package api

import (
	"encoding/csv"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/pkg/request"
	"github.com/nekoimi/get-magnet/internal/pkg/respond"
	"github.com/nekoimi/get-magnet/internal/store"
)

func (h handler) normalize(f *store.Filter) {
	if src, e := h.Runner.Sources.Get(f.Source); e == nil {
		f.Source = src.Info().Name
	}
}

func (h handler) items(api *mux.Router) {
	db := h.db
	api.HandleFunc("/items/magnets", func(w http.ResponseWriter, r *http.Request) {
		if !h.configured {
			http.Error(w, "请先配置远程浏览器", 400)
			return
		}
		var req struct {
			Source string  `json:"source"`
			Scope  string  `json:"scope"`
			IDs    []int64 `json:"ids"`
		}
		if !parse(w, r, &req) {
			return
		}
		n, e := h.Runner.EnqueueMagnets(r.Context(), req.Source, req.Scope, req.IDs)
		result(w, n, e)
	}).Methods("POST")
	api.HandleFunc("/items/auto-category", func(w http.ResponseWriter, r *http.Request) {
		var f store.Filter
		if !parse(w, r, &f) {
			return
		}
		if len(f.IDs) == 0 || len(f.IDs) > 100 {
			http.Error(w, "请选择本页资料", 400)
			return
		}
		n, e := db.UnlockCategory(r.Context(), f.IDs)
		result(w, n, e)
	}).Methods("POST")
	api.HandleFunc("/items/move", func(w http.ResponseWriter, r *http.Request) {
		var f store.Filter
		if !parse(w, r, &f) {
			return
		}
		if len(f.IDs) == 0 || len(f.IDs) > 100 || f.CategoryID <= 0 {
			http.Error(w, "请选择本页资料和目标分类", 400)
			return
		}
		n, e := db.MoveItems(r.Context(), f.IDs, f.CategoryID)
		result(w, n, e)
	}).Methods("POST")
	api.HandleFunc("/items", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		size, offset := pagination(r)
		f := store.Filter{
			Bookmarked:     q.Get("bookmarked") == "1" || q.Get("bookmarked") == "true",
			FavoriteActor:  q.Get("favorite_actor") == "1" || q.Get("favorite_actor") == "true",
			Unread:         q.Get("unread") == "1" || q.Get("unread") == "true",
			SeriesID:       number(q.Get("series_id")),
			SeriesUnread:   q.Get("series_unread") == "1" || q.Get("series_unread") == "true",
			FavoriteSeries: q.Get("favorite_series") == "1" || q.Get("favorite_series") == "true",
			ActorID:        number(q.Get("actor_id")),
			Q:              q.Get("q"),
			From:           q.Get("from"),
			Until:          q.Get("until"),
			ReleaseFrom:    q.Get("release_from"),
			ReleaseUntil:   q.Get("release_until"),
			Sort:           q.Get("sort"),
			Run:            number(q.Get("run")),
			TaskID:         number(q.Get("task_id")),
			CategoryID:     number(q.Get("category_id")),
			Source:         q.Get("source"),
		}
		h.normalize(&f)
		if _, _, err := f.Where(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		items := []model.Item{}
		counts, err := db.ItemsWithCounts(r.Context(), f, size, offset, func(it model.Item) error { items = append(items, it); return nil })
		if err != nil {
			fail(w, err)
			return
		}
		respond.Ok(w, map[string]any{
			"items": items, "total": counts.Total, "all_total": counts.AllTotal,
			"has_favorite_series": counts.HasFavoriteSeries,
			"bookmarked_total":    counts.BookmarkedTotal, "has_bookmarks": counts.HasBookmarks,
			"favorite_total": counts.FavoriteTotal, "has_favorites": counts.HasFavorites,
		})
	}).Methods("GET")
	api.HandleFunc("/items/{id:[1-9][0-9]*}/bookmark", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Bookmarked *bool      `json:"bookmarked"`
			RestoreAt  *time.Time `json:"restore_at"`
		}
		if !parse(w, r, &req) {
			return
		}
		if req.Bookmarked == nil || (req.RestoreAt != nil && (!*req.Bookmarked || req.RestoreAt.IsZero() || req.RestoreAt.After(time.Now()))) {
			http.Error(w, "影片收藏参数无效", http.StatusBadRequest)
			return
		}
		at, err := db.SetBookmark(r.Context(), id(r), *req.Bookmarked, req.RestoreAt)
		result(w, map[string]any{"bookmarked_at": at}, err)
	}).Methods("PATCH")
	api.HandleFunc("/items/{id:[1-9][0-9]*}", func(w http.ResponseWriter, r *http.Request) {
		var result model.Item
		_, err := db.Items(r.Context(), store.Filter{IDs: []int64{id(r)}}, 0, 0, func(it model.Item) error { result = it; return nil })
		if err != nil {
			fail(w, err)
			return
		}
		if result.ID == 0 {
			http.NotFound(w, r)
			return
		}
		respond.Ok(w, result)
	}).Methods("GET")
	api.HandleFunc("/items/export", h.export()).Methods("POST")
}

func safeCSV(s string) string {
	v := strings.TrimSpace(s)
	if len(v) > 0 && strings.ContainsAny(v[:1], "=+-@") {
		return "'" + s
	}
	return s
}

func (h handler) export() http.HandlerFunc {
	db := h.db
	return func(w http.ResponseWriter, r *http.Request) {
		var f struct {
			store.Filter
			Format string `json:"format"`
		}
		if request.Parse(r, &f) != nil || (f.Format != "csv" && f.Format != "txt") || len(f.IDs) > 100 {
			http.Error(w, "导出参数无效", 400)
			return
		}
		h.normalize(&f.Filter)
		if _, _, err := f.Where(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename=get-magnet."+f.Format)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		cw := csv.NewWriter(w)
		cw.UseCRLF = true
		started := false
		if f.Format == "csv" {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		}
		_, err := db.Items(r.Context(), f.Filter, 0, 0, func(it model.Item) error {
			if f.Format == "txt" {
				started = true
				_, err := io.WriteString(w, it.Links[0]+"\r\n")
				return err
			}
			if !started {
				started = true
				if _, err := io.WriteString(w, "\ufeff"); err != nil {
					return err
				}
				if err := cw.Write([]string{"编号", "标题", "演员", "来源", "分类", "首次采集任务", "来源地址", "采集时间", "优选链接", "全部链接", "系列", "发行日期"}); err != nil {
					return err
				}
			}
			var origins, urls, series []string
			for _, g := range it.Series {
				series = append(series, g.Name)
			}
			for _, src := range it.Sources {
				origins = append(origins, src.Origin)
				urls = append(urls, src.URL)
			}
			return cw.Write([]string{safeCSV(it.Number), safeCSV(it.Title), safeCSV(it.ActorNames()), safeCSV(strings.Join(origins, " | ")), safeCSV(it.CategoryName), safeCSV(it.TaskName), safeCSV(strings.Join(urls, " | ")), it.Created.In(time.FixedZone("CST", 8*3600)).Format(time.DateTime), it.Links[0], strings.Join(it.Links, "\n"), safeCSV(strings.Join(series, " | ")), it.ReleaseDate})
		})
		cw.Flush()
		if err == nil {
			err = cw.Error()
		}
		if err != nil {
			if started {
				panic(http.ErrAbortHandler)
			}
			w.Header().Del("Content-Disposition")
			fail(w, err)
		}
	}
}
