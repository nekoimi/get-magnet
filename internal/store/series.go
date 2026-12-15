package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

// Only site identities create automatic associations. Retain earlier evidence
// when later pages omit a series, and never override a manual selection.
func saveSeries(ctx context.Context, tx *sql.Tx, sourceID int64, key string, refs []model.SeriesRef) (bool, error) {
	if refs == nil {
		return false, nil
	}
	if len(refs) > 0 {
		// Serialize first observations to avoid orphan records when two films share a series.
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(72840503)"); err != nil {
			return false, err
		}
	}
	changed := false
	for _, ref := range refs {
		if key == "" || ref.ExternalID == "" || ref.Name == "" || ref.URL == "" {
			return false, model.ErrInvalid
		}
		var sid int64
		err := tx.QueryRowContext(ctx, "SELECT id FROM series_sources WHERE source=$1 AND external_id=$2", key, ref.ExternalID).Scan(&sid)
		if err == sql.ErrNoRows {
			err = tx.QueryRowContext(ctx, `WITH created AS (INSERT INTO series(name,studio) VALUES($1,$2) RETURNING id)
 INSERT INTO series_sources(series_id,source,external_id,name,url) SELECT id,$3,$4,$1,$5 FROM created RETURNING id`, ref.Name, ref.Studio, key, ref.ExternalID, ref.URL).Scan(&sid)
		} else if err == nil {
			_, err = tx.ExecContext(ctx, "UPDATE series_sources SET name=$2,url=$3 WHERE id=$1 AND (name,url) IS DISTINCT FROM ($2,$3)", sid, ref.Name, ref.URL)
		}
		if err != nil {
			return false, err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO item_source_series(source_id,series_source_id,original_name)
 VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, sourceID, sid, ref.Name)
		if err != nil {
			return false, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return false, err
		}
		changed = changed || n > 0
	}
	_, err := tx.ExecContext(ctx, "UPDATE item_sources SET series_checked_at=now() WHERE id=$1", sourceID)
	return changed, err
}

// Lock followed rows until commit so a concurrent unfavorite also clears
// reminders created by this ingestion. Imports and later observations skip this.
func notifySeries(ctx context.Context, tx *sql.Tx, itemID, sourceID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO series_unread(series_id,item_id)
 SELECT g.id,$1 FROM series g WHERE g.favorited_at IS NOT NULL AND g.id IN (
 SELECT r.series_id FROM item_source_series x JOIN series_sources r ON r.id=x.series_source_id
 WHERE x.source_id=$2) ORDER BY g.id FOR SHARE OF g`, itemID, sourceID)
	return err
}

func (s Store) SetSeries(ctx context.Context, itemID int64, ids []int64, auto bool) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, "UPDATE items SET series_locked=$2 WHERE id=$1 RETURNING id", itemID, !auto).Scan(&itemID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM item_series WHERE item_id=$1", itemID); err != nil {
		return err
	}
	if !auto && len(ids) > 0 {
		res, err := tx.ExecContext(ctx, "INSERT INTO item_series(item_id,series_id) SELECT $1,id FROM series WHERE id=ANY($2)", itemID, pq.Array(ids))
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != int64(len(ids)) {
			return sql.ErrNoRows
		}
	}
	// Keep reminders only for memberships still visible after the edit.
	if _, err = tx.ExecContext(ctx, `DELETE FROM series_unread u WHERE item_id=$1 AND NOT EXISTS(
 SELECT 1 FROM visible_series v WHERE v.item_id=$1 AND v.series_id=u.series_id)`, itemID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s Store) SaveSeries(ctx context.Context, v model.Series) (int64, error) {
	q := `INSERT INTO series(name,aliases,studio) VALUES($1,$2,$3) RETURNING id`
	args := []any{v.Name, pq.Array(v.Aliases), v.Studio}
	if v.ID > 0 {
		q = `UPDATE series SET name=$1,aliases=$2,studio=$3 WHERE id=$4 RETURNING id`
		args = append(args, v.ID)
	}
	var id int64
	err := s.QueryRowContext(ctx, q, args...).Scan(&id)
	return id, err
}

const seriesMatches = `(strpos(lower(g.name||' '||g.studio||' '||array_to_string(g.aliases,' ')),lower($1))>0
 OR EXISTS(SELECT 1 FROM series_sources ss WHERE ss.series_id=g.id AND strpos(lower(ss.name),lower($1))>0))`

func (s Store) SetSeriesFavorite(ctx context.Context, id int64, favorite bool) (*time.Time, error) {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var at *time.Time
	err = tx.QueryRowContext(ctx, `UPDATE series SET favorited_at =
 CASE WHEN $2 THEN coalesce(favorited_at, now()) END
 WHERE id=$1 RETURNING favorited_at`, id, favorite).Scan(&at)
	if err != nil {
		return nil, err
	}
	if !favorite {
		if _, err = tx.ExecContext(ctx, "DELETE FROM series_unread WHERE series_id=$1", id); err != nil {
			return nil, err
		}
	}
	return at, tx.Commit()
}

func (s Store) ReadSeriesUpdates(ctx context.Context, id, through int64) error {
	_, err := s.ExecContext(ctx, "DELETE FROM series_unread WHERE series_id=$1 AND item_id<=$2", id, through)
	return err
}

func (s Store) SeriesUpdates(ctx context.Context) (int, error) {
	var count int
	err := s.QueryRowContext(ctx, "SELECT count(DISTINCT series_id) FROM series_unread").Scan(&count)
	return count, err
}

type SeriesFilter struct {
	Unread        bool
	ID            int64
	Q             string
	Favorite      bool
	Limit, Offset int
}

type SeriesPage struct {
	UnreadTotal   int            `json:"unread_total"`
	Series        []model.Series `json:"series"`
	Total         int            `json:"total"`
	AllTotal      int            `json:"all_total"`
	FavoriteTotal int            `json:"favorite_total"`
}

func (s Store) Series(ctx context.Context, f SeriesFilter) (SeriesPage, error) {
	where := ` FROM series g WHERE ($2::bigint=0 OR g.id=$2) AND ($1='' OR ` + seriesMatches + `)`
	query := strings.TrimSpace(f.Q)
	page := SeriesPage{Series: []model.Series{}}
	const hasUpdates = "g.id IN (SELECT series_id FROM series_unread)"
	if err := s.QueryRowContext(ctx, "SELECT count(*),count(g.favorited_at),count(*) FILTER (WHERE "+hasUpdates+")"+where, query, f.ID).Scan(&page.AllTotal, &page.FavoriteTotal, &page.UnreadTotal); err != nil {
		return page, err
	}
	page.Total = page.AllTotal
	order := "id DESC"
	if f.Favorite {
		where += " AND g.favorited_at IS NOT NULL"
		order = "favorited_at DESC,id DESC"
		page.Total = page.FavoriteTotal
	}
	if f.Unread {
		where += " AND " + hasUpdates
		order = "last_unread_id DESC,id DESC"
		page.Total = page.UnreadTotal
	}
	rows, err := s.QueryContext(ctx, `WITH page AS (SELECT g.*,
 (SELECT max(item_id) FROM series_unread WHERE series_id=g.id) AS last_unread_id`+where+` ORDER BY `+order+` LIMIT $3 OFFSET $4)
 SELECT p.id,p.name,p.aliases,p.studio,p.favorited_at,
 coalesce((SELECT json_agg(json_build_object('source',s.source,'external_id',s.external_id,'name',s.name,'url',s.url) ORDER BY s.id)
 FROM series_sources s WHERE s.series_id=p.id),'[]'),
 count(i.id),count(i.bookmarked_at),count(u.item_id),coalesce(p.last_unread_id,0) AS last_unread_id
 FROM page p LEFT JOIN visible_series v ON p.id=v.series_id LEFT JOIN items i ON v.item_id=i.id
 LEFT JOIN series_unread u ON u.series_id=p.id AND u.item_id=i.id
 GROUP BY p.id,p.name,p.aliases,p.studio,p.favorited_at,p.last_unread_id ORDER BY `+order, query, f.ID, f.Limit, f.Offset)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var g model.Series
		var sources []byte
		if err = rows.Scan(&g.ID, &g.Name, pq.Array(&g.Aliases), &g.Studio, &g.FavoritedAt, &sources, &g.Count, &g.Bookmarked, &g.Unread, &g.LastUnreadID); err != nil {
			return page, err
		}
		if err = json.Unmarshal(sources, &g.Sources); err != nil {
			return page, err
		}
		page.Series = append(page.Series, g)
	}
	return page, rows.Err()
}

const pendingSeries = ` FROM item_sources s JOIN items i ON i.id=s.item_id
 WHERE s.origin=$1 AND s.series_checked_at IS NULL AND NOT i.series_locked`

func (s Store) SeriesPending(ctx context.Context, origin string) (int, error) {
	var n int
	err := s.QueryRowContext(ctx, "SELECT count(*)"+pendingSeries, origin).Scan(&n)
	return n, err
}

func (s Store) EnqueueSeries(ctx context.Context, key, origin string) (int64, bool, error) {
	var id int64
	err := s.QueryRowContext(ctx, `INSERT INTO collection_runs(task_name,source,entry,kind,max_pages,trigger_type,status)
 SELECT '补全系列 · '||$1,$2,'','series_backfill',count(*),'manual','queued'`+pendingSeries+` HAVING count(*)>0
 ON CONFLICT DO NOTHING RETURNING id`, origin, key).Scan(&id)
	if err != sql.ErrNoRows {
		return id, err == nil, err
	}
	err = s.QueryRowContext(ctx, "SELECT id FROM collection_runs WHERE kind='series_backfill' AND source=$1 AND "+active, key).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return id, false, err
}

type SeriesTarget struct {
	SourceID, ItemID int64
	URL, Number      string
}

func (s Store) NextSeries(ctx context.Context, origin string, after int64) (SeriesTarget, error) {
	var t SeriesTarget
	err := s.QueryRowContext(ctx, `SELECT s.id,s.item_id,s.url,i.normalized_number`+pendingSeries+` AND s.id>$2 ORDER BY s.id LIMIT 1`, origin, after).Scan(&t.SourceID, &t.ItemID, &t.URL, &t.Number)
	return t, err
}

func (s Store) BackfillSeries(ctx context.Context, t SeriesTarget, key string, refs []model.SeriesRef) (bool, error) {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var locked bool
	err = tx.QueryRowContext(ctx, `SELECT i.series_locked OR s.series_checked_at IS NOT NULL
 FROM items i JOIN item_sources s ON s.item_id=i.id WHERE i.id=$1 AND s.id=$2 AND i.normalized_number=$3 AND s.url=$4
 FOR UPDATE OF i,s`, t.ItemID, t.SourceID, t.Number, t.URL).Scan(&locked)
	if err != nil || locked {
		return false, err
	}
	changed, err := saveSeries(ctx, tx, t.SourceID, key, refs)
	if err != nil {
		return false, err
	}
	return changed, tx.Commit()
}
