package store

import (
	"context"
	"database/sql"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

func (s Store) Categories(ctx context.Context) ([]model.Category, error) {
	rows, e := s.QueryContext(ctx, `SELECT id,coalesce(code,''),name,color,sort_order,description,is_system,updated_at,
 (SELECT count(*) FROM collection_tasks WHERE category_id=c.id),
 (SELECT count(*) FROM items WHERE category_id=c.id)
 FROM categories c ORDER BY sort_order,id`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []model.Category{}
	for rows.Next() {
		var c model.Category
		if e = rows.Scan(&c.ID, &c.Code, &c.Name, &c.Color, &c.Order, &c.Description, &c.System, &c.Updated, &c.Tasks, &c.Items); e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s Store) SaveCategory(ctx context.Context, c model.Category) (int64, error) {
	args := []any{c.Name, c.Color, c.Order, c.Description}
	q := `INSERT INTO categories(name,color,sort_order,description) VALUES($1,$2,$3,$4) RETURNING id`
	if c.ID != 0 {
		q = `UPDATE categories SET name=$1,color=$2,sort_order=$3,description=$4,updated_at=now() WHERE id=$5 AND code IS NULL RETURNING id`
		args = append(args, c.ID)
	}
	var id int64
	err := s.QueryRowContext(ctx, q, args...).Scan(&id)
	return id, err
}

// Lock the source before checking references. A move and deletion must succeed together.
func (s Store) DeleteCategory(ctx context.Context, id, target int64) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var locked int64
	if e = tx.QueryRowContext(ctx, `SELECT id FROM categories WHERE id=$1 AND code IS NULL FOR UPDATE`, id).Scan(&locked); e != nil {
		return e
	}
	var busy bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM collection_tasks WHERE category_id=$1)
 OR EXISTS(SELECT 1 FROM collection_runs WHERE category_id=$1 AND status IN ('queued','running','waiting_age'))`, id).Scan(&busy)
	if e != nil {
		return e
	}
	if busy {
		return ErrInUse
	}
	if target > 0 {
		if _, e = tx.ExecContext(ctx, "UPDATE items SET category_id=$1,category_locked=true WHERE category_id=$2", target, id); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM categories WHERE id=$1", id); e != nil {
		return e
	}
	return tx.Commit()
}

func (s Store) MoveItems(ctx context.Context, ids []int64, target int64) (int64, error) {
	result, e := s.ExecContext(ctx, "UPDATE items SET category_id=$1,category_locked=true WHERE id=ANY($2)", target, pq.Array(ids))
	if e != nil {
		return 0, e
	}
	n, e := result.RowsAffected()
	if e == nil && n == 0 {
		return 0, sql.ErrNoRows
	}
	return n, e
}
