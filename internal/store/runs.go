package store

import (
	"context"
	"time"

	"github.com/lib/pq"
)

type Run struct {
	ID         int64      `json:"id"`
	Entry      string     `json:"entry"`
	Trigger    string     `json:"trigger"`
	Status     string     `json:"status"`
	Page       int        `json:"page"`
	Added      int        `json:"added"`
	Duplicates int        `json:"duplicates"`
	Failed     int        `json:"failed"`
	Errors     []string   `json:"errors"`
	Started    time.Time  `json:"started"`
	Finished   *time.Time `json:"finished"`
}

func (s Store) BeginRun(ctx context.Context, r *Run) error {
	return s.QueryRowContext(ctx, "INSERT INTO collection_runs(entry,trigger_type,status) VALUES($1,$2,'running') RETURNING id,started_at", r.Entry, r.Trigger).Scan(&r.ID, &r.Started)
}

func (s Store) Progress(ctx context.Context, r Run) error {
	_, err := s.ExecContext(ctx, `UPDATE collection_runs SET page=$2,added=$3,duplicates=$4,failed=$5,errors=$6,status=$7,finished_at=CASE WHEN $7 IN ('running','waiting_age') THEN NULL ELSE now() END WHERE id=$1`, r.ID, r.Page, r.Added, r.Duplicates, r.Failed, pq.Array(r.Errors), r.Status)
	return err
}

func (s Store) Runs(ctx context.Context, id int64) ([]Run, error) {
	rows, err := s.QueryContext(ctx, `SELECT id,entry,trigger_type,status,page,added,duplicates,failed,errors,started_at,finished_at FROM collection_runs WHERE $1::bigint=0 OR id=$1 ORDER BY id DESC LIMIT 100`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Run{}
	for rows.Next() {
		var r Run
		if err = rows.Scan(&r.ID, &r.Entry, &r.Trigger, &r.Status, &r.Page, &r.Added, &r.Duplicates, &r.Failed, pq.Array(&r.Errors), &r.Started, &r.Finished); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}
