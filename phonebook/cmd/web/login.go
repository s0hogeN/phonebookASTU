package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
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

func (app *application) login(w http.ResponseWriter, r *http.Request) {
	if app.username == "" {
		http.Error(w, "Вход временно отключён. Проверьте настройки администратора.", http.StatusServiceUnavailable)
		return
	}
	if r.Method != http.MethodPost {
		if _, ok := app.sessions.get(sessionID(r)); ok {
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		}
		app.render(w, "login.html", "")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if r.ParseForm() != nil {
		http.Error(w, "Некорректная форма", 400)
		return
	}
	password := sha256.Sum256([]byte(r.PostForm.Get("password")))
	if subtle.ConstantTimeCompare(password[:], app.password[:]) != 1 || r.PostForm.Get("login") != app.username {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		app.render(w, "login.html", "Неверный логин или пароль")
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
