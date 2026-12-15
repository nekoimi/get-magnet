package api

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/store"
)

func (h handler) gfriends(api *mux.Router) {
	api.HandleFunc("/images/gfriends/sync", func(w http.ResponseWriter, r *http.Request) {
		n, e := h.Runner.QueueIndex(r.Context(), "manual")
		result(w, n, e)
	}).Methods("POST")
	api.HandleFunc("/actors/avatars/preview", func(w http.ResponseWriter, r *http.Request) {
		var req store.ImageRequest
		if !parse(w, r, &req) {
			return
		}
		rep, e := h.Runner.GFPreview(r.Context(), req, 0)
		result(w, rep, e)
	}).Methods("POST")
	api.HandleFunc("/actors/{id:[0-9]+}/avatar/gfriends", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			c, e := h.db.ImageSettings(r.Context())
			if e != nil || !c.Gfriends || h.Runner.Media == nil || h.Runner.GF.Load(h.Runner.Media.Root) == nil {
				result(w, nil, e)
				return
			}
			rep, e := h.Runner.GFPreview(r.Context(), store.ImageRequest{}, id(r))
			result(w, rep, e)
			return
		}
		var req struct {
			Revision, Action, Key string
			Offset                int
		}
		if !parse(w, r, &req) {
			return
		}
		n, e := h.Runner.GFAction(r.Context(), id(r), req.Revision, req.Action, req.Key, req.Offset)
		result(w, n, e)
	}).Methods("GET", "POST")
}
