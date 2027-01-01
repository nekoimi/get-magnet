package collect

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/profile"
	"github.com/nekoimi/get-magnet/internal/store"
)

type ProfileReader interface {
	Lookup(context.Context, profile.Site, string, browser.Page) ([]model.ProfileSource, error)
}

func (r *Runner) EnqueueProfiles(ctx context.Context, id int64, provider, scope, path string) (int64, error) {
	if scope != "pending" && r.Profiles == nil {
		return 0, errors.New("当前服务未配置档案来源")
	}
	site, e := profile.Resolve(provider)
	if e != nil {
		return 0, e
	}
	if scope != "pending" && site.Key == model.AVBase && (r.NoImageBrowser || r.Browser == nil) {
		return 0, errors.New("AVBase 需要配置远程浏览器")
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
	if site.Key == model.AVBase && scope != "pending" && path == "" {
		site.Label = "AVBase 优先"
	}
	run, e := r.DB.EnqueueProfiles(ctx, id, site.Key, site.Label, scope, path)
	if e == nil {
		r.startLocked()
	}
	return run, e
}

func profileJob(kind string) bool {
	return kind == "profile_sync" || kind == "profile_maintenance" || kind == "profile_translation"
}

type profileCache map[string][]model.ProfileSource

func (r *Runner) syncOne(ctx context.Context, page browser.Page, cache profileCache, id int64, provider, entry string) (string, error) {
	if r.Profiles == nil {
		return "", errors.New("未配置档案来源")
	}
	site, e := profile.Resolve(provider)
	if e != nil {
		return "", e
	}
	names, bound, path, e := r.DB.ProfileTarget(ctx, id, site.Key)
	if e != nil {
		return "", e
	}
	var paths []string
	switch {
	case entry != "":
		paths = []string{entry}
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
		var ok bool
		found, ok = cache[u]
		if !ok {
			found, e = r.Profiles.Lookup(ctx, site, u, page)
			if e != nil {
				return "", e
			}
			if len(cache) >= 256 {
				clear(cache)
			}
			cache[u] = found
		}
		if len(found) > 0 {
			break
		}
	}
	return r.DB.ObserveProfiles(ctx, id, site.Key, bound, entry != "", found)
}

func (r *Runner) syncProfiles(ctx context.Context, run *model.Run) error {
	ids, e := r.DB.ProfileTargets(ctx, run.ID)
	if e != nil {
		return e
	}
	cache := profileCache{}
	page, closeTab := r.lazyPage(ctx, run)
	defer closeTab()
	var portraits []int64
	defer func() {
		if ctx.Err() != nil {
			return
		}
		for len(portraits) > 0 {
			n := min(100, len(portraits))
			r.BoundAvatar(ctx, portraits[:n]...)
			portraits = portraits[n:]
		}
	}()
	offline := map[string]bool{}
	backfill := run.Kind == "profile_maintenance" && run.Trigger == "auto_bind"
	recheck := backfill || (run.Kind == "profile_sync" && run.Trigger == "recheck")
	if backfill {
		ids = ids[min(run.Page, len(ids)):]
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		key := run.Source
		switch run.Kind {
		case "profile_translation":
			key = ""
		case "profile_maintenance":
			if backfill {
				break
			}
			due, e := r.due(ctx, id, run.Trigger)
			if e != nil {
				return e
			}
			switch {
			case due[model.AVBase]:
				key = model.AVBase
			case due[model.Wikipedia]:
				key = model.Wikipedia
			default:
				key = ""
			}
		}
		failure := func(label string, err error) {
			run.Failed++
			if len(run.Errors) < 10 {
				run.Errors = append(run.Errors, fmt.Sprintf("演员 #%d · %s · %v", id, label, err))
			}
		}
		updated := false
		for key != "" && !offline[key] {
			var outcome string
			var err error
			if recheck {
				outcome, err = r.DB.RecheckProfile(ctx, id, key)
			} else {
				outcome, err = r.syncOne(ctx, page, cache, id, key, run.Entry)
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !recheck {
				if e = r.DB.RecordAttempt(ctx, id, key, outcome, err); e != nil {
					return e
				}
			}
			if err != nil {
				if terminal(err) {
					run.Failed++
					run.Page++
					return fmt.Errorf("演员 #%d · %w", id, err)
				}
				if errors.Is(err, profile.ErrUnavailable) {
					if run.Kind == "profile_sync" {
						run.Failed++
						run.Page++
						return fmt.Errorf("演员 #%d · %w", id, err)
					}
					offline[key] = true
				}
				failure(key, err)
				break
			}
			switch outcome {
			case "bound":
				updated = true
				run.Updated++
				if key == model.AVBase {
					portraits = append(portraits, id)
				}
			case "pending":
				run.PendingProfiles++
			case "skipped":
				// Only a clean miss can fall back. Re-read the due dates after
				// recording it so a recent Wiki lookup is not repeated.
				if key == model.AVBase && !recheck && run.Entry == "" && !offline[model.Wikipedia] {
					fallback := true
					if run.Kind == "profile_maintenance" {
						due, e := r.due(ctx, id, run.Trigger)
						if e != nil {
							return e
						}
						fallback = due[model.Wikipedia]
					}
					if fallback {
						key = model.Wikipedia
						continue
					}
				}
				run.Skipped++
			}
			break
		}
		if run.Kind == "profile_translation" || ((!recheck || updated) && r.TranslationStatus().Enabled) {
			err := r.translate(ctx, id, run)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if run.Kind == "profile_translation" && err != nil && !errors.Is(err, store.ErrNoTranslation) {
				run.Page++
				run.Failed++
				return err
			}
			switch {
			case errors.Is(err, store.ErrNoTranslation):
				if run.Kind == "profile_translation" {
					run.Skipped++
				}
			case err != nil:
				failure("中文简介", err)
			default:
				run.Translated++
			}
		}
		run.Page++
		if e = r.progress(ctx, run); e != nil {
			return e
		}
	}
	return nil
}
