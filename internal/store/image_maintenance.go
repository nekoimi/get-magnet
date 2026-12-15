package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

func (s Store) ImageSettings(ctx context.Context) (model.ImageSettings, error) {
	c := model.DefaultImageSettings()
	var raw []byte
	if err := s.QueryRowContext(ctx, "SELECT settings FROM image_settings").Scan(&raw); err != nil {
		return c, err
	}
	err := json.Unmarshal(raw, &c)
	return c, err
}

func (s Store) SaveImageSettings(ctx context.Context, c model.ImageSettings) error {
	if c.RetryDays == nil {
		c.RetryDays = []int{}
	}
	data, e := json.Marshal(c)
	if e != nil {
		return e
	}
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "UPDATE image_settings SET settings=$1", string(data)); e != nil {
		return e
	}
	for _, table := range []string{"item_covers", "actor_avatars"} {
		if _, e = tx.ExecContext(ctx, "UPDATE "+table+` SET retry_at=image_retry_time(outcome,failures,checked_at,$1::jsonb->'retry_days') WHERE outcome='retry'`, string(data)); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// Use the same eligibility rules at dispatch and when a queued target starts.
const dueImages = `WITH records AS (
 SELECT true avatar,a.id target,a.favorite,a.created_at,$1::int days
 FROM actors a WHERE $3 AND a.merged_into IS NULL AND NOT a.maintenance_paused AND a.pinned_image IS NULL
 AND ($8::bigint=0 OR a.id=$8) AND (NOT $5 OR a.favorite)
 AND (($6 AND EXISTS(SELECT FROM visible_sources s WHERE s.actor_id=a.id AND s.source='javdb'))
 OR EXISTS(SELECT FROM actor_profile_sources p JOIN actors owner ON owner.id=p.actor_id WHERE coalesce(owner.merged_into,owner.id)=a.id
 AND p.status='bound' AND p.provider='avbase') OR ` + gfAvailable + `)
 UNION ALL
 SELECT false,i.id,i.bookmarked_at IS NOT NULL,i.created_at,$2::int FROM items i
 WHERE $4 AND $6 AND i.pinned_image IS NULL AND ($8=0 OR i.id=$8) AND (NOT $5 OR i.bookmarked_at IS NOT NULL)
 AND EXISTS(SELECT FROM item_sources src WHERE src.item_id=i.id AND src.origin='JavDB')
), due AS (
 SELECT r.avatar,r.target,r.favorite,
 CASE WHEN st.target IS NULL THEN 0 WHEN st.retry_at IS NOT NULL THEN 1 ELSE 2 END priority,
 coalesce(st.retry_at,st.succeeded_at,r.created_at) AS since
 FROM records r LEFT JOIN image_status st USING(avatar,target)
 WHERE (st.target IS NULL OR st.retry_at<=$7 OR (st.outcome='ok' AND st.succeeded_at+interval '24 hours'*r.days<=$7))
 AND ($8<>0 OR NOT EXISTS(SELECT FROM collection_runs q WHERE q.kind=CASE WHEN r.avatar THEN 'avatar_backfill' ELSE 'cover_backfill' END
 AND q.status IN('running','queued','waiting_age') AND r.target=ANY(q.image_targets)))
)`

func dueArgs(c model.ImageSettings, browser bool, now time.Time, id int64) []any {
	return []any{c.AvatarDays, c.CoverDays, c.Avatars, c.Covers, c.FavoritesOnly, browser, now, id}
}

func (s Store) ImageDue(ctx context.Context, avatar bool, id int64, browser bool) (bool, error) {
	c, e := s.ImageSettings(ctx)
	if e != nil {
		return false, e
	}
	var yes bool
	args := append(dueArgs(c, browser, time.Now(), id), avatar)
	e = s.QueryRowContext(ctx, dueImages+" SELECT EXISTS(SELECT FROM due WHERE avatar=$9)", args...).Scan(&yes)
	return yes, e
}

func (s Store) EnqueueImageMaintenance(ctx context.Context, trigger string, browser bool, now time.Time) ([]int64, error) {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var first bool
	var raw []byte
	if e = tx.QueryRowContext(ctx, "SELECT settings,prefer_avatar FROM image_settings FOR UPDATE").Scan(&raw, &first); e != nil {
		return nil, e
	}
	c := model.DefaultImageSettings()
	if e = json.Unmarshal(raw, &c); e != nil {
		return nil, e
	}
	jobs := []int64{}
	if trigger == "schedule" && !c.Enabled {
		return jobs, nil
	}
	args := append(dueArgs(c, browser, now, 0), first, c.Limit)
	rows, e := tx.QueryContext(ctx, dueImages+`
 SELECT avatar,target FROM due ORDER BY
 row_number() OVER (PARTITION BY avatar ORDER BY priority,favorite DESC,since,target),
 (avatar=$9) DESC LIMIT $10`, args...)
	if e != nil {
		return nil, e
	}
	batch := map[bool][]int64{}
	for rows.Next() {
		var avatar bool
		var id int64
		if e = rows.Scan(&avatar, &id); e != nil {
			rows.Close()
			return nil, e
		}
		batch[avatar] = append(batch[avatar], id)
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return nil, e
	}
	for _, avatar := range []bool{first, !first} {
		ids := batch[avatar]
		if len(ids) == 0 {
			continue
		}
		kind, name, source := CoverJob, "维护影片封面", "javdb"
		if avatar {
			kind, name = AvatarJob, "维护演员头像"
			if !browser {
				source = "avbase"
			}
		}
		var id int64
		e = tx.QueryRowContext(ctx, `INSERT INTO collection_runs(kind,task_name,entry,source,trigger_type,status,max_pages,image_targets,image_refresh)
 VALUES($1,$2,'',$3,$4,'queued',$5,$6,true) RETURNING id`, kind, name, source, trigger, len(ids), pq.Array(ids)).Scan(&id)
		if e != nil {
			return nil, e
		}
		jobs = append(jobs, id)
	}
	if len(jobs) > 0 {
		if _, e = tx.ExecContext(ctx, "UPDATE image_settings SET prefer_avatar=NOT prefer_avatar"); e != nil {
			return nil, e
		}
	}
	return jobs, tx.Commit()
}

func (s Store) ImageRetry(ctx context.Context, id int64, avatar bool) (string, *time.Time, error) {
	var reason string
	var at *time.Time
	err := s.QueryRowContext(ctx, "SELECT outcome,retry_at FROM image_status WHERE target=$1 AND avatar=$2", id, avatar).Scan(&reason, &at)
	if err == sql.ErrNoRows {
		err = nil
	}
	return reason, at, err
}

func (s Store) LatestImageRuns(ctx context.Context) ([]model.Run, error) {
	return s.readRuns(ctx, "WHERE kind='gfriends_sync' OR (kind IN ('avatar_backfill','cover_backfill') AND trigger_type IN ('schedule','maintenance')) ORDER BY id DESC LIMIT 2")
}
