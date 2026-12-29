package postgresql

import (
	"context"

	"github.com/jackc/pgx/v5"
	"phonebook.astu.ru/pkg/models"
)

const empFields = `id,coalesce(fio,''),coalesce(unit,''),coalesce(job_title,''),coalesce(email,''),
 coalesce(cabinet,''),coalesce(external_phone,''),coalesce(short_num,''),coalesce(unit_general,''),coalesce(serialnum,0),coalesce(parent,''),xmin::text`

func listEmployees(ctx context.Context, db reader) ([]models.Employee, error) {
	rows, err := db.Query(ctx, "SELECT "+empFields+" FROM employees ORDER BY serialnum NULLS LAST,id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[models.Employee])
}
func (s *Store) Employees(ctx context.Context) ([]models.Employee, error) {
	return listEmployees(ctx, s.DB)
}

func (s *Store) SaveEmployee(ctx context.Context, e models.Employee, create bool) (models.Employee, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM units WHERE label=$1)", e.Unit).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrUnit
		}
		args := []any{e.Fio, e.Unit, e.JobTitle, e.Email, e.Cabinet, e.ShortNum, e.UnitGen, e.SerialNum, e.Parent, e.ExternalPhone}
		stmt := `INSERT INTO employees(fio,unit,job_title,email,cabinet,short_num,unit_general,serialnum,parent,external_phone)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10::text,''))`
		if !create {
			stmt = `UPDATE employees SET
    fio=CASE WHEN fio IS NULL AND $1::text='' THEN NULL ELSE $1 END,
    unit=$2,job_title=CASE WHEN job_title IS NULL AND $3::text='' THEN NULL ELSE $3 END,
    email=CASE WHEN email IS NULL AND $4::text='' THEN NULL ELSE $4 END,
    cabinet=CASE WHEN cabinet IS NULL AND $5::text='' THEN NULL ELSE $5 END,
    short_num=CASE WHEN short_num IS NULL AND $6::text='' THEN NULL ELSE $6 END,
    unit_general=CASE WHEN unit_general IS NULL AND $7::text='' THEN NULL ELSE $7 END,
    serialnum=CASE WHEN serialnum IS NULL AND $8::integer=0 THEN NULL ELSE $8 END,
    parent=CASE WHEN parent IS NULL AND $9::text='' THEN NULL ELSE $9 END,
    external_phone=NULLIF($10::text,'')
    WHERE id=$11 AND xmin::text=$12`
			args = append(args, e.ID, e.Version)
		}
		return tx.QueryRow(ctx, stmt+" RETURNING id,xmin::text", args...).Scan(&e.ID, &e.Version)
	})
	return e, err
}

func (s *Store) DeleteEmployee(ctx context.Context, id int, version string) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "DELETE FROM employees WHERE id=$1 AND xmin::text=$2 RETURNING id", id, version).Scan(&id)
	})
}
