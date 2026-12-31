package collect

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/metadata"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/store"
	"github.com/nekoimi/get-magnet/internal/translation"
)

var labels = map[string]string{"javdb": "JavDB 影片资料", "official": "片商官网", "avbase": "AVBase 作品", "sod": "SOD 作品", "title_zh": "翻译影片标题", "description_zh": "翻译影片简介"}

func (r *Runner) EnqueueFilm(ctx context.Context, j store.FilmJob, preview bool) (int64, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, e := r.DB.FilmSettings(ctx)
	if e != nil {
		return 0, 0, e
	}
	if !c.Allows(j.Provider) {
		return 0, 0, errors.New("请先启用对应的资料来源")
	}
	if (j.Provider == "javdb" || j.Provider == model.AVBase) && (r.Browser == nil || r.NoImageBrowser) {
		return 0, 0, errors.New("请先配置远程浏览器")
	}
	if strings.HasSuffix(j.Provider, "_zh") && !r.TranslationStatus().Enabled {
		return 0, 0, translation.ErrDisabled
	}
	b, e := r.DB.FilmTargets(ctx, j)
	if e != nil || preview || len(b.IDs) == 0 {
		return 0, b.Total, e
	}
	trigger := "manual"
	if j.Discovery > 0 || j.Auto {
		trigger = "discovery"
	}
	id, e := r.DB.AddJob(ctx, "film_metadata", j.Provider, labels[j.Provider], trigger, b, len(b.IDs))
	if e == nil {
		r.startLocked()
	}
	return id, b.Total, e
}

func (r *Runner) autoTitles(ctx context.Context, id int64) error {
	if !r.TranslationStatus().Enabled {
		return nil
	}
	c, e := r.DB.FilmSettings(ctx)
	if e != nil || !c.AutoTitle {
		return e
	}
	for {
		n, total, err := r.EnqueueFilm(ctx, store.FilmJob{Provider: "title_zh", Mode: "missing", Discovery: id}, false)
		if err != nil || n == 0 || total <= 200 {
			return err
		}
	}
}

func chinese(s string) bool {
	han := false
	for _, r := range s {
		if unicode.In(r, unicode.Katakana, unicode.Hiragana, unicode.Hangul) {
			return false
		}
		if unicode.Is(unicode.Han, r) {
			han = true
		}
	}
	return han
}

func (r *Runner) translateFilm(ctx context.Context, m store.Film, k string, refresh bool) (bool, error) {
	src := m.Original(k)
	if src == "" || m.Locks[k] || !refresh && (m.Fields[k] != "" || chinese(src) || m.Translated[k] == model.Fingerprint(src)) {
		return false, nil
	}
	if !r.TranslationStatus().Enabled {
		return false, translation.ErrDisabled
	}
	if k == "title_zh" {
		ctx = translation.TitleContext(ctx)
	}
	v, e := r.Translation.Current().Translate(ctx, src)
	if e != nil {
		return false, e
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	return true, r.DB.SaveFilmTranslation(ctx, m, k, v)
}

type filmReader interface {
	Film(context.Context, browser.Page, string, string) (model.FilmSource, error)
}

func (r *Runner) syncFilms(ctx context.Context, run *model.Run) error {
	var batch store.FilmBatch
	if e := r.DB.ReadJob(ctx, run.ID, &batch); e != nil {
		return e
	}
	if run.Page > len(batch.IDs) {
		return errors.New("任务进度无效")
	}
	var page browser.Page
	var reader filmReader
	p := run.Source
	if p == "javdb" {
		src, e := r.Sources.Get(p)
		if e != nil {
			return e
		}
		var ok bool
		reader, ok = src.(filmReader)
		if !ok {
			return errors.New("无法读取影片详情")
		}
	}
	if p == "javdb" || p == model.AVBase {
		var closeTab func()
		var e error
		page, closeTab, e = r.openPage(ctx, run)
		if e != nil {
			return e
		}
		defer closeTab()
	}
	for _, id := range batch.IDs[run.Page:] {
		if e := ctx.Err(); e != nil {
			return e
		}
		settings, e := r.DB.FilmSettings(ctx)
		if e != nil {
			return e
		}
		if !settings.Allows(p) || run.Trigger == "discovery" && ((p == "title_zh" && !settings.AutoTitle) || (p == "description_zh" && !settings.AutoDescription)) {
			return errors.New("已停用该项补全")
		}
		m, e := r.DB.Film(ctx, id)
		if e != nil {
			return e
		}
		var x model.FilmSource
		var changed bool
		refresh := batch.Mode == "refresh"
		translating := strings.HasSuffix(p, "_zh")
		switch {
		case translating:
			changed, e = r.translateFilm(ctx, m, p, refresh)
			if e == nil && changed {
				run.Translated++
			}
			if e == nil && !changed {
				if err := r.DB.FilmCheck(ctx, id, p, "skipped", "无需翻译"); err != nil {
					return err
				}
			}
		case p == "javdb":
			var raw string
			e = r.DB.QueryRowContext(ctx, "SELECT url FROM item_sources WHERE item_id=$1 AND origin='JavDB' ORDER BY id LIMIT 1", id).Scan(&raw)
			if e == nil {
				x, e = reader.Film(ctx, page, raw, m.Number)
			}
		case p == model.AVBase:
			x, e = metadata.LookupAVBase(ctx, page, m.Number)
		default:
			x, e = r.FilmClient.Lookup(ctx, p, m.Number)
		}
		if e == nil && !translating {
			current, err := r.DB.FilmSettings(ctx)
			if err != nil {
				return err
			}
			if !current.Allows(p) {
				return errors.New("来源已关闭")
			}
			changed, e = r.DB.ObserveFilm(ctx, m, x, refresh)
			if e == nil && changed && x.Fields["description"] != "" && current.AutoDescription && r.TranslationStatus().Enabled {
				if _, _, err := r.EnqueueFilm(ctx, store.FilmJob{Provider: "description_zh", Mode: "missing", Auto: true, Filter: store.Filter{IDs: []int64{id}}}, false); err != nil {
					return err
				}
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if terminal(e) || errors.Is(e, metadata.ErrLimited) {
			run.Page++
			run.Failed++
			return fmt.Errorf("%s · %w", m.Number, e)
		}
		if errors.Is(e, translation.ErrDisabled) {
			return e
		}
		switch {
		case e != nil:
			status := "failed"
			switch {
			case errors.Is(e, metadata.ErrMissing), errors.Is(e, metadata.ErrUnsupported):
				status = "missing"
			case errors.Is(e, metadata.ErrNumber), errors.Is(e, model.ErrImageIdentity), errors.Is(e, store.ErrRevision), errors.Is(e, store.ErrConflict):
				status = "conflict"
			}
			if status == "missing" {
				run.Skipped++
			} else {
				run.Failed++
				if len(run.Errors) < 10 {
					run.Errors = append(run.Errors, fmt.Sprintf("%s · %v", m.Number, e))
				}
			}
			if err := r.DB.FilmCheck(ctx, id, p, status, e.Error()); err != nil {
				return err
			}
		case changed:
			run.Updated++
		case translating:
			run.Skipped++
		default:
			run.Duplicates++
		}
		run.Page++
		if e = r.progress(ctx, run); e != nil {
			return e
		}
		if run.Page%20 == 0 && run.Page < len(batch.IDs) {
			var waiting bool
			if e = r.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM collection_runs WHERE status='queued')").Scan(&waiting); e != nil {
				return e
			}
			if waiting {
				return errYieldImages
			}
		}
	}
	return nil
}
