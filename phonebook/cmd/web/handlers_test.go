package main

import (
	"crypto/sha256"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"phonebook.astu.ru/pkg/models"
)

func fixture(t *testing.T) (*application, http.Handler) {
	t.Helper()
	pages, err := template.ParseGlob("../../ui/html/*.html")
	if err != nil {
		t.Fatal(err)
	}

	app := &application{pages: pages, username: "admin", password: sha256.Sum256([]byte("test-only")), secure: true}
	return app, app.routes()
}
func request(h http.Handler, method, path, body string, c *http.Cookie, csrf string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if c != nil {
		r.AddCookie(c)
	}
	if method == "POST" {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("X-CSRF-Token", csrf)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func signIn(t *testing.T, h http.Handler, old *http.Cookie) *http.Cookie {
	t.Helper()
	w := request(h, "POST", "/author", "login=admin&password=test-only", old, "")
	if w.Code != 303 || len(w.Result().Cookies()) != 1 {
		t.Fatal("login", w.Code)
	}
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 28800 {
		t.Fatal("cookie flags")
	}
	return c
}

func TestIndependentSessions(t *testing.T) {
	app, h := fixture(t)
	bad := request(h, "POST", "/author", "login=admin&password=wrong", nil, "")
	if bad.Code != 401 || len(bad.Result().Cookies()) != 1 || bad.Result().Cookies()[0].Name != browserCookie {
		t.Fatal("bad password accepted")
	}
	check := func(c *http.Cookie, code int) {
		t.Helper()
		w := request(h, "GET", "/admin", "", c, "")
		if w.Code != code || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("admin", w.Code)
		}
	}
	a := signIn(t, h, nil)
	check(nil, 303)
	check(a, 200)
	b := signIn(t, h, nil)
	request(h, "GET", "/author", "", nil, "")
	request(h, "GET", "/author", "", a, "")
	check(a, 200)
	check(b, 200)
	s, _ := app.sessions.get(a.Value)
	if w := request(h, "POST", "/logout", "csrf=wrong", a, ""); w.Code != 403 {
		t.Fatal("logout without CSRF")
	}
	check(a, 200)
	w := request(h, "POST", "/logout", "csrf="+s.csrf, a, "")
	if w.Code != 303 || w.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatal("logout")
	}
	check(a, 303)
	check(b, 200)
	c := signIn(t, h, b)
	check(b, 303)
	check(c, 200)
	app.sessions.entries[c.Value] = session{expires: time.Now().Add(-time.Minute)}
	check(c, 303)
}
func TestSessionConcurrency(t *testing.T) {
	var store sessionStore
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, err := store.start("")
			if err != nil {
				t.Error(err)
				return
			}
			if _, ok := store.get(id); !ok {
				t.Error("missing session")
			}
			store.end(id)
		}()
	}
	wg.Wait()
	if len(store.entries) != 0 {
		t.Fatal("sessions not revoked")
	}
}

func TestProtectedAPI(t *testing.T) {
	app, h := fixture(t)
	c := signIn(t, h, nil)
	for _, route := range []string{"GET /api/employees", "POST /api/employees", "PUT /api/employees/empup", "DELETE /api/employees/empdel", "GET /api/units", "POST /api/units", "PUT /api/units/unitsup", "DELETE /api/unitsdel", "GET /admin/session"} {
		method, path, _ := strings.Cut(route, " ")
		if w := request(h, method, path, "", nil, ""); w.Code != 401 {
			t.Errorf("%s returned %d", route, w.Code)
		}
		if method != "GET" {
			if w := request(h, method, path, "", c, ""); w.Code != 403 {
				t.Errorf("%s without CSRF returned %d", route, w.Code)
			}
		}
	}
	s, _ := app.sessions.get(c.Value)
	if w := request(h, "PUT", "/api/employees/empup?id=2", `{"fio":"А"}`, c, s.csrf); w.Code != 400 {
		t.Fatalf("partial update: %v", w.Code)
	}
	if w := request(h, "DELETE", "/api/unitsdel?id=2", "", c, s.csrf); w.Code != 400 {
		t.Fatalf("missing version: %v", w.Code)
	}
}

func TestConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PHONEBOOK_DSN", "")
	t.Setenv("PHONEBOOK_ADMIN_PASSWORD", "")
	if _, err := adminConfig(); err == nil {
		t.Fatal("missing config")
	}
	for name, data := range map[string]string{
		"db.json":    `{"login":"user","pass":"a:b@/?#","host":"localhost","port":"5432"}`,
		"admin.json": `{"login":"manager","pass":"test-only"}`,
	} {
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := adminConfig()
	if err != nil || c.Login != "manager" || c.Pass != "test-only" {
		t.Fatal("admin config")
	}
	cfg, err := dbConfig("")
	if err != nil || cfg.ConnConfig.Database != "phonebook" || cfg.ConnConfig.Password != "a:b@/?#" {
		t.Fatal("db config")
	}
	t.Setenv("PHONEBOOK_ADMIN_PASSWORD", "override")
	c, err = adminConfig()
	if err != nil || c.Pass != "override" {
		t.Fatal("environment")
	}
}
func TestDepartmentSearch(t *testing.T) {
	units := []models.Unit{{ID: 1, Label: "Отдел", Visible: 1}, {ID: 2, Label: "Секция"}, {ID: 3, Label: "Отдел кадров", Visible: 1}}
	staff := []models.Employee{{ID: 1, Unit: " Отдел ", Fio: "Иванов"}, {ID: 2, Unit: "Секция", UnitGen: "ОТДЕЛ"}, {ID: 3, Unit: "Отдел кадров"}}
	id := 1
	g := group(units, staff, "", &id)
	if len(g) != 2 || len(g[0].Employees) != 1 || len(g[1].Employees) != 1 {
		t.Fatal(g)
	}
	if len(group(units, staff, "иванов", nil)) != 1 {
		t.Fatal("search")
	}
	if len(group(units, staff, "%", nil)) != 0 {
		t.Fatal("wildcard")
	}
}
