package api

import (
	"net/http"
	"strings"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/collect"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/pkg/respond"
	"github.com/nekoimi/get-magnet/internal/profile"
	"github.com/nekoimi/get-magnet/internal/store"
)

func (h handler) actors(api *mux.Router) {
	h.matching(api)
	const path = "/actors/{id:[1-9][0-9]{0,17}}"
	h.maintenance(api, path)
	api.HandleFunc("/actors/profiles", func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Provider, Scope string }
		if !parse(w, r, &input) {
			return
		}
		n, e := h.Runner.EnqueueProfiles(r.Context(), 0, input.Provider, input.Scope, "")
		result(w, n, e)
	}).Methods("POST")
	api.HandleFunc(path+"/profiles", func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Provider, URL string }
		if !parse(w, r, &input) {
			return
		}
		n, e := h.Runner.EnqueueProfiles(r.Context(), id(r), input.Provider, "single", input.URL)
		result(w, n, e)
	}).Methods("POST")
	api.HandleFunc(path+"/profiles", func(w http.ResponseWriter, r *http.Request) {
		var input model.ProfileDecision
		if !parse(w, r, &input) {
			return
		}
		site, e := profile.Resolve(input.Provider)
		if e != nil {
			result(w, nil, e)
			return
		}
		input.Provider = site.Key
		e = h.db.DecideProfile(r.Context(), id(r), input)
		if e == nil && (input.Action == "bind" || input.Field == "biography") {
			h.Runner.AfterBiography(r.Context(), id(r))
		}
		result(w, true, e)
	}).Methods("PATCH")
	api.HandleFunc(path+"/favorite", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Favorite *bool }
		if !parse(w, r, &body) {
			return
		}
		if body.Favorite == nil {
			http.Error(w, "请指定收藏状态", 400)
			return
		}
		result(w, true, h.db.Favorite(r.Context(), id(r), *body.Favorite))
	}).Methods("PATCH")
	api.HandleFunc(path+"/merge", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Target   int64 `json:"target_id"`
			SameSite bool  `json:"confirm_same_site"`
		}
		if !parse(w, r, &body) {
			return
		}
		result(w, body.Target, h.db.ConfirmMerge(r.Context(), id(r), body.Target, body.SameSite))
	}).Methods("POST")
	api.HandleFunc(path+"/avatar", func(w http.ResponseWriter, r *http.Request) {
		png, e := h.db.ActorAvatar(r.Context(), id(r))
		if e != nil {
			result(w, nil, e)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Header().Set("Vary", "Authorization")
		w.Write(png)
	}).Methods("GET")
	api.HandleFunc(path+"/profile", func(w http.ResponseWriter, r *http.Request) {
		if !h.configured {
			http.Error(w, "请先配置远程浏览器", 400)
			return
		}
		var body struct {
			Source     string
			ExternalID string `json:"external_id"`
		}
		if !parse(w, r, &body) {
			return
		}
		n, created, e := h.Runner.EnqueueProfile(r.Context(), id(r), body.Source, body.ExternalID)
		result(w, map[string]any{"id": n, "created": created}, e)
	}).Methods("POST")
	api.HandleFunc(path+"/read", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Through int64 }
		if !parse(w, r, &body) {
			return
		}
		if body.Through <= 0 {
			http.Error(w, "请指定已读范围", 400)
			return
		}
		result(w, true, h.db.ReadUpdates(r.Context(), id(r), body.Through))
	}).Methods("POST")
	api.HandleFunc("/actors", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f := store.ActorFilter{Favorite: q.Get("favorite") == "1", Unread: q.Get("unread") == "1", SuggestFor: number(q.Get("suggest_for")), Query: q.Get("q"), Source: q.Get("source"), Sort: q.Get("sort"), Missing: q.Get("missing") == "1"}
		f.Limit, f.Offset = pagination(r)
		f.PendingProfile = q.Get("pending_profile") == "1"
		actors, total, err := h.db.Actors(r.Context(), f)
		if err != nil {
			fail(w, err)
			return
		}
		respond.Ok(w, map[string]any{"actors": actors, "total": total})
	}).Methods("GET")
	api.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		a, err := h.db.Actor(r.Context(), id(r))
		a.TranslationEnabled = h.Runner.TranslationStatus().Enabled
		result(w, a, err)
	}).Methods("GET")
	save := func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Name       string
			Aliases    []string
			Remark     string
			Biography  string
			Chinese    *model.ChineseBio
			NameLocked *bool            `json:"name_locked"`
			Info       *model.ActorInfo `json:"profile"`
		}
		if !parse(w, r, &input) {
			return
		}
		a := model.Actor{Biography: strings.TrimSpace(input.Biography), ActorSummary: model.ActorSummary{ID: id(r), Name: strings.TrimSpace(input.Name)}, Remark: strings.TrimSpace(input.Remark), Aliases: []string{}}
		a.NameLocked = input.NameLocked == nil || *input.NameLocked
		a.Info = input.Info
		a.Chinese = input.Chinese
		if len([]rune(a.Biography)) > 2000 {
			http.Error(w, "简介不超过 2000 字", 400)
			return
		}
		if a.Name == "" || len([]rune(a.Name)) > 120 || len([]rune(a.Remark)) > 1000 || len(input.Aliases) > 50 {
			http.Error(w, "请填写演员名称，别名最多 50 个，备注不超过 1000 字", 400)
			return
		}
		seen := map[string]bool{strings.ToLower(a.Name): true}
		for _, raw := range input.Aliases {
			alias := strings.TrimSpace(raw)
			if len([]rune(alias)) > 120 {
				http.Error(w, "每个别名不超过 120 字", 400)
				return
			}
			key := strings.ToLower(alias)
			if alias != "" && !seen[key] {
				a.Aliases = append(a.Aliases, alias)
				seen[key] = true
			}
		}
		n, err := h.db.SaveActor(r.Context(), a)
		if err == nil && a.Biography != "" {
			h.Runner.AfterBiography(r.Context(), n)
		}
		result(w, n, err)
	}
	api.HandleFunc("/actors", save).Methods("POST")
	api.HandleFunc(path, save).Methods("PUT")
	api.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { result(w, true, h.db.DeleteActor(r.Context(), id(r))) }).Methods("DELETE")
	api.HandleFunc("/items/{id:[1-9][0-9]{0,17}}/actors", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			IDs []int64 `json:"actor_ids"`
		}
		if !parse(w, r, &body) {
			return
		}
		if body.IDs == nil || len(body.IDs) > 200 {
			http.Error(w, "请提交演员列表，最多 200 人", 400)
			return
		}
		seen := map[int64]bool{}
		for _, n := range body.IDs {
			if n <= 0 || seen[n] {
				http.Error(w, "演员编号无效或重复", 400)
				return
			}
			seen[n] = true
		}
		result(w, true, h.db.SetActors(r.Context(), id(r), body.IDs))
	}).Methods("PUT")
	api.HandleFunc("/actors/backfill", func(w http.ResponseWriter, r *http.Request) {
		counts := map[string]int{}
		for _, src := range h.Runner.Sources {
			if _, ok := src.(collect.ActorReader); !ok {
				continue
			}
			var n int
			if err := h.db.QueryRowContext(r.Context(), "SELECT count(*) FROM items WHERE origin=$1 AND actors_pending", src.Info().Name).Scan(&n); err != nil {
				fail(w, err)
				return
			}
			counts[src.Info().Key] = n
		}
		respond.Ok(w, counts)
	}).Methods("GET")
	api.HandleFunc("/actors/backfill", func(w http.ResponseWriter, r *http.Request) {
		if !h.configured {
			http.Error(w, "请先配置远程浏览器", 400)
			return
		}
		var input struct{ Source string }
		if !parse(w, r, &input) {
			return
		}
		id, created, err := h.Runner.EnqueueActors(r.Context(), input.Source)
		result(w, map[string]any{"id": id, "created": created}, err)
	}).Methods("POST")
}
