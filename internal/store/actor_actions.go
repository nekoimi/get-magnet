package store

import (
	"context"
	"errors"
	"strings"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

var ErrActorConflict = errors.New("两份档案在同一站点拥有不同身份，请先核对，无法合并")

func (s Store) Favorite(ctx context.Context, id int64, on bool) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = tx.QueryRowContext(ctx, "UPDATE actors SET favorite=$2,updated_at=now() WHERE id=$1 RETURNING id", id, on).Scan(&id); e != nil {
		return e
	}
	if !on {
		if _, e = tx.ExecContext(ctx, "UPDATE item_actors SET unread=false WHERE actor_id=$1 AND unread", id); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// Merge keeps the chosen target id. Lock both profiles in id order so two
// operators cannot redirect credits in opposite directions.
func (s Store) MergeActors(ctx context.Context, from, to int64) error {
	if from == to || to <= 0 {
		return errors.New("请选择其他演员作为目标")
	}
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var old, target model.Actor
	for _, id := range []int64{min(from, to), max(from, to)} {
		a := &target
		if id == from {
			a = &old
		}
		e = tx.QueryRowContext(ctx, `SELECT name,aliases,remark,biography,favorite FROM actors WHERE id=$1 FOR UPDATE`, id).Scan(
			&a.Name, pq.Array(&a.Aliases), &a.Remark, &a.Biography, &a.Favorite)
		if e != nil {
			return e
		}
	}
	var conflict bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM actor_sources a JOIN actor_sources b ON a.source=b.source
 WHERE a.actor_id=$1 AND b.actor_id=$2)`, from, to).Scan(&conflict)
	if e != nil {
		return e
	}
	if conflict {
		return ErrActorConflict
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
	if len(names) > 50 || len([]rune(note)) > 1000 || len([]rune(bio)) > 2000 {
		return errors.New("合并后别名、备注或简介过长，请先精简")
	}
	if _, e = tx.ExecContext(ctx, `UPDATE actors SET aliases=$2,remark=$3,biography=$4,favorite=$5,
 updated_at=now(),pending_origin=NULL,pending_name=NULL WHERE id=$1`, to, pq.Array(names), note, bio, target.Favorite || old.Favorite); e != nil {
		return e
	}
	for _, q := range []string{
		`UPDATE actor_sources SET actor_id=$2 WHERE actor_id=$1`,
		`INSERT INTO item_actors(item_id,actor_id,position,identity_confirmed,unread)
 SELECT item_id,$2,position,identity_confirmed,unread FROM item_actors WHERE actor_id=$1
 ON CONFLICT(item_id,actor_id) DO UPDATE SET position=least(item_actors.position,excluded.position),
 identity_confirmed=item_actors.identity_confirmed OR excluded.identity_confirmed,unread=item_actors.unread OR excluded.unread`,
	} {
		if _, e = tx.ExecContext(ctx, q, from, to); e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM item_actors WHERE actor_id=$1", from); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM actors WHERE id=$1", from); e != nil {
		return e
	}
	return tx.Commit()
}

func (s Store) UpdateProfile(ctx context.Context, key string, p *model.ActorProfile) (bool, error) {
	if p == nil || p.ExternalID == "" || p.Name == "" {
		return false, errors.New("未识别演员档案")
	}
	if p.Aliases == nil {
		p.Aliases = []string{}
	}
	result, err := s.ExecContext(ctx, `UPDATE actor_sources SET name=$3,profile_aliases=$4,avatar=COALESCE($5,avatar),synced_at=now()
 WHERE source=$1 AND external_id=$2`, key, p.ExternalID, p.Name, pq.Array(p.Aliases), p.Avatar)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func (s Store) ActorAvatar(ctx context.Context, id int64) ([]byte, error) {
	var png []byte
	err := s.QueryRowContext(ctx, `SELECT avatar FROM actor_sources WHERE actor_id=$1 AND avatar IS NOT NULL
 ORDER BY synced_at DESC,id LIMIT 1`, id).Scan(&png)
	return png, err
}

func (s Store) ActorEntry(ctx context.Context, id int64, key string) (string, error) {
	var entry string
	err := s.QueryRowContext(ctx, "SELECT url FROM actor_sources WHERE actor_id=$1 AND source=$2", id, key).Scan(&entry)
	return entry, err
}

func (s Store) ReadUpdates(ctx context.Context, id, through int64) error {
	_, err := s.ExecContext(ctx, "UPDATE item_actors SET unread=false WHERE actor_id=$1 AND item_id<=$2 AND unread", id, through)
	return err
}

func (s Store) Updates(ctx context.Context) (int, error) {
	var total int
	err := s.QueryRowContext(ctx, "SELECT count(DISTINCT actor_id) FROM item_actors WHERE unread").Scan(&total)
	return total, err
}
