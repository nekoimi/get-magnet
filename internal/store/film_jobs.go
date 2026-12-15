package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/metadata"
)

type FilmSettings struct {
	Official        bool `json:"official"`
	AVBase          bool `json:"avbase"`
	SOD             bool `json:"sod"`
	AutoTitle       bool `json:"auto_title"`
	AutoDescription bool `json:"auto_description"`
}

func (c FilmSettings) Allows(p string) bool {
	switch p {
	case "official":
		return c.Official
	case "avbase":
		return c.AVBase
	case "sod":
		return c.SOD
	case "javdb", "title_zh", "description_zh":
		return true
	}
	return false
}

func (s Store) FilmSettings(ctx context.Context) (c FilmSettings, e error) {
	var raw []byte
	if e = s.QueryRowContext(ctx, "SELECT settings FROM metadata_settings").Scan(&raw); e == nil {
		e = json.Unmarshal(raw, &c)
	}
	return
}

func (s Store) SaveFilmSettings(ctx context.Context, c FilmSettings) error {
	_, e := s.ExecContext(ctx, "UPDATE metadata_settings SET settings=$1", encodeJSON(c))
	return e
}

type FilmJob struct {
	Auto      bool   `json:"-"`
	Provider  string `json:"provider"`
	Mode      string `json:"mode"`
	Filter    Filter `json:"filter"`
	Discovery int64  `json:"-"`
}

type FilmBatch struct {
	IDs   []int64
	Mode  string
	Total int
}

func (s Store) FilmTargets(ctx context.Context, j FilmJob) (out FilmBatch, e error) {
	where, args, e := j.Filter.Where()
	if e != nil {
		return out, e
	}
	if len(j.Filter.IDs) > 100 {
		return out, errors.New("每次最多选择 100 条")
	}
	bind := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	p := bind(j.Provider)
	where += " AND NOT EXISTS(SELECT FROM collection_runs r WHERE r.kind='film_metadata' AND r.source=" + p + " AND " + active + " AND r.job_data->'IDs' @> to_jsonb(items.id))"
	if j.Discovery > 0 {
		where += " AND items.run_id=" + bind(j.Discovery)
	}
	switch j.Provider {
	case "javdb":
		where += " AND EXISTS(SELECT FROM item_sources s WHERE s.item_id=items.id AND s.origin='JavDB')"
	case "title_zh", "description_zh":
		field := j.Provider
		where += " AND NOT EXISTS(SELECT FROM item_metadata m WHERE m.item_id=items.id AND (m.locks->>'" + field + "')::boolean)"
		if field == "description_zh" {
			where += " AND EXISTS(SELECT FROM item_metadata m WHERE m.item_id=items.id AND m.description IS NOT NULL)"
		}
		if j.Mode == "missing" {
			where += " AND NOT EXISTS(SELECT FROM item_metadata m WHERE m.item_id=items.id AND m." + field + " IS NOT NULL)"
		}
	case "official":
		where += " AND split_part(normalized_number,'-',1)=ANY(" + bind(pq.Array(metadata.OfficialPrefixes())) + ") AND normalized_number ~ '^[A-Z]+-[0-9]+$'"
	case "sod":
		where += " AND normalized_number ~ '^SD[A-Z]*-[0-9]+$'"
	case "avbase":
		// AVBase search accepts the original normalized work number.
	default:
		return out, errors.New("未知来源")
	}
	if j.Mode == "missing" && (j.Provider == "official" || j.Provider == "avbase" || j.Provider == "sod" || j.Provider == "javdb") {
		fields := []string{"release_date", "runtime_minutes", "directors", "tags", "studio", "label"}
		if j.Provider != "javdb" {
			fields = append(fields, "description")
		}
		if j.Provider == "avbase" {
			fields = []string{"release_date", "runtime_minutes", "tags", "studio", "label", "description"}
		}
		where += " AND NOT EXISTS(SELECT FROM item_metadata m WHERE m.item_id=items.id"
		for _, k := range fields {
			where += " AND (m." + k + " IS NOT NULL OR coalesce((m.locks->>'" + k + "')::boolean,false))"
		}
		where += ")"
	}
	switch j.Mode {
	case "missing":
		where += " AND NOT EXISTS(SELECT FROM item_metadata_checks c WHERE c.item_id=items.id AND c.provider=" + p + " AND version=1 AND (retry_at IS NULL OR retry_at>now()))"
	case "failed":
		where += " AND EXISTS(SELECT FROM item_metadata_checks c WHERE c.item_id=items.id AND c.provider=" + p + " AND status='failed')"
	case "refresh":
	default:
		return out, errors.New("未知补全范围")
	}
	out.Mode = j.Mode
	e = s.QueryRowContext(ctx, `SELECT coalesce((array_agg(id ORDER BY (SELECT checked_at FROM item_metadata_checks c WHERE c.item_id=items.id AND c.provider=`+p+`) NULLS FIRST,id))[1:200],'{}'),count(*) FROM items`+where, args...).Scan(pq.Array(&out.IDs), &out.Total)
	return
}

func (s Store) FilmCoverage(ctx context.Context, f Filter) (map[string]int, error) {
	where, args, e := f.Where()
	if e != nil {
		return nil, e
	}
	var all, title, description, zh, complete int
	e = s.QueryRowContext(ctx, `SELECT count(*),count(m.title_zh),count(m.description),count(m.description_zh),
 count(*) FILTER(WHERE m.release_date IS NOT NULL AND m.runtime_minutes IS NOT NULL AND m.studio IS NOT NULL AND m.label IS NOT NULL AND m.directors IS NOT NULL AND m.tags IS NOT NULL)
 FROM (SELECT id FROM items`+where+`) subset LEFT JOIN item_metadata m ON m.item_id=subset.id`, args...).Scan(&all, &title, &description, &zh, &complete)
	return map[string]int{"all": all, "title": title, "description": description, "zh": zh, "complete": complete}, e
}

func (s Store) AddJob(ctx context.Context, kind, provider, name, trigger string, data any, n int) (int64, error) {
	var id int64
	e := s.QueryRowContext(ctx, `INSERT INTO collection_runs(kind,source,task_name,entry,trigger_type,status,job_data,max_pages) VALUES($1,$2,$3,'',$4,'queued',$5,$6) RETURNING id`, kind, provider, name, trigger, encodeJSON(data), n).Scan(&id)
	return id, e
}

func (s Store) ReadJob(ctx context.Context, id int64, data any) error {
	var b []byte
	if e := s.QueryRowContext(ctx, "SELECT job_data FROM collection_runs WHERE id=$1", id).Scan(&b); e != nil {
		return e
	}
	return json.Unmarshal(b, data)
}
