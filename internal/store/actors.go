package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

type ActorFilter struct {
	ID                  int64
	Query, Source, Sort string
	Missing             bool
	Limit, Offset       int
}

func (s Store) Actors(ctx context.Context, f ActorFilter) ([]model.Actor, int, error) {
	const where = `FROM actors a WHERE ($1::bigint=0 OR a.id=$1)
 AND ($2='' OR strpos(lower(a.name||' '||array_to_string(a.aliases,' ')),lower($2))>0
 OR EXISTS(SELECT 1 FROM actor_sources src WHERE src.actor_id=a.id AND strpos(lower(src.name),lower($2))>0))
 AND ($3='' OR EXISTS(SELECT 1 FROM actor_sources src WHERE src.actor_id=a.id AND src.source=$3))
 AND (NOT $4 OR NOT EXISTS(SELECT 1 FROM actor_sources src WHERE src.actor_id=a.id))`
	args := []any{f.ID, strings.TrimSpace(f.Query), f.Source, f.Missing}
	var total int
	if err := s.QueryRowContext(ctx, "SELECT count(*) "+where, args...).Scan(&total); err != nil {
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
	const columns = `SELECT a.id,a.name,a.aliases,a.remark,a.created_at,
 COALESCE((SELECT json_agg(json_build_object('source',src.source,'external_id',src.external_id,'name',src.name,'url',src.url) ORDER BY src.id)
 FROM actor_sources src WHERE src.actor_id=a.id),'[]'),
 (SELECT count(*) FROM item_actors ia WHERE ia.actor_id=a.id) AS item_count,
 (SELECT max(i.created_at) FROM item_actors ia JOIN items i ON i.id=ia.item_id WHERE ia.actor_id=a.id) AS latest `
	rows, err := s.QueryContext(ctx, columns+where+" ORDER BY "+order+" LIMIT $5 OFFSET $6", append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	actors := []model.Actor{}
	for rows.Next() {
		var a model.Actor
		var sources []byte
		if err = rows.Scan(&a.ID, &a.Name, pq.Array(&a.Aliases), &a.Remark, &a.Created, &sources, &a.Count, &a.Latest); err != nil {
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
	rows, err := s.QueryContext(ctx, `SELECT c.id,c.name,count(*) FROM item_actors ia JOIN items i ON i.id=ia.item_id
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
	recent, err := s.QueryContext(ctx, `SELECT i.id,i.number,i.title,i.created_at FROM item_actors ia
 JOIN items i ON i.id=ia.item_id WHERE ia.actor_id=$1 ORDER BY i.created_at DESC,i.id DESC LIMIT 5`, id)
	if err != nil {
		return d, err
	}
	defer recent.Close()
	for recent.Next() {
		var it model.RecentItem
		if err = recent.Scan(&it.ID, &it.Number, &it.Title, &it.Created); err != nil {
			return d, err
		}
		d.Recent = append(d.Recent, it)
	}
	return d, recent.Err()
}

func (s Store) SaveActor(ctx context.Context, a model.Actor) (int64, error) {
	q := `INSERT INTO actors(name,aliases,remark) VALUES($1,$2,$3) RETURNING id`
	args := []any{a.Name, pq.Array(a.Aliases), a.Remark}
	if a.ID != 0 {
		q = `UPDATE actors SET name=$1,aliases=$2,remark=$3,updated_at=now() WHERE id=$4 RETURNING id`
		args = append(args, a.ID)
	}
	var id int64
	err := s.QueryRowContext(ctx, q, args...).Scan(&id)
	return id, err
}

func (s Store) DeleteActor(ctx context.Context, id int64) error {
	var deleted int64
	err := s.QueryRowContext(ctx, `DELETE FROM actors WHERE id=$1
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
