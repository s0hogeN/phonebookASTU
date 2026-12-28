package main

import (
	"context"
	"net/http"
	"time"
)

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", app.home)
	mux.HandleFunc("GET /search", app.search)
	mux.HandleFunc("GET /download-excel", app.excelDownload)
	mux.HandleFunc("GET /author", app.login)
	mux.HandleFunc("POST /author", app.login)
	mux.HandleFunc("GET /admin", app.requireAdmin(app.admin))
	mux.HandleFunc("POST /logout", app.requireAdmin(app.logout))
	mux.HandleFunc("GET /admin/session", app.requireAdmin(func(w http.ResponseWriter, _ *http.Request, s session) {
		sendJSON(w, map[string]string{"csrf": s.csrf})
	}))
	for _, route := range []string{"GET /api/employees", "POST /api/employees", "PUT /api/employees/empup", "DELETE /api/employees/empdel"} {
		mux.HandleFunc(route, app.requireAdmin(app.employees))
	}
	for _, route := range []string{"GET /api/units", "POST /api/units", "PUT /api/units/unitsup", "DELETE /api/unitsdel"} {
		mux.HandleFunc(route, app.requireAdmin(app.units))
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("./ui/static/"))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; object-src 'none'")
		if r.Method != "GET" && r.Method != "HEAD" && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Запрос отклонён", 403)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}
