package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

var errMergeLength = errors.New("合并后别名、备注或简介过长，请先精简")
var ErrActorConflict = errors.New("存在同站点不同身份，需要单独确认")

func (s Store) Favorite(ctx context.Context, id int64, on bool) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = tx.QueryRowContext(ctx, "UPDATE actors SET favorite=$2,updated_at=now() WHERE id=$1 AND merged_into IS NULL RETURNING id", id, on).Scan(&id); e != nil {
		return e
	}
	if !on {
		if _, e = tx.ExecContext(ctx, "UPDATE item_actors SET unread=false WHERE actor_id IN (SELECT id FROM actors WHERE coalesce(merged_into,id)=$1) AND unread", id); e != nil {
			return e
		}
	}
	return tx.Commit()
}

func (s Store) MergeActors(ctx context.Context, from, to int64) error {
	return s.ConfirmMerge(ctx, from, to, false)
}
func (s Store) ConfirmMerge(ctx context.Context, from, to int64, sameSite bool) error {
	return s.identityTx(ctx, func(tx *sql.Tx) error {
		if err := refreshMatches(ctx, tx, false); err != nil {
			return err
		}
		if err := merge(ctx, tx, from, to, sameSite, "manual"); err != nil {
			return err
		}
		return refreshMatches(ctx, tx, false)
	})
}

// Preserve the physical owner of each source and credit. Only their visible
// root changes. New observations therefore follow the right identity on undo.
func merge(ctx context.Context, tx *sql.Tx, from, to int64, sameSite bool, method string) error {
	if from == to || from <= 0 || to <= 0 {
		return errors.New("请选择不同的演员")
	}
	var e error
	var old, target model.Actor
	for _, id := range []int64{min(from, to), max(from, to)} {
		a := &target
		if id == from {
			a = &old
		}
		e = tx.QueryRowContext(ctx, `SELECT name,aliases,remark,biography,favorite FROM actors WHERE id=$1 AND merged_into IS NULL FOR UPDATE`, id).Scan(
			&a.Name, pq.Array(&a.Aliases), &a.Remark, &a.Biography, &a.Favorite)
		if e != nil {
			return e
		}
	}
	var conflict bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM visible_sources a JOIN visible_sources b ON a.source=b.source
 WHERE a.actor_id=$1 AND b.actor_id=$2)`, from, to).Scan(&conflict)
	if e != nil {
		return e
	}
	if conflict && !sameSite {
		return ErrActorConflict
	}
	var excluded bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM excluded_roots WHERE lo=least($1::bigint,$2::bigint) AND hi=greatest($1,$2))", from, to).Scan(&excluded); e != nil {
		return e
	}
	if excluded {
		return errors.New("已标记为不同演员，请先取消排除")
	}
	names := []string{}
	seen := map[string]bool{strings.ToLower(target.Name): true}
	for _, v := range append(append(target.Aliases, old.Name), old.Aliases...) {
		key := strings.ToLower(strings.TrimSpace(v))
		if key != "" && !seen[key] {
			seen[key] = true
			names = append(names, v)
		}
	}
	combine := func(a, b string) string {
		if a == "" {
			return b
		}
		if b == "" || b == a {
			return a
		}
		return a + "\n" + b
	}
	note, bio := combine(target.Remark, old.Remark), combine(target.Biography, old.Biography)
	if bio != target.Biography {
		var locked bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM actor_profiles WHERE actor_id=$1 AND 'biography'=ANY(locked_fields))", to).Scan(&locked); e != nil {
			return e
		}
		if locked {
			bio = target.Biography
		}
	}
	if len(names) > 50 || len([]rune(note)) > 1000 || len([]rune(bio)) > 2000 {
		return errMergeLength
	}
	var history int64
	e = tx.QueryRowContext(ctx, `INSERT INTO actor_merges(from_id,to_id,from_name,to_name,members,method,evidence,before_state,after_state)
 SELECT $1::bigint,$2::bigint,$3,$4,ARRAY(SELECT id FROM actors WHERE coalesce(merged_into,id)=$1),$5,
 coalesce((SELECT to_jsonb(m) FROM actor_matches m WHERE m.lo=least($1,$2) AND m.hi=greatest($1,$2)),'{}'),
 jsonb_build_object('aliases',aliases,'remark',remark,'biography',biography,'favorite',favorite,'bio_origin',profile_origins->'biography'),'{}'
 FROM actors WHERE id=$2 RETURNING id`, from, to, old.Name, target.Name, method).Scan(&history)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE actors SET aliases=$2,remark=$3,biography=$4,favorite=$5,
 profile_origins=CASE WHEN biography<>$4 THEN profile_origins-'biography' ELSE profile_origins END,
 updated_at=now() WHERE id=$1`, to, pq.Array(names), note, bio, target.Favorite || old.Favorite); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE actors SET merged_into=$2 WHERE coalesce(merged_into,id)=$1`, from, to); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE actor_merges SET after_state=jsonb_build_object('aliases',a.aliases,'remark',a.remark,
 'biography',a.biography,'favorite',a.favorite) FROM actors a WHERE actor_merges.id=$1 AND a.id=$2`, history, to); e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "DELETE FROM actor_matches WHERE lo IN ($1,$2) OR hi IN ($1,$2)", from, to)
	return e
}

func (s Store) UpdateProfile(ctx context.Context, key string, p *model.ActorProfile) (bool, error) {
	if p == nil || p.ExternalID == "" || p.Name == "" || len([]rune(p.Name)) > 120 {
		return false, errors.New("未识别演员档案")
	}
	if p.Aliases == nil {
		p.Aliases = []string{}
	}
	var updated bool
	err := s.QueryRowContext(ctx, `WITH refreshed AS (
 UPDATE actor_sources SET name=$3,profile_aliases=$4,avatar=coalesce($5,avatar),synced_at=now()
 WHERE source=$1 AND external_id=$2 RETURNING actor_id),
 renamed AS (UPDATE actors a SET name=$3,updated_at=now() FROM refreshed r WHERE a.id=r.actor_id AND NOT a.name_locked AND a.merged_into IS NULL
 AND NOT EXISTS(SELECT 1 FROM actors child WHERE child.merged_into=a.id) AND a.name<>$3)
 SELECT EXISTS(SELECT 1 FROM refreshed)`, key, p.ExternalID, p.Name, pq.Array(p.Aliases), p.Avatar).Scan(&updated)
	return updated, err
}

func (s Store) ActorAvatar(ctx context.Context, id int64) ([]byte, error) {
	var png []byte
	err := s.QueryRowContext(ctx, `SELECT avatar FROM visible_sources WHERE actor_id=$1 AND avatar IS NOT NULL
 ORDER BY synced_at DESC NULLS LAST,id LIMIT 1`, id).Scan(&png)
	return png, err
}

func (s Store) ActorEntry(ctx context.Context, id int64, key, external string) (string, error) {
	var entry string
	err := s.QueryRowContext(ctx, "SELECT min(url) FROM visible_sources WHERE actor_id=$1 AND source=$2 AND ($3='' OR external_id=$3) HAVING count(*)=1", id, key, external).Scan(&entry)
	return entry, err
}

func (s Store) ReadUpdates(ctx context.Context, id, through int64) error {
	_, err := s.ExecContext(ctx, "UPDATE item_actors SET unread=false WHERE actor_id IN (SELECT id FROM actors WHERE coalesce(merged_into,id)=$1) AND item_id<=$2 AND unread", id, through)
	return err
}

func (s Store) Updates(ctx context.Context) (int, error) {
	var total int
	err := s.QueryRowContext(ctx, "SELECT count(DISTINCT coalesce(a.merged_into,a.id)) FROM item_actors ia JOIN actors a ON ia.actor_id=a.id WHERE unread").Scan(&total)
	return total, err
}
