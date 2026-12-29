package main

import (
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBrowserLock(t *testing.T) {
	app, h := fixture(t)
	now := time.Unix(100000, 0)
	app.attempts.clock = func() time.Time { return now }
	active := signIn(t, h, nil)
	get := request(h, "GET", "/author", "", nil, "")
	cookies := get.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != browserCookie || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].Path != "/author" {
		t.Fatal("login cookie")
	}
	browser := cookies[0]
	for i, form := range []string{"login=wrong&password=test-only", "login=admin&password=bad", "login=admin&password=bad"} {
		w := request(h, "POST", "/author", form, browser, "")
		if i < 2 {
			if w.Code != 401 || !strings.Contains(w.Body.String(), []string{"две попытки", "одна попытка"}[i]) {
				t.Fatal(i, w.Code, w.Body.String())
			}
		} else if w.Code != 429 || w.Header().Get("Retry-After") != "3600" || !strings.Contains(w.Body.String(), "01:00:00") {
			t.Fatal(w.Code, w.Body.String())
		}
		for _, c := range w.Result().Cookies() {
			if c.Name == cookieName {
				t.Fatal("unexpected session")
			}
		}
	}
	// Другой браузер за тем же адресом и открытая сессия продолжают работать.
	signIn(t, h, nil)
	if w := request(h, "GET", "/admin", "", active, ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	now = now.Add(time.Hour - time.Millisecond)
	for _, method := range []string{"GET", "POST"} {
		w := request(h, method, "/author", "login=admin&password=test-only", browser, "")
		if w.Code != 429 || w.Header().Get("Retry-After") != "1" || strings.Contains(w.Body.String(), "name=\"password\"") {
			t.Fatal(method, w.Code, w.Body.String())
		}
	}
	now = now.Add(time.Millisecond)
	signIn(t, h, browser)
}

func TestCorrectPasswordResetsBrowser(t *testing.T) {
	_, h := fixture(t)
	browser := request(h, "GET", "/author", "", nil, "").Result().Cookies()[0]
	for i := 0; i < 2; i++ {
		if w := request(h, "POST", "/author", "login=admin&password=no", browser, ""); w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
	signIn(t, h, browser)
	w := request(h, "POST", "/author", "login=admin&password=no", browser, "")
	if w.Code != 401 || !strings.Contains(w.Body.String(), "две попытки") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestIPLockAndRollingWindow(t *testing.T) {
	app, h := fixture(t)
	now := time.Unix(100000, 0)
	app.attempts.clock = func() time.Time { return now }
	// Каждый запрос идёт без cookie. Первая ошибка выйдет за пределы часа.
	fail := func(want int) {
		w := request(h, "POST", "/author", "login=admin&password=bad", nil, "")
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
	}
	fail(401)
	now = now.Add(30 * time.Minute)
	for i := 0; i < 10; i++ {
		fail(401)
	}
	now = now.Add(30 * time.Minute)
	fail(401)
	signIn(t, h, nil)
	fail(429)
	if w := request(h, "POST", "/author", "login=admin&password=test-only", nil, ""); w.Code != 429 || w.Header().Get("Retry-After") != "3600" {
		t.Fatal(w.Code)
	}
	other := httptest.NewRequest("GET", "/author", nil)
	other.RemoteAddr = "192.0.2.7:4040"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, other)
	if w.Code != 200 {
		t.Fatal("other IP", w.Code)
	}
	now = now.Add(time.Hour)
	signIn(t, h, nil)
}

func TestLoginProxy(t *testing.T) {
	app, _ := fixture(t)
	r := httptest.NewRequest("GET", "/author", nil)
	r.RemoteAddr = "[::ffff:127.0.0.1]:1234"
	r.Header.Set("X-Real-IP", "192.0.2.5")
	r.Header.Set("X-Forwarded-For", "192.0.2.6")
	if app.loginIP(r) != "127.0.0.1" {
		t.Fatal("untrusted header")
	}
	app.trustedProxy = netip.MustParseAddr("127.0.0.1")
	if app.loginIP(r) != "192.0.2.5" {
		t.Fatal("trusted proxy")
	}
	r.Header.Set("X-Real-IP", "192.0.2.5, 192.0.2.6")
	if app.loginIP(r) != "127.0.0.1" {
		t.Fatal("multiple addresses")
	}
}

func TestConcurrentLoginLimit(t *testing.T) {
	for _, limit := range []int{browserThreshold, ipThreshold} {
		var l loginLimiter
		var checks atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 64; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				key := "same"
				if limit == ipThreshold {
					key = strconv.Itoa(i)
				}
				l.check(key, "192.0.2.1", func() bool { checks.Add(1); return false })
			}(i)
		}
		wg.Wait()
		if int(checks.Load()) != limit {
			t.Fatalf("checked %d passwords, want %d", checks.Load(), limit)
		}
	}
}
