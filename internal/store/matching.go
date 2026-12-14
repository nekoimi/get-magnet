package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
)

//go:embed match.sql
var matchSQL string

func (s Store) identityTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(72840503)"); err != nil {
		return err
	}
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func refreshMatches(ctx context.Context, tx *sql.Tx, full bool) error {
	if full {
		if _, e := tx.ExecContext(ctx, "INSERT INTO match_dirty SELECT id FROM actors WHERE merged_into IS NULL ON CONFLICT DO NOTHING"); e != nil {
			return e
		}
	} else {
		var dirty bool
		if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM match_dirty)").Scan(&dirty); e != nil || !dirty {
			return e
		}
	}
	_, e := tx.ExecContext(ctx, matchSQL)
	return e
}

func (s Store) MatchActors(ctx context.Context, full bool) (int, error) {
	n := 0
	err := s.identityTx(ctx, func(tx *sql.Tx) error {
		if e := refreshMatches(ctx, tx, full); e != nil {
			return e
		}
		var on bool
		if e := tx.QueryRowContext(ctx, "SELECT automatic FROM match_settings").Scan(&on); e != nil || !on {
			return e
		}
		// Only mutually unique high-confidence matches may be joined.
		rows, e := tx.QueryContext(ctx, `WITH targets AS (SELECT lo id FROM actor_matches WHERE eligible UNION ALL SELECT hi FROM actor_matches WHERE eligible),
 unique_ids AS (SELECT id FROM targets GROUP BY id HAVING count(*)=1)
 SELECT hi,lo FROM actor_matches WHERE eligible AND lo IN(SELECT id FROM unique_ids) AND hi IN(SELECT id FROM unique_ids) ORDER BY lo`)
		if e != nil {
			return e
		}
		var pairs [][2]int64
		for rows.Next() {
			var p [2]int64
			if e = rows.Scan(&p[0], &p[1]); e != nil {
				rows.Close()
				return e
			}
			pairs = append(pairs, p)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		for _, p := range pairs {
			if e = merge(ctx, tx, p[0], p[1], false, "auto"); errors.Is(e, errMergeLength) {
				continue
			} else if e != nil {
				return e
			}
			n++
		}
		if n > 0 {
			return refreshMatches(ctx, tx, false)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// Validate the selected disjoint pairs against fresh evidence in a single
// transaction. Same-site and coappearance cases require individual review.
func (s Store) MergeSelected(ctx context.Context, pairs [][2]int64) error {
	if len(pairs) < 1 || len(pairs) > 20 {
		return errors.New("请选择本页的 1 到 20 组候选")
	}
	return s.identityTx(ctx, func(tx *sql.Tx) error {
		if e := refreshMatches(ctx, tx, false); e != nil {
			return e
		}
		used := map[int64]bool{}
		for _, p := range pairs {
			lo, hi := p[0], p[1]
			if used[lo] || used[hi] {
				return errors.New("同一演员只能选中一次")
			}
			used[lo], used[hi] = true, true
			var ok bool
			if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM actor_matches WHERE lo=$1 AND hi=$2 AND eligible)", lo, hi).Scan(&ok); e != nil {
				return e
			}
			if !ok {
				return errors.New("匹配依据已变化或不足，请重新核对")
			}
		}
		for _, p := range pairs {
			if e := merge(ctx, tx, p[1], p[0], false, "manual"); e != nil {
				return e
			}
		}
		return refreshMatches(ctx, tx, false)
	})
}

func (s Store) Exclude(ctx context.Context, a, b int64, exclude bool) error {
	if a == b || a <= 0 || b <= 0 {
		return errors.New("请选择不同的演员")
	}
	lo, hi := min(a, b), max(a, b)
	return s.identityTx(ctx, func(tx *sql.Tx) error {
		if exclude {
			if _, e := tx.ExecContext(ctx, "INSERT INTO match_exclusions(lo,hi) VALUES($1,$2) ON CONFLICT DO NOTHING", lo, hi); e != nil {
				return e
			}
		} else if _, e := tx.ExecContext(ctx, "DELETE FROM match_exclusions WHERE lo=$1 AND hi=$2", lo, hi); e != nil {
			return e
		}
		if _, e := tx.ExecContext(ctx, "INSERT INTO match_dirty VALUES($1),($2) ON CONFLICT DO NOTHING", lo, hi); e != nil {
			return e
		}
		return refreshMatches(ctx, tx, false)
	})
}

func (s Store) UndoMerge(ctx context.Context, id int64) error {
	return s.identityTx(ctx, func(tx *sql.Tx) error {
		var from, to int64
		var safe bool
		e := tx.QueryRowContext(ctx, `SELECT m.from_id,m.to_id,
 a.merged_into IS NULL AND NOT EXISTS(SELECT 1 FROM actor_merges later WHERE later.id>m.id AND later.to_id=m.to_id AND later.reverted_at IS NULL)
 AND (m.after_state-'favorite')=jsonb_build_object('aliases',a.aliases,'remark',a.remark,'biography',a.biography)
 FROM actor_merges m JOIN actors a ON a.id=m.to_id WHERE m.id=$1 AND m.reverted_at IS NULL FOR UPDATE`, id).Scan(&from, &to, &safe)
		if e != nil {
			return e
		}
		if !safe {
			return errors.New("请先撤销后续合并，或核对合并后修改的别名、简介和备注")
		}
		for _, q := range []string{
			`UPDATE actors a SET merged_into=CASE WHEN a.id=m.from_id THEN NULL ELSE m.from_id END FROM actor_merges m WHERE m.id=$1 AND a.id=ANY(m.members)`,
			`UPDATE actors a SET aliases=ARRAY(SELECT jsonb_array_elements_text(m.before_state->'aliases')),remark=m.before_state->>'remark',
 profile_origins=CASE WHEN a.biography<>(m.before_state->>'biography') THEN
   (a.profile_origins-'biography') || jsonb_strip_nulls(jsonb_build_object('biography',m.before_state->'bio_origin'))
   ELSE a.profile_origins END,
 biography=m.before_state->>'biography',updated_at=now(),
 favorite=CASE WHEN a.favorite=(m.after_state->>'favorite')::boolean THEN (m.before_state->>'favorite')::boolean ELSE a.favorite END
 FROM actor_merges m WHERE m.id=$1 AND a.id=m.to_id`,
			`UPDATE actor_merges SET reverted_at=now() WHERE id=$1`,
			`UPDATE item_actors ia SET unread=false FROM actors a JOIN actors root ON root.id=coalesce(a.merged_into,a.id)
 JOIN actor_merges m ON root.id IN(m.from_id,m.to_id) WHERE m.id=$1 AND ia.actor_id=a.id AND ia.unread AND NOT root.favorite`,
		} {
			if _, e = tx.ExecContext(ctx, q, id); e != nil {
				return e
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO match_exclusions(lo,hi) VALUES($1,$2) ON CONFLICT DO NOTHING", min(from, to), max(from, to)); e != nil {
			return e
		}
		return refreshMatches(ctx, tx, false)
	})
}

func (s Store) Review(ctx context.Context, tab string, offset int) (map[string]any, error) {
	var page json.RawMessage
	var automatic bool
	var total int
	var q string
	switch tab {
	case "history":
		q = `SELECT id,from_id hi,to_id lo,from_name right_name,to_name left_name,method,evidence,created_at,reverted_at FROM actor_merges ORDER BY id DESC`
	case "excluded":
		q = `SELECT x.*,a.name left_name,b.name right_name FROM match_exclusions x JOIN actors a ON a.id=x.lo JOIN actors b ON b.id=x.hi ORDER BY created_at DESC,lo,hi`
	default:
		q = `SELECT m.*,ARRAY(SELECT DISTINCT i.number FROM observed_credits l JOIN observed_credits r USING(item_id) JOIN items i ON i.id=l.item_id
 WHERE l.actor_id=m.lo AND r.actor_id=m.hi ORDER BY i.number LIMIT 20) numbers,a.name left_name,b.name right_name,
 ARRAY(SELECT source||' / '||external_id FROM visible_sources WHERE actor_id=m.lo) left_sites,
 ARRAY(SELECT source||' / '||external_id FROM visible_sources WHERE actor_id=m.hi) right_sites
 FROM actor_matches m JOIN actors a ON a.id=m.lo JOIN actors b ON b.id=m.hi ORDER BY eligible DESC,solo DESC,shared DESC,lo,hi`
	}
	table := "actor_matches"
	if tab == "history" {
		table = "actor_merges"
	} else if tab == "excluded" {
		table = "match_exclusions"
	}
	err := s.QueryRowContext(ctx, "WITH page AS ("+q+" LIMIT 20 OFFSET $1) SELECT automatic,(SELECT count(*) FROM "+table+"),coalesce((SELECT json_agg(page) FROM page),'[]') FROM match_settings", offset).Scan(&automatic, &total, &page)
	return map[string]any{"automatic": automatic, "total": total, "entries": page}, err
}
