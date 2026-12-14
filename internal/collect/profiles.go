package collect

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/profile"
)

type ProfileReader interface {
	Lookup(context.Context, profile.Site, string) ([]model.ProfileSource, error)
}

func (r *Runner) EnqueueProfiles(ctx context.Context, id int64, provider, scope, path string) (int64, error) {
	if r.Profiles == nil {
		return 0, errors.New("当前服务未配置档案来源")
	}
	site, e := profile.Resolve(provider)
	if e != nil {
		return 0, e
	}
	if path != "" {
		v, e := site.Canonical(path)
		if e != nil {
			return 0, e
		}
		path = v
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.Parent.Err(); e != nil {
		return 0, e
	}
	run, e := r.DB.EnqueueProfiles(ctx, id, site.Key, site.Label, scope, path)
	if e == nil {
		r.startLocked()
	}
	return run, e
}

func (r *Runner) syncProfiles(ctx context.Context, run *model.Run) error {
	if r.Profiles == nil {
		return errors.New("未配置档案来源")
	}
	site, e := profile.Resolve(run.Source)
	if e != nil {
		return e
	}
	ids, e := r.DB.ProfileTargets(ctx, run.ID)
	if e != nil {
		return e
	}
	cache := map[string][]model.ProfileSource{}
	lookup := func(path string) ([]model.ProfileSource, error) {
		if result, ok := cache[path]; ok {
			return result, nil
		}
		result, e := r.Profiles.Lookup(ctx, site, path)
		if e == nil {
			if len(cache) >= 256 {
				clear(cache)
			}
			cache[path] = result
		}
		return result, e
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		names, bound, path, err := r.DB.ProfileTarget(ctx, id, site.Key)
		if err == nil {
			var paths []string
			switch {
			case run.Entry != "":
				paths = []string{run.Entry}
			case bound > 0:
				paths = []string{path}
			default:
				for _, name := range names {
					if u := site.URL(strings.Join(strings.Fields(name), "")); u != "" {
						paths = append(paths, u)
					}
				}
			}
			var found []model.ProfileSource
			for _, u := range paths {
				found, err = lookup(u)
				if err != nil || len(found) > 0 {
					break
				}
			}
			if err == nil {
				var outcome string
				outcome, err = r.DB.ObserveProfiles(ctx, id, site.Key, bound, run.Entry != "", found)
				if err == nil {
					switch outcome {
					case "bound":
						run.Updated++
					case "pending":
						run.PendingProfiles++
					default:
						run.Skipped++
					}
				}
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, profile.ErrUnavailable) {
			run.Failed++
			run.Page++
			return fmt.Errorf("演员 #%d · %w", id, err)
		}
		if err != nil {
			run.Failed++
			if len(run.Errors) < 10 {
				run.Errors = append(run.Errors, fmt.Sprintf("演员 #%d · %v", id, err))
			}
		}
		run.Page++
		if e = r.progress(ctx, run); e != nil {
			return e
		}
	}
	return nil
}
