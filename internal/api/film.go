package api

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/store"
)

func (h handler) films(api *mux.Router) {
	api.HandleFunc("/items/metadata/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" {
			var c store.FilmSettings
			if !parse(w, r, &c) {
				return
			}
			if e := h.db.SaveFilmSettings(r.Context(), c); e != nil {
				result(w, nil, e)
				return
			}
		}
		c, e := h.db.FilmSettings(r.Context())
		result(w, c, e)
	}).Methods("GET", "PUT")
	api.HandleFunc("/items/metadata/coverage", func(w http.ResponseWriter, r *http.Request) {
		var f store.Filter
		if !parse(w, r, &f) {
			return
		}
		h.normalize(&f)
		v, e := h.db.FilmCoverage(r.Context(), f)
		result(w, v, e)
	}).Methods("POST")
	api.HandleFunc("/items/metadata/jobs", func(w http.ResponseWriter, r *http.Request) {
		var j store.FilmJob
		if !parse(w, r, &j) {
			return
		}
		h.normalize(&j.Filter)
		preview := r.URL.Query().Get("preview") == "1"
		n, total, e := h.Runner.EnqueueFilm(r.Context(), j, preview)
		if e == nil && preview {
			v, err := h.db.FilmPreview(r.Context(), j, total)
			result(w, v, err)
			return
		}
		result(w, map[string]any{"id": n, "total": total}, e)
	}).Methods("POST")
	api.HandleFunc("/items/{id:[0-9]+}/metadata", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PATCH" {
			var x store.FilmEdit
			if !parse(w, r, &x) {
				return
			}
			if e := h.db.EditFilm(r.Context(), id(r), x); e != nil {
				result(w, nil, e)
				return
			}
		}
		m, e := h.db.Film(r.Context(), id(r))
		if e != nil {
			result(w, nil, e)
			return
		}
		jobs, e := h.db.ActiveFilmJobs(r.Context(), m.ID)
		result(w, struct {
			store.Film
			Active []store.FilmActivity `json:"active_jobs"`
		}{m, jobs}, e)
	}).Methods("GET", "PATCH")
}
