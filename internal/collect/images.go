package collect

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/profile"
	"github.com/nekoimi/get-magnet/internal/store"
)

var errYieldImages = errors.New("图片批次完成")

type imageReader interface {
	ReadImage(context.Context, browser.Page, string, string, bool) (model.ImageHints, error)
}

func imageJob(k string) bool { return k == store.AvatarJob || k == store.CoverJob }

func (r *Runner) EnqueueImages(ctx context.Context, kind string, req store.ImageRequest, discovery int64) (int64, error) {
	if r.Media == nil {
		return 0, errors.New("图片存储未配置")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.Parent.Err(); e != nil {
		return 0, e
	}
	id, e := r.DB.EnqueueImages(ctx, kind, req, discovery)
	if e == nil && id > 0 {
		r.startLocked()
	}
	return id, e
}

// A profile observation is only eligible once the binding is confirmed.
func (r *Runner) BoundAvatar(ctx context.Context, ids ...int64) {
	if r.Media == nil || len(ids) == 0 {
		return
	}
	if _, e := r.EnqueueImages(ctx, store.AvatarJob, store.ImageRequest{Scope: "selected", IDs: ids, FromBinding: true}, 0); e != nil {
		log.Printf("档案头像入队失败: %v", e)
	}
}

func (r *Runner) updateProfile(ctx context.Context, key string, p *model.ActorProfile) (bool, error) {
	if r.Media == nil || p == nil || len(p.Avatar) == 0 {
		return r.DB.UpdateProfile(ctx, key, p)
	}
	copy := *p
	copy.Avatar = nil
	ok, e := r.DB.UpdateProfile(ctx, key, &copy)
	if !ok || e != nil {
		return ok, e
	}
	var v store.ImageSource
	v.Provider, v.External = key, p.ExternalID
	if err := r.DB.QueryRowContext(ctx, "SELECT actor_id FROM actor_sources WHERE source=$1 AND external_id=$2", key, p.ExternalID).Scan(&v.Owner); err == nil {
		a, err := r.Media.Save(p.Avatar, true)
		if err == nil {
			err = r.DB.RecordImage(ctx, v, a, p.URL, nil)
		}
		if err != nil {
			log.Printf("演员头像保存失败: %v", err)
		}
	}
	return ok, e
}

func (r *Runner) avbaseImage(ctx context.Context, v store.ImageSource) (model.ImageHints, error) {
	if len(v.URLs) > 0 && v.URLs[0] != "" {
		return model.ImageHints{URLs: v.URLs}, nil
	}
	if r.Profiles == nil {
		return model.ImageHints{}, errors.New("档案来源未配置")
	}
	site, _ := profile.Resolve(model.AVBase)
	found, e := r.Profiles.Lookup(ctx, site, v.URL)
	if e != nil {
		return model.ImageHints{}, e
	}
	for _, p := range found {
		if strconv.FormatInt(p.ExternalID, 10) == v.External && p.AvatarURL != "" {
			return model.ImageHints{URLs: []string{p.AvatarURL}}, nil
		}
	}
	return model.ImageHints{}, errors.New("已绑定的档案没有可用头像")
}

func (r *Runner) syncImages(ctx context.Context, run *model.Run) error {
	ids, refresh, e := r.DB.ImageTargets(ctx, run.ID)
	if e != nil {
		return e
	}
	avatar := run.Kind == store.AvatarJob
	var page browser.Page
	var closeTab func()
	defer func() {
		if closeTab != nil {
			closeTab()
		}
	}()
	read := func(v store.ImageSource) (model.ImageHints, error) {
		if v.Provider == model.AVBase {
			return r.avbaseImage(ctx, v)
		}
		src, e := r.Sources.Get(run.Source)
		if e != nil {
			return model.ImageHints{}, e
		}
		reader, ok := src.(imageReader)
		if !ok || r.Browser == nil {
			return model.ImageHints{}, errors.New("未配置图片来源或浏览器")
		}
		if page == nil {
			page, closeTab, e = r.openPage(ctx, run)
			if e != nil {
				return model.ImageHints{}, e
			}
		}
		return reader.ReadImage(ctx, page, v.URL, v.External, avatar)
	}
	if run.Page > len(ids) {
		return errors.New("图片队列进度无效")
	}
	for _, id := range ids[run.Page:] {
		if e := ctx.Err(); e != nil {
			return e
		}
		sources, e := r.DB.ImageSources(ctx, id, avatar, refresh)
		if e != nil {
			return e
		}
		var last error
		if run.Source == model.AVBase {
			sources = slices.DeleteFunc(sources, func(v store.ImageSource) bool { return v.Provider != model.AVBase })
		}
		for _, v := range sources {
			// The newly observed URLs were extracted with the film number.
			// Only revisit that page when the direct download failed.
			var asset media.Asset
			var raw string
			var err error
			direct := v.Cover && run.Trigger == "discovery" && len(v.URLs) > 0
			if direct {
				asset, raw, err = r.downloadImage(ctx, model.ImageHints{URLs: v.URLs}, false, v.URL)
			}
			if !direct || (err != nil && ctx.Err() == nil) {
				var hints model.ImageHints
				hints, err = read(v)
				if terminal(err) {
					return err
				}
				if err == nil {
					if direct && len(hints.PNG) > 0 {
						hints.URLs = nil
					}
					asset, raw, err = r.downloadImage(ctx, hints, avatar, v.URL)
				}
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err == nil {
				if e = r.DB.RecordImage(ctx, v, asset, raw, nil); e != nil {
					return e
				}
				last = nil
				break
			}
			last = err
			if e = r.DB.RecordImage(ctx, v, media.Asset{}, "", err); e != nil {
				return e
			}
		}
		switch {
		case len(sources) == 0:
			run.Skipped++
		case last != nil:
			run.Failed++
			if len(run.Errors) < 10 {
				run.Errors = append(run.Errors, fmt.Sprintf("#%d · %v", id, last))
			}
		default:
			run.Updated++
		}
		run.Page++
		if e = r.progress(ctx, run); e != nil {
			return e
		}
		// Yield to other jobs without losing the selection or creating a second run.
		if run.Page%20 == 0 && run.Page < len(ids) {
			var other bool
			if e := r.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM collection_runs WHERE status='queued')").Scan(&other); e != nil {
				return e
			}
			if other {
				return errYieldImages
			}
		}
	}
	return nil
}

func (r *Runner) downloadImage(ctx context.Context, hints model.ImageHints, avatar bool, pageURL string) (media.Asset, string, error) {
	err := errors.New("来源暂无可用图片")
	for _, raw := range hints.URLs {
		if ctx.Err() != nil {
			return media.Asset{}, "", ctx.Err()
		}
		asset, e := r.Media.Fetch(ctx, raw, avatar)
		if e == nil {
			return asset, raw, nil
		}
		err = e
	}
	if len(hints.PNG) > 0 {
		asset, e := r.Media.Save(hints.PNG, avatar)
		return asset, pageURL, e
	}
	return media.Asset{}, "", err
}
