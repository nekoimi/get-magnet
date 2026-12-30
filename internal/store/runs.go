package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

const runColumns = `id,COALESCE(task_id,0),task_name,source,COALESCE(category_id,0),category_name,category_mode,added_subtitles,added_censored,upgraded,skipped,
 entry,kind,max_pages,trigger_type,status,page,added,updated_items,added_links,duplicates,failed,errors,queued_at,started_at,finished_at,pending_profiles,translated,added_ltx`
const active = `status IN ('queued','running','waiting_age')`

func scanRun(row scanner) (r model.Run, err error) {
	err = row.Scan(&r.ID, &r.TaskID, &r.TaskName, &r.Source, &r.CategoryID, &r.CategoryName, &r.CategoryMode, &r.AddedSubtitles, &r.AddedCensored, &r.Upgraded, &r.Skipped, &r.Entry, &r.Kind, &r.Pages,
		&r.Trigger, &r.Status, &r.Page, &r.Added, &r.Updated, &r.AddedLinks, &r.Duplicates, &r.Failed, pq.Array(&r.Errors), &r.Queued, &r.Started, &r.Finished, &r.PendingProfiles, &r.Translated, &r.AddedLTX)
	return
}

func (s Store) Enqueue(ctx context.Context, r model.Run) (int64, bool, error) {
	var id int64
	err := s.QueryRowContext(ctx, `INSERT INTO collection_runs(task_id,task_name,source,category_id,category_name,entry,kind,max_pages,trigger_type,status,category_mode)
 SELECT NULLIF($1::bigint,0),$2,$3,c.id,coalesce(c.name,'自动分类'),$5,$6,$7,$8,'queued',coalesce(nullif($9,''),'fixed')
 FROM (SELECT 1) AS seed LEFT JOIN categories c ON c.id=$4 AND $9<>'auto'
 WHERE $9='auto' OR c.id IS NOT NULL
 ON CONFLICT DO NOTHING RETURNING id`, r.TaskID, r.TaskName, r.Source, r.CategoryID, r.Entry, r.Kind, r.Pages, r.Trigger, r.CategoryMode).Scan(&id)
	if err == sql.ErrNoRows && r.TaskID > 0 {
		err = s.QueryRowContext(ctx, "SELECT id FROM collection_runs WHERE task_id=$1 AND "+active, r.TaskID).Scan(&id)
		return id, false, err
	}
	return id, err == nil, err
}

func (s Store) EnqueueActorBackfill(ctx context.Context, key, origin string) (int64, bool, error) {
	var id int64
	err := s.QueryRowContext(ctx, `INSERT INTO collection_runs(task_name,source,entry,kind,max_pages,trigger_type,status)
 SELECT $1,$2,'','actor_backfill',count(*),'manual','queued' FROM items
 WHERE origin=$3 AND actors_pending HAVING count(*)>0
 ON CONFLICT DO NOTHING RETURNING id`, "补全演员 · "+origin, key, origin).Scan(&id)
	if err != sql.ErrNoRows {
		return id, err == nil, err
	}
	err = s.QueryRowContext(ctx, "SELECT id FROM collection_runs WHERE kind='actor_backfill' AND source=$1 AND "+active, key).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return id, false, err
}

func (s Store) Claim(ctx context.Context) (model.Run, error) {
	return scanRun(s.QueryRowContext(ctx, `UPDATE collection_runs SET status='running',started_at=coalesce(started_at,now())
 WHERE id=(SELECT id FROM collection_runs WHERE status='queued' ORDER BY queued_at,id LIMIT 1 FOR UPDATE)
 RETURNING `+runColumns))
}

func (s Store) CancelQueued(ctx context.Context, id int64) (bool, error) {
	res, e := s.ExecContext(ctx, "UPDATE collection_runs SET status='stopped',finished_at=now() WHERE id=$1 AND status='queued'", id)
	if e != nil {
		return false, e
	}
	n, e := res.RowsAffected()
	return n == 1, e
}

func (s Store) Progress(ctx context.Context, r model.Run) error {
	_, err := s.ExecContext(ctx, `UPDATE collection_runs SET page=$2,added=$3,duplicates=$4,failed=$5,errors=$6,status=$7,
 updated_items=$8,added_links=$9,added_subtitles=$10,added_censored=$11,upgraded=$12,skipped=$13,
 pending_profiles=$14,translated=$15,added_ltx=$16,queued_at=CASE WHEN $7='queued' THEN now() ELSE queued_at END,finished_at=CASE WHEN $7 IN ('running','waiting_age','queued') THEN NULL ELSE now() END WHERE id=$1`, r.ID, r.Page, r.Added, r.Duplicates, r.Failed, pq.Array(r.Errors), r.Status, r.Updated, r.AddedLinks, r.AddedSubtitles, r.AddedCensored, r.Upgraded, r.Skipped, r.PendingProfiles, r.Translated, r.AddedLTX)
	return err
}

func (s Store) Run(ctx context.Context, id int64) (model.Run, error) {
	return scanRun(s.QueryRowContext(ctx, "SELECT "+runColumns+" FROM collection_runs WHERE id=$1", id))
}

func (s Store) readRuns(ctx context.Context, q string, args ...any) ([]model.Run, error) {
	rows, e := s.QueryContext(ctx, "SELECT "+runColumns+" FROM collection_runs "+q, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []model.Run{}
	for rows.Next() {
		r, e := scanRun(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s Store) Active(ctx context.Context) ([]model.Run, error) {
	return s.readRuns(ctx, "WHERE "+active+" ORDER BY (status='queued'),queued_at,id")
}

type RunFilter struct {
	TaskID        int64
	Status        string
	From, Until   *time.Time
	Limit, Offset int
}

func (s Store) History(ctx context.Context, f RunFilter) ([]model.Run, int, error) {
	const where = `WHERE ($1::bigint=0 OR task_id=$1) AND ($2='' OR status=$2)
 AND ($3::timestamptz IS NULL OR queued_at >= $3) AND ($4::timestamptz IS NULL OR queued_at < $4)`
	args := []any{f.TaskID, f.Status, f.From, f.Until}
	var total int
	if e := s.QueryRowContext(ctx, "SELECT count(*) FROM collection_runs "+where, args...).Scan(&total); e != nil {
		return nil, 0, e
	}
	runs, e := s.readRuns(ctx, where+" ORDER BY id DESC LIMIT $5 OFFSET $6", append(args, f.Limit, f.Offset)...)
	return runs, total, e
}

func (s Store) EnqueueProfile(ctx context.Context, key, entry string) (int64, bool, error) {
	var id int64
	err := s.QueryRowContext(ctx, `INSERT INTO collection_runs(task_name,source,entry,kind,max_pages,trigger_type,status)
 VALUES('刷新演员档案',$1,$2,'actor_profile',1,'manual','queued') ON CONFLICT DO NOTHING RETURNING id`, key, entry).Scan(&id)
	if err != sql.ErrNoRows {
		return id, err == nil, err
	}
	err = s.QueryRowContext(ctx, "SELECT id FROM collection_runs WHERE kind='actor_profile' AND source=$1 AND entry=$2 AND "+active, key, entry).Scan(&id)
	return id, false, err
}
