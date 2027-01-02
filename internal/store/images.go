package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
)

const avatarChoice = ` FROM visible_avatars v WHERE v.actor_id=a.id AND asset_id IS NOT NULL
 ORDER BY (provider='gfriends') DESC,(provider='avbase') DESC,succeeded_at DESC NULLS LAST,asset_id DESC,provider,source_url LIMIT 1`
const avatarSelect = "SELECT asset_id" + avatarChoice
const legacyChoice = ` FROM visible_sources src WHERE src.actor_id=a.id AND src.avatar IS NOT NULL
 ORDER BY synced_at DESC NULLS LAST,id LIMIT 1`
const legacyVersion = `coalesce((extract(epoch from synced_at)*1000)::bigint,id)`
const avatarVersion = `coalesce(a.pinned_image,(` + avatarSelect + `),
 (SELECT ` + legacyVersion + legacyChoice + `),0)`
const coverChoice = ` FROM visible_covers v WHERE v.item_id=items.id AND asset_id IS NOT NULL
 ORDER BY succeeded_at DESC NULLS LAST,asset_id DESC,source_id DESC LIMIT 1`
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

const avatarFailed = `EXISTS(SELECT FROM image_status st WHERE st.avatar AND st.target=a.id AND st.outcome<>'ok')`
const avbaseAvailable = `EXISTS(SELECT FROM actor_profile_sources p JOIN actors owner ON owner.id=p.actor_id
 WHERE coalesce(owner.merged_into,owner.id)=a.id AND p.provider='avbase' AND p.status='bound')`
const AvatarSource = "avatars"
const AvatarJob = "avatar_backfill"
const CoverJob = "cover_backfill"

type ImageRequest struct {
	Preview     string      `json:"preview"`
	Gfriends    bool        `json:"-"`
	FromBinding bool        `json:"-"`
	Scope       string      `json:"scope"`
	RunID       int64       `json:"run_id,omitempty"`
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
		source = AvatarSource
		available := avbaseAvailable
		if req.Gfriends {
			available += " OR " + gfAvailable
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
			targets += ` AND (src.run_id=$1 OR EXISTS(
 SELECT FROM collection_runs r WHERE r.id=$1 AND r.kind='magnet_refresh' AND r.trigger_type='history'
 AND src.id=ANY(r.magnet_source_ids) AND src.last_checked_at>=r.started_at AND cardinality(src.cover_urls)>0))`
			args = append(args, discovery)
		}
		targets += ")"
		version = coverVersion
		failed = "EXISTS(SELECT FROM image_status st WHERE NOT st.avatar AND st.target=items.id AND st.outcome<>'ok')"
	} else {
		return 0, errors.New("图片类型无效")
	}
	field := "items.id"
	if kind == AvatarJob {
		field = "a.id"
	}
	if req.FromBinding || discovery > 0 || req.Scope == "failed_run" {
		if kind == AvatarJob {
			targets += " AND NOT a.maintenance_paused AND a.pinned_image IS NULL"
		} else if req.Scope == "failed_run" {
			targets += " AND items.pinned_image IS NULL"
		}
		targets += " AND NOT EXISTS (SELECT FROM collection_runs q WHERE q.kind='" + kind + "' AND q." + active + " AND " + field + "=ANY(q.image_targets))"
	}
	if discovery > 0 {
		trigger = "discovery"
	}
	bind := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
	refresh := false
	switch req.Scope {
	case "selected_missing":
		if kind != AvatarJob || len(req.IDs) == 0 || len(req.IDs) > 100 {
			return 0, errors.New("请选择本页演员")
		}
		targets += " AND a.id=ANY(" + bind(pq.Array(req.IDs)) + "::bigint[]) AND NOT a.maintenance_paused AND " + version + "=0"
	case "missing", "current", "favorites":
		if kind == AvatarJob {
			targets += " AND NOT a.maintenance_paused"
		}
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
	case "failed_run":
		if req.RunID <= 0 || len(req.IDs) != 0 {
			return 0, errors.New("请选择要重试的图片批次")
		}
		ids, err := s.failedImageTargets(ctx, req.RunID, kind)
		if err != nil || len(ids) == 0 {
			return 0, err
		}
		targets += " AND " + field + "=ANY(" + bind(pq.Array(ids)) + "::bigint[])"
		label += " · 重试 #" + strconv.FormatInt(req.RunID, 10) + " 失败项"
		refresh = true
	case "selected", "candidates":
		if req.Scope == "candidates" {
			if len(req.IDs) != 1 {
				return 0, errors.New("每次仅可获取一条记录的候选图片")
			}
			trigger = "candidates"
			label = "获取候选图片"
		}
		if len(req.IDs) == 0 || len(req.IDs) > 100 {
			return 0, errors.New("请选择本页记录")
		}
		targets += " AND " + field + "=ANY(" + bind(pq.Array(req.IDs)) + "::bigint[])"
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

// Earlier batches only retained a short error log. For those batches, limit
// recovery to the processed prefix and observations made during that run.
func (s Store) failedImageTargets(ctx context.Context, run int64, kind string) ([]int64, error) {
	var ids []int64
	err := s.QueryRowContext(ctx, `WITH batch AS (
 SELECT id,started_at,finished_at,errors,failed,page,image_targets[1:page] AS checked
 FROM collection_runs WHERE id=$1 AND kind=$2 AND source<>'gfriends'
 AND finished_at IS NOT NULL AND failed>0 AND status NOT IN ('queued','running','waiting_age')
), recorded AS (
 SELECT target,failed_at FROM image_run_failures WHERE run_id=$1
), logged AS (
 SELECT substring(msg FROM '^#([1-9][0-9]{0,17}) · ')::bigint AS target
 FROM batch b CROSS JOIN LATERAL unnest(b.errors) msg
), legacy AS (
 SELECT unnest(b.checked) AS target FROM batch b WHERE (SELECT count(*) FROM recorded)<b.failed
), failed AS (
 SELECT target FROM recorded
 UNION
 SELECT target FROM legacy,batch b WHERE b.failed=b.page OR target IN (SELECT target FROM logged)
 UNION
 SELECT target FROM legacy WHERE target IN (
  SELECT st.target FROM image_status st,batch b WHERE st.avatar=$3 AND st.outcome<>'ok'
  AND st.checked_at BETWEEN b.started_at AND b.finished_at AND (SELECT count(target) FROM logged)<b.failed
 )
)
SELECT ARRAY(SELECT f.target FROM failed f LEFT JOIN recorded rec USING(target) WHERE NOT EXISTS (
 SELECT FROM image_observations o WHERE o.avatar=$3 AND o.target=f.target AND o.succeeded_at>coalesce(rec.failed_at,b.finished_at)
)) FROM batch b`, run, kind, kind == AvatarJob).Scan(pq.Array(&ids))
	if err == sql.ErrNoRows {
		return nil, errors.New("请选择已结束且有失败项的对应图片批次")
	}
	return ids, err
}

func (s Store) ImageTargets(ctx context.Context, run int64) (ids []int64, refresh bool, err error) {
	err = s.QueryRowContext(ctx, "SELECT image_targets,image_refresh FROM collection_runs WHERE id=$1", run).Scan(pq.Array(&ids), &refresh)
	return
}

type ImageSource struct {
	match                   *gfMatch
	Hash                    string
	Cover                   bool
	Cooling                 bool
	AssetID                 int64
	Owner                   int64
	Provider, External, URL string
	URLs                    []string
}

// Recheck locks and the active Gfriends original after waiting in the queue.
// Unselected previews and excluded matches are not visible avatars.
func (s Store) BindingAvatarState(ctx context.Context, id int64) (eligible bool, hash string, err error) {
	err = s.QueryRowContext(ctx, `SELECT coalesce(m.sha256,'') FROM actors a
 LEFT JOIN LATERAL (SELECT asset_id,provider`+avatarChoice+`) chosen ON true
 LEFT JOIN media_assets m ON m.id=chosen.asset_id AND chosen.provider='gfriends'
 WHERE a.id=$1 AND a.merged_into IS NULL AND NOT a.maintenance_paused AND a.pinned_image IS NULL`, id).Scan(&hash)
	if err == sql.ErrNoRows {
		return false, "", nil
	}
	return err == nil, hash, err
}

func (s Store) ImageSources(ctx context.Context, id int64, avatar, refresh bool) ([]ImageSource, error) {
	var rows *sql.Rows
	var err error
	if avatar {
		rows, err = s.QueryContext(ctx, `SELECT t.owner,t.provider,t.external_id,t.url,t.urls,coalesce(v.asset_id,0),coalesce(m.sha256,''),
 coalesce(v.outcome<>'ok' AND (v.retry_at IS NULL OR v.retry_at>now()),false),t.candidate,t.revision FROM (
 SELECT a.id owner,p.provider,p.external_id::text,coalesce(p.observation->>'url','') url,ARRAY[coalesce(p.observation->>'avatar_url','')] urls,
 NULL::jsonb candidate,'' revision
 FROM actor_profile_sources p JOIN actors a ON a.id=p.actor_id
 WHERE p.provider='avbase' AND p.status='bound' AND coalesce(a.merged_into,a.id)=$1
 UNION ALL
 SELECT a.id,'gfriends',p.file_key,'','{}'::text[],p.candidate,p.version||'-'||g.generation
 FROM actors a JOIN avatar_match_plan p ON p.actor_id=a.id,avatar_generation g,image_settings cfg
 WHERE a.id=$1 AND a.merged_into IS NULL AND `+gfEligible+`
 ) t LEFT JOIN actor_avatars v ON v.actor_id=t.owner AND v.provider=t.provider AND v.external_id=t.external_id LEFT JOIN media_assets m ON m.id=v.asset_id
 WHERE $2 OR EXISTS(SELECT FROM actors a WHERE a.id=$1 AND `+avatarVersion+`=0)
 ORDER BY (t.provider='gfriends') DESC,t.owner,t.external_id`, id, refresh)
	} else {
		rows, err = s.QueryContext(ctx, `SELECT s.id,s.origin,items.normalized_number,s.url,s.cover_urls,coalesce(c.asset_id,0),coalesce(m.sha256,''),coalesce(c.outcome<>'ok' AND (c.retry_at IS NULL OR c.retry_at>now()),false) FROM item_sources s
 LEFT JOIN item_covers c ON c.source_id=s.id LEFT JOIN media_assets m ON m.id=c.asset_id
 JOIN items ON s.item_id=items.id WHERE s.item_id=$1 AND s.origin='JavDB' AND ($2 OR `+coverVersion+`=0) ORDER BY s.id DESC`, id, refresh)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ImageSource
	for rows.Next() {
		v := ImageSource{Cover: !avatar}
		var candidate []byte
		var revision string
		cols := []any{&v.Owner, &v.Provider, &v.External, &v.URL, pq.Array(&v.URLs), &v.AssetID, &v.Hash, &v.Cooling}
		if avatar {
			cols = append(cols, &candidate, &revision)
		}
		if err := rows.Scan(cols...); err != nil {
			return nil, err
		}
		if v.Provider == "gfriends" {
			v.match = &gfMatch{revision: revision, automatic: true, refresh: refresh}
			if err := json.Unmarshal(candidate, &v.match.candidate); err != nil {
				return nil, err
			}
			v.URL = v.match.candidate.URL()
			v.URLs = []string{v.URL}
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type ImageObservation struct {
	Source  ImageSource
	Asset   media.Asset
	URL     string
	Failure error
}

func (s Store) RecordImage(ctx context.Context, v ImageSource, asset media.Asset, raw string, failure error) error {
	return s.RecordImages(ctx, []ImageObservation{{Source: v, Asset: asset, URL: raw, Failure: failure}})
}

// One target's observations share the same checked_at, even when a later
// candidate fails. No database locks are held while fetching the images.
func (s Store) RecordImages(ctx context.Context, observations []ImageObservation) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var delays []byte
	var gfEnabled bool
	if e = tx.QueryRowContext(ctx, `SELECT settings->'retry_days',coalesce((settings->>'gfriends')::boolean,false)
 FROM image_settings FOR SHARE`).Scan(&delays, &gfEnabled); e != nil {
		return e
	}
	for _, o := range observations {
		if o.Source.match != nil {
			if !gfEnabled {
				return ErrImageChanged
			}
			if err := recordGFMatch(ctx, tx, o); err != nil {
				return err
			}
		}
		if e = recordObservation(ctx, tx, o, delays); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// A failed observation never clears a previously usable image.
func recordObservation(ctx context.Context, tx *sql.Tx, o ImageObservation, delays []byte) error {
	v, asset, raw, failure := o.Source, o.Asset, o.URL, o.Failure
	var e error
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
	reason := "ok"
	switch {
	case failure == nil:
	case errors.Is(failure, model.ErrImageMissing):
		reason = "missing"
	case errors.Is(failure, model.ErrImageIdentity):
		reason = "conflict"
	default:
		reason = "retry"
	}
	// Keep the last successful timestamp and asset when the next fetch fails.
	// The settings row lock serializes changes to retry intervals with observations.
	table, cols, vals, keys := "item_covers", "source_id", "$6", "source_id"
	args := []any{assetID, raw, msg, reason, string(delays), v.Owner}
	if !v.Cover {
		table, cols, vals, keys = "actor_avatars", "actor_id,provider,external_id", "$6,$7,$8", "actor_id,provider,external_id"
		args = append(args, v.Provider, v.External)
	}
	attempts := "CASE WHEN $4='retry' THEN " + table + ".failures+1 ELSE 0 END"
	_, e = tx.ExecContext(ctx, `INSERT INTO `+table+"("+cols+`,asset_id,source_url,error,outcome,succeeded_at,failures,retry_at)
 VALUES(`+vals+`,nullif($1::bigint,0),$2,$3,$4,CASE WHEN $4='ok' THEN now() END,($4='retry')::int,image_retry_time($4,1,now(),$5::jsonb))
 ON CONFLICT(`+keys+`) DO UPDATE SET
 asset_id=coalesce(excluded.asset_id,`+table+`.asset_id),
 source_url=CASE WHEN excluded.asset_id IS NULL THEN `+table+`.source_url ELSE excluded.source_url END,
 succeeded_at=coalesce(excluded.succeeded_at,`+table+`.succeeded_at),
 error=$3,outcome=$4,checked_at=now(),failures=`+attempts+`,
 retry_at=image_retry_time($4,`+attempts+`,now(),$5::jsonb)`, args...)
	return e
}

func registerAsset(ctx context.Context, tx *sql.Tx, asset media.Asset) (int64, error) {
	var assetID int64
	var dhash any
	if asset.HasDHash {
		dhash = asset.DHash
	}
	err := tx.QueryRowContext(ctx, `INSERT INTO media_assets(sha256,width,height,size_bytes,dhash) VALUES($1,$2,$3,$4,$5)
 ON CONFLICT(sha256) DO UPDATE SET size_bytes=excluded.size_bytes,dhash=coalesce(excluded.dhash,media_assets.dhash) RETURNING id`, asset.Hash, asset.Width, asset.Height, asset.Size, dhash).Scan(&assetID)
	return assetID, err
}
