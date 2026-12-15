package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/media"
)

const avatarChoice = ` FROM visible_avatars v WHERE v.actor_id=a.id AND asset_id IS NOT NULL
 ORDER BY (provider='avbase') DESC,checked_at DESC,asset_id DESC,provider,source_url LIMIT 1`
const avatarSelect = "SELECT asset_id" + avatarChoice
const legacyChoice = ` FROM visible_sources src WHERE src.actor_id=a.id AND src.avatar IS NOT NULL
 ORDER BY synced_at DESC NULLS LAST,id LIMIT 1`
const legacyVersion = `coalesce((extract(epoch from synced_at)*1000)::bigint,id)`
const avatarVersion = `coalesce(a.pinned_image,(` + avatarSelect + `),
 (SELECT ` + legacyVersion + legacyChoice + `),0)`
const coverChoice = ` FROM visible_covers v WHERE v.item_id=items.id AND asset_id IS NOT NULL
 ORDER BY checked_at DESC,asset_id DESC,source_id DESC LIMIT 1`
const coverSelect = "SELECT asset_id" + coverChoice
const coverVersion = `coalesce(items.pinned_image,(` + coverSelect + `),0)`

func (s Store) ImageHash(ctx context.Context, id int64, avatar bool) (string, error) {
	return s.ImageFile(ctx, id, avatar, false)
}

func (s Store) ImageFile(ctx context.Context, id int64, avatar, automatic bool) (string, error) {
	choice, from := coverSelect, " FROM items WHERE id=$1"
	if avatar {
		choice, from = avatarSelect, " FROM actors a WHERE a.id=$1 AND a.merged_into IS NULL"
	}
	pick := "(" + choice + ")"
	if !automatic {
		pick = "coalesce(pinned_image," + pick + ")"
	}
	var hash string
	err := s.QueryRowContext(ctx, "SELECT sha256 FROM media_assets WHERE id=(SELECT "+pick+from+")", id).Scan(&hash)
	return hash, err
}

const avatarFailed = `EXISTS(SELECT FROM visible_avatars v WHERE v.actor_id=a.id AND v.error<>'' AND NOT EXISTS(
 SELECT FROM visible_avatars newer WHERE newer.actor_id=v.actor_id AND newer.checked_at>=v.checked_at AND newer.error=''))`
const AvatarJob = "avatar_backfill"
const CoverJob = "cover_backfill"

type ImageRequest struct {
	AVBaseOnly  bool        `json:"-"`
	FromBinding bool        `json:"-"`
	Scope       string      `json:"scope"`
	IDs         []int64     `json:"ids"`
	Filter      Filter      `json:"filter"`
	Actors      ActorFilter `json:"actors"`
}

func (s Store) EnqueueImages(ctx context.Context, kind string, req ImageRequest, discovery int64) (int64, error) {
	var targets, version, failed string
	var args []any
	trigger := "manual"
	if req.FromBinding {
		trigger = "change"
	}
	source := "javdb"
	label := "补全封面"
	if kind == AvatarJob {
		label = "补全头像"
		f := ActorFilter{}
		if req.Scope == "current" {
			f = req.Actors
			f.SuggestFor = 0
			f.ID = 0
		}
		where, a := actorWhere(f)
		args = a
		available := `EXISTS(SELECT FROM actor_profile_sources p JOIN actors owner ON p.actor_id=owner.id
 WHERE coalesce(owner.merged_into,owner.id)=a.id AND p.provider='avbase' AND p.status='bound')`
		if req.AVBaseOnly {
			source = "avbase"
		} else {
			available += ` OR EXISTS(SELECT FROM visible_sources src WHERE src.actor_id=a.id AND src.source='javdb')`
		}
		targets = "SELECT a.id,a.favorite AS priority " + where + " AND (" + available + ")"
		version = avatarVersion
		failed = avatarFailed
		if discovery > 0 {
			targets += ` AND NOT a.maintenance_paused AND EXISTS (SELECT FROM item_actors ia JOIN actors child ON ia.actor_id=child.id
 JOIN item_sources src ON src.item_id=ia.item_id JOIN collection_runs r ON r.id=src.run_id
 WHERE coalesce(child.merged_into,child.id)=a.id AND child.created_at>=r.started_at AND r.id=$7)`
			args = append(args, discovery)
		}
	} else if kind == CoverJob {
		f := Filter{}
		if req.Scope == "current" {
			f = req.Filter
			f.IDs = nil
		}
		where, a, e := f.Where()
		if e != nil {
			return 0, e
		}
		args = a
		targets = `SELECT id,bookmarked_at IS NOT NULL AS priority FROM items` + where + ` AND EXISTS(SELECT FROM item_sources src WHERE src.item_id=items.id AND src.origin='JavDB'`
		if discovery > 0 {
			targets += " AND src.run_id=$1"
			args = append(args, discovery)
		}
		targets += ")"
		version = coverVersion
		failed = "EXISTS(SELECT FROM visible_covers v WHERE v.item_id=items.id AND v.error<>'')"
	} else {
		return 0, errors.New("图片类型无效")
	}
	if discovery > 0 {
		trigger = "discovery"
	}
	bind := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
	refresh := false
	switch req.Scope {
	case "missing", "current", "favorites":
		targets += " AND " + version + "=0"
		if req.Scope == "favorites" {
			if kind == AvatarJob {
				targets += " AND a.favorite"
			} else {
				targets += " AND bookmarked_at IS NOT NULL"
			}
		}
	case "failed":
		targets += " AND " + failed
		refresh = true
	case "selected":
		if len(req.IDs) == 0 || len(req.IDs) > 100 {
			return 0, errors.New("请选择本页记录")
		}
		if kind == AvatarJob {
			targets += " AND a.id"
		} else {
			targets += " AND items.id"
		}
		targets += "=ANY(" + bind(pq.Array(req.IDs)) + "::bigint[])"
		refresh = true
	case "all":
		refresh = true
	default:
		return 0, errors.New("请选择图片补全范围")
	}
	// Freeze the selected IDs, but recheck identity and current image selection at execution.
	q := `WITH targets AS (` + targets + `)
 INSERT INTO collection_runs(kind,task_name,entry,source,trigger_type,status,max_pages,image_targets,image_refresh)
 SELECT ` + bind(kind) + "," + bind(label) + `,'',` + bind(source) + `,` + bind(trigger) + `,'queued',count(*),array_agg(id ORDER BY priority DESC,id),` + bind(refresh) + `
 FROM targets HAVING count(*)>0 RETURNING id`
	var id int64
	err := s.QueryRowContext(ctx, q, args...).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return id, err
}

func (s Store) ImageTargets(ctx context.Context, run int64) (ids []int64, refresh bool, err error) {
	err = s.QueryRowContext(ctx, "SELECT image_targets,image_refresh FROM collection_runs WHERE id=$1", run).Scan(pq.Array(&ids), &refresh)
	return
}

type ImageSource struct {
	Cover                   bool
	Owner                   int64
	Provider, External, URL string
	URLs                    []string
}

func (s Store) ImageSources(ctx context.Context, id int64, avatar, refresh bool) ([]ImageSource, error) {
	var rows *sql.Rows
	var err error
	if avatar {
		rows, err = s.QueryContext(ctx, `SELECT owner,provider,external_id,url,urls FROM (
 SELECT a.id owner,p.provider,p.external_id::text,p.observation->>'url' url,ARRAY[coalesce(p.observation->>'avatar_url','')] urls
 FROM actor_profile_sources p JOIN actors a ON a.id=p.actor_id
 WHERE p.provider='avbase' AND p.status='bound' AND coalesce(a.merged_into,a.id)=$1
 UNION ALL SELECT s.actor_id,s.source,s.external_id,s.url,'{}'::text[] FROM actor_sources s JOIN actors a ON s.actor_id=a.id
 WHERE s.source='javdb' AND coalesce(a.merged_into,a.id)=$1) t
 WHERE $2 OR EXISTS(SELECT FROM actors a WHERE a.id=$1 AND `+avatarVersion+`=0)
 ORDER BY (provider='avbase') DESC,owner,external_id`, id, refresh)
	} else {
		rows, err = s.QueryContext(ctx, `SELECT s.id,s.origin,items.normalized_number,s.url,s.cover_urls FROM item_sources s
 JOIN items ON s.item_id=items.id WHERE s.item_id=$1 AND s.origin='JavDB' AND ($2 OR `+coverVersion+`=0) ORDER BY s.id DESC`, id, refresh)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ImageSource
	for rows.Next() {
		v := ImageSource{Cover: !avatar}
		if e := rows.Scan(&v.Owner, &v.Provider, &v.External, &v.URL, pq.Array(&v.URLs)); e != nil {
			return nil, e
		}

		out = append(out, v)
	}
	return out, rows.Err()
}

// A failed observation never clears a previously usable image.
func (s Store) RecordImage(ctx context.Context, v ImageSource, asset media.Asset, raw string, failure error) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var assetID int64
	var msg string
	if failure == nil {
		assetID, e = registerAsset(ctx, tx, asset)
		if e != nil {
			return e
		}
	} else {
		msg = failure.Error()
	}
	if v.Cover {
		_, e = tx.ExecContext(ctx, `INSERT INTO item_covers(source_id,asset_id,source_url,error) VALUES($1,nullif($2::bigint,0),$3,$4)
 ON CONFLICT(source_id) DO UPDATE SET asset_id=coalesce(excluded.asset_id,item_covers.asset_id),
 source_url=CASE WHEN excluded.asset_id IS NULL THEN item_covers.source_url ELSE excluded.source_url END,error=excluded.error,checked_at=now()`, v.Owner, assetID, raw, msg)
	} else {
		_, e = tx.ExecContext(ctx, `INSERT INTO actor_avatars(actor_id,provider,external_id,asset_id,source_url,error)
 VALUES($1,$2,$3,nullif($4::bigint,0),$5,$6)
 ON CONFLICT(actor_id,provider,external_id) DO UPDATE SET asset_id=coalesce(excluded.asset_id,actor_avatars.asset_id),
 source_url=CASE WHEN excluded.asset_id IS NULL THEN actor_avatars.source_url ELSE excluded.source_url END,error=excluded.error,checked_at=now()`, v.Owner, v.Provider, v.External, assetID, raw, msg)
	}
	if e != nil {
		return e
	}
	return tx.Commit()
}

func registerAsset(ctx context.Context, tx *sql.Tx, asset media.Asset) (int64, error) {
	var assetID int64
	err := tx.QueryRowContext(ctx, `INSERT INTO media_assets(sha256,width,height,size_bytes) VALUES($1,$2,$3,$4)
 ON CONFLICT(sha256) DO UPDATE SET size_bytes=excluded.size_bytes RETURNING id`, asset.Hash, asset.Width, asset.Height, asset.Size).Scan(&assetID)
	return assetID, err
}
