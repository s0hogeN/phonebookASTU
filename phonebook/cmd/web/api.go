package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"phonebook.astu.ru/pkg/models"
)

// При обновлении проверяем все поля, чтобы неполный JSON не обнулил данные.
func decode(w http.ResponseWriter, r *http.Request, v any, required string) bool {
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
		http.Error(w, "Ожидался JSON", 415)
		return false
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
	var fields map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err != nil || json.Unmarshal(b, &fields) != nil || dec.Decode(v) != nil {
		http.Error(w, "Некорректный формат записи.", 400)
		return false
	}
	if r.Method == "PUT" {
		for _, k := range strings.Fields(required) {
			if val, ok := fields[k]; !ok || string(val) == "null" {
				http.Error(w, "Не хватает полей записи.", 400)
				return false
			}
		}
	}
	return true
}

func identifier(w http.ResponseWriter, r *http.Request, bodyID int, version string) (int, bool) {
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || (bodyID != 0 && bodyID != id) || version == "" {
		http.Error(w, "Не указан ID или версия записи.", 400)
		return 0, false
	}
	return id, true
}

func (app *application) employees(w http.ResponseWriter, r *http.Request, _ session) {
	ctx := r.Context()
	switch r.Method {
	case "GET", "HEAD":
		rows, err := app.store.Employees(ctx)
		if err != nil {
			databaseError(w, err)
			return
		}
		sendJSON(w, rows)
	case "DELETE":
		version := r.Header.Get("X-Record-Version")
		id, ok := identifier(w, r, 0, version)
		if !ok {
			return
		}
		if err := app.store.DeleteEmployee(ctx, id, version); err != nil {
			databaseError(w, err)
			return
		}
		w.WriteHeader(204)
	default:
		var e models.Employee
		if !decode(w, r, &e, "fio unit job_title email cabinet external_phone short_num unit_general serialnum parent") {
			return
		}
		if r.Method == "PUT" {
			id, ok := identifier(w, r, e.ID, e.Version)
			if !ok {
				return
			}
			e.ID = id
		}
		e.ExternalPhone = strings.TrimSpace(e.ExternalPhone)
		if e.ExternalPhone != "" && models.DialNumber(e.ExternalPhone) == "" {
			http.Error(w, "Введите один внешний номер с кодом города или оставьте поле пустым.", 422)
			return
		}
		if strings.TrimSpace(e.Unit) == "" || strings.TrimSpace(e.Fio+e.JobTitle+e.Email+e.ShortNum+e.ExternalPhone+e.Cabinet) == "" {
			http.Error(w, "Выберите подразделение и заполните данные сотрудника.", 422)
			return
		}
		saved, err := app.store.SaveEmployee(ctx, e, r.Method == "POST")
		if err != nil {
			databaseError(w, err)
			return
		}
		sendJSON(w, saved)
	}
}

func (app *application) units(w http.ResponseWriter, r *http.Request, _ session) {
	ctx := r.Context()
	switch r.Method {
	case "GET", "HEAD":
		rows, err := app.store.Units(ctx)
		if err != nil {
			databaseError(w, err)
			return
		}
		for i := range rows {
			rows[i].Phone = models.ExternalNumbers(rows[i].Phone)
		}
		sendJSON(w, rows)
	case "DELETE":
		version := r.Header.Get("X-Record-Version")
		id, ok := identifier(w, r, 0, version)
		if !ok {
			return
		}
		if err := app.store.DeleteUnit(ctx, id, version); err != nil {
			databaseError(w, err)
			return
		}
		w.WriteHeader(204)
	default:
		var u models.Unit
		if !decode(w, r, &u, "label serialnum visible email phone") {
			return
		}
		if r.Method == "PUT" {
			id, ok := identifier(w, r, u.ID, u.Version)
			if !ok {
				return
			}
			u.ID = id
		}
		u.Label = strings.TrimSpace(u.Label)
		u.Phone = strings.TrimSpace(u.Phone)
		if u.Label == "" || (u.Visible != 0 && u.Visible != 1) {
			http.Error(w, "Проверьте название и видимость подразделения.", 422)
			return
		}
		saved, err := app.store.SaveUnit(ctx, u, r.Method == "POST")
		if err != nil {
			databaseError(w, err)
			return
		}
		sendJSON(w, saved)
	}
}
