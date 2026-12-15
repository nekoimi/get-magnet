package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/nekoimi/get-magnet/internal/media"
)

// Include ALL physical references. Rejected bindings and merged identities
// can become visible again, and must not be treated as unused assets.
func (s Store) ImageReferences(ctx context.Context) (map[media.FileKey]bool, error) {
	rows, e := s.QueryContext(ctx, `SELECT m.sha256,r.avatar FROM media_assets m JOIN (
 SELECT asset_id,true AS avatar FROM actor_avatars
 UNION SELECT pinned_image,true FROM actors
 UNION SELECT asset_id,false FROM item_covers
 UNION SELECT pinned_image,false FROM items
 ) r ON r.asset_id=m.id`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := make(map[media.FileKey]bool)
	for rows.Next() {
		var k media.FileKey
		if e = rows.Scan(&k.Hash, &k.Avatar); e != nil {
			return nil, e
		}
		out[k] = true
	}
	return out, rows.Err()
}

type ImageCoverage struct {
	Total         int `json:"total"`
	Available     int `json:"available"`
	Missing       int `json:"missing"`
	Never         int `json:"never"`
	NoSourceImage int `json:"no_source_image"`
}
type ImageStats struct {
	Checked       time.Time     `json:"checked"`
	Storage       media.Storage `json:"storage"`
	Actors        ImageCoverage `json:"actors"`
	Items         ImageCoverage `json:"items"`
	MissingThumbs int           `json:"missing_thumbs"`
	Retries       int           `json:"retries"`
	Due           int           `json:"due"`
	Blocked       int           `json:"blocked"`
}

func (s Store) SaveImageStats(ctx context.Context, disk media.Storage) (ImageStats, error) {
	out := ImageStats{Checked: time.Now(), Storage: disk}
	rows, e := s.QueryContext(ctx, `WITH records AS (
 SELECT true avatar,a.id target,coalesce(a.pinned_image,(`+avatarSelect+`)) asset_id,
 EXISTS(SELECT FROM visible_sources src WHERE src.actor_id=a.id AND src.avatar IS NOT NULL) legacy,
 a.pinned_image IS NOT NULL OR a.maintenance_paused paused
 FROM actors a WHERE a.merged_into IS NULL
 UNION ALL
 SELECT false,items.id,coalesce(items.pinned_image,(`+coverSelect+`)),false,items.pinned_image IS NOT NULL FROM items
 )
 SELECT r.avatar,coalesce(m.sha256,''),r.legacy,r.paused,coalesce(st.outcome,''),st.retry_at
 FROM records r LEFT JOIN image_status st USING(avatar,target) LEFT JOIN media_assets m ON m.id=r.asset_id`)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var k media.FileKey
		var legacy, paused bool
		var reason string
		var next *time.Time
		if e = rows.Scan(&k.Avatar, &k.Hash, &legacy, &paused, &reason, &next); e != nil {
			return out, e
		}
		c := &out.Items
		if k.Avatar {
			c = &out.Actors
		}
		c.Total++
		switch {
		case k.Hash != "" && !disk.Present[k]:
			c.Missing++
		case k.Hash != "" || legacy:
			c.Available++
			if !k.Avatar && !disk.Present[media.FileKey{Hash: k.Hash, Thumb: true}] {
				out.MissingThumbs++
			}
		case reason == "":
			c.Never++
		}
		if paused {
			continue
		}
		switch reason {
		case "missing":
			c.NoSourceImage++
		case "conflict":
			out.Blocked++
		case "retry":
			if next == nil {
				out.Blocked++
			} else {
				out.Retries++
				if !next.After(out.Checked) {
					out.Due++
				}
			}
		}
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	out.Storage.Revision = ""
	out.Storage.Present = nil
	raw, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	_, e = s.ExecContext(ctx, "UPDATE image_settings SET stats=$1", string(raw))
	return out, e
}

func (s Store) ImageStats(ctx context.Context) (json.RawMessage, error) {
	var raw []byte
	e := s.QueryRowContext(ctx, "SELECT stats FROM image_settings").Scan(&raw)
	return raw, e
}
