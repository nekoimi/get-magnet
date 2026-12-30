package collect

import (
	"context"
	"errors"
	"fmt"

	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source"
	"github.com/nekoimi/get-magnet/internal/store"
)

func countMagnets(run *model.Run, res store.SaveResult) {
	run.AddedLinks += res.Links
	if res.Upgraded {
		run.Upgraded++
	}
	if res.Added {
		switch res.Category {
		case "ltx":
			run.AddedLTX++
		case "zh_subtitle":
			run.AddedSubtitles++
		case "censored_magnet":
			run.AddedCensored++
		}
	}
}

func (r *Runner) EnqueueMagnets(ctx context.Context, key, scope string, ids []int64) (int64, error) {
	src, err := r.Sources.Get(key)
	if err != nil || !src.Info().AutoCategory {
		return 0, errors.New("该来源不支持磁力检查")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err = r.Parent.Err(); err != nil {
		return 0, err
	}
	id, err := r.DB.EnqueueMagnets(ctx, key, src.Info().Name, scope, ids)
	if err == nil {
		r.startLocked()
	}
	return id, err
}

func (r *Runner) refreshMagnets(ctx context.Context, run *model.Run, src source.Source) error {
	targets, e := r.DB.MagnetTargets(ctx, run.ID)
	if e != nil {
		return e
	}
	page, closeTab, e := r.openPage(ctx, run)
	if e != nil {
		return e
	}
	defer closeTab()
	history := run.Trigger == "history"
	for _, target := range targets {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		entry, err := src.Validate(target.URL)
		if err == nil && entry.Kind != "detail" {
			err = errors.New("来源地址不是影片详情页")
		}
		var it model.Item
		if err == nil {
			it, err = src.Detail(ctx, page, entry.URL)
		}
		if terminal(err) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil && (model.NormalizeNumber(it.Number) != target.Number || !it.MagnetsChecked) {
			err = store.ErrConflict
		}
		if err == nil {
			it.Origin = src.Info().Name
			it.SourceKey = run.Source
			it.Path = target.Path
			it.CategoryMode = "auto"
			it.RefreshSourceID = target.ID
			// Historical series must respect manual locks and prior verification.
			refs := it.SeriesRefs
			if history {
				it.SeriesRefs = nil
			}
			var res store.SaveResult
			res, err = r.DB.Ingest(ctx, it, run.ID)
			if err == nil {
				if history {
					changed, e := r.historyMetadata(ctx, target, it, refs)
					if e != nil {
						if !errors.Is(e, store.ErrActorMismatch) {
							return e
						}
						if len(run.Errors) < 10 {
							run.Errors = append(run.Errors, fmt.Sprintf("%s · %v", target.Number, e))
						}
					}
					res.Updated = res.Updated || changed
				}
				countMagnets(run, res)
				if res.Updated {
					run.Updated++
				} else {
					run.Duplicates++
				}
			}
		}
		if err != nil {
			if errors.Is(err, model.ErrNoMagnets) && !history {
				run.Skipped++
			} else {
				if e = r.DB.MagnetFailed(ctx, src.Info().Name, target.Path); e != nil {
					return e
				}
				run.Failed++
				if len(run.Errors) < 10 {
					run.Errors = append(run.Errors, fmt.Sprintf("%s · %v", target.Number, err))
				}
			}
		}
		run.Page++
		if e = r.progress(ctx, run); e != nil {
			return e
		}
	}
	if history && r.Media != nil {
		// Queue the cover URLs already observed in this batch. As with collection,
		// the image settings decide whether to download newly discovered covers.
		if _, err := r.EnqueueImages(ctx, store.CoverJob, store.ImageRequest{Scope: "missing"}, run.ID); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) historyMetadata(ctx context.Context, t store.MagnetTarget, it model.Item, refs []model.SeriesRef) (bool, error) {
	var changed bool
	if refs != nil {
		target := store.SeriesTarget{ItemID: t.ItemID, SourceID: t.ID, Number: t.Number, URL: t.URL}
		var err error
		changed, err = r.DB.BackfillSeries(ctx, target, it.SourceKey, refs)
		if err != nil {
			return false, err
		}
	}
	// BackfillCast reconciles provisional names with the film's primary source.
	if !t.Primary || len(it.ActorRefs) == 0 {
		return changed, nil
	}
	it.ID = t.ItemID
	it.Number = t.Number
	linked, err := r.DB.BackfillCast(ctx, it)
	return changed || linked, err
}
