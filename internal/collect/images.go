package collect

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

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
	if discovery > 0 || req.FromBinding {
		c, e := r.DB.ImageSettings(ctx)
		if e != nil {
			return 0, e
		}
		if (kind == store.AvatarJob && !c.DiscoverAvatars) || (kind == store.CoverJob && !c.DiscoverCovers) {
			return 0, nil
		}
		req.AVBaseOnly = r.NoImageBrowser
	}
	if kind == store.AvatarJob && !req.FromBinding && (req.Scope != "candidates" || req.Preview != "") {
		idx, err := r.prepareIndex(ctx)
		if err != nil {
			return 0, err
		}
		req.Gfriends = idx != nil
		if req.Preview != "" {
			report, err := r.GFPreview(ctx, req, 0)
			if err != nil {
				return 0, err
			}
			if report.Revision != req.Preview {
				return 0, store.ErrRevision
			}
		}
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
		r.Media.Files.RLock()
		defer r.Media.Files.RUnlock()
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

func (r *Runner) avbaseImage(ctx context.Context, page browser.Page, v store.ImageSource) (model.ImageHints, error) {
	if len(v.URLs) > 0 && v.URLs[0] != "" {
		return model.ImageHints{URLs: v.URLs}, nil
	}
	if r.NoImageBrowser || r.Browser == nil {
		return model.ImageHints{}, errors.New("无已保存头像地址，刷新 AVBase 需要远程浏览器")
	}
	if r.Profiles == nil {
		return model.ImageHints{}, errors.New("档案来源未配置")
	}
	site, _ := profile.Resolve(model.AVBase)
	found, e := r.Profiles.Lookup(ctx, site, v.URL, page)
	if e != nil {
		return model.ImageHints{}, e
	}
	for _, p := range found {
		if strconv.FormatInt(p.ExternalID, 10) == v.External && p.AvatarURL != "" {
			return model.ImageHints{URLs: []string{p.AvatarURL}}, nil
		}
	}
	if len(found) > 0 {
		for _, p := range found {
			if strconv.FormatInt(p.ExternalID, 10) == v.External {
				return model.ImageHints{}, model.ErrImageMissing
			}
		}
		return model.ImageHints{}, model.ErrImageIdentity
	}
	return model.ImageHints{}, model.ErrImageMissing
}

func (r *Runner) imageTargetLabel(ctx context.Context, id int64, avatar bool) string {
	label := fmt.Sprintf("#%d", id)
	if avatar {
		var name string
		// The actor can disappear during a refresh. Keep the original error and ID.
		if err := r.DB.QueryRowContext(ctx, "SELECT name FROM actors WHERE id=$1", id).Scan(&name); err == nil {
			label += " · " + strings.Join(strings.Fields(name), " ")
		}
	}
	return label
}

func imageProvider(key string) string {
	switch key {
	case model.AVBase:
		return "AVBase"
	case "javdb":
		return "JavDB"
	case "gfriends":
		return "Gfriends"
	}
	return key
}

func (r *Runner) syncImages(ctx context.Context, run *model.Run) error {
	if r.Media == nil {
		return errors.New("图片存储未配置")
	}
	if run.Trigger == "manual" || run.Trigger == "candidates" {
		// An explicit refetch can restore even the last missing original.
		if e := r.Media.CheckVolume(false); e != nil {
			return e
		}
	} else if e := r.checkImageVolume(ctx); e != nil {
		return e
	}
	r.Media.Files.RLock()
	defer r.Media.Files.RUnlock()
	if run.Kind == store.AvatarJob && run.Source != "gfriends" {
		if _, err := r.prepareIndex(ctx); err != nil {
			return err
		}
	}
	if run.Source == "gfriends" {
		return r.gfPage(ctx, run)
	}
	maintenance := run.Trigger == "schedule" || run.Trigger == "maintenance"
	candidates := run.Trigger == "candidates"
	ids, refresh, e := r.DB.ImageTargets(ctx, run.ID)
	if e != nil {
		return e
	}
	avatar := run.Kind == store.AvatarJob
	page, closeTab := r.lazyPage(ctx, run)
	defer closeTab()
	var unavailable error
	read := func(v store.ImageSource) (model.ImageHints, error) {
		if v.Provider == model.AVBase {
			// A refresh must pick up URL changes since the last profile sync.
			// Binding jobs already have a freshly observed URL.
			if refresh && run.Trigger != "change" && r.Profiles != nil && !r.NoImageBrowser && r.Browser != nil {
				v.URLs = nil
			}
			return r.avbaseImage(ctx, page, v)
		}
		src, e := r.Sources.Get(run.Source)
		if e != nil {
			return model.ImageHints{}, e
		}
		reader, ok := src.(imageReader)
		if !ok || r.Browser == nil {
			unavailable = errors.New("未配置图片来源或浏览器")
			return model.ImageHints{}, unavailable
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
		stop := func(provider string, cause error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			run.Failed++
			run.Page++
			return fmt.Errorf("%s · %s · %w", r.imageTargetLabel(ctx, id, avatar), imageProvider(provider), cause)
		}
		sources, e := r.DB.ImageSources(ctx, id, avatar, refresh)
		if e != nil {
			return e
		}
		eligibleGF := avatar && r.GF.Status().Version != "" && run.Trigger != "change" && !candidates
		if maintenance {
			due, err := r.DB.ImageDue(ctx, avatar, id, !r.NoImageBrowser)
			if err != nil {
				return err
			}
			if !due {
				eligibleGF = false
				sources = nil
			}
			sources = slices.DeleteFunc(sources, func(v store.ImageSource) bool { return v.Cooling })
		}
		var observations []store.ImageObservation
		if run.Source == model.AVBase {
			sources = slices.DeleteFunc(sources, func(v store.ImageSource) bool { return v.Provider != model.AVBase })
		}
		for _, v := range sources {
			// The newly observed URLs were extracted with the film number.
			// Only revisit that page when the direct download failed.
			var asset media.Asset
			var raw string
			var err error
			direct := v.Cover && !refresh && len(v.URLs) > 0
			if direct {
				asset, raw, err = r.downloadImage(ctx, model.ImageHints{URLs: v.URLs}, false, v.URL)
			}
			if errors.Is(err, media.ErrRestricted) {
				return stop(v.Provider, err)
			}
			if !direct || (err != nil && ctx.Err() == nil) {
				var hints model.ImageHints
				hints, err = read(v)
				if terminal(err) || unavailable != nil || errors.Is(err, profile.ErrUnavailable) {
					return stop(v.Provider, err)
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
			var disk *os.PathError
			if errors.As(err, &disk) {
				return errors.New("图片目录写入失败，请检查挂载和权限")
			}
			if errors.Is(err, media.ErrRestricted) {
				return stop(v.Provider, err)
			}
			observations = append(observations, store.ImageObservation{Source: v, Asset: asset, URL: raw, Failure: err})
			if err == nil && !candidates {
				break
			}
		}
		// Recheck all source identities after the last slow network operation.
		if len(observations) > 0 {
			live, err := r.DB.ImageSources(ctx, id, avatar, true)
			if err != nil {
				return err
			}
			observations = slices.DeleteFunc(observations, func(o store.ImageObservation) bool {
				v := o.Source
				return !slices.ContainsFunc(live, func(x store.ImageSource) bool {
					return x.Owner == v.Owner && x.External == v.External && x.Provider == v.Provider && x.URL == v.URL && x.AssetID == v.AssetID
				})
			})
			if maintenance {
				eligible, err := r.DB.ImageDue(ctx, avatar, id, !r.NoImageBrowser)
				if err != nil {
					return err
				}
				if !eligible {
					observations = nil
				}
			}
		}
		var failures []string
		var saved, changed bool
		if len(observations) > 0 {
			if e := r.DB.RecordImages(ctx, observations); e != nil {
				return e
			}
			for _, o := range observations {
				if o.Failure != nil {
					failures = append(failures, imageProvider(o.Source.Provider)+" · "+o.Failure.Error())
					continue
				}
				saved = true
				changed = changed || o.Source.Hash != o.Asset.Hash
			}
		}
		if eligibleGF && !saved {
			c, rev, err := r.DB.GFSource(ctx, id)
			if err == nil {
				err = r.fetchGF(ctx, id, c, rev, true)
				if errors.Is(err, media.ErrRestricted) || ctx.Err() != nil {
					return stop("gfriends", err)
				}
				if err == nil {
					saved = true
					changed = true
				} else if !errors.Is(err, store.ErrImageChanged) {
					failures = append(failures, "Gfriends · "+err.Error())
				}
			} else if err != sql.ErrNoRows {
				return err
			}
		}
		switch {
		case !saved && len(failures) == 0:
			run.Skipped++
		case !saved:
			run.Failed++
			if len(run.Errors) < 10 {
				_, next, e := r.DB.ImageRetry(ctx, id, avatar)
				if e != nil {
					return e
				}
				note := " · 请手动核对或重试"
				if next != nil {
					note = " · 可重试时间 " + next.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04")
				}
				run.Errors = append(run.Errors, r.imageTargetLabel(ctx, id, avatar)+" · "+strings.Join(failures, " / ")+note)
			}
		case maintenance && !changed:
			run.Duplicates++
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
	err := model.ErrImageMissing
	for _, raw := range hints.URLs {
		if ctx.Err() != nil {
			return media.Asset{}, "", ctx.Err()
		}
		asset, e := r.Media.Fetch(ctx, raw, avatar)
		if e == nil {
			return asset, raw, nil
		}
		err = e
		var disk *os.PathError
		if errors.Is(e, media.ErrRestricted) || errors.As(e, &disk) {
			return media.Asset{}, "", e
		}
	}
	if len(hints.PNG) > 0 {
		asset, e := r.Media.Save(hints.PNG, avatar)
		if e != nil {
			if len(hints.URLs) > 0 {
				return media.Asset{}, "", fmt.Errorf("直连下载 %v / 浏览器截图 %w", err, e)
			}
			return media.Asset{}, "", fmt.Errorf("浏览器截图 %w", e)
		}
		return asset, pageURL, nil
	}
	return media.Asset{}, "", err
}
