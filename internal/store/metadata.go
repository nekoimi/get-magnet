package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

var ErrRevision = errors.New("资料已更新，请刷新后核对")

type Film struct {
	ID         int64              `json:"id"`
	Number     string             `json:"number"`
	Title      string             `json:"title"`
	Revision   int64              `json:"revision"`
	Fields     model.FilmFields   `json:"fields"`
	Locks      map[string]bool    `json:"locks"`
	Origins    map[string]string  `json:"origins"`
	Translated map[string]string  `json:"translated"`
	Stale      map[string]bool    `json:"stale"`
	Sources    []model.FilmSource `json:"sources"`
	Checks     json.RawMessage    `json:"checks"`
}

func (m Film) Original(field string) string {
	if field == "title_zh" {
		return m.Title
	}
	return m.Fields["description"]
}

func readFilm(ctx context.Context, q imageQuerier, id int64, lock bool) (m Film, e error) {
	if lock {
		if e = q.QueryRowContext(ctx, "SELECT id FROM items WHERE id=$1 FOR UPDATE", id).Scan(&id); e != nil {
			return
		}
	}
	var data []byte
	e = q.QueryRowContext(ctx, `SELECT i.id,i.normalized_number,i.title,coalesce(m.revision,0),
 json_build_object('fields',json_strip_nulls(json_build_object('title_zh',m.title_zh,'release_date',to_char(m.release_date,'YYYY-MM-DD'),
 'runtime_minutes',m.runtime_minutes::text,'studio',m.studio,'label',m.label,'directors',array_to_string(m.directors,E'\n'),
 'tags',array_to_string(m.tags,E'\n'),'description',m.description,'description_zh',m.description_zh)),
 'locks',coalesce(m.locks,'{}'),'origins',coalesce(m.origins,'{}'),'translated',coalesce(m.translated_from,'{}'))
 FROM items i LEFT JOIN item_metadata m ON m.item_id=i.id WHERE i.id=$1`, id).Scan(&m.ID, &m.Number, &m.Title, &m.Revision, &data)
	if e != nil {
		return
	}
	if e = json.Unmarshal(data, &m); e != nil {
		return
	}
	m.Stale = map[string]bool{}
	for key, hash := range m.Translated {
		m.Stale[key] = hash != "" && hash != model.Fingerprint(m.Original(key))
	}
	return
}

func (s Store) Film(ctx context.Context, id int64) (m Film, e error) {
	m, e = readFilm(ctx, s.DB, id, false)
	if e != nil {
		return
	}
	rows, e := s.QueryContext(ctx, `SELECT provider,work_key,number,url,title,fields,extra,fetched_at::text,excluded FROM item_metadata_sources WHERE item_id=$1 ORDER BY provider,work_key`, id)
	if e != nil {
		return m, e
	}
	defer rows.Close()
	for rows.Next() {
		var x model.FilmSource
		var fields, extra []byte
		if e = rows.Scan(&x.Provider, &x.Key, &x.Number, &x.URL, &x.Title, &fields, &extra, &x.Fetched, &x.Excluded); e != nil {
			return
		}
		if e = json.Unmarshal(fields, &x.Fields); e != nil {
			return
		}
		if e = json.Unmarshal(extra, &x.Extra); e != nil {
			return
		}
		m.Sources = append(m.Sources, x)
	}
	if e = rows.Err(); e != nil {
		return
	}
	var b []byte
	e = s.QueryRowContext(ctx, `SELECT coalesce(json_agg(c ORDER BY provider),'[]') FROM item_metadata_checks c WHERE item_id=$1`, id).Scan(&b)
	m.Checks = b
	return
}

func encodeJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
func listArg(s string) any {
	if s == "" {
		return nil
	}
	return pq.Array(strings.Split(s, "\n"))
}

func (m Film) save(ctx context.Context, tx *sql.Tx) error {
	f := m.Fields
	_, e := tx.ExecContext(ctx, `INSERT INTO item_metadata(item_id,revision,title_zh,release_date,runtime_minutes,studio,label,directors,tags,description,description_zh,origins,locks,translated_from)
 VALUES($1,$2,nullif($3,''),nullif($4,'')::date,nullif($5,'')::integer,nullif($6,''),nullif($7,''),$8,$9,nullif($10,''),nullif($11,''),$12,$13,$14)
 ON CONFLICT(item_id) DO UPDATE SET revision=excluded.revision,updated_at=now(),title_zh=excluded.title_zh,release_date=excluded.release_date,
 runtime_minutes=excluded.runtime_minutes,studio=excluded.studio,label=excluded.label,directors=excluded.directors,tags=excluded.tags,
 description=excluded.description,description_zh=excluded.description_zh,origins=excluded.origins,locks=excluded.locks,translated_from=excluded.translated_from`,
		m.ID, m.Revision+1, f["title_zh"], f["release_date"], f["runtime_minutes"], f["studio"], f["label"], listArg(f["directors"]), listArg(f["tags"]), f["description"], f["description_zh"], encodeJSON(m.Origins), encodeJSON(m.Locks), encodeJSON(m.Translated))
	return e
}

type FilmEdit struct {
	Revision int64  `json:"revision"`
	Field    string `json:"field"`
	Value    string `json:"value"`
	Action   string `json:"action"`
	Origin   string `json:"origin"`
}

func (s Store) EditFilm(ctx context.Context, id int64, x FilmEdit) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	m, e := readFilm(ctx, tx, id, true)
	if e != nil {
		return e
	}
	if m.Revision != x.Revision {
		return ErrRevision
	}
	k := x.Field
	if !slices.Contains(model.FilmKeys, k) && x.Action != "exclude" && x.Action != "restore" {
		return errors.New("未知字段")
	}
	switch x.Action {
	case "exclude", "restore":
		var key string
		e = tx.QueryRowContext(ctx, `UPDATE item_metadata_sources SET excluded=$3 WHERE item_id=$1 AND provider||'/'||work_key=$2 RETURNING work_key`, id, x.Origin, x.Action == "exclude").Scan(&key)
		if e != nil {
			return e
		}
	case "lock", "unlock":
		m.Locks[k] = x.Action == "lock"
	case "edit", "select":
		origin := "manual"
		if x.Action == "select" {
			var value string
			e = tx.QueryRowContext(ctx, `SELECT fields->>$3 FROM item_metadata_sources WHERE item_id=$1 AND provider||'/'||work_key=$2 AND NOT excluded AND number=$4 AND fields ? $3`, id, x.Origin, k, m.Number).Scan(&value)
			if e != nil || value != x.Value {
				return ErrRevision
			}
			origin = x.Origin
		}
		delete(m.Fields, k)
		m.Fields.Put(k, x.Value)
		if strings.TrimSpace(x.Value) != "" && m.Fields[k] == "" {
			return errors.New("字段格式错误或内容过长")
		}
		m.Locks[k] = true
		m.Origins[k] = origin
		delete(m.Translated, k)
	default:
		return errors.New("无效操作")
	}
	if e = m.save(ctx, tx); e != nil {
		return e
	}
	// Clearing or replacing the input invalidates the check for the previous translation.
	if x.Action == "edit" || x.Action == "select" {
		provider := k
		if k == "description" {
			provider = "description_zh"
		}
		if provider == "title_zh" || provider == "description_zh" {
			if _, e = tx.ExecContext(ctx, "DELETE FROM item_metadata_checks WHERE item_id=$1 AND provider=$2", id, provider); e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}

func recordCheck(ctx context.Context, tx *sql.Tx, id int64, provider, status, reason string) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO item_metadata_checks(item_id,provider,status,reason,failures,retry_at) VALUES($1,$2,$3,$4,($3='failed')::int,CASE WHEN $3='failed' THEN now()+interval '1 day' END)
 ON CONFLICT(item_id,provider) DO UPDATE SET version=excluded.version,status=$3,reason=$4,checked_at=now(),
 failures=CASE WHEN $3='failed' THEN item_metadata_checks.failures+1 ELSE 0 END,
 retry_at=CASE WHEN $3='failed' AND item_metadata_checks.failures<3 THEN now()+interval '1 day'*(ARRAY[1,3,7])[item_metadata_checks.failures+1] END`, id, provider, status, reason)
	return e
}

func (s Store) FilmCheck(ctx context.Context, id int64, provider, status, reason string) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = recordCheck(ctx, tx, id, provider, status, reason); e != nil {
		return e
	}
	return tx.Commit()
}

func observeFilm(ctx context.Context, tx *sql.Tx, id int64, number string, x model.FilmSource, refresh bool) (bool, error) {
	m, e := readFilm(ctx, tx, id, true)
	if e != nil {
		return false, e
	}
	if number != m.Number || model.NormalizeNumber(x.Number) != number || x.Key == "" {
		return false, ErrConflict
	}
	var excluded bool
	e = tx.QueryRowContext(ctx, `INSERT INTO item_metadata_sources(item_id,provider,work_key,number,url,title,fields,extra)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(item_id,provider,work_key) DO UPDATE SET
 fetched_at=now(),url=excluded.url,title=excluded.title,fields=item_metadata_sources.fields||excluded.fields,extra=excluded.extra RETURNING excluded`,
		id, x.Provider, x.Key, number, x.URL, x.Title, encodeJSON(x.Fields), encodeJSON(x.Extra)).Scan(&excluded)
	if e != nil {
		return false, e
	}
	changed := false
	if !excluded {
		for k, v := range x.Fields {
			if k == "title_zh" || k == "description_zh" || m.Locks[k] || m.Fields[k] == v || (m.Fields[k] != "" && (!refresh || m.Origins[k] != x.Origin())) {
				continue
			}
			before := m.Fields[k]
			m.Fields.Put(k, v)
			if m.Fields[k] != before {
				changed = true
				m.Origins[k] = x.Origin()
			}
		}
	}
	if changed {
		if e = m.save(ctx, tx); e != nil {
			return false, e
		}
	}
	return changed, recordCheck(ctx, tx, id, x.Provider, "ok", "")
}

func (s Store) ObserveFilm(ctx context.Context, m Film, x model.FilmSource, refresh bool) (bool, error) {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	live, e := readFilm(ctx, tx, m.ID, true)
	if e != nil {
		return false, e
	}
	if live.Revision != m.Revision {
		return false, ErrRevision
	}
	changed, e := observeFilm(ctx, tx, m.ID, m.Number, x, refresh)
	if e != nil {
		return false, e
	}
	return changed, tx.Commit()
}

func (s Store) SaveFilmTranslation(ctx context.Context, prev Film, k, v string) error {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	m, e := readFilm(ctx, tx, prev.ID, true)
	if e != nil {
		return e
	}
	if (k != "title_zh" && k != "description_zh") || m.Locks[k] || m.Revision != prev.Revision || m.Original(k) != prev.Original(k) || strings.TrimSpace(v) == "" {
		return ErrRevision
	}
	m.Fields.Put(k, v)
	if m.Fields[k] == "" {
		return errors.New("译文无效")
	}
	m.Translated[k] = model.Fingerprint(m.Original(k))
	m.Origins[k] = "translation"
	if e = m.save(ctx, tx); e != nil {
		return e
	}
	if e = recordCheck(ctx, tx, m.ID, k, "ok", ""); e != nil {
		return e
	}
	return tx.Commit()
}
