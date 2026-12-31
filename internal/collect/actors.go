package collect

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source"
)

type ActorReader interface {
	ReadActors(context.Context, browser.Page, string, string) ([]model.ActorRef, error)
}

func (r *Runner) EnqueueActors(ctx context.Context, key string) (int64, bool, error) {
	src, e := r.Sources.Get(key)
	if e != nil {
		return 0, false, e
	}
	if _, ok := src.(ActorReader); !ok {
		return 0, false, errors.New("该来源不支持补全影片出演名单")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Parent.Err() != nil {
		return 0, false, r.Parent.Err()
	}
	id, created, e := r.DB.EnqueueActorBackfill(ctx, key, src.Info().Name)
	if e == nil && created {
		r.startLocked()
	}
	return id, created, e
}

func (r *Runner) backfillActors(ctx context.Context, run *model.Run, src source.Source) error {
	reader, ok := src.(ActorReader)
	if !ok {
		return errors.New("该来源不支持补全影片出演名单")
	}
	page, closeTab, err := r.openPage(ctx, run)
	if err != nil {
		return err
	}
	defer closeTab()
	var after int64
	for run.Page < run.Pages {
		it, e := r.DB.PendingCast(ctx, src.Info().Name, after)
		if e == sql.ErrNoRows {
			return nil
		}
		if e != nil {
			return e
		}
		after = it.ID
		it.SourceKey = run.Source
		entry, e := src.Validate(it.URL)
		if e == nil && entry.Kind != "detail" {
			e = errors.New("不是受支持的详情页")
		}
		if e == nil {
			it.ActorRefs, e = reader.ReadActors(ctx, page, entry.URL, it.Number)
		}
		if terminal(e) {
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e == nil {
			var changed bool
			changed, e = r.DB.BackfillCast(ctx, it)
			if changed {
				run.Updated++
			}
		}
		run.Page++
		if e != nil {
			run.Failed++
			if len(run.Errors) < 10 {
				run.Errors = append(run.Errors, fmt.Sprintf("%s · %v", it.Number, e))
			}
		}
		if err = r.progress(ctx, run); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) EnqueueMatch(ctx context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.Parent.Err(); e != nil {
		return 0, e
	}
	var id int64
	err := r.DB.QueryRowContext(ctx, `INSERT INTO collection_runs(task_name,entry,kind,max_pages,trigger_type,status)
 VALUES('演员身份匹配','','actor_match',1,'manual','queued')
 ON CONFLICT DO NOTHING RETURNING id`).Scan(&id)
	if err == sql.ErrNoRows {
		err = r.DB.QueryRowContext(ctx, `SELECT id FROM collection_runs WHERE kind='actor_match' AND status IN ('queued','running','waiting_age')`).Scan(&id)
	}
	if err == nil {
		r.startLocked()
	}
	return id, err
}
