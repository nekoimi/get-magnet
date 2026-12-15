package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/lib/pq"
	gf "github.com/nekoimi/get-magnet/internal/avatar/gfriends"
	"github.com/nekoimi/get-magnet/internal/model"
)

type matchRow struct {
	ID        int64        `json:"id"`
	State     string       `json:"state"`
	Reason    string       `json:"reason"`
	Key       string       `json:"key"`
	Candidate gf.Candidate `json:"candidate"`
}

type MatchReport struct {
	Counts   map[string]int `json:"counts"`
	Revision string         `json:"revision"`
	Match    *gf.Result     `json:"match,omitempty"`
}

const gfAvailable = `EXISTS(SELECT FROM avatar_match_plan p,avatar_generation g,image_settings cfg WHERE p.actor_id=a.id AND p.state='auto'
 AND g.planned=g.generation AND p.version=g.version AND NOT a.maintenance_paused AND (cfg.settings->>'gfriends')::boolean AND ` + avatarVersion + `=0)`

func (s Store) MatchIndex(ctx context.Context, idx *gf.Index, save bool, req ImageRequest, single int64) (report MatchReport, e error) {
	if idx == nil {
		return report, errors.New("请先同步 Gfriends 索引")
	}
	tx, e := s.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return report, e
	}
	defer tx.Rollback()
	var gen, planned int64
	var version string
	if e = tx.QueryRowContext(ctx, "SELECT generation,planned,version FROM avatar_generation").Scan(&gen, &planned, &version); e != nil {
		return
	}
	if save && planned == gen && version == idx.Version {
		return report, nil
	}
	rows, e := tx.QueryContext(ctx, `SELECT a.id,a.name, a.aliases,ARRAY(SELECT DISTINCT name FROM visible_sources WHERE actor_id=a.id ORDER BY name),
 EXISTS(SELECT FROM actor_profile_sources p WHERE p.actor_id=a.id AND p.status='bound'),
 ARRAY(SELECT file_key FROM actor_avatar_matches m JOIN actors owner ON owner.id=m.actor_id WHERE coalesce(owner.merged_into,owner.id)=a.id AND m.excluded),
 ARRAY(SELECT DISTINCT unnest(profile_aliases) FROM visible_sources WHERE actor_id=a.id)
 FROM actors a WHERE a.merged_into IS NULL ORDER BY a.id`)
	if e != nil {
		return
	}
	defer rows.Close()
	var actors []gf.Actor
	for rows.Next() {
		var a gf.Actor
		var name string
		var site, excluded, aliases []string
		if e = rows.Scan(&a.ID, &name, pq.Array(&a.Aliases), pq.Array(&site), &a.Verified, pq.Array(&excluded), pq.Array(&aliases)); e != nil {
			return
		}
		a.Verified = a.Verified || len(site) > 0
		a.Names = append([]string{name}, site...)
		a.Aliases = append(a.Aliases, aliases...)
		a.Excluded = map[string]bool{}
		for _, k := range excluded {
			a.Excluded[k] = true
		}
		actors = append(actors, a)
	}
	if e = rows.Err(); e != nil {
		return
	}
	results := idx.Match(actors)
	report.Revision = fmt.Sprintf("%s-%d", idx.Version, gen)
	if save {
		plans := make([]matchRow, 0, len(results))
		for id, r := range results {
			p := matchRow{ID: id, State: r.State, Key: r.Auto, Reason: r.Reason}
			for _, c := range r.Candidates {
				if c.Key == r.Auto {
					p.Candidate = c
					break
				}
			}
			plans = append(plans, p)
		}
		if _, e = tx.ExecContext(ctx, `UPDATE avatar_generation SET planned=generation,version=$1`, idx.Version); e != nil {
			return
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO avatar_match_plan(actor_id,state,reason,file_key,candidate,version)
 SELECT id,state,reason,key,candidate,$2 FROM jsonb_to_recordset($1::jsonb) AS t(id bigint,state text,reason text,key text,candidate jsonb)
 ON CONFLICT(actor_id) DO UPDATE SET state=excluded.state,reason=excluded.reason,file_key=excluded.file_key,candidate=excluded.candidate,version=excluded.version`, encodeJSON(plans), idx.Version)
		if e != nil {
			return
		}
		return report, tx.Commit()
	}
	if single > 0 {
		r, ok := results[single]
		if !ok {
			return report, sql.ErrNoRows
		}
		report.Match = &r
		return report, nil
	}
	filter := ActorFilter{}
	if req.Scope == "current" {
		filter = req.Actors
		filter.SuggestFor = 0
		filter.ID = 0
	}
	if req.Scope == "favorites" {
		filter.Favorite = true
	}
	where, args := actorWhere(filter)
	if len(req.IDs) > 0 {
		where += " AND a.id=ANY($7)"
		args = append(args, pq.Array(req.IDs))
	}
	data, e := tx.QueryContext(ctx, `SELECT a.id,a.maintenance_paused,a.pinned_image IS NOT NULL,`+avatarVersion+" "+where+" ORDER BY a.id", args...)
	if e != nil {
		return
	}
	defer data.Close()
	report.Counts = map[string]int{}
	var signature strings.Builder
	for data.Next() {
		var id, v int64
		var paused, pin bool
		if e = data.Scan(&id, &paused, &pin, &v); e != nil {
			return
		}
		key := results[id].State
		switch {
		case pin:
			key = "locked"
		case paused:
			key = "paused"
		case v > 0:
			key = "present"
		}
		report.Counts[key]++
		fmt.Fprintf(&signature, "%d/%s;", id, key)
	}
	report.Revision = model.Fingerprint(report.Revision + signature.String())
	return report, data.Err()
}

func (s Store) GFDecision(ctx context.Context, id int64, key string, exclude bool) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	_, e = tx.ExecContext(ctx, `INSERT INTO actor_avatar_matches(actor_id,file_key,excluded) VALUES($1,$2,$3)
 ON CONFLICT(actor_id,file_key) DO UPDATE SET excluded=$3,automatic=false,updated_at=now()`, id, key, exclude)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE avatar_generation SET generation=generation+1"); e != nil {
		return e
	}
	return tx.Commit()
}

func (s Store) GFSource(ctx context.Context, id int64) (c gf.Candidate, rev string, e error) {
	var b []byte
	e = s.QueryRowContext(ctx, `SELECT p.candidate,p.version||'-'||g.generation FROM avatar_match_plan p JOIN actors a ON a.id=p.actor_id,avatar_generation g
 WHERE a.id=$1 AND `+gfAvailable+` AND a.merged_into IS NULL AND NOT a.maintenance_paused`, id).Scan(&b, &rev)
	if e == nil {
		e = json.Unmarshal(b, &c)
	}
	return
}

// Loading a preview must not overwrite an existing automatic selection.
func (s Store) ExistingGF(ctx context.Context, id int64, c gf.Candidate) (hash string, e error) {
	e = s.QueryRowContext(ctx, `SELECT a.sha256 FROM actor_avatars v JOIN media_assets a ON a.id=v.asset_id
 JOIN actor_avatar_matches m ON m.actor_id=v.actor_id AND m.file_key=v.external_id
 WHERE v.provider='gfriends' AND v.actor_id=$1 AND v.external_id=$2 AND (m.automatic OR v.source_url=$3)`, id, c.Key, c.URL()).Scan(&hash)
	if e == sql.ErrNoRows {
		e = nil
	}
	return
}

func (s Store) SaveGF(ctx context.Context, id int64, c gf.Candidate, rev string, auto bool, o ImageObservation) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var delays []byte
	var enabled bool
	if e = tx.QueryRowContext(ctx, "SELECT settings->'retry_days',coalesce((settings->>'gfriends')::boolean,false) FROM image_settings FOR SHARE").Scan(&delays, &enabled); e != nil {
		return e
	}
	if !enabled {
		return ErrImageChanged
	}
	var skip bool
	if e = tx.QueryRowContext(ctx, `SELECT a.maintenance_paused OR `+avatarVersion+`<>0 FROM actors a WHERE a.id=$1 AND a.merged_into IS NULL FOR UPDATE`, id).Scan(&skip); e != nil {
		return e
	}
	if auto && skip {
		return ErrImageChanged
	}
	var valid bool
	if e = tx.QueryRowContext(ctx, `SELECT generation=planned AND version||'-'||generation=$1 FROM avatar_generation FOR SHARE`, rev).Scan(&valid); e != nil {
		return e
	}
	if !valid {
		return ErrImageChanged
	}
	if auto {
		if _, e = tx.ExecContext(ctx, `UPDATE actor_avatar_matches SET automatic=false WHERE actor_id=$1 AND automatic AND file_key<>$2`, id, c.Key); e != nil {
			return e
		}
	}
	var key string
	e = tx.QueryRowContext(ctx, `INSERT INTO actor_avatar_matches(actor_id,file_key,automatic,candidate,version) VALUES($1,$2,$3,$4,$5)
 ON CONFLICT(actor_id,file_key) DO UPDATE SET candidate=$4,version=$5,updated_at=now(),automatic=actor_avatar_matches.automatic OR $3
 WHERE NOT actor_avatar_matches.excluded RETURNING file_key`, id, c.Key, auto, encodeJSON(c), rev).Scan(&key)
	if e != nil {
		return e
	}
	o.Source = ImageSource{Owner: id, Provider: "gfriends", External: c.Key}
	o.URL = c.URL()
	if e = recordObservation(ctx, tx, o, delays); e != nil {
		return e
	}
	return tx.Commit()
}
