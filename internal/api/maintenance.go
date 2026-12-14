package api

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/model"
)

func (h handler) maintenance(api *mux.Router, path string) {
	api.HandleFunc("/actors/maintenance", func(w http.ResponseWriter, r *http.Request) {
		c, e := h.db.Maintenance(r.Context())
		result(w, map[string]any{"settings": c, "translation_enabled": h.Runner.TranslationStatus().Enabled}, e)
	}).Methods("GET")
	api.HandleFunc("/actors/maintenance", func(w http.ResponseWriter, r *http.Request) {
		var c model.Maintenance
		if !parse(w, r, &c) {
			return
		}
		result(w, true, h.SaveMaintenance(r.Context(), c))
	}).Methods("PUT")
	api.HandleFunc("/actors/maintenance/run", func(w http.ResponseWriter, r *http.Request) {
		n, e := h.Runner.EnqueueMaintenance(r.Context(), "manual", 0)
		result(w, n, e)
	}).Methods("POST")
	api.HandleFunc(path+"/maintenance", func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Paused *bool }
		if !parse(w, r, &input) {
			return
		}
		if input.Paused == nil {
			http.Error(w, "请指定暂停状态", 400)
			return
		}
		result(w, true, h.db.PauseMaintenance(r.Context(), id(r), *input.Paused))
	}).Methods("PATCH")
	api.HandleFunc(path+"/translate", func(w http.ResponseWriter, r *http.Request) {
		n, e := h.Runner.EnqueueTranslation(r.Context(), id(r))
		result(w, n, e)
	}).Methods("POST")
}
