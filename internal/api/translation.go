package api

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/translation"
)

func (h handler) translation(api *mux.Router) {
	api.HandleFunc("/translation", func(w http.ResponseWriter, r *http.Request) {
		settings := h.Runner.Translation
		if settings == nil {
			result(w, nil, translation.ErrDisabled)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet {
			result(w, settings.Status(), nil)
			return
		}
		var u translation.Update
		if !parse(w, r, &u) {
			return
		}
		status, e := settings.Save(r.Context(), u)
		result(w, status, e)
	}).Methods("GET", "PUT")
	api.HandleFunc("/translation/models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		settings := h.Runner.Translation
		if settings == nil {
			result(w, nil, translation.ErrDisabled)
			return
		}
		var input struct {
			Draft translation.Update `json:"draft"`
		}
		if !parse(w, r, &input) {
			return
		}
		ids, e := settings.Models(r.Context(), input.Draft)
		result(w, map[string]any{"models": ids}, e)
	}).Methods("POST")
	api.HandleFunc("/translation/test", func(w http.ResponseWriter, r *http.Request) {
		settings := h.Runner.Translation
		if settings == nil {
			result(w, nil, translation.ErrDisabled)
			return
		}
		var input struct {
			Draft *translation.Update `json:"draft"`
		}
		if !parse(w, r, &input) {
			return
		}
		text, e := settings.Test(r.Context(), input.Draft)
		result(w, text, e)
	}).Methods("POST")
}
