package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"phonebook.astu.ru/pkg/models"
	"phonebook.astu.ru/pkg/models/postgresql"
)

func (app *application) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := app.pages.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("Шаблон %s: %v", name, err)
	}
}
func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

func sendJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("Ответ JSON: %T", err)
	}
}

func databaseError(w http.ResponseWriter, err error) {
	switch err {
	case postgresql.ErrChanged, postgresql.ErrLinked, postgresql.ErrDuplicate:
		http.Error(w, err.Error(), 409)
		return
	case postgresql.ErrUnit, postgresql.ErrPhone:
		http.Error(w, err.Error(), 422)
		return
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		log.Printf("PostgreSQL SQLSTATE=%s", pgErr.Code)
		if pgErr.Code == "42703" && strings.Contains(pgErr.Message, "external_phone") {
			http.Error(w, "Обновите базу справочника. Выполните миграцию 001_employee_external_phone.sql.", http.StatusServiceUnavailable)
			return
		}
		if strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23") {
			http.Error(w, "Проверьте значения полей и ограничения таблицы.", 422)
			return
		}
	} else {
		log.Printf("Ошибка обращения к PostgreSQL: %T", err)
	}
	http.Error(w, "База данных временно недоступна. Повторите попытку.", http.StatusServiceUnavailable)
}

func (app *application) home(w http.ResponseWriter, r *http.Request) {
	units, err := app.store.Units(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	last, err := app.store.LastModified(r.Context())
	if err != nil {
		log.Printf("Дата обновления недоступна (%T)", err)
	}
	app.render(w, "main.html", struct {
		Units   []models.Unit
		LastMod string
	}{units, last})
}

func (app *application) admin(w http.ResponseWriter, r *http.Request, s session) {
	if wantsJSON(r) {
		units, employees, err := app.store.Snapshot(r.Context())
		if err != nil {
			databaseError(w, err)
			return
		}
		sendJSON(w, group(units, employees, "", nil))
		return
	}
	app.render(w, "adminForm.html", s.csrf)
}

// visible управляет пунктом меню. Как и в исходной версии, в поиск и
// выгрузку входят также дочерние отделы без собственной кнопки.
func group(units []models.Unit, staff []models.Employee, query string, selected *int) []models.Group {
	out := make([]models.Group, 0, len(units))
	index := map[string]int{}
	target := ""
	for _, u := range units {
		u.Version = ""
		if selected != nil && u.ID == *selected && u.Visible == 1 {
			target = models.Key(u.Label)
		}
		key := models.Key(u.Label)
		if _, ok := index[key]; !ok {
			index[key] = len(out)
		}
		u.Phone = models.ExternalNumbers(u.Phone)
		out = append(out, models.Group{Unit: u, Phones: models.DepartmentPhones(u.Phone), Employees: []models.Employee{}})
	}
	if selected != nil && target == "" {
		return []models.Group{}
	}
	q := models.Key(query)
	matches := make([]bool, len(out))
	phoneMatches := make([]bool, len(out))
	for i, g := range out {
		matches[i] = q == "" || strings.Contains(models.Key(g.Unit.Label+" "+g.Unit.Email), q)
		phoneMatches[i] = strings.Contains(models.Key(g.Unit.Phone), q) || models.MatchesPhone(g.Phones, q)
	}
	for _, e := range staff {
		k := models.Key(e.Unit)
		i, ok := index[k]
		if !ok || k == "" {
			continue
		}
		if selected != nil && k != target && models.Key(e.UnitGen) != target {
			continue
		}
		phoneMatch := phoneMatches[i]
		if e.ExternalPhone != "" {
			phoneMatch = strings.Contains(models.Key(e.ExternalPhone), q) || models.MatchesPhone(out[i].EmployeePhones(e), q)
		}
		if !matches[i] && !phoneMatch && !strings.Contains(models.Key(strings.Join([]string{e.Fio, e.JobTitle, e.Email, e.Cabinet, e.ShortNum, e.Unit, e.UnitGen}, " ")), q) {
			continue
		}
		e.Version = ""
		out[i].Employees = append(out[i].Employees, e)
	}
	filtered := out[:0]
	for i, g := range out {
		if len(g.Employees) > 0 || (selected != nil && g.Unit.ID == *selected) ||
			(selected == nil && (matches[i] || phoneMatches[i])) {
			g.PhoneRuns = g.Runs()
			filtered = append(filtered, g)
		}
	}
	return filtered
}

func (app *application) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var id *int
	if r.URL.Query().Has("unit_id") {
		n, err := strconv.Atoi(r.URL.Query().Get("unit_id"))
		if err != nil {
			http.Error(w, "Некорректное подразделение", 400)
			return
		}
		id = &n
	}
	if id == nil && q == "" {
		sendJSON(w, []models.Group{})
		return
	}
	units, staff, err := app.store.Snapshot(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	sendJSON(w, group(units, staff, q, id))
}
