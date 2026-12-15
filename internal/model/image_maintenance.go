package model

import "errors"

type ImageSettings struct {
	Gfriends        bool   `json:"gfriends"`
	GfriendsDaily   bool   `json:"gfriends_daily"`
	FaceCrop        bool   `json:"face_crop"`
	DiscoverAvatars bool   `json:"discover_avatars"`
	DiscoverCovers  bool   `json:"discover_covers"`
	Enabled         bool   `json:"enabled"`
	Cron            string `json:"cron"`
	Avatars         bool   `json:"avatars"`
	Covers          bool   `json:"covers"`
	FavoritesOnly   bool   `json:"favorites_only"`
	AvatarDays      int    `json:"avatar_days"`
	CoverDays       int    `json:"cover_days"`
	Limit           int    `json:"limit"`
	RetryDays       []int  `json:"retry_days"`
}

func DefaultImageSettings() ImageSettings {
	return ImageSettings{DiscoverAvatars: true, DiscoverCovers: true, Cron: "0 3 * * *", Avatars: true, Covers: true, AvatarDays: 30, CoverDays: 90, Limit: 50, RetryDays: []int{1, 3, 7}}
}

func (c ImageSettings) Validate() error {
	if !c.Avatars && !c.Covers {
		return errors.New("请至少选择一种维护图片")
	}
	if c.AvatarDays < 1 || c.AvatarDays > 365 || c.CoverDays < 1 || c.CoverDays > 365 {
		return errors.New("刷新周期须为 1 到 365 天")
	}
	if c.Limit < 1 || c.Limit > 500 {
		return errors.New("每批维护 1 到 500 条")
	}
	if len(c.RetryDays) > 10 {
		return errors.New("重试次数最多 10 次")
	}
	for _, d := range c.RetryDays {
		if d < 1 || d > 365 {
			return errors.New("重试间隔须为 1 到 365 天")
		}
	}
	return nil
}

var ErrImageIdentity = errors.New("图片来源身份或编号不一致，已保留原关联")
var ErrImageMissing = errors.New("来源暂无可用图片")
