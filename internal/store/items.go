package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

type Store struct{ *sql.DB }

var ErrConflict = errors.New("编号与路径对应不同记录")

func (s Store) HasPath(ctx context.Context, origin, path string) (bool, error) {
	var found bool
	err := s.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM items WHERE origin=$1 AND path=$2 AND path <> '')", origin, path).Scan(&found)
	return found, err
}

func (s Store) Save(ctx context.Context, it model.Item, runID int64) (bool, error) {
	u, err := url.Parse(it.URL)
	it.Number = strings.ToUpper(strings.TrimSpace(it.Number))
	it.Title = strings.TrimSpace(it.Title)
	it.Links = model.UniqueLinks(it.Links)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Path == "" || model.Path(u) == "" || it.Number == "" || it.Title == "" || it.Origin == "" || len(it.Links) == 0 {
		return false, model.ErrInvalid
	}
	if it.Created.IsZero() {
		it.Created = time.Now()
	}
	path := it.Path
	if path == "" {
		path = model.Path(u)
	}
	var names []string
	pending := len(it.ActorRefs) == 0
	for _, ref := range it.ActorRefs {
		names = append(names, ref.Name)
		if ref.ExternalID == "" {
			pending = true
		}
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `INSERT INTO items(origin,path,source_url,number,title,actors,links,created_at,run_id,category_id,task_id,actors_pending)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9::bigint,0),
 COALESCE(NULLIF($10::bigint,0),(SELECT id FROM categories WHERE is_system)),NULLIF($11::bigint,0),$12)
 ON CONFLICT DO NOTHING RETURNING id`, it.Origin, path, it.URL, it.Number, it.Title, strings.Join(names, ", "), pq.Array(it.Links), it.Created, runID, it.CategoryID, it.TaskID, pending).Scan(&it.ID)
	if err == nil {
		if err = saveCast(ctx, tx, it, nil, runID > 0); err != nil {
			return false, err
		}
		if err = tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	if err != sql.ErrNoRows {
		return false, err
	}
	var count int
	err = tx.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE origin=$1 AND (path=$2 OR number=$3)", it.Origin, path, it.Number).Scan(&count)
	if count > 1 {
		return false, ErrConflict
	}
	return false, err
}

type Filter struct {
	Unread     bool    `json:"unread"`
	ActorID    int64   `json:"actor_id"`
	CategoryID int64   `json:"category_id"`
	TaskID     int64   `json:"task_id"`
	Source     string  `json:"source"`
	Q          string  `json:"q"`
	From       string  `json:"from"`
	Until      string  `json:"until"`
	Run        int64   `json:"run"`
	IDs        []int64 `json:"ids"`
}

func (f Filter) Where() (string, []any, error) {
	w := " WHERE true"
	var args []any
	add := func(clause string, arg any) { args = append(args, arg); w += " AND " + fmt.Sprintf(clause, len(args)) }
	if q := strings.TrimSpace(f.Q); q != "" {
		add(`(strpos(lower(number||' '||title),lower($%[1]d))>0 OR EXISTS(
 SELECT 1 FROM item_actors ia JOIN actors a ON a.id=ia.actor_id WHERE ia.item_id=items.id
 AND strpos(lower(a.name||' '||array_to_string(a.aliases,' ')),lower($%[1]d))>0))`, q)
	}
	if f.From != "" && f.Until != "" && f.From > f.Until {
		return "", nil, errors.New("日期范围无效")
	}
	for i, v := range []string{f.From, f.Until} {
		if v == "" {
			continue
		}
		d, err := time.ParseInLocation("2006-01-02", v, time.FixedZone("CST", 8*3600))
		if err != nil {
			return "", nil, errors.New("日期格式无效")
		}
		if i == 0 {
			add("created_at >= $%d", d)
		} else {
			add("created_at < $%d", d.AddDate(0, 0, 1))
		}
	}
	if f.ActorID > 0 {
		condition := "EXISTS(SELECT 1 FROM item_actors ia WHERE ia.item_id=items.id AND ia.actor_id=$%d"
		if f.Unread {
			condition += " AND ia.unread"
		}
		add(condition+")", f.ActorID)
	}
	if f.CategoryID > 0 {
		add("category_id=$%d", f.CategoryID)
	}
	if f.TaskID > 0 {
		add("task_id=$%d", f.TaskID)
	}
	if f.Source != "" {
		add("origin=$%d", f.Source)
	}
	if f.Run > 0 {
		add("run_id=$%d", f.Run)
	}
	if len(f.IDs) > 0 {
		add("id=ANY($%d)", pq.Array(f.IDs))
	}
	return w, args, nil
}

// A zero limit streams all matching rows to the export writer.
func (s Store) Items(ctx context.Context, f Filter, limit, offset int, visit func(model.Item) error) (int, error) {
	w, args, err := f.Where()
	if err != nil {
		return 0, err
	}
	var total int
	query := `SELECT id,origin,number,title,
 COALESCE((SELECT json_agg(json_build_object('id',a.id,'name',a.name) ORDER BY ia.position,a.id)
 FROM item_actors ia JOIN actors a ON a.id=ia.actor_id WHERE ia.item_id=items.id),'[]'),source_url,links,created_at,category_id,
 (SELECT name FROM categories WHERE id=items.category_id),coalesce(task_id,0),
 coalesce((SELECT task_name FROM collection_runs WHERE id=items.run_id),''),coalesce(run_id,0) FROM items` + w + " ORDER BY created_at DESC,id DESC"
	if limit > 0 {
		if err = s.QueryRowContext(ctx, "SELECT count(*) FROM items"+w, args...).Scan(&total); err != nil {
			return 0, err
		}
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)
	}
	rows, err := s.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var it model.Item
		var cast []byte
		if err = rows.Scan(&it.ID, &it.Origin, &it.Number, &it.Title, &cast, &it.URL, pq.Array(&it.Links), &it.Created, &it.CategoryID, &it.CategoryName, &it.TaskID, &it.TaskName, &it.RunID); err != nil {
			return 0, err
		}
		if err = json.Unmarshal(cast, &it.Actors); err != nil {
			return 0, err
		}
		if err = visit(it); err != nil {
			return 0, err
		}
	}
	return total, rows.Err()
}
