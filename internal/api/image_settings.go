package api

import (
	"errors"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
)

func (h handler) imageSettings(api *mux.Router) {
	api.HandleFunc("/images/settings", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		w.Header().Set("Cache-Control", "no-store")
		if h.Runner.Media == nil {
			http.Error(w, "图片存储未配置", 503)
			return
		}
		if r.Method == "PUT" {
			var c model.ImageSettings
			if !parse(w, r, &c) {
				return
			}
			if e := h.SaveImageSettings(ctx, c); e != nil {
				result(w, nil, e)
				return
			}
		}
		c, e := h.db.ImageSettings(ctx)
		if e != nil {
			fail(w, e)
			return
		}
		runs, e := h.db.LatestImageRuns(ctx)
		if e != nil {
			fail(w, e)
			return
		}
		stats, e := h.db.ImageStats(ctx)
		if e != nil {
			fail(w, e)
			return
		}
		result(w, map[string]any{"settings": c, "stats": stats, "latest": runs, "directory": h.Runner.Media.Root, "browser": h.configured, "index": h.Runner.GF.Status()}, nil)
	}).Methods("GET", "PUT")
	api.HandleFunc("/images/maintenance", func(w http.ResponseWriter, r *http.Request) {
		jobs, e := h.Runner.MaintainImages(r.Context(), "maintenance")
		result(w, jobs, e)
	}).Methods("POST")
	api.HandleFunc("/images/stats", func(w http.ResponseWriter, r *http.Request) {
		stats, e := h.Runner.RefreshImageStats(r.Context())
		result(w, stats, e)
	}).Methods("POST")
	api.HandleFunc("/images/cleanup", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Revision string `json:"revision"`
		}
		if r.Method == "POST" {
			if !parse(w, r, &input) {
				return
			}
			if input.Revision == "" {
				http.Error(w, "请先预览清理范围", 400)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		disk, e := h.Runner.ImageStorage(r.Context(), input.Revision)
		if errors.Is(e, media.ErrStale) {
			http.Error(w, e.Error(), 409)
			return
		}
		result(w, disk, e)
	}).Methods("GET", "POST")
}
