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
		return 0, false, errors.New("该来源不支持演员信息补全")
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
		return errors.New("该来源不支持演员信息补全")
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

func (r *Runner) EnqueueProfile(ctx context.Context, id int64, key, external string) (int64, bool, error) {
	src, e := r.Sources.Get(key)
	if e != nil {
		return 0, false, e
	}
	raw, e := r.DB.ActorEntry(ctx, id, key, external)
	if e != nil {
		return 0, false, e
	}
	entry, e := src.Validate(raw)
	if e != nil || entry.Kind != "actor" {
		return 0, false, errors.New("该来源不支持演员主页")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Parent.Err() != nil {
		return 0, false, r.Parent.Err()
	}
	n, created, e := r.DB.EnqueueProfile(ctx, key, entry.URL)
	if e == nil {
		r.startLocked()
	}
	return n, created, e
}

func (r *Runner) syncProfile(ctx context.Context, run *model.Run, src source.Source) error {
	entry, e := src.Validate(run.Entry)
	if e != nil || entry.Kind != "actor" {
		return errors.New("演员主页地址无效")
	}
	page, closeTab, e := r.openPage(ctx, run)
	if e != nil {
		return e
	}
	defer closeTab()
	list, e := src.List(ctx, page, entry.URL)
	if e != nil {
		return e
	}
	ok, e := r.DB.UpdateProfile(ctx, run.Source, list.Profile)
	if e != nil {
		return e
	}
	if !ok {
		return errors.New("演员站点身份已变更")
	}
	run.Page, run.Updated = 1, 1
	return nil
}

func (s *Scheduler) FavoriteTasks(ctx context.Context, req Request) (int, int, error) {
	src, e := s.Runner.Sources.Get(req.Source)
	if e != nil {
		return 0, 0, e
	}
	req.CategoryMode, req.CategoryID, e = s.Runner.resolveCategory(ctx, req.Source, req.CategoryMode, req.CategoryID)
	if e != nil {
		return 0, 0, e
	}
	if req.Pages < 1 || req.Pages > 20 {
		return 0, 0, errors.New("请选择分类并填写 1 到 20 的页数")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Runner.DB.FavoriteTasks(ctx, req.Source, req.CategoryMode, req.CategoryID, req.Pages, func(raw string) bool {
		entry, err := src.Validate(raw)
		return err == nil && entry.Kind == "actor" && entry.URL == raw
	})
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
