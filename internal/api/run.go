package api

import (
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/collect"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/pkg/respond"
	"github.com/nekoimi/get-magnet/internal/store"
)

func (h handler) runs(api *mux.Router) {
	const path = "/runs/{id:[1-9][0-9]{0,17}}"
	api.HandleFunc("/runs", func(w http.ResponseWriter, r *http.Request) {
		if !h.configured {
			http.Error(w, "请先配置远程浏览器", 400)
			return
		}
		var req collect.Request
		if !parse(w, r, &req) {
			return
		}
		n, created, e := h.Runner.Enqueue(r.Context(), model.Task{CategoryMode: req.CategoryMode, Name: "临时采集", Source: req.Source, URL: req.URL, Pages: req.Pages, CategoryID: req.CategoryID}, "manual")
		result(w, map[string]any{"id": n, "created": created}, e)
	}).Methods("POST")
	api.HandleFunc("/runs", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		f := store.RunFilter{TaskID: number(q.Get("task_id")), Status: q.Get("status")}
		f.Limit, f.Offset = pagination(r)
		for _, key := range []string{"from", "until"} {
			if v := q.Get(key); v != "" {
				d, e := time.ParseInLocation("2006-01-02", v, time.FixedZone("CST", 8*3600))
				if e != nil {
					http.Error(w, "日期格式无效", 400)
					return
				}
				if key == "from" {
					f.From = &d
				} else {
					d = d.AddDate(0, 0, 1)
					f.Until = &d
				}
			}
		}
		if f.From != nil && f.Until != nil && !f.From.Before(*f.Until) {
			http.Error(w, "日期范围无效", 400)
			return
		}
		runs, total, e := h.db.History(r.Context(), f)
		if e != nil {
			fail(w, e)
			return
		}
		active, e := h.db.Active(r.Context())
		if e != nil {
			fail(w, e)
			return
		}
		updates, e := h.db.Updates(r.Context())
		if e != nil {
			fail(w, e)
			return
		}
		seriesUpdates, e := h.db.SeriesUpdates(r.Context())
		if e != nil {
			fail(w, e)
			return
		}
		respond.Ok(w, map[string]any{"series_updates": seriesUpdates, "actor_updates": updates, "runs": runs, "total": total, "active": active, "configured": h.configured})
	}).Methods("GET")
	api.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { v, e := h.db.Run(r.Context(), id(r)); result(w, v, e) }).Methods("GET")
	api.HandleFunc(path+"/stop", func(w http.ResponseWriter, r *http.Request) { respond.Ok(w, h.Runner.Stop(id(r))) }).Methods("POST")
}
