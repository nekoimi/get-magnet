package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/nekoimi/get-magnet/internal/model"
)

var ErrInUse = errors.New("仍有关联任务、资料或正在排队和执行的采集")

type scanner interface{ Scan(...any) error }

const taskQuery = `SELECT id,name,source,entry_url,category_id,max_pages,cron,schedule_enabled,remark,created_at,updated_at,
 (SELECT max(queued_at) FROM collection_runs WHERE task_id=t.id)
 FROM collection_tasks t`

func scanTask(row scanner) (t model.Task, err error) {
	err = row.Scan(&t.ID, &t.Name, &t.Source, &t.URL, &t.CategoryID, &t.Pages, &t.Cron, &t.Enabled, &t.Remark, &t.Created, &t.Updated, &t.Last)
	return
}

func (s Store) Task(ctx context.Context, id int64) (model.Task, error) {
	return scanTask(s.QueryRowContext(ctx, taskQuery+" WHERE id=$1", id))
}

func (s Store) Tasks(ctx context.Context) ([]model.Task, error) {
	rows, err := s.QueryContext(ctx, taskQuery+" ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []model.Task{}
	for rows.Next() {
		t, e := scanTask(rows)
		if e != nil {
			return nil, e
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func (s Store) SaveTask(ctx context.Context, t model.Task) (int64, error) {
	q := `INSERT INTO collection_tasks(name,source,entry_url,category_id,max_pages,cron,schedule_enabled,remark)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`
	args := []any{t.Name, t.Source, t.URL, t.CategoryID, t.Pages, t.Cron, t.Enabled, t.Remark}
	if t.ID != 0 {
		q = `UPDATE collection_tasks SET name=$1,source=$2,entry_url=$3,category_id=$4,max_pages=$5,cron=$6,
 schedule_enabled=$7,remark=$8,updated_at=now() WHERE id=$9 RETURNING id`
		args = append(args, t.ID)
	}
	var id int64
	err := s.QueryRowContext(ctx, q, args...).Scan(&id)
	return id, err
}

func (s Store) DeleteTask(ctx context.Context, id int64) error {
	var deleted int64
	err := s.QueryRowContext(ctx, `DELETE FROM collection_tasks WHERE id=$1 AND NOT EXISTS
 (SELECT 1 FROM collection_runs WHERE task_id=$1 AND status IN ('queued','running','waiting_age')) RETURNING id`, id).Scan(&deleted)
	if err == sql.ErrNoRows {
		return ErrInUse
	}
	return err
}
