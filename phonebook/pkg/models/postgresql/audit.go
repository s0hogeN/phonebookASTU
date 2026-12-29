package postgresql

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"phonebook.astu.ru/pkg/models"
)

type Store struct{ DB *pgxpool.Pool }

var (
	ErrChanged   = errors.New("Запись изменили или удалили. Обновите список и проверьте данные.")
	ErrDuplicate = errors.New("Такое название уже есть. Укажите уникальное название подразделения.")
	ErrLinked    = errors.New("В подразделении есть сотрудники или ссылки на него. Сначала перенесите записи.")
	ErrPhone     = errors.New("Укажите до трёх внешних номеров без добавочного. Добавочный номер задаётся в карточке сотрудника.")
	ErrUnit      = errors.New("Выберите существующее подразделение из списка.")
)

func (s *Store) LastModified(ctx context.Context) (string, error) {
	var date string
	err := s.DB.QueryRow(ctx, `SELECT COALESCE(to_char(max(last_modified),'DD.MM.YYYY'),'') FROM table_audit`).Scan(&date)
	return date, err
}

type reader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// Поиск и выгрузка видят один и тот же снимок обеих таблиц при переименовании отдела.
func (s *Store) Snapshot(ctx context.Context) ([]models.Unit, []models.Employee, error) {
	var units []models.Unit
	var staff []models.Employee
	err := pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		units, err = listUnits(ctx, tx)
		if err != nil {
			return err
		}
		staff, err = listEmployees(ctx, tx)
		return err
	})
	return units, staff, err
}

// Ссылки на отдел хранятся строками. Сериализуем короткие операции записи
// справочника между его экземплярами, не блокируя чтение.
func (s *Store) write(ctx context.Context, fn func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(716420,1)"); err != nil {
			return err
		}
		return fn(tx)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrChanged
	}
	return err
}
