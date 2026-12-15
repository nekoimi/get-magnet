package api

import (
	"net/http"
	"strings"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/collect"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/pkg/respond"
	"github.com/nekoimi/get-magnet/internal/store"
)

func (h handler) series(api *mux.Router) {
	const path = "/series/{id:[1-9][0-9]{0,17}}"
	api.HandleFunc("/series", func(w http.ResponseWriter, r *http.Request) {
		limit, offset := pagination(r)
		q := r.URL.Query()
		page, e := h.db.Series(r.Context(), store.SeriesFilter{
			Unread:   q.Get("unread") == "1" || q.Get("unread") == "true",
			Q:        q.Get("q"),
			Favorite: q.Get("favorite") == "1" || q.Get("favorite") == "true",
			Limit:    limit, Offset: offset,
		})
		result(w, page, e)
	}).Methods("GET")
	api.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		page, e := h.db.Series(r.Context(), store.SeriesFilter{ID: id(r), Limit: 1})
		if e != nil {
			fail(w, e)
			return
		}
		if len(page.Series) == 0 {
			http.NotFound(w, r)
			return
		}
		respond.Ok(w, page.Series[0])
	}).Methods("GET")
	api.HandleFunc(path+"/favorite", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Favorite *bool `json:"favorite"`
		}
		if !parse(w, r, &v) {
			return
		}
		if v.Favorite == nil {
			http.Error(w, "请指定系列收藏状态", 400)
			return
		}
		at, e := h.db.SetSeriesFavorite(r.Context(), id(r), *v.Favorite)
		result(w, map[string]any{"favorited_at": at}, e)
	}).Methods("PATCH")
	api.HandleFunc(path+"/read", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Through int64 `json:"through"`
		}
		if !parse(w, r, &body) {
			return
		}
		if body.Through <= 0 {
			http.Error(w, "请指定已读范围", 400)
			return
		}
		result(w, true, h.db.ReadSeriesUpdates(r.Context(), id(r), body.Through))
	}).Methods("POST")
	save := func(w http.ResponseWriter, r *http.Request) {
		var v model.Series
		if !parse(w, r, &v) {
			return
		}
		v.ID = id(r)
		v.Name = strings.TrimSpace(v.Name)
		v.Studio = strings.TrimSpace(v.Studio)
		if v.Name == "" || len([]rune(v.Name)) > 300 || len([]rune(v.Studio)) > 200 || len(v.Aliases) > 50 {
			http.Error(w, "请检查系列名称、片商和别名", 400)
			return
		}
		seen := map[string]bool{v.Name: true}
		aliases := []string{}
		for _, name := range v.Aliases {
			name = strings.TrimSpace(name)
			if len([]rune(name)) > 300 {
				http.Error(w, "系列别名过长", 400)
				return
			}
			if name != "" && !seen[name] {
				aliases = append(aliases, name)
				seen[name] = true
			}
		}
		v.Aliases = aliases
		n, e := h.db.SaveSeries(r.Context(), v)
		result(w, n, e)
	}
	api.HandleFunc("/series", save).Methods("POST")
	api.HandleFunc(path, save).Methods("PUT")
	api.HandleFunc("/items/{id:[1-9][0-9]{0,17}}/series", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			IDs  []int64 `json:"ids"`
			Auto bool    `json:"auto"`
		}
		if !parse(w, r, &v) {
			return
		}
		if (!v.Auto && v.IDs == nil) || (v.Auto && len(v.IDs) > 0) || len(v.IDs) > 50 {
			http.Error(w, "请指定系列列表或恢复自动关联", 400)
			return
		}
		seen := map[int64]bool{}
		for _, n := range v.IDs {
			if n <= 0 || seen[n] {
				http.Error(w, "无效或重复的系列", 400)
				return
			}
			seen[n] = true
		}
		result(w, true, h.db.SetSeries(r.Context(), id(r), v.IDs, v.Auto))
	}).Methods("PUT")
	api.HandleFunc("/series/backfill", func(w http.ResponseWriter, r *http.Request) {
		counts := map[string]int{}
		for _, src := range h.Runner.Sources {
			if _, ok := src.(collect.SeriesReader); !ok {
				continue
			}
			n, e := h.db.SeriesPending(r.Context(), src.Info().Name)
			if e != nil {
				fail(w, e)
				return
			}
			counts[src.Info().Key] = n
		}
		respond.Ok(w, counts)
	}).Methods("GET")
	api.HandleFunc("/series/backfill", func(w http.ResponseWriter, r *http.Request) {
		if !h.configured {
			http.Error(w, "请先配置远程浏览器", 400)
			return
		}
		var v struct {
			Source string `json:"source"`
		}
		if !parse(w, r, &v) {
			return
		}
		n, created, e := h.Runner.EnqueueSeries(r.Context(), v.Source)
		result(w, map[string]any{"id": n, "created": created}, e)
	}).Methods("POST")
}
