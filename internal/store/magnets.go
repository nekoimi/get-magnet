package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

// Only a single verified observation can supply both attributes. A stronger
// observation replaces the previous row as a whole, even across sources.
func saveMagnets(ctx context.Context, tx *sql.Tx, it model.Item, sourceID int64, res *SaveResult) error {
	for _, link := range it.Links {
		hash := model.LinkHash(link)
		meta := it.LinkDetails[hash]
		rank := 40
		if it.MagnetsChecked {
			rank = meta.MagnetRank()
		}
		ltx := it.MagnetsChecked && meta.LTX
		r, e := tx.ExecContext(ctx, `INSERT INTO item_links(item_id,source_id,info_hash,url,name,size_label,hd,subtitle,created_at,magnet_rank,ltx)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT DO NOTHING`, it.ID, sourceID, hash, link, meta.Name, meta.Size, meta.HD, meta.Subtitle, it.Created, rank, ltx)
		if e != nil {
			return e
		}
		n, e := r.RowsAffected()
		if e != nil {
			return e
		}
		if n == 1 {
			res.Links++
			continue
		}
		if !it.MagnetsChecked {
			continue
		}
		r, e = tx.ExecContext(ctx, `UPDATE item_links SET source_id=$2,url=$4,name=$5,size_label=$6,hd=$7,subtitle=$8,magnet_rank=$9,ltx=$10
 WHERE item_id=$1 AND info_hash=$3 AND (
   (NOT ltx AND $10) OR (ltx=$10 AND magnet_rank>$9) OR
   (ltx=$10 AND magnet_rank=$9 AND source_id=$2 AND (name,size_label) IS DISTINCT FROM ($5,$6))
 )`, it.ID, sourceID, hash, link, meta.Name, meta.Size, meta.HD, meta.Subtitle, rank, ltx)
		if e != nil {
			return e
		}
		n, e = r.RowsAffected()
		if e != nil {
			return e
		}
		if n > 0 {
			res.Updated = true
		}
	}
	if !res.Added && res.Links > 0 {
		res.Updated = true
	}
	if !it.MagnetsChecked {
		return nil
	}
	if _, e := tx.ExecContext(ctx, `UPDATE item_sources SET last_checked_at=now(),magnet_metadata_version=1,
 censored=censored OR $2,ltx_list=ltx_list OR $3,magnet_failed=false WHERE id=$1`, sourceID, it.Censored, it.LTXList); e != nil {
		return e
	}
	// A fixed task sets the destination for new records. Rechecking an
	// unlocked record from another task must still update its classification.
	if res.Added && it.CategoryMode == "fixed" {
		_, e := tx.ExecContext(ctx, "UPDATE items SET category_locked=true WHERE id=$1", it.ID)
		return e
	}
	if it.CategoryMode == "" {
		return nil
	}
	var old string
	e := tx.QueryRowContext(ctx, `SELECT coalesce(c.code,''),`+autoCode+` FROM items i JOIN categories c ON c.id=i.category_id
 WHERE i.id=$1 AND NOT i.category_locked`, it.ID).Scan(&old, &res.Category)
	if e == sql.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	if old != res.Category {
		if !res.Added {
			res.Updated = true
		}
		res.Upgraded = old == "censored_magnet" && res.Category == "zh_subtitle"
		_, e = tx.ExecContext(ctx, `UPDATE items SET category_id=(SELECT id FROM categories WHERE code=$2) WHERE id=$1`, it.ID, res.Category)
	}
	return e
}

// Reuse this expression for both ingestion and explicit unlocks.
const autoCode = `CASE WHEN EXISTS(SELECT 1 FROM item_links WHERE item_id=i.id AND ltx)
 OR EXISTS(SELECT 1 FROM item_sources WHERE item_id=i.id AND ltx_list) THEN 'ltx'
 WHEN EXISTS(SELECT 1 FROM item_links WHERE item_id=i.id AND magnet_rank<10)
 THEN 'zh_subtitle' WHEN EXISTS(SELECT 1 FROM item_sources WHERE item_id=i.id AND censored AND magnet_metadata_version>0)
 THEN 'censored_magnet' ELSE 'uncategorized' END`

func (s Store) UnlockCategory(ctx context.Context, ids []int64) (int64, error) {
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT id FROM items WHERE id=ANY($1) ORDER BY id FOR UPDATE", pq.Array(ids)); e != nil {
		return 0, e
	}
	r, e := tx.ExecContext(ctx, `UPDATE items i SET category_locked=false,updated_at=now(),
 category_id=(SELECT id FROM categories WHERE code=`+autoCode+`)
 WHERE i.id=ANY($1) AND EXISTS(SELECT 1 FROM item_sources WHERE item_id=i.id AND magnet_metadata_version>0)`, pq.Array(ids))
	if e != nil {
		return 0, e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return 0, e
	}
	if n != int64(len(ids)) {
		return 0, errors.New("请先补全所选资料的磁力属性")
	}
	return n, tx.Commit()
}

func (s Store) SkipMagnetCheck(ctx context.Context, origin, path string, hint, censored, ltxList bool) (bool, error) {
	var skip bool
	err := s.QueryRowContext(ctx, `SELECT magnet_metadata_version>=1 AND NOT magnet_failed AND (NOT $4 OR censored) AND (NOT $5 OR ltx_list) AND
 last_checked_at > now() - CASE WHEN EXISTS(SELECT 1 FROM item_links WHERE item_id=s.item_id AND magnet_rank<10)
 THEN interval '7 days' WHEN $3 THEN interval '0 seconds' ELSE interval '24 hours' END
 FROM item_sources s WHERE origin=$1 AND path=$2 AND path<>''`, origin, path, hint, censored, ltxList).Scan(&skip)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return skip, err
}

// Snapshot source identities so that queued jobs cannot drift to other items.
func (s Store) EnqueueMagnets(ctx context.Context, key, origin, scope string, ids []int64) (int64, error) {
	label, ok := map[string]string{"history": "历史资料综合补全", "missing": "补全缺失属性", "all": "重新检查全部", "selected": "刷新选中资料", "failed": "重试失败"}[scope]
	if !ok || (scope == "history" && (key != "javdb" || len(ids) > 0)) || len(ids) > 100 || (scope == "selected") != (len(ids) > 0) {
		return 0, errors.New("请选择有效的磁力检查范围")
	}
	var id int64
	err := s.QueryRowContext(ctx, `INSERT INTO collection_runs(task_name,source,entry,kind,max_pages,trigger_type,status,category_mode,category_name,magnet_source_ids)
 SELECT $1,$2,'','magnet_refresh',count(*),CASE WHEN $4='history' THEN 'history' ELSE 'manual' END,'queued','auto','自动分类',array_agg(id ORDER BY id)
 FROM (SELECT id FROM item_sources WHERE origin=$3 AND ($4='all' OR ($4='selected' AND item_id=ANY($5)) OR
 ($4='missing' AND magnet_metadata_version<1) OR ($4='failed' AND magnet_failed)
 OR ($4='history' AND run_id IS NULL AND magnet_metadata_version<1 AND NOT magnet_failed))
 ORDER BY id LIMIT CASE WHEN $4='history' THEN 200 END) AS batch HAVING count(*)>0
 ON CONFLICT DO NOTHING RETURNING id`, "磁力 · "+label, key, origin, scope, pq.Array(ids)).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, errors.New("没有符合条件的资料，或已有磁力检查任务正在执行")
	}
	return id, err
}

type MagnetTarget struct {
	ID, ItemID        int64
	Primary           bool
	Path, URL, Number string
}

func (s Store) MagnetTargets(ctx context.Context, run int64) ([]MagnetTarget, error) {
	rows, e := s.QueryContext(ctx, `SELECT s.id,s.item_id,i.path=s.path AND i.origin=s.origin,s.path,s.url,i.normalized_number
 FROM collection_runs r CROSS JOIN LATERAL unnest(r.magnet_source_ids) AS x(sid)
 JOIN item_sources s ON s.id=x.sid JOIN items i ON i.id=s.item_id WHERE r.id=$1 ORDER BY s.id`, run)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var targets []MagnetTarget
	for rows.Next() {
		var t MagnetTarget
		if e = rows.Scan(&t.ID, &t.ItemID, &t.Primary, &t.Path, &t.URL, &t.Number); e != nil {
			return nil, e
		}
		targets = append(targets, t)
	}
	return targets, rows.Err()
}

func (s Store) MagnetFailed(ctx context.Context, origin, path string) error {
	_, e := s.ExecContext(ctx, "UPDATE item_sources SET magnet_failed=true WHERE origin=$1 AND path=$2", origin, path)
	return e
}
