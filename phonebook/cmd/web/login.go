package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const cookieName = "phonebook_session"
const sessionTTL = 8 * time.Hour

type session struct {
	csrf    string
	expires time.Time
}
type sessionStore struct {
	mu      sync.Mutex
	entries map[string]session
}

func token() (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

func (s *sessionStore) start(old string) (string, error) {
	id, err := token()
	if err != nil {
		return "", err
	}
	csrf, err := token()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = make(map[string]session)
	}
	now := time.Now()
	for k, v := range s.entries {
		if !now.Before(v.expires) {
			delete(s.entries, k)
		}
	}
	delete(s.entries, old)
	s.entries[id] = session{csrf: csrf, expires: now.Add(sessionTTL)}
	return id, nil
}

func (s *sessionStore) get(id string) (session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.entries[id]
	if ok && !time.Now().Before(v.expires) {
		delete(s.entries, id)
		return session{}, false
	}
	return v, ok
}
func (s *sessionStore) end(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, id)
}

func sessionID(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func (app *application) setCookie(w http.ResponseWriter, id string) {
	age := int(sessionTTL.Seconds())
	if id == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: id, Path: "/", MaxAge: age, HttpOnly: true, Secure: app.secure, SameSite: http.SameSiteLaxMode})
}

type loginView struct {
	Error string
	Retry int
	Wait  string
}

// Отдельная cookie для попыток входа не даёт прав администратора.
func loginBrowser(r *http.Request) (string, error) {
	if c, err := r.Cookie(browserCookie); err == nil && len(c.Value) == 64 {
		if raw, err := hex.DecodeString(c.Value); err == nil {
			return hex.EncodeToString(raw), nil
		}
	}
	return token()
}

func (app *application) rememberBrowser(w http.ResponseWriter, id string) {
	http.SetCookie(w, &http.Cookie{Name: browserCookie, Value: id, Path: "/author", MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, Secure: app.secure, SameSite: http.SameSiteLaxMode})
}

func (app *application) login(w http.ResponseWriter, r *http.Request) {
	if app.username == "" {
		http.Error(w, "Вход временно отключён. Проверьте настройки администратора.", http.StatusServiceUnavailable)
		return
	}
	post := r.Method == http.MethodPost
	if !post {
		if _, ok := app.sessions.get(sessionID(r)); ok {
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		}
	}
	browser, err := loginBrowser(r)
	if err != nil {
		http.Error(w, "Не удалось открыть форму входа", 500)
		return
	}
	var verify func() bool
	if post {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if r.ParseForm() != nil {
			http.Error(w, "Некорректная форма", 400)
			return
		}
		verify = func() bool {
			password := sha256.Sum256([]byte(r.PostForm.Get("password")))
			return subtle.ConstantTimeCompare(password[:], app.password[:]) == 1 && r.PostForm.Get("login") == app.username
		}
	}
	result := app.attempts.check(browser, app.loginIP(r), verify)
	if result.full {
		http.Error(w, "Вход временно недоступен. Повторите попытку позже.", http.StatusServiceUnavailable)
		return
	}
	if !post || result.remaining > 0 || result.retry > 0 {
		app.rememberBrowser(w, browser)
	}
	if result.retry > 0 {
		seconds := int((result.retry + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusTooManyRequests)
		app.render(w, "login.html", loginView{Retry: seconds, Wait: fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)})
		return
	}
	if !post {
		app.render(w, "login.html", loginView{})
		return
	}
	if result.remaining > 0 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		message := "Неверный логин или пароль. Осталась одна попытка."
		if result.remaining == 2 {
			message = "Неверный логин или пароль. Осталось две попытки."
		}
		app.render(w, "login.html", loginView{Error: message})
		return
	}
	id, err := app.sessions.start(sessionID(r))
	if err != nil {
		http.Error(w, "Не удалось открыть сессию", 500)
		return
	}
	app.setCookie(w, id)
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (app *application) requireAdmin(next func(http.ResponseWriter, *http.Request, session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, ok := app.sessions.get(sessionID(r))
		if !ok {
			if (r.URL.Path == "/admin" && !wantsJSON(r)) || r.URL.Path == "/logout" {
				http.Redirect(w, r, "/author", http.StatusSeeOther)
				return
			}
			http.Error(w, "Войдите повторно", http.StatusUnauthorized)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			csrf := r.Header.Get("X-CSRF-Token")
			if r.URL.Path == "/logout" {
				r.Body = http.MaxBytesReader(w, r.Body, 4096)
				csrf = r.PostFormValue("csrf")
			}
			if subtle.ConstantTimeCompare([]byte(csrf), []byte(s.csrf)) != 1 {
				http.Error(w, "Обновите страницу", 403)
				return
			}
		}
		next(w, r, s)
	}
}
func (app *application) logout(w http.ResponseWriter, r *http.Request, _ session) {
	app.sessions.end(sessionID(r))
	app.setCookie(w, "")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
