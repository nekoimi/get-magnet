package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

var ErrInUse = errors.New("仍有关联任务、资料或正在排队和执行的采集")

type scanner interface{ Scan(...any) error }

const taskQuery = `SELECT id,name,source,entry_url,coalesce(category_id,0),category_mode,max_pages,cron,schedule_enabled,remark,created_at,updated_at,
 (SELECT max(queued_at) FROM collection_runs WHERE task_id=t.id)
 FROM collection_tasks t`

func scanTask(row scanner) (t model.Task, err error) {
	err = row.Scan(&t.ID, &t.Name, &t.Source, &t.URL, &t.CategoryID, &t.CategoryMode, &t.Pages, &t.Cron, &t.Enabled, &t.Remark, &t.Created, &t.Updated, &t.Last)
	return
}

func (s Store) Task(ctx context.Context, id int64) (model.Task, error) {
	return scanTask(s.QueryRowContext(ctx, taskQuery+" WHERE id=$1", id))
}

func (s Store) Tasks(ctx context.Context) ([]model.Task, error) {
	rows, err := s.QueryContext(ctx, taskQuery+" ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []model.Task{}
	for rows.Next() {
		t, e := scanTask(rows)
		if e != nil {
			return nil, e
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func (s Store) SaveTask(ctx context.Context, t model.Task) (int64, error) {
	q := `INSERT INTO collection_tasks(name,source,entry_url,category_id,max_pages,cron,schedule_enabled,remark,category_mode)
 VALUES($1,$2,$3,nullif($4::bigint,0),$5,$6,$7,$8,$9) RETURNING id`
	args := []any{t.Name, t.Source, t.URL, t.CategoryID, t.Pages, t.Cron, t.Enabled, t.Remark, t.CategoryMode}
	if t.ID != 0 {
		q = `UPDATE collection_tasks SET name=$1,source=$2,entry_url=$3,category_id=nullif($4::bigint,0),max_pages=$5,cron=$6,
 schedule_enabled=$7,remark=$8,category_mode=$9,updated_at=now() WHERE id=$10 RETURNING id`
		args = append(args, t.ID)
	}
	var id int64
	err := s.QueryRowContext(ctx, q, args...).Scan(&id)
	return id, err
}

func (s Store) DeleteTask(ctx context.Context, id int64) error {
	var deleted int64
	err := s.QueryRowContext(ctx, `DELETE FROM collection_tasks WHERE id=$1 AND NOT EXISTS
 (SELECT 1 FROM collection_runs WHERE task_id=$1 AND status IN ('queued','running','waiting_age')) RETURNING id`, id).Scan(&deleted)
	if err == sql.ErrNoRows {
		return ErrInUse
	}
	return err
}

// Create manual tasks only. Never change an existing schedule or page limit.
func (s Store) FavoriteTasks(ctx context.Context, kind, key, mode string, category int64, pages int, valid func(string) bool) (int, int, error) {
	var query string
	switch kind {
	case "actor":
		query = `SELECT '演员 · '||left(a.name,95),src.url FROM actors a LEFT JOIN visible_sources src
 ON a.id=src.actor_id AND src.source=$1 WHERE a.favorite`
	case "series":
		query = `SELECT '系列 · '||left(g.name,95),src.url FROM series g LEFT JOIN series_sources src
 ON g.id=src.series_id AND src.source=$1 WHERE g.favorited_at IS NOT NULL`
	default:
		return 0, 0, errors.New("不支持的收藏类型")
	}
	rows, e := s.QueryContext(ctx, query, key)
	if e != nil {
		return 0, 0, e
	}
	defer rows.Close()
	total := 0
	var names, urls []string
	seen := map[string]bool{}
	for rows.Next() {
		var name string
		var u sql.NullString
		if e = rows.Scan(&name, &u); e != nil {
			return 0, 0, e
		}
		total++
		if u.Valid && !seen[u.String] && valid(u.String) {
			seen[u.String] = true
			names = append(names, name)
			urls = append(urls, u.String)
		}
	}
	if e = rows.Err(); e != nil {
		return 0, 0, e
	}
	if len(urls) == 0 {
		return 0, total, nil
	}
	res, e := s.ExecContext(ctx, `INSERT INTO collection_tasks(name,source,entry_url,category_id,max_pages,schedule_enabled,cron,remark,category_mode)
 SELECT src.name,$1,src.url,nullif($2::bigint,0),$3,false,'','',$5
 FROM unnest($4::text[],$6::text[]) AS src(url,name)
 WHERE NOT EXISTS(SELECT 1 FROM collection_tasks t WHERE t.source=$1 AND t.entry_url=src.url AND coalesce(t.category_id,0)=$2 AND t.category_mode=$5)`, key, category, pages, pq.Array(urls), mode, pq.Array(names))
	if e != nil {
		return 0, 0, e
	}
	n, e := res.RowsAffected()
	return int(n), total - int(n), e
}

// Older clients sent a category without a mode. Treat built-in JavDB targets
// as automatic and keep user categories fixed.
func (s Store) ResolveCategory(ctx context.Context, capable bool, mode string, id int64) (string, int64, error) {
	if capable && (mode == "auto" || (mode == "" && id == 0)) {
		return "auto", 0, nil
	}
	if (mode != "" && mode != "fixed") || id <= 0 {
		return "", 0, errors.New("请选择有效的分类方式和分类")
	}
	if capable {
		var builtin bool
		if e := s.QueryRowContext(ctx, "SELECT code IS NOT NULL FROM categories WHERE id=$1", id).Scan(&builtin); e != nil {
			return "", 0, e
		}
		if builtin {
			if mode == "" {
				return "auto", 0, nil
			}
			return "", 0, errors.New("固定分类请选择自定义分类")
		}
	}
	return "fixed", id, nil
}
