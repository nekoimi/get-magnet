package legacy

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

// Verify against the source snapshot, never a prior report or just totals.
func (p *plan) verify(ctx context.Context, tx *sql.Tx) error {
	admins, err := readAdmins(ctx, tx)
	if err != nil {
		return err
	}
	if !slices.Equal(admins, p.admins) {
		return errors.New("管理员核对失败")
	}
	rows, err := tx.QueryContext(ctx, `SELECT i.id,i.normalized_number,i.number,i.title,i.created_at,i.updated_at,i.path,i.source_url,
 i.origin='JavDB' AND c.is_system AND NOT i.category_locked AND i.task_id IS NULL AND i.run_id IS NULL,
 ARRAY(SELECT a.name FROM item_actors ia JOIN actors a ON a.id=ia.actor_id WHERE ia.item_id=i.id ORDER BY ia.position),
 ARRAY(SELECT l.info_hash FROM item_links l WHERE l.item_id=i.id ORDER BY l.magnet_rank,l.id),
 ARRAY(SELECT l.url FROM item_links l WHERE l.item_id=i.id ORDER BY l.magnet_rank,l.id)
 FROM items i JOIN categories c ON c.id=i.category_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var key, num, title, path, url string
		var created, updated time.Time
		var ok bool
		var actors, hashes, links []string
		if err = rows.Scan(&id, &key, &num, &title, &created, &updated, &path, &url, &ok, pq.Array(&actors), pq.Array(&hashes), pq.Array(&links)); err != nil {
			return err
		}
		f := p.films[key]
		if f == nil {
			return fmt.Errorf("目标库含非本次迁移的影片 id=%d", id)
		}
		if !ok || f.Number != num || f.Path != path || f.URL != url || f.Title != title || !f.Created.Equal(created) || !f.Updated.Equal(updated) || !slices.Equal(f.Actors, actors) {
			return fmt.Errorf("旧 id=%d 影片、分类、时间或演员不符", f.ID)
		}
		if len(hashes) != len(f.Links) || len(links) != len(hashes) || len(links) == 0 || links[0] != f.Links[0] {
			return fmt.Errorf("旧 id=%d 磁力数量或优选不符", f.ID)
		}
		for i, hash := range hashes {
			if hash != model.LinkHash(links[i]) || !slices.Contains(f.Links, links[i]) {
				return fmt.Errorf("旧 id=%d 磁力内容不符", f.ID)
			}
		}
		f.itemID = id
		p.Verified++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if p.Verified != p.Items {
		return fmt.Errorf("影片核对失败，预期 %d，实际 %d", p.Items, p.Verified)
	}
	rows, err = tx.QueryContext(ctx, `SELECT s.item_id,s.id,s.origin,s.path,s.number,s.url,s.title,s.collected_at,
 ARRAY(SELECT l.url FROM item_links l WHERE l.item_id=s.item_id AND l.source_id=s.id ORDER BY l.id),
 ARRAY(SELECT a.name FROM item_source_actors a WHERE a.source_id=s.id ORDER BY a.position)
 FROM item_sources s`)
	if err != nil {
		return err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var id, sid int64
		var origin, path, num, url, title string
		var created time.Time
		var names, links []string
		if err = rows.Scan(&id, &sid, &origin, &path, &num, &url, &title, &created, pq.Array(&links), pq.Array(&names)); err != nil {
			return err
		}
		e := p.sources[path]
		if e == nil || origin != "JavDB" || e.Raw != num || e.Title != title || e.URL != url || !e.Created.Equal(created) || !slices.Equal(e.Links, links) || !slices.Equal(e.Actors, names) || p.films[e.Number].itemID != id {
			return fmt.Errorf("目标来源 id=%d 与旧库不符", sid)
		}
		e.itemID = id
		e.sourceID = sid
		n++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if n != p.Sources {
		return fmt.Errorf("来源核对失败，预期 %d，实际 %d", p.Sources, n)
	}
	return nil
}
