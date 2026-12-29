package postgresql

import (
	"context"
	"github.com/jackc/pgx/v5"
	"phonebook.astu.ru/pkg/models"
)

func listUnits(ctx context.Context, db reader) ([]models.Unit, error) {
	rows, err := db.Query(ctx, `SELECT id,coalesce(label,''),coalesce(serialnum,0),coalesce(visible,0),
  coalesce(email,''),coalesce(phone,''),xmin::text FROM units ORDER BY serialnum NULLS LAST,id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[models.Unit])
}
func (s *Store) Units(ctx context.Context) ([]models.Unit, error) { return listUnits(ctx, s.DB) }

// Находим исходные варианты названия с учётом старых пробелов и регистра.
func links(ctx context.Context, tx pgx.Tx, label string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT unit FROM employees UNION SELECT unit_general FROM employees`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name *string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if name != nil && models.Key(label) != "" && models.Key(*name) == models.Key(label) {
			names = append(names, *name)
		}
	}
	return names, rows.Err()
}

func currentLabel(ctx context.Context, tx pgx.Tx, id int, version string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, "SELECT coalesce(label,'') FROM units WHERE id=$1 AND xmin::text=$2 FOR UPDATE", id, version).Scan(&name)
	return name, err
}

func (s *Store) SaveUnit(ctx context.Context, u models.Unit, create bool) (models.Unit, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		all, err := listUnits(ctx, tx)
		if err != nil {
			return err
		}
		phone := u.Phone
		unchanged := false
		for _, v := range all {
			if !create && v.ID == u.ID && models.ExternalNumbers(v.Phone) == u.Phone {
				// При правке других полей оставляем исходное значение в БД.
				phone = v.Phone
				unchanged = true
			}
			if (create || v.ID != u.ID) && models.Key(v.Label) == models.Key(u.Label) {
				return ErrDuplicate
			}
		}
		if !unchanged && !models.ValidDepartmentPhones(phone) {
			return ErrPhone
		}
		if create {
			return tx.QueryRow(ctx, `INSERT INTO units(label,serialnum,visible,email,phone)
    VALUES($1,$2,$3,$4,$5) RETURNING id,xmin::text`, u.Label, u.SerialNum, u.Visible, u.Email, u.Phone).Scan(&u.ID, &u.Version)
		}
		old, err := currentLabel(ctx, tx, u.ID, u.Version)
		if err != nil {
			return err
		}
		if old != u.Label {
			for _, v := range all {
				if v.ID != u.ID && models.Key(v.Label) == models.Key(old) {
					return ErrDuplicate
				}
			}
		}
		err = tx.QueryRow(ctx, `UPDATE units SET label=$1,
   serialnum=CASE WHEN serialnum IS NULL AND $2::integer=0 THEN NULL ELSE $2 END,
   visible=$3,email=CASE WHEN email IS NULL AND $4::text='' THEN NULL ELSE $4 END,
   phone=CASE WHEN phone IS NULL AND $5::text='' THEN NULL ELSE $5 END
   WHERE id=$6 RETURNING xmin::text`, u.Label, u.SerialNum, u.Visible, u.Email, phone, u.ID).Scan(&u.Version)
		if err != nil || old == u.Label {
			return err
		}
		names, err := links(ctx, tx, old)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE employees SET
   unit=CASE WHEN unit=ANY($1::text[]) THEN $2 ELSE unit END,
   unit_general=CASE WHEN unit_general=ANY($1::text[]) THEN $2 ELSE unit_general END
   WHERE unit=ANY($1::text[]) OR unit_general=ANY($1::text[])`, names, u.Label)
		return err
	})
	return u, err
}

func (s *Store) DeleteUnit(ctx context.Context, id int, version string) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		label, err := currentLabel(ctx, tx, id, version)
		if err != nil {
			return err
		}
		names, err := links(ctx, tx, label)
		if err != nil {
			return err
		}
		if len(names) > 0 {
			return ErrLinked
		}
		return tx.QueryRow(ctx, "DELETE FROM units WHERE id=$1 RETURNING id", id).Scan(&id)
	})
}
