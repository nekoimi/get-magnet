package collect

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/nekoimi/get-magnet/internal/avatar/gfriends"
	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/metadata"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source"
	"github.com/nekoimi/get-magnet/internal/store"
	"github.com/nekoimi/get-magnet/internal/translation"
)

type Browser interface {
	Open(context.Context, func(bool) error) (browser.Page, func(), error)
}

type Runner struct {
	GF             gfriends.Cache
	FilmClient     metadata.Client
	Media          *media.Service
	NoImageBrowser bool
	Translation    *translation.Settings
	Profiles       ProfileReader
	DB             store.Store
	Sources        source.Registry
	draining       bool
	Browser        Browser
	Parent         context.Context
	mu             sync.Mutex
	id             int64
	cancel         context.CancelFunc
	wg             sync.WaitGroup
}

type Request struct {
	CategoryMode string `json:"category_mode"`
	Source       string `json:"source"`
	CategoryID   int64  `json:"category_id"`
	URL          string `json:"url"`
	Pages        int    `json:"pages"`
}

func (r *Runner) Validate(req Request) (source.Entry, int, error) {
	src, e := r.Sources.Get(req.Source)
	if e != nil {
		return source.Entry{}, 0, e
	}
	entry, e := src.Validate(req.URL)
	if e != nil {
		return entry, 0, e
	}
	if req.CategoryID < 0 || (req.CategoryID == 0 && (req.CategoryMode == "fixed" || !src.Info().AutoCategory)) {
		return entry, 0, errors.New("请选择分类")
	}
	if req.Pages == 0 {
		req.Pages = 3
	}
	if entry.Kind == "detail" {
		req.Pages = 1
	}
	if req.Pages < 1 || req.Pages > 20 {
		return entry, 0, errors.New("采集页数应为 1 到 20")
	}
	return entry, req.Pages, nil
}

func (r *Runner) resolveCategory(ctx context.Context, key, mode string, id int64) (string, int64, error) {
	src, e := r.Sources.Get(key)
	if e != nil {
		return "", 0, e
	}
	return r.DB.ResolveCategory(ctx, src.Info().AutoCategory, mode, id)
}

func (r *Runner) Enqueue(ctx context.Context, t model.Task, trigger string) (int64, bool, error) {
	entry, pages, e := r.Validate(Request{CategoryMode: t.CategoryMode, Source: t.Source, CategoryID: t.CategoryID, URL: t.URL, Pages: t.Pages})
	if e != nil {
		return 0, false, e
	}
	t.CategoryMode, t.CategoryID, e = r.resolveCategory(ctx, t.Source, t.CategoryMode, t.CategoryID)
	if e != nil {
		return 0, false, e
	}
	run := model.Run{
		CategoryMode: t.CategoryMode,
		TaskID:       t.ID, TaskName: t.Name, Source: t.Source, CategoryID: t.CategoryID,
		Entry: entry.URL, Kind: entry.Kind, Pages: pages, Trigger: trigger,
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Parent.Err() != nil {
		return 0, false, r.Parent.Err()
	}
	id, created, err := r.DB.Enqueue(ctx, run)
	if err == nil {
		r.startLocked()
	}
	return id, created, err
}

func (r *Runner) Resume() error {
	if _, e := r.DB.ExecContext(r.Parent, "UPDATE collection_runs SET status='interrupted',finished_at=now() WHERE status IN ('running','waiting_age')"); e != nil {
		return e
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.startLocked()
	return nil
}

func (r *Runner) startLocked() {
	if r.draining {
		return
	}
	r.draining = true
	r.wg.Add(1)
	go r.drain()
}

// Claim and change the active id under the same lock used for enqueue and stop.
func (r *Runner) drain() {
	defer r.wg.Done()
	for {
		r.mu.Lock()
		if r.Parent.Err() != nil {
			r.draining = false
			r.mu.Unlock()
			return
		}
		run, err := r.DB.Claim(r.Parent)
		if errors.Is(err, sql.ErrNoRows) {
			r.draining = false
			r.mu.Unlock()
			return
		}
		if err != nil {
			r.mu.Unlock()
			log.Print(err)
			select {
			case <-time.After(3 * time.Second):
			case <-r.Parent.Done():
			}
			continue
		}
		ctx, cancel := context.WithCancel(r.Parent)
		r.id, r.cancel = run.ID, cancel
		r.mu.Unlock()
		err = r.execute(ctx, &run)
		if err == nil && run.Kind != "film_metadata" && run.Kind != "gfriends_sync" && !imageJob(run.Kind) && run.Kind != "actor_match" && run.Kind != "magnet_refresh" && run.Kind != "series_backfill" && !profileJob(run.Kind) {
			if _, e := r.DB.MatchActors(ctx, false); e != nil {
				log.Printf("演员增量匹配失败: %v", e)
				err = errors.New("资料已保存，演员匹配失败，请在智能整理中重新匹配")
			}
			if err == nil && run.Started != nil && (run.Added > 0 || run.Updated > 0) {
				if e := r.autoTitles(ctx, run.ID); e != nil {
					log.Printf("影片标题翻译入队失败: %v", e)
				}
				if _, e := r.EnqueueMaintenance(ctx, "discovery", run.ID); e != nil {
					log.Printf("新演员维护入队失败: %v", e)
				}
				if r.Media != nil && run.Source == "javdb" {
					for _, kind := range []string{store.CoverJob, store.AvatarJob} {
						if _, e := r.EnqueueImages(ctx, kind, store.ImageRequest{Scope: "missing"}, run.ID); e != nil {
							log.Printf("图片补全入队失败: %v", e)
						}
					}
				}
			}
		}
		r.mu.Lock()
		r.finish(ctx, &run, err)
		cancel()
		r.id, r.cancel = 0, nil
		r.mu.Unlock()
	}
}

func (r *Runner) finish(ctx context.Context, run *model.Run, err error) {
	switch {
	case r.Parent.Err() != nil:
		run.Status = "interrupted"
	case ctx.Err() != nil:
		run.Status = "stopped"
	case errors.Is(err, errYieldImages):
		run.Status = "queued"
		err = nil
	case errors.Is(err, browser.ErrManual), errors.Is(err, browser.ErrAgeTimeout), errors.Is(err, browser.ErrAgeRequired):
		run.Status = "manual"
	case err != nil || (imageJob(run.Kind) && run.Failed > 0 && run.Failed == run.Page):
		run.Status = "failed"
	case run.Failed > 0:
		run.Status = "partial"
	default:
		run.Status = "completed"
	}
	if err != nil && ctx.Err() == nil {
		run.Errors = append(run.Errors, err.Error())
	}
	end, finish := context.WithTimeout(context.Background(), 5*time.Second)
	defer finish()
	if err := r.DB.Progress(end, *run); err != nil {
		log.Printf("写入采集结果失败: %v", err)
	}
}

func (r *Runner) Wait() { r.wg.Wait() }

func (r *Runner) Stop(id int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id == r.id && r.cancel != nil {
		r.cancel()
		return true
	}
	ok, err := r.DB.CancelQueued(r.Parent, id)
	if err != nil {
		log.Print(err)
	}
	return ok
}

func (r *Runner) execute(ctx context.Context, run *model.Run) error {
	if run.Kind == "gfriends_sync" {
		return r.syncIndex(ctx, run)
	}
	if run.Kind == "film_metadata" {
		return r.syncFilms(ctx, run)
	}
	if imageJob(run.Kind) {
		return r.syncImages(ctx, run)
	}
	if profileJob(run.Kind) {
		return r.syncProfiles(ctx, run)
	}
	if run.Kind == "actor_match" {
		n, e := r.DB.MatchActors(ctx, true)
		if e == nil {
			run.Updated = n
			run.Page = 1
		}
		return e
	}
	src, err := r.Sources.Get(run.Source)
	if err != nil {
		return err
	}
	if run.Kind == "magnet_refresh" {
		return r.refreshMagnets(ctx, run, src)
	}
	if run.Kind == "actor_profile" {
		return r.syncProfile(ctx, run, src)
	}
	if run.Kind == "series_backfill" {
		return r.backfillSeries(ctx, run, src)
	}
	if run.Kind == "actor_backfill" {
		return r.backfillActors(ctx, run, src)
	}
	entry, err := src.Validate(run.Entry)
	if err != nil {
		return err
	}
	single := entry.Kind == "detail"
	var hints map[string]bool
	known := func(raw string) (bool, error) {
		path, err := src.Identity(raw)
		if err != nil {
			return false, err
		}
		var found bool
		if src.Info().AutoCategory {
			found, err = r.DB.SkipMagnetCheck(ctx, src.Info().Name, path, hints[path], entry.Censored, entry.LTXList)
		} else {
			found, err = r.DB.HasPath(ctx, src.Info().Name, path)
		}
		if err != nil {
			if ctx.Err() == nil {
				log.Print(err)
			}
			return false, errors.New("无法查询资料库")
		}
		if found {
			run.Duplicates++
		}
		return found, nil
	}
	if single {
		if found, err := known(run.Entry); found || err != nil {
			run.Page = 1
			return err
		}
	}
	load, closeTab, err := r.openPage(ctx, run)
	if err != nil {
		return err
	}
	defer closeTab()
	progress := func() error { return r.progress(ctx, run) }
	var pending *model.ActorProfile
	seen := map[string]bool{}
	for next := run.Entry; next != "" && run.Page < run.Pages && !seen[next]; {
		run.Page++
		if err := progress(); err != nil {
			return err
		}
		links := []string{next}
		if single {
			next = ""
		} else {
			seen[next] = true
			list, err := src.List(ctx, load, next)
			if err != nil {
				return err
			}
			if list.Profile != nil && run.Page == 1 {
				if ok, e := r.updateProfile(ctx, run.Source, list.Profile); e != nil {
					return e
				} else if !ok {
					pending = list.Profile
				}
			}
			links, next, hints = list.Details, list.NextURL, list.SubtitleHints
		}
		for _, raw := range links {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if seen[raw] {
				continue
			}
			seen[raw] = true
			if !single {
				found, err := known(raw)
				if err != nil {
					return err
				}
				if found {
					if err := progress(); err != nil {
						return err
					}
					continue
				}
			}
			it, err := src.Detail(ctx, load, raw)
			if terminal(err) {
				return err
			}
			if err == nil {
				it.Origin = src.Info().Name
				it.SourceKey = src.Info().Key
				it.CategoryID = run.CategoryID
				it.CategoryMode = run.CategoryMode
				it.Censored = it.Censored || entry.Censored
				it.LTXList = entry.LTXList
				it.TaskID = run.TaskID
				it.Path, err = src.Identity(it.URL)
			}
			if err == nil {
				var res store.SaveResult
				res, err = r.DB.Ingest(ctx, it, run.ID)
				countMagnets(run, res)
				switch {
				case errors.Is(err, store.ErrConflict), errors.Is(err, model.ErrInvalid):
				case err != nil:
					log.Print(err)
					return errors.New("保存资料失败")
				case res.Added || res.Updated:
					if res.Added {
						run.Added++
					} else {
						run.Updated++
					}
					if pending != nil {
						for _, ref := range it.ActorRefs {
							if ref.ExternalID == pending.ExternalID {
								if _, e := r.updateProfile(ctx, run.Source, pending); e != nil {
									return e
								}
								pending = nil
								break
							}
						}
					}
				default:
					run.Duplicates++
				}
			}
			if err != nil && src.Info().AutoCategory && !errors.Is(err, model.ErrNoMagnets) {
				if path, e := src.Identity(raw); e == nil && path != "" {
					if e = r.DB.MagnetFailed(ctx, src.Info().Name, path); e != nil {
						return e
					}
				}
			}
			if errors.Is(err, model.ErrNoMagnets) {
				run.Skipped++
			} else if err != nil {
				run.Failed++
				if len(run.Errors) < 10 {
					run.Errors = append(run.Errors, fmt.Sprintf("%s · %s", raw, err))
				}
			}
			if err = progress(); err != nil {
				return err
			}
		}
	}
	return nil
}

var errProgress = errors.New("无法更新采集进度")
var errOpenTab = errors.New("远程浏览器启动失败")

func (r *Runner) progress(ctx context.Context, run *model.Run) error {
	if err := r.DB.Progress(ctx, *run); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Print(err)
		return errProgress
	}
	return nil
}

func terminal(err error) bool {
	return errors.Is(err, browser.ErrManual) || errors.Is(err, browser.ErrDisconnected) || errors.Is(err, errOpenTab) ||
		errors.Is(err, browser.ErrRateLimited) ||
		errors.Is(err, browser.ErrAgeTimeout) || errors.Is(err, browser.ErrAgeRequired) || errors.Is(err, errProgress)
}

func (r *Runner) openPage(ctx context.Context, run *model.Run) (browser.Page, func(), error) {
	if r.Browser == nil || r.NoImageBrowser {
		return nil, nil, errors.New("请先配置远程浏览器")
	}
	fetch, closeTab, err := r.Browser.Open(ctx, func(waiting bool) error {
		run.Status = "running"
		if waiting {
			if run.Trigger == "schedule" {
				return browser.ErrAgeRequired
			}
			run.Status = "waiting_age"
		}
		return r.progress(ctx, run)
	})
	if err != nil {
		return nil, nil, err
	}

	load := func(raw string, rules browser.Rules) (string, string, error) {
		html, final, err := fetch(raw, rules)
		var status browser.HTTPError
		if err != nil && !terminal(err) && !errors.As(err, &status) && ctx.Err() == nil {
			return fetch(raw, rules)
		}
		return html, final, err
	}
	return load, closeTab, nil
}

// Mixed batches may only need Wikipedia, cached avatar URLs or translation.
// Open one tab on the first navigation and share it until the batch ends.
func (r *Runner) lazyPage(ctx context.Context, run *model.Run) (browser.Page, func()) {
	var page browser.Page
	var closeTab func()
	var err error
	load := func(raw string, rules browser.Rules) (string, string, error) {
		if page == nil && err == nil {
			page, closeTab, err = r.openPage(ctx, run)
			if err != nil {
				err = fmt.Errorf("%w · %w", errOpenTab, err)
			}
		}
		if err != nil {
			return "", "", err
		}
		return page(raw, rules)
	}
	return load, func() {
		if closeTab != nil {
			closeTab()
		}
	}
}
