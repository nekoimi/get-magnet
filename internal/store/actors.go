package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

type ActorFilter struct {
	Avatar                    string
	PendingProfile            bool
	ID                        int64
	Query, Source, Sort       string
	Missing, Favorite, Unread bool
	SuggestFor                int64
	Limit, Offset             int
}

func actorWhere(f ActorFilter) (string, []any) {
	const where = `FROM actors a WHERE a.merged_into IS NULL AND ($1::bigint=0 OR a.id=$1)
 AND ($2='' OR EXISTS(SELECT 1 FROM visible_names n WHERE n.actor_id=a.id AND strpos(n.normalized_name,actor_key($2))>0))
 AND ($3='' OR EXISTS(SELECT 1 FROM visible_sources src WHERE src.actor_id=a.id AND src.source=$3))
 AND (NOT $4 OR NOT EXISTS(SELECT 1 FROM visible_sources src WHERE src.actor_id=a.id))
 AND (NOT $5 OR a.favorite)
 AND (NOT $6 OR EXISTS(SELECT 1 FROM visible_credits ia WHERE ia.actor_id=a.id AND ia.unread))`
	args := []any{f.ID, strings.TrimSpace(f.Query), f.Source, f.Missing, f.Favorite, f.Unread}
	clause := where
	switch f.Avatar {
	case "review":
		clause += " AND EXISTS(SELECT FROM avatar_match_plan gm WHERE gm.actor_id=a.id AND gm.state='review') AND " + avatarVersion + "=0"
	case "missing":
		clause += " AND " + avatarVersion + "=0"
	case "present":
		clause += " AND " + avatarVersion + ">0"
	case "failed":
		clause += " AND " + avatarFailed
	}
	if f.PendingProfile {
		clause += " AND EXISTS(SELECT FROM actor_profile_sources p WHERE p.actor_id=a.id AND p.status='pending')"
	}
	if f.SuggestFor > 0 {
		clause += ` AND a.id<>$7 AND EXISTS(SELECT 1 FROM visible_names n JOIN visible_names m USING(normalized_name)
 WHERE n.actor_id=a.id AND m.actor_id=$7)
 AND NOT EXISTS(SELECT 1 FROM excluded_roots x WHERE x.lo=least(a.id,$7) AND x.hi=greatest(a.id,$7))`
		args = append(args, f.SuggestFor)
	}
	return clause, args
}
func (s Store) Actors(ctx context.Context, f ActorFilter) ([]model.Actor, int, error) {
	clause, args := actorWhere(f)
	var total int
	if err := s.QueryRowContext(ctx, "SELECT count(*) "+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := "a.id DESC"
	switch f.Sort {
	case "count":
		order = "item_count DESC,a.id DESC"
	case "latest":
		order = "latest DESC NULLS LAST,a.id DESC"
	case "name":
		order = "a.name,a.id"
	}
	const columns = `SELECT a.id,a.name,a.aliases,a.remark,a.created_at,a.favorite,a.biography,a.name_locked,
 (SELECT count(*) FROM visible_credits ia WHERE ia.actor_id=a.id AND ia.unread),
 COALESCE((SELECT max(item_id) FROM visible_credits ia WHERE ia.actor_id=a.id AND ia.unread),0),
 ` + avatarVersion + `, a.pinned_image IS NOT NULL,
 COALESCE((SELECT json_agg(json_build_object('source',src.source,'external_id',src.external_id,'name',src.name,'url',src.url,'profile_aliases',src.profile_aliases,'synced_at',src.synced_at) ORDER BY src.id)
 FROM visible_sources src WHERE src.actor_id=a.id),'[]'),
 (SELECT count(*) FROM visible_credits ia WHERE ia.actor_id=a.id) AS item_count,
 (SELECT max(i.created_at) FROM visible_credits ia JOIN items i ON i.id=ia.item_id WHERE ia.actor_id=a.id) AS latest `
	limit := fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := s.QueryContext(ctx, columns+clause+" ORDER BY "+order+limit, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	actors := []model.Actor{}
	for rows.Next() {
		var a model.Actor
		var sources []byte
		if err = rows.Scan(&a.ID, &a.Name, pq.Array(&a.Aliases), &a.Remark, &a.Created, &a.Favorite, &a.Biography, &a.NameLocked, &a.Unread, &a.LastUnreadID, &a.AvatarVersion, &a.AvatarLocked, &sources, &a.Count, &a.Latest); err != nil {
			return nil, 0, err
		}
		if err = json.Unmarshal(sources, &a.Sources); err != nil {
			return nil, 0, err
		}
		actors = append(actors, a)
	}
	return actors, total, rows.Err()
}

func (s Store) Actor(ctx context.Context, id int64) (model.ActorDetail, error) {
	d := model.ActorDetail{Categories: []model.ActorCategory{}, Recent: []model.RecentItem{}}
	actors, _, err := s.Actors(ctx, ActorFilter{ID: id, Limit: 1})
	if err != nil {
		return d, err
	}
	if len(actors) == 0 {
		return d, sql.ErrNoRows
	}
	d.Actor = actors[0]
	d.Chinese = &model.ChineseBio{}
	if err = s.QueryRowContext(ctx, `SELECT biography_zh,zh_locked,zh_model,zh_updated_at,
 biography_zh<>'' AND zh_original IS DISTINCT FROM sha256(convert_to(biography,'UTF8'))
 FROM actors WHERE id=$1`, id).Scan(&d.Chinese.Text, &d.Chinese.Locked, &d.Chinese.Model, &d.Chinese.Updated, &d.Chinese.Stale); err != nil {
		return d, err
	}
	c, err := s.Maintenance(ctx)
	if err != nil {
		return d, err
	}
	d.Maintenance, err = s.MaintenanceStatus(ctx, id, c)
	if err != nil {
		return d, err
	}
	if err = s.actorInfo(ctx, &d); err != nil {
		return d, err
	}
	if d.ProfileSources, err = s.ProfileSources(ctx, id); err != nil {
		return d, err
	}
	var history []byte
	err = s.QueryRowContext(ctx, `SELECT coalesce(json_agg(json_build_object('name',n.name,'source',src.source,'external_id',src.external_id,'seen',n.last_seen) ORDER BY n.last_seen DESC),'[]')
 FROM visible_names n JOIN actor_sources src ON src.id=n.source_id WHERE n.actor_id=$1 AND n.kind='site' AND src.name<>n.name`, id).Scan(&history)
	if err != nil {
		return d, err
	}
	d.History = json.RawMessage(history)
	rows, err := s.QueryContext(ctx, `SELECT c.id,c.name,count(*) FROM visible_credits ia JOIN items i ON i.id=ia.item_id
 JOIN categories c ON c.id=i.category_id WHERE ia.actor_id=$1 GROUP BY c.id ORDER BY c.sort_order,c.id`, id)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var c model.ActorCategory
		if err = rows.Scan(&c.ID, &c.Name, &c.Count); err != nil {
			return d, err
		}
		d.Categories = append(d.Categories, c)
	}
	if err = rows.Err(); err != nil {
		return d, err
	}
	recent, err := s.QueryContext(ctx, `SELECT items.id,items.number,items.title,items.created_at,items.bookmarked_at, `+coverVersion+` FROM visible_credits ia
 JOIN items ON items.id=ia.item_id WHERE ia.actor_id=$1 ORDER BY items.created_at DESC,items.id DESC LIMIT 5`, id)
	if err != nil {
		return d, err
	}
	defer recent.Close()
	for recent.Next() {
		var it model.RecentItem
		if err = recent.Scan(&it.ID, &it.Number, &it.Title, &it.Created, &it.BookmarkedAt, &it.CoverVersion); err != nil {
			return d, err
		}
		d.Recent = append(d.Recent, it)
	}
	return d, recent.Err()
}

func (s Store) SaveActor(ctx context.Context, a model.Actor) (int64, error) {
	if a.Info != nil {
		if err := a.Info.Normalize(time.Now().In(time.FixedZone("CST", 8*3600))); err != nil {
			return 0, err
		}
	}
	q := `INSERT INTO actors(name,aliases,remark,biography,name_locked) VALUES($1,$2,$3,$4,$5) RETURNING id`
	args := []any{a.Name, pq.Array(a.Aliases), a.Remark, a.Biography, a.NameLocked}
	if a.ID != 0 {
		q = `UPDATE actors SET name=$1,aliases=$2,remark=$3,biography=$4,name_locked=$5,updated_at=now() WHERE id=$6 AND merged_into IS NULL RETURNING id`
		args = append(args, a.ID)
	}
	var id int64
	err := s.identityTx(ctx, func(tx *sql.Tx) error {
		if a.ID != 0 {
			// Remove attribution only for values actually edited, including clears.
			var raw any
			if a.Info != nil {
				b, e := json.Marshal(a.Info)
				if e != nil {
					return e
				}
				raw = string(b)
			}
			if _, e := tx.ExecContext(ctx, `UPDATE actors a SET profile_origins=profile_origins-ARRAY(
    SELECT k FROM jsonb_object_keys(a.profile_origins) k
    WHERE CASE WHEN k='biography' THEN a.biography<>$2
    ELSE $3::jsonb IS NOT NULL AND (SELECT to_jsonb(p)->k FROM actor_profiles p WHERE actor_id=a.id) IS DISTINCT FROM ($3::jsonb->k) END)
    WHERE a.id=$1 AND profile_origins<>'{}'`, a.ID, a.Biography, raw); e != nil {
				return e
			}
		}
		if e := tx.QueryRowContext(ctx, q, args...).Scan(&id); e != nil {
			return e
		}
		if a.Info != nil {
			if e := saveActorInfo(ctx, tx, id, a.Info); e != nil {
				return e
			}
		}
		if v := a.Chinese; v != nil {
			v.Text = strings.TrimSpace(v.Text)
			if len([]rune(v.Text)) > 4000 {
				return errors.New("中文简介最多 4000 字")
			}
			// A text change always locks the field. Unlocking a manual entry explicitly
			// permits a new translation, even if the original text is unchanged.
			e := tx.QueryRowContext(ctx, `UPDATE actors SET
 zh_locked=biography_zh<>$2 OR $3,
 zh_model=CASE WHEN biography_zh<>$2 THEN '' ELSE zh_model END,
 zh_original=CASE WHEN biography_zh<>$2 THEN sha256(convert_to(biography,'UTF8'))
  WHEN NOT $3 AND zh_model='' THEN NULL ELSE zh_original END,
 zh_updated_at=now(),biography_zh=$2
 WHERE id=$1 AND zh_updated_at IS NOT DISTINCT FROM $4::timestamptz RETURNING id`, id, v.Text, v.Locked, v.Updated).Scan(&id)
			if e == sql.ErrNoRows {
				return errors.New("中文简介已更新，请刷新后重新编辑")
			}
			if e != nil {
				return e
			}
			if _, e = tx.ExecContext(ctx, "DELETE FROM actor_maintenance_attempts WHERE actor_id=$1 AND provider='translation'", id); e != nil {
				return e
			}
		}
		return refreshMatches(ctx, tx, false)
	})
	return id, err
}

func (s Store) DeleteActor(ctx context.Context, id int64) error {
	var deleted int64
	err := s.QueryRowContext(ctx, `DELETE FROM actors WHERE id=$1 AND merged_into IS NULL AND NOT EXISTS(SELECT 1 FROM actors WHERE merged_into=$1)
 AND NOT EXISTS(SELECT 1 FROM item_actors WHERE actor_id=$1) RETURNING id`, id).Scan(&deleted)
	if err == sql.ErrNoRows {
		var exists bool
		if e := s.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM actors WHERE id=$1)", id).Scan(&exists); e != nil {
			return e
		}
		if exists {
			return ErrActorInUse
		}
	}
	return err
}
