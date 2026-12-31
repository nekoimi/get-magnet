package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"math/bits"
	"time"

	"github.com/nekoimi/get-magnet/internal/media"
)

type ImageInfo struct {
	Version  int64  `json:"version"`
	Provider string `json:"provider"`
	URL      string `json:"url,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	Legacy   bool   `json:"legacy,omitempty"`
}

type Candidate struct {
	Similar string `json:"similar,omitempty"`
	DHash   *int64 `json:"-"`
	ImageInfo
	Key     string     `json:"key"`
	Fetched *time.Time `json:"fetched"`
	Error   string     `json:"error,omitempty"`
	Hash    string     `json:"-"`
}
type ImageSelection struct {
	Candidates []Candidate `json:"candidates,omitempty"`
	Current    ImageInfo   `json:"current"`
	Automatic  ImageInfo   `json:"automatic"`
	PinnedAt   *time.Time  `json:"pinned_at"`
	Revision   string      `json:"revision"`
}

var ErrImageChanged = errors.New("图片已变化，请重新打开管理窗口")

type imageQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s Store) ImageSelection(ctx context.Context, id int64, avatar bool) (ImageSelection, error) {
	state, e := imageSelection(ctx, s.DB, id, avatar)
	if e == nil {
		state.Candidates, e = imageCandidates(ctx, s.DB, id, avatar)
	}
	return state, e
}

// Use the same source ordering for previews, the served bytes and the list version.
func imageSelection(ctx context.Context, db imageQuerier, id int64, avatar bool) (ImageSelection, error) {
	var state ImageSelection
	from, choice, where := "items", coverChoice, "items.id=$1"
	legacy := "SELECT NULL::bigint AS version,NULL::text AS provider,NULL::text AS url"
	if avatar {
		from, choice, where = "actors a", avatarChoice, "a.id=$1 AND a.merged_into IS NULL"
		legacy = "SELECT " + legacyVersion + " AS version,src.source AS provider,src.url" + legacyChoice
	}
	c, a := &state.Current, &state.Automatic
	err := db.QueryRowContext(ctx, `SELECT coalesce(pin.id,0),image_provider,image_url,coalesce(pin.width,0),coalesce(pin.height,0),image_pinned_at,
 coalesce(src.asset_id,old.version,0),coalesce(src.provider,old.provider,''),coalesce(src.source_url,old.url,''),
 coalesce(auto.width,0),coalesce(auto.height,0),src.asset_id IS NULL AND old.version IS NOT NULL
 FROM `+from+`
 LEFT JOIN media_assets pin ON pin.id=pinned_image
 LEFT JOIN LATERAL (SELECT asset_id,provider,source_url`+choice+`) src ON true
 LEFT JOIN media_assets auto ON auto.id=src.asset_id
 LEFT JOIN LATERAL (`+legacy+`) old ON src.asset_id IS NULL WHERE `+where, id).Scan(
		&c.Version, &c.Provider, &c.URL, &c.Width, &c.Height, &state.PinnedAt,
		&a.Version, &a.Provider, &a.URL, &a.Width, &a.Height, &a.Legacy)
	if err != nil {
		return state, err
	}
	var stamp int64
	if state.PinnedAt == nil {
		*c = *a
	} else {
		stamp = state.PinnedAt.UnixMicro()
	}
	state.Revision = fmt.Sprintf("%d-%d-%d-%t", c.Version, stamp, a.Version, a.Legacy)
	return state, nil
}

// Pins are snapshots, never writes to a source row. A delayed collector result can
// update the automatic candidate but cannot replace a user's chosen image.
func (s Store) ChangeImage(ctx context.Context, id int64, avatar bool, revision, action string, asset media.Asset) error {
	return s.SelectImage(ctx, id, avatar, revision, action, "", asset)
}
func (s Store) SelectImage(ctx context.Context, id int64, avatar bool, revision, action, key string, asset media.Asset) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	table, where := "items", "id=$1"
	if avatar {
		table, where = "actors", "id=$1 AND merged_into IS NULL"
	}
	var owner int64
	if e = tx.QueryRowContext(ctx, "SELECT id FROM "+table+" WHERE "+where+" FOR UPDATE", id).Scan(&owner); e != nil {
		return e
	}
	state, e := imageSelection(ctx, tx, id, avatar)
	if e != nil {
		return e
	}
	if revision != state.Revision {
		return ErrImageChanged
	}
	var pin int64
	var provider, url string
	switch action {
	case "auto":
		if state.PinnedAt == nil {
			return errors.New("已使用自动选图")
		}
	case "pin":
		if state.PinnedAt != nil || state.Current.Version == 0 {
			return errors.New("当前图片不可锁定")
		}
		pin, provider, url = state.Current.Version, state.Current.Provider, state.Current.URL
		if state.Current.Legacy {
			if asset.Hash == "" {
				return errors.New("旧头像转换失败")
			}
			pin, e = registerAsset(ctx, tx, asset)
		}
	case "candidate":
		choices, err := imageCandidates(ctx, tx, id, avatar)
		if err != nil {
			return err
		}
		for _, v := range choices {
			if v.Key == key {
				pin, provider, url = v.Version, v.Provider, v.URL
				break
			}
		}
		if pin == 0 {
			return ErrImageChanged
		}
	case "upload":
		if asset.Hash == "" {
			return errors.New("请选择图片")
		}
		provider = "upload"
		pin, e = registerAsset(ctx, tx, asset)
	default:
		return errors.New("无效的图片操作")
	}
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "UPDATE "+table+` SET pinned_image=nullif($2::bigint,0),image_provider=$3,image_url=$4,
 image_pinned_at=CASE WHEN $2<>0 THEN clock_timestamp() END WHERE id=$1`, id, pin, provider, url)
	if e != nil {
		return e
	}
	return tx.Commit()
}

// Only offer observations that still belong to the current visible identity.
// The key binds the source and content, so a stale picker cannot pin another asset.
func imageCandidates(ctx context.Context, db imageQuerier, id int64, avatar bool) ([]Candidate, error) {
	source, owner := "visible_covers v", "v.source_id::text"
	where := "v.item_id=$1"
	if avatar {
		source, owner = "avatar_candidates v", "v.owner_id::text||'/'||v.external_id"
		where = "v.actor_id=$1"
	}
	rows, err := db.QueryContext(ctx, "SELECT "+owner+`,m.id,v.provider,v.source_url,m.width,m.height,v.succeeded_at,v.error,m.sha256,m.dhash
 FROM `+source+` JOIN media_assets m ON m.id=v.asset_id WHERE `+where+`
 ORDER BY (v.provider='gfriends') DESC,(v.provider='avbase') DESC,v.succeeded_at DESC NULLS LAST,m.id DESC,1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Candidate
	for rows.Next() {
		var v Candidate
		var physical string
		if err = rows.Scan(&physical, &v.Version, &v.Provider, &v.URL, &v.Width, &v.Height, &v.Fetched, &v.Error, &v.Hash, &v.DHash); err != nil {
			return nil, err
		}
		v.Key = fmt.Sprintf("%x", sha256.Sum256([]byte(physical+"|"+v.Provider+"|"+v.Hash+"|"+v.URL)))
		if avatar && v.DHash != nil {
			for _, prior := range out {
				if prior.Similar == "" && prior.DHash != nil && bits.OnesCount64(uint64(*prior.DHash^*v.DHash)) <= 4 {
					v.Similar = prior.Key
					break
				}
			}
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s Store) CandidateHash(ctx context.Context, id int64, avatar bool, key string) (string, error) {
	choices, e := imageCandidates(ctx, s.DB, id, avatar)
	if e != nil {
		return "", e
	}
	for _, c := range choices {
		if c.Key == key {
			return c.Hash, nil
		}
	}
	return "", sql.ErrNoRows
}
