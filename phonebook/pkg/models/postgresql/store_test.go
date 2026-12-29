package postgresql

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"phonebook.astu.ru/pkg/models"
)

// Отдельная тестовая БД. Запросы ограничены временной схемой соединения.
func TestStore(t *testing.T) {
	dsn := os.Getenv("PHONEBOOK_TEST_DSN")
	if dsn == "" {
		t.Skip("set PHONEBOOK_TEST_DSN to run PostgreSQL integration checks")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("test DSN")
	}
	cfg.MaxConns = 1
	cfg.ConnConfig.RuntimeParams["search_path"] = "pg_temp"
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(ctx, `
 CREATE TEMP TABLE units (id serial primary key,label text,serialnum int,visible int,email text,phone text);
 CREATE TEMP TABLE employees (id serial primary key,fio text,unit text,job_title text,email text,
 cabinet text,external_phone text,short_num text,unit_general text,serialnum int,parent text);
 CREATE TEMP TABLE table_audit (last_modified timestamp);`)
	if err != nil {
		t.Fatal(err)
	}
	s := Store{DB: db}
	if d, err := s.LastModified(ctx); err != nil || d != "" {
		t.Fatal(d, err)
	}
	u, err := s.SaveUnit(ctx, models.Unit{Label: "Кафедра", Visible: 1}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveUnit(ctx, models.Unit{Label: " кафедра "}, true); err != ErrDuplicate {
		t.Fatal(err)
	}
	e, err := s.SaveEmployee(ctx, models.Employee{Unit: u.Label, UnitGen: u.Label, Fio: "Тест", ExternalPhone: "12-34-56", ShortNum: "001"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteUnit(ctx, u.ID, u.Version); err != ErrLinked {
		t.Fatal(err)
	}
	u.Label = "Обновлено"
	u, err = s.SaveUnit(ctx, u, false)
	if err != nil {
		t.Fatal(err)
	}
	_, staff, err := s.Snapshot(ctx)
	if err != nil || len(staff) != 1 || staff[0].Unit != u.Label || staff[0].UnitGen != u.Label || staff[0].ExternalPhone != "12-34-56" {
		t.Fatal(staff, err)
	}
	if err = s.DeleteEmployee(ctx, e.ID, e.Version); err != ErrChanged {
		t.Fatal(err)
	}
	e = staff[0]
	e.Fio = "Новая запись"
	e.ExternalPhone = ""
	saved, err := s.SaveEmployee(ctx, e, false)
	if err != nil {
		t.Fatal(err)
	}
	staff, err = s.Employees(ctx)
	if err != nil || len(staff) != 1 || staff[0].ExternalPhone != "" || staff[0].ShortNum != "001" {
		t.Fatal(staff, err)
	}
	if _, err = s.SaveEmployee(ctx, e, false); err != ErrChanged {
		t.Fatal(err)
	}
	if err = s.DeleteEmployee(ctx, saved.ID, saved.Version); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteUnit(ctx, u.ID, u.Version); err != nil {
		t.Fatal(err)
	}
}
