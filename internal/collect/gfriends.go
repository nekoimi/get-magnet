package collect

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/nekoimi/get-magnet/internal/avatar/gfriends"
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/store"
)

func (r *Runner) prepareIndex(ctx context.Context) (*gfriends.Index, error) {
	if r.Media == nil {
		return nil, nil
	}
	cfg, e := r.DB.ImageSettings(ctx)
	if e != nil || !cfg.Gfriends {
		return nil, e
	}
	idx := r.GF.Load(r.Media.Root)
	if idx != nil {
		_, e = r.DB.MatchIndex(ctx, idx, true, store.ImageRequest{}, 0)
	}
	return idx, e
}

func (r *Runner) QueueIndex(ctx context.Context, trigger string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, e := r.DB.ImageSettings(ctx)
	if e != nil {
		return 0, e
	}
	if !c.Gfriends || r.Media == nil {
		return 0, errors.New("请先启用 Gfriends 并保存设置")
	}
	var id int64
	e = r.DB.QueryRowContext(ctx, "SELECT id FROM collection_runs WHERE kind='gfriends_sync' AND status IN ('running','queued') LIMIT 1").Scan(&id)
	if e == sql.ErrNoRows {
		id, e = r.DB.AddJob(ctx, "gfriends_sync", "gfriends", "同步头像索引", trigger, nil, 1)
	}
	if e == nil {
		r.startLocked()
	}
	return id, e
}

func (r *Runner) syncIndex(ctx context.Context, run *model.Run) error {
	c, e := r.DB.ImageSettings(ctx)
	if e != nil {
		return e
	}
	if !c.Gfriends || r.Media == nil {
		run.Skipped++
		return nil
	}
	if e = r.GF.Sync(ctx, r.Media.Root); e != nil {
		return e
	}
	if _, e = r.prepareIndex(ctx); e != nil {
		return e
	}
	run.Page = 1
	run.Updated = 1
	return nil
}

func (r *Runner) GFPreview(ctx context.Context, req store.ImageRequest, id int64) (store.MatchReport, error) {
	c, e := r.DB.ImageSettings(ctx)
	if e != nil {
		return store.MatchReport{}, e
	}
	if r.Media == nil || !c.Gfriends {
		return store.MatchReport{}, errors.New("请先启用 Gfriends")
	}
	return r.DB.MatchIndex(ctx, r.GF.Load(r.Media.Root), false, req, id)
}

func (r *Runner) GFAction(ctx context.Context, id int64, revision, action, key string, offset int) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, e := r.prepareIndex(ctx); e != nil {
		return 0, e
	}
	report, e := r.GFPreview(ctx, store.ImageRequest{}, id)
	if e != nil {
		return 0, e
	}
	if report.Revision != revision {
		return 0, store.ErrRevision
	}
	list := report.Match.Candidates
	switch action {
	case "exclude", "restore":
		for _, c := range list {
			if c.Key == key {
				if e = r.DB.GFDecision(ctx, id, key, action == "exclude"); e != nil {
					return 0, e
				}
				_, e = r.prepareIndex(ctx)
				return 0, e
			}
		}
	case "fetch":
		if offset < 0 || offset >= len(list) {
			return 0, store.ErrRevision
		}
		page := list[offset : offset+min(5, len(list)-offset)]
		data := avatarPage{ID: id, Revision: revision, Candidates: page}
		n, e := r.DB.AddJob(ctx, store.AvatarJob, "gfriends", "获取 Gfriends 候选", "candidates", data, len(page))
		if e == nil {
			r.startLocked()
		}
		return n, e
	}
	return 0, errors.New("候选不存在")
}

type avatarPage struct {
	ID         int64
	Revision   string
	Candidates []gfriends.Candidate
}

func (r *Runner) fetchGF(ctx context.Context, id int64, c gfriends.Candidate, rev string, auto bool) error {
	cfg, e := r.DB.ImageSettings(ctx)
	if e != nil {
		return e
	}
	if !cfg.Gfriends {
		return store.ErrImageChanged
	}
	if !auto {
		hash, e := r.DB.ExistingGF(ctx, id, c)
		if e != nil {
			return e
		}
		if hash != "" && r.Media.HasOriginal(media.FileKey{Avatar: true, Hash: hash}) {
			return nil
		}
	}
	a, failure := r.Media.Fetch(ctx, c.URL(), true)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(failure, media.ErrRestricted) {
		return failure
	}
	if e = r.DB.SaveGF(ctx, id, c, rev, auto, store.ImageObservation{Asset: a, Failure: failure}); e != nil {
		return e
	}
	return failure
}

func (r *Runner) gfPage(ctx context.Context, run *model.Run) error {
	var p avatarPage
	if e := r.DB.ReadJob(ctx, run.ID, &p); e != nil {
		return e
	}
	if run.Page > len(p.Candidates) {
		return store.ErrRevision
	}
	if r.GF.Load(r.Media.Root) == nil {
		return store.ErrRevision
	}
	report, e := r.GFPreview(ctx, store.ImageRequest{}, p.ID)
	if e != nil {
		return e
	}
	if report.Revision != p.Revision {
		return store.ErrRevision
	}
	for _, c := range p.Candidates[run.Page:] {
		if c.Excluded {
			run.Skipped++
		} else if e := r.fetchGF(ctx, p.ID, c, p.Revision, false); e != nil {
			if errors.Is(e, media.ErrRestricted) || ctx.Err() != nil {
				return e
			}
			run.Failed++
			run.Errors = append(run.Errors, fmt.Sprintf("%s · %v", c.Dir, e))
		} else {
			run.Updated++
		}
		run.Page++
		if e := r.progress(ctx, run); e != nil {
			return e
		}
	}
	return nil
}
