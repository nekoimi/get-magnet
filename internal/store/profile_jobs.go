package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"
)

func (s Store) EnqueueProfiles(ctx context.Context, actor int64, provider, site, scope, path string) (int64, error) {
	var label, where string
	trigger := "manual"
	switch scope {
	case "single":
		if actor <= 0 {
			return 0, errors.New("请选择演员")
		}
		label = "单人"
	case "favorites":
		label = "收藏演员"
		where = " AND a.favorite"
	case "missing":
		label = "未匹配演员"
		where = " AND NOT EXISTS(SELECT FROM actor_profile_sources p WHERE p.actor_id=a.id AND p.provider=$4 AND p.status IN ('bound','pending'))"
	case "pending":
		label, trigger = "复核待确认档案", "recheck"
		where = ` AND NOT a.maintenance_paused
 AND EXISTS(SELECT FROM actor_profile_sources p WHERE p.actor_id=a.id AND p.provider=$4 AND p.status='pending')
 AND NOT EXISTS(SELECT FROM actor_profile_sources p WHERE p.actor_id=a.id AND p.provider=$4 AND p.status='bound')`
	case "all":
		label = "全部演员"
	default:
		return 0, errors.New("请选择补全范围")
	}
	if scope != "single" && (actor != 0 || path != "") {
		return 0, errors.New("批量补全不能指定个人主页")
	}
	if scope != "pending" {
		label += "档案补全"
	}
	var id int64
	e := s.QueryRowContext(ctx, `WITH targets AS (SELECT a.id,a.favorite FROM actors a WHERE a.merged_into IS NULL AND ($1::bigint=0 OR a.id=$1)`+where+`)
 INSERT INTO collection_runs(kind,source,task_name,entry,max_pages,trigger_type,status,profile_targets)
 SELECT 'profile_sync',$4,$2,$3,count(*),$5,'queued',array_agg(id ORDER BY favorite DESC,id)
 FROM targets HAVING count(*)>0 ON CONFLICT DO NOTHING RETURNING id`, actor, site+" · "+label, path, provider, trigger).Scan(&id)
	if e == sql.ErrNoRows {
		if e = s.QueryRowContext(ctx, "SELECT id FROM collection_runs WHERE kind='profile_sync' AND "+active).Scan(&id); e == nil {
			return 0, errors.New("已有档案补全任务，请在执行记录中查看")
		}
		if e == sql.ErrNoRows {
			if scope == "pending" {
				return 0, errors.New("该来源没有可复核的待确认档案")
			}
			return 0, errors.New("当前范围没有待补全的演员")
		}
	}
	return id, e
}

func (s Store) ProfileTargets(ctx context.Context, run int64) ([]int64, error) {
	var ids []int64
	e := s.QueryRowContext(ctx, "SELECT profile_targets FROM collection_runs WHERE id=$1 AND kind IN ('profile_sync','profile_maintenance','profile_translation')", run).Scan(pq.Array(&ids))
	return ids, e
}
