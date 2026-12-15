package api

import (
	"github.com/gorilla/mux"
	"net/http"
)

func (h handler) matching(api *mux.Router) {
	api.HandleFunc("/actors/matches", func(w http.ResponseWriter, r *http.Request) {
		page := number(r.URL.Query().Get("page"))
		if page < 1 || page > 10000000 {
			page = 1
		}
		v, e := h.db.Review(r.Context(), r.URL.Query().Get("tab"), int(page-1)*20)
		result(w, v, e)
	}).Methods("GET")
	api.HandleFunc("/actors/matches/run", func(w http.ResponseWriter, r *http.Request) {
		n, e := h.Runner.EnqueueMatch(r.Context())
		result(w, n, e)
	}).Methods("POST")
	api.HandleFunc("/actors/matches/settings", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Automatic *bool }
		if !parse(w, r, &body) {
			return
		}
		if body.Automatic == nil {
			http.Error(w, "请指定自动合并状态", 400)
			return
		}
		_, e := h.db.ExecContext(r.Context(), "UPDATE match_settings SET automatic=$1", *body.Automatic)
		result(w, true, e)
	}).Methods("PUT")
	api.HandleFunc("/actors/matches/merge", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Pairs [][2]int64 }
		if !parse(w, r, &body) {
			return
		}
		result(w, len(body.Pairs), h.db.MergeSelected(r.Context(), body.Pairs))
	}).Methods("POST")
	api.HandleFunc("/actors/matches/exclude", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Lo, Hi  int64
			Exclude *bool
		}
		if !parse(w, r, &body) {
			return
		}
		if body.Exclude == nil {
			http.Error(w, "请指定是否排除", 400)
			return
		}
		result(w, true, h.db.Exclude(r.Context(), body.Lo, body.Hi, *body.Exclude))
	}).Methods("POST")
	api.HandleFunc("/actors/merges/{id:[1-9][0-9]{0,17}}/undo", func(w http.ResponseWriter, r *http.Request) {
		result(w, true, h.db.UndoMerge(r.Context(), id(r)))
	}).Methods("POST")
}
