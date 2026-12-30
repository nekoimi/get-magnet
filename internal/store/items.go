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
	err := s.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM item_sources WHERE origin=$1 AND path=$2 AND path <> '')", origin, path).Scan(&found)
	return found, err
}

type SaveResult struct {
	Added, Updated bool
	Category       string
	Upgraded       bool
	Links          int
}

func (s Store) Save(ctx context.Context, it model.Item, runID int64) (bool, error) {
	res, e := s.Ingest(ctx, it, runID)
	return res.Added, e
}

func (s Store) Ingest(ctx context.Context, it model.Item, runID int64) (SaveResult, error) {
	var result SaveResult
	u, err := url.Parse(it.URL)
	if it.RawNumber == "" {
		it.RawNumber = it.Number
	}
	it.Number = model.NormalizeNumber(it.RawNumber)
	it.Title = strings.TrimSpace(it.Title)
	it.Links = model.UniqueLinks(it.Links)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || model.Path(u) == "" || it.Number == "" || it.Title == "" || it.Origin == "" || len(it.Links) == 0 {
		return result, model.ErrInvalid
	}
	if it.Created.IsZero() {
		it.Created = time.Now()
	}
	if it.Path == "" {
		it.Path = model.Path(u)
	}
	pending := len(it.ActorRefs) == 0
	var names []string
	for _, ref := range it.ActorRefs {
		names = append(names, ref.Name)
		if ref.ExternalID == "" {
			pending = true
		}
	}
	cast := strings.Join(names, ", ")
	tx, e := s.BeginTx(ctx, nil)
	if e != nil {
		return result, e
	}
	defer tx.Rollback()
	// The unique number serializes simultaneous observations from different sources.
	e = tx.QueryRowContext(ctx, `INSERT INTO items(origin,path,source_url,number,normalized_number,title,actors,created_at,run_id,category_id,task_id,actors_pending)
 VALUES($1,$2,$3,$4,$4,$5,$6,$7,NULLIF($8::bigint,0),coalesce(nullif($9::bigint,0),(SELECT id FROM categories WHERE is_system)),nullif($10::bigint,0),$11)
 ON CONFLICT(normalized_number) DO NOTHING RETURNING id`, it.Origin, it.Path, it.URL, it.Number, it.Title, cast, it.Created, runID, it.CategoryID, it.TaskID, pending).Scan(&it.ID)
	added := e == nil
	var locked bool
	if e == sql.ErrNoRows {
		e = tx.QueryRowContext(ctx, "SELECT id,cast_locked FROM items WHERE normalized_number=$1 FOR UPDATE", it.Number).Scan(&it.ID, &locked)
	}
	if e != nil {
		return result, e
	}
	var sourceID int64
	e = tx.QueryRowContext(ctx, `INSERT INTO item_sources(item_id,origin,path,url,number,title,task_id,run_id,collected_at,complete_cast,original_cast)
 VALUES($1,$2,$3,$4,$5,$6,nullif($7::bigint,0),nullif($8::bigint,0),$9,$10,$11)
 ON CONFLICT DO NOTHING RETURNING id`, it.ID, it.Origin, it.Path, it.URL, it.RawNumber, it.Title, it.TaskID, runID, it.Created, it.CompleteCast && !pending && len(it.ActorRefs) == 1, cast).Scan(&sourceID)
	newSource := e == nil
	if e == sql.ErrNoRows {
		var existing int64
		if e = tx.QueryRowContext(ctx, "SELECT id,item_id FROM item_sources WHERE origin=$1 AND path=$2", it.Origin, it.Path).Scan(&sourceID, &existing); e != nil {
			return result, e
		}
		if existing != it.ID {
			return result, ErrConflict
		}
		if !it.MagnetsChecked && it.SeriesRefs == nil {
			return result, nil
		}
	} else if e != nil {
		return result, e
	}
	if it.RefreshSourceID != 0 && (newSource || it.RefreshSourceID != sourceID) {
		return result, ErrConflict
	}
	var saved SaveResult
	saved.Added = added
	saved.Updated = !added && newSource
	seriesChanged, e := saveSeries(ctx, tx, sourceID, it.SourceKey, it.SeriesRefs)
	if e != nil {
		return result, e
	}
	if seriesChanged && added && runID > 0 {
		if e = notifySeries(ctx, tx, it.ID, sourceID); e != nil {
			return result, e
		}
	}
	if seriesChanged && !added {
		saved.Updated = true
	}
	if newSource || it.MagnetsChecked {
		if e = saveMagnets(ctx, tx, it, sourceID, &saved); e != nil {
			return result, e
		}
	}
	if len(it.CoverURLs) > 0 {
		if _, e = tx.ExecContext(ctx, "UPDATE item_sources SET cover_urls=$2 WHERE id=$1", sourceID, pq.Array(it.CoverURLs)); e != nil {
			return result, e
		}
	}
	if newSource {
		if e = saveCast(ctx, tx, it, nil, added && runID > 0, sourceID, locked); e != nil {
			return result, e
		}
	}
	if it.Metadata != nil && it.Origin == "JavDB" {
		changed, err := observeFilm(ctx, tx, it.ID, it.Number, it.FilmSource(), false)
		if err != nil {
			return result, err
		}
		saved.Updated = saved.Updated || (!added && changed)
	}
	if !added {
		if _, e = tx.ExecContext(ctx, "UPDATE items SET updated_at=now() WHERE id=$1", it.ID); e != nil {
			return result, e
		}
	}
	if e = tx.Commit(); e != nil {
		return result, e
	}
	return saved, nil
}

// SetBookmark keeps the original time on retries and when undoing a removal.
func (s Store) SetBookmark(ctx context.Context, id int64, on bool, restore *time.Time) (*time.Time, error) {
	var at *time.Time
	err := s.QueryRowContext(ctx, `UPDATE items SET bookmarked_at =
 CASE WHEN $2 THEN coalesce(bookmarked_at, $3::timestamptz, now()) END
 WHERE id=$1 RETURNING bookmarked_at`, id, on, restore).Scan(&at)
	return at, err
}

// Match the visible actor after a merge. IN counts each film once even
// when several favorites are credited, independently of unread state.
const hasFavoriteActor = `items.id IN (
 SELECT v.item_id FROM visible_credits v JOIN actors a ON a.id=v.actor_id WHERE a.favorite
)`

type Filter struct {
	SeriesUnread   bool    `json:"series_unread"`
	FavoriteSeries bool    `json:"favorite_series"`
	SeriesID       int64   `json:"series_id"`
	Bookmarked     bool    `json:"bookmarked"`
	FavoriteActor  bool    `json:"favorite_actor"`
	Unread         bool    `json:"unread"`
	ActorID        int64   `json:"actor_id"`
	CategoryID     int64   `json:"category_id"`
	TaskID         int64   `json:"task_id"`
	Source         string  `json:"source"`
	Q              string  `json:"q"`
	From           string  `json:"from"`
	Until          string  `json:"until"`
	ReleaseFrom    string  `json:"release_from"`
	ReleaseUntil   string  `json:"release_until"`
	Sort           string  `json:"sort"`
	Run            int64   `json:"run"`
	IDs            []int64 `json:"ids"`
}

func (f Filter) Where() (string, []any, error) {
	where, args, err := f.baseWhere()
	if err != nil {
		return "", nil, err
	}
	return f.viewWhere(where), args, nil
}

func (f Filter) viewWhere(base string) string {
	if f.Bookmarked {
		return base + " AND bookmarked_at IS NOT NULL"
	}
	return base
}

func (f Filter) baseWhere() (string, []any, error) {
	w := " WHERE true"
	var args []any
	add := func(clause string, arg any) { args = append(args, arg); w += " AND " + fmt.Sprintf(clause, len(args)) }
	if q := strings.TrimSpace(f.Q); q != "" {
		args = append(args, model.NormalizeNumber(q))
		key := len(args)
		args = append(args, q)
		w += fmt.Sprintf(` AND (strpos(lower(normalized_number),lower($%[1]d))>0
 OR strpos(lower(number||' '||title),lower($%[2]d))>0
 OR EXISTS(SELECT FROM item_metadata m WHERE m.item_id=items.id AND strpos(lower(m.title_zh),lower($%[2]d))>0)
 OR EXISTS(SELECT 1 FROM item_sources s WHERE s.item_id=items.id AND strpos(lower(s.title||' '||s.number),lower($%[2]d))>0)
 OR EXISTS(SELECT 1 FROM visible_series vs JOIN series g ON g.id=vs.series_id WHERE vs.item_id=items.id AND `+strings.ReplaceAll(seriesMatches, "$1", "$%[2]d")+`)
 OR EXISTS(SELECT 1 FROM visible_credits ia JOIN visible_names n ON n.actor_id=ia.actor_id WHERE ia.item_id=items.id AND strpos(n.normalized_name,actor_key($%[2]d))>0))`, key, len(args))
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
	if f.Sort != "" && f.Sort != "release_desc" && f.Sort != "release_asc" {
		return "", nil, errors.New("影片排序方式无效")
	}
	// Release dates are calendar days. All callers of Where (including jobs) query items directly.
	if f.ReleaseFrom != "" || f.ReleaseUntil != "" {
		if f.ReleaseUntil != "" && f.ReleaseFrom > f.ReleaseUntil {
			return "", nil, errors.New("发行日期范围无效")
		}
		w += " AND EXISTS (SELECT FROM item_metadata m WHERE m.item_id=items.id"
		for i, v := range []string{f.ReleaseFrom, f.ReleaseUntil} {
			if v == "" {
				continue
			}
			if d, err := time.Parse(time.DateOnly, v); err != nil || d.Year() < 1 {
				return "", nil, errors.New("发行日期格式无效")
			}
			if i == 0 {
				add("m.release_date >= $%d::date", v)
			} else {
				add("m.release_date <= $%d::date", v)
			}
		}
		w += ")"
	}
	if f.FavoriteActor {
		w += " AND " + hasFavoriteActor
	}
	if f.FavoriteSeries {
		w += ` AND items.id IN (SELECT vs.item_id FROM visible_series vs
 JOIN series g ON g.id=vs.series_id WHERE g.favorited_at IS NOT NULL)`
	}
	if f.SeriesUnread {
		if f.SeriesID <= 0 {
			return "", nil, errors.New("请选择要查看未读资料的系列")
		}
		add("EXISTS(SELECT 1 FROM series_unread u WHERE u.item_id=items.id AND u.series_id=$%d)", f.SeriesID)
	} else if f.SeriesID > 0 {
		add("EXISTS(SELECT 1 FROM visible_series vs WHERE vs.item_id=items.id AND vs.series_id=$%d)", f.SeriesID)
	}
	if f.ActorID > 0 {
		condition := "EXISTS(SELECT 1 FROM visible_credits ia WHERE ia.item_id=items.id AND ia.actor_id=$%d"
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
		add("EXISTS(SELECT 1 FROM item_sources src WHERE src.item_id=items.id AND src.origin=$%d)", f.Source)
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
	counts, err := s.ItemsWithCounts(ctx, f, limit, offset, visit)
	return counts.Total, err
}

type ItemCounts struct {
	AllTotal          int
	BookmarkedTotal   int
	HasBookmarks      bool
	Total             int
	FavoriteTotal     int
	HasFavoriteSeries bool
	HasFavorites      bool
}

func (s Store) ItemsWithCounts(ctx context.Context, f Filter, limit, offset int, visit func(model.Item) error) (ItemCounts, error) {
	var counts ItemCounts
	base, args, err := f.baseWhere()
	if err != nil {
		return counts, err
	}
	query := `SELECT id,origin,number,title,coalesce(md.title_zh,''),coalesce(to_char(md.release_date,'YYYY-MM-DD'),''), ` + coverVersion + `, items.pinned_image IS NOT NULL,
 COALESCE((SELECT json_agg(json_build_object('id',a.id,'name',a.name,'favorite',a.favorite,'avatar_version',` + avatarVersion + `) ORDER BY ia.position,a.id)
 FROM visible_credits ia JOIN actors a ON a.id=ia.actor_id WHERE ia.item_id=items.id),'[]'),source_url,
 ARRAY(SELECT url FROM item_links l WHERE l.item_id=items.id ORDER BY l.ltx DESC,l.magnet_rank,l.id),
 (SELECT json_agg(json_build_object('origin',s.origin,'name',l.name,'size',l.size_label,'ltx',l.ltx,'hd',l.magnet_rank<40 AND l.hd,'subtitle',l.magnet_rank<40 AND l.subtitle) ORDER BY l.ltx DESC,l.magnet_rank,l.id)
 FROM item_links l JOIN item_sources s ON s.id=l.source_id WHERE l.item_id=items.id),
 (SELECT json_agg(json_build_object('origin',s.origin,'title',s.title,'number',s.number,'url',s.url,'created',s.collected_at,
 'task',coalesce(r.task_name,''),'run_id',coalesce(s.run_id,0),
 'cast',coalesce((SELECT array_agg(c.name ORDER BY c.position) FROM item_source_actors c WHERE c.source_id=s.id),string_to_array(s.original_cast,', '))) ORDER BY s.collected_at,s.id)
 FROM item_sources s LEFT JOIN collection_runs r ON r.id=s.run_id WHERE s.item_id=items.id),
 series_locked,COALESCE((SELECT json_agg(json_build_object('id',g.id,'name',g.name,'favorited_at',g.favorited_at) ORDER BY g.id)
 FROM visible_series vs JOIN series g ON g.id=vs.series_id WHERE vs.item_id=items.id),'[]'),
 created_at,bookmarked_at,category_locked,(SELECT max(last_checked_at) FROM item_sources WHERE item_id=items.id),category_id,
 (SELECT name FROM categories WHERE id=items.category_id),coalesce(task_id,0),
 coalesce((SELECT task_name FROM collection_runs WHERE id=items.run_id),''),coalesce(run_id,0) FROM items LEFT JOIN item_metadata md ON md.item_id=items.id` + f.viewWhere(base)
	query += " ORDER BY "
	switch f.Sort {
	case "release_desc":
		query += "md.release_date DESC NULLS LAST,"
	case "release_asc":
		query += "md.release_date ASC NULLS LAST,"
	}
	if f.Bookmarked {
		query += "bookmarked_at DESC,id DESC"
	} else {
		query += "created_at DESC,id DESC"
	}
	if limit > 0 {
		// Both tabs include every other filter. The actor toggle counts films in the active tab.
		favoriteCount := "count(*)"
		if f.Bookmarked {
			favoriteCount = "count(bookmarked_at)"
		}
		if !f.FavoriteActor {
			favoriteCount += " FILTER (WHERE " + hasFavoriteActor + ")"
		}
		countQuery := `SELECT count(*),count(bookmarked_at),` + favoriteCount + `,
 EXISTS (SELECT 1 FROM actors WHERE favorite AND merged_into IS NULL),
 EXISTS (SELECT 1 FROM series WHERE favorited_at IS NOT NULL),
 EXISTS (SELECT 1 FROM items WHERE bookmarked_at IS NOT NULL)
 FROM items` + base
		if err = s.QueryRowContext(ctx, countQuery, args...).Scan(
			&counts.AllTotal, &counts.BookmarkedTotal, &counts.FavoriteTotal, &counts.HasFavorites, &counts.HasFavoriteSeries, &counts.HasBookmarks,
		); err != nil {
			return counts, err
		}
		counts.Total = counts.AllTotal
		if f.Bookmarked {
			counts.Total = counts.BookmarkedTotal
		}
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)
	}
	rows, err := s.QueryContext(ctx, query, args...)
	if err != nil {
		return counts, err
	}
	defer rows.Close()
	for rows.Next() {
		var it model.Item
		var cast, links, sources, groups []byte
		if err = rows.Scan(&it.ID, &it.Origin, &it.Number, &it.Title, &it.TitleZH, &it.ReleaseDate, &it.CoverVersion, &it.CoverLocked, &cast, &it.URL, pq.Array(&it.Links), &links, &sources, &it.SeriesLocked, &groups, &it.Created, &it.BookmarkedAt, &it.CategoryLocked, &it.LastChecked, &it.CategoryID, &it.CategoryName, &it.TaskID, &it.TaskName, &it.RunID); err != nil {
			return counts, err
		}
		if err = json.Unmarshal(groups, &it.Series); err != nil {
			return counts, err
		}
		if err = json.Unmarshal(cast, &it.Actors); err != nil {
			return counts, err
		}
		if e := json.Unmarshal(links, &it.LinkInfo); e != nil {
			return counts, e
		}
		if e := json.Unmarshal(sources, &it.Sources); e != nil {
			return counts, e
		}
		if err = visit(it); err != nil {
			return counts, err
		}
	}
	return counts, rows.Err()
}
