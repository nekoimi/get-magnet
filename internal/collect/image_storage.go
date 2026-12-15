package collect

import (
	"context"
	"errors"

	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/store"
)

func (r *Runner) checkImageVolume(ctx context.Context) error {
	refs, e := r.DB.ImageReferences(ctx)
	if e != nil {
		return e
	}
	if len(refs) > 0 {
		for k := range refs {
			if r.Media.HasOriginal(k) {
				return r.Media.CheckVolume(true)
			}
		}
		return media.ErrVolume
	}
	return r.Media.CheckVolume(false)
}

func (r *Runner) ImageStorage(ctx context.Context, confirm string) (media.Storage, error) {
	var disk media.Storage
	if r.Media == nil {
		return disk, media.ErrVolume
	}
	if confirm != "" {
		if !r.Media.Files.TryLock() {
			return disk, errors.New("有图片正在写入或检查，请稍后再清理")
		}
		defer r.Media.Files.Unlock()
	} else {
		r.Media.Files.RLock()
		defer r.Media.Files.RUnlock()
	}
	refs, e := r.DB.ImageReferences(ctx)
	if e != nil {
		return disk, e
	}
	return r.Media.Inspect(ctx, refs, confirm)
}

func (r *Runner) RefreshImageStats(ctx context.Context) (store.ImageStats, error) {
	disk, e := r.ImageStorage(ctx, "")
	if e != nil {
		return store.ImageStats{}, e
	}
	return r.DB.SaveImageStats(ctx, disk)
}
