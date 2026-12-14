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

type SeriesReader interface {
	ReadSeries(context.Context, browser.Page, string, string) ([]model.SeriesRef, error)
}

var errSeriesUnsupported = errors.New("该来源不支持系列补全")

func (r *Runner) EnqueueSeries(ctx context.Context, key string) (int64, bool, error) {
	src, e := r.Sources.Get(key)
	if e != nil {
		return 0, false, e
	}
	if _, ok := src.(SeriesReader); !ok {
		return 0, false, errSeriesUnsupported
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if e = r.Parent.Err(); e != nil {
		return 0, false, e
	}
	id, created, e := r.DB.EnqueueSeries(ctx, key, src.Info().Name)
	if e == nil && created {
		r.startLocked()
	}
	return id, created, e
}

func (r *Runner) backfillSeries(ctx context.Context, run *model.Run, src source.Source) error {
	reader, ok := src.(SeriesReader)
	if !ok {
		return errSeriesUnsupported
	}
	page, closeTab, err := r.openPage(ctx, run)
	if err != nil {
		return err
	}
	defer closeTab()
	var after int64
	for run.Page < run.Pages {
		t, e := r.DB.NextSeries(ctx, src.Info().Name, after)
		if e == sql.ErrNoRows {
			return nil
		}
		if e != nil {
			return e
		}
		after = t.SourceID
		entry, e := src.Validate(t.URL)
		if e == nil && entry.Kind != "detail" {
			e = errors.New("来源地址不是影片详情页")
		}
		var refs []model.SeriesRef
		if e == nil {
			refs, e = reader.ReadSeries(ctx, page, entry.URL, t.Number)
		}
		if terminal(e) {
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e == nil && refs == nil {
			e = errors.New("未识别详情页系列信息")
		}
		if e == nil {
			var changed bool
			changed, e = r.DB.BackfillSeries(ctx, t, run.Source, refs)
			if e == nil {
				if changed {
					run.Updated++
				} else {
					run.Skipped++
				}
			}
		}
		if e != nil {
			run.Failed++
			if len(run.Errors) < 10 {
				run.Errors = append(run.Errors, fmt.Sprintf("%s · %v", t.Number, e))
			}
		}
		run.Page++
		if err = r.progress(ctx, run); err != nil {
			return err
		}
	}
	return nil
}
