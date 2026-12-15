package api

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/collect"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/pkg/respond"
)

func (h handler) tasks(api *mux.Router) {
	for section, kind := range map[string]string{"actors": "actor", "series": "series"} {
		api.HandleFunc("/"+section+"/favorite-tasks", func(w http.ResponseWriter, r *http.Request) {
			var req collect.Request
			if !parse(w, r, &req) {
				return
			}
			created, skipped, e := h.FavoriteTasks(r.Context(), kind, req)
			result(w, map[string]int{"created": created, "skipped": skipped}, e)
		}).Methods("POST")
	}
	const path = "/tasks/{id:[1-9][0-9]{0,17}}"
	api.HandleFunc("/sources", func(w http.ResponseWriter, r *http.Request) { respond.Ok(w, h.Runner.Sources.Infos()) }).Methods("GET")
	api.HandleFunc("/sources/{key}/validate", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL string `json:"url"`
		}
		if !parse(w, r, &req) {
			return
		}
		src, e := h.Runner.Sources.Get(mux.Vars(r)["key"])
		if e != nil {
			result(w, nil, e)
			return
		}
		entry, e := src.Validate(req.URL)
		result(w, entry, e)
	}).Methods("POST")
	api.HandleFunc("/tasks/cron-preview", func(w http.ResponseWriter, r *http.Request) {
		var t model.Task
		if !parse(w, r, &t) {
			return
		}
		times, e := collect.Preview(t.Cron)
		result(w, times, e)
	}).Methods("POST")
	api.HandleFunc("/tasks", func(w http.ResponseWriter, r *http.Request) {
		tasks, e := h.db.Tasks(r.Context())
		if e != nil {
			fail(w, e)
			return
		}
		h.SetNextRuns(tasks)
		respond.Ok(w, tasks)
	}).Methods("GET")
	api.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		t, e := h.db.Task(r.Context(), id(r))
		t.Next = h.Next(t.ID)
		result(w, t, e)
	}).Methods("GET")
	save := func(w http.ResponseWriter, r *http.Request) {
		var t model.Task
		if !parse(w, r, &t) {
			return
		}
		t.ID = id(r)
		n, e := h.Save(r.Context(), t)
		result(w, n, e)
	}
	api.HandleFunc("/tasks", save).Methods("POST")
	api.HandleFunc(path, save).Methods("PUT")
	api.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		result(w, true, h.Delete(r.Context(), id(r)))
	}).Methods("DELETE")
	api.HandleFunc(path+"/schedule", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Enabled *bool `json:"schedule_enabled"`
		}
		if !parse(w, r, &body) {
			return
		}
		if body.Enabled == nil {
			http.Error(w, "请指定定时状态", 400)
			return
		}
		n, e := h.Toggle(r.Context(), id(r), *body.Enabled)
		result(w, n, e)
	}).Methods("PATCH")
	api.HandleFunc(path+"/run", func(w http.ResponseWriter, r *http.Request) {
		if !h.configured {
			http.Error(w, "请先配置远程浏览器", 400)
			return
		}
		n, created, e := h.Run(r.Context(), id(r))
		result(w, map[string]any{"id": n, "created": created}, e)
	}).Methods("POST")
}
