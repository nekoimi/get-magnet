package server

import (
	"encoding/csv"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/api/auth"
	"github.com/nekoimi/get-magnet/internal/api/middleware"
	"github.com/nekoimi/get-magnet/internal/api/user"
	"github.com/nekoimi/get-magnet/internal/collect"
	"github.com/nekoimi/get-magnet/internal/pkg/request"
	"github.com/nekoimi/get-magnet/internal/pkg/respond"
	"github.com/nekoimi/get-magnet/internal/store"
	"github.com/nekoimi/get-magnet/web"
)

func fail(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "数据库操作失败，请重试", 500)
}

func id(r *http.Request) int64 { v, _ := strconv.ParseInt(mux.Vars(r)["id"], 10, 64); return v }

func Router(runner *collect.Runner, configured bool) http.Handler {
	root := mux.NewRouter()
	root.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }).Methods("GET", "HEAD")
	root.HandleFunc("/api/auth/login", auth.Login).Methods("POST")
	api := root.PathPrefix("/api").Subrouter()
	api.Use(middleware.AuthMiddleware)
	api.HandleFunc("/auth/logout", auth.Logout).Methods("POST")
	api.HandleFunc("/v1/me", user.Me).Methods("GET")
	db := runner.DB
	api.HandleFunc("/runs", func(w http.ResponseWriter, r *http.Request) {
		var req collect.Request
		if request.Parse(r, &req) != nil {
			http.Error(w, "请检查采集参数", 400)
			return
		}
		n, started, err := runner.Start(req, "manual")
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		respond.Ok(w, map[string]any{"id": n, "started": started})
	}).Methods("POST")
	runs := func(w http.ResponseWriter, r *http.Request) {
		list, err := db.Runs(r.Context(), id(r))
		if err != nil {
			fail(w, err)
			return
		}
		if id(r) != 0 {
			if len(list) == 0 {
				http.NotFound(w, r)
				return
			}
			respond.Ok(w, list[0])
			return
		}
		respond.Ok(w, map[string]any{
			"runs":       list,
			"configured": configured,
			"presets":    []string{collect.Default, collect.Alternate},
		})
	}
	api.HandleFunc("/runs", runs).Methods("GET")
	api.HandleFunc("/runs/{id:[1-9][0-9]*}", runs).Methods("GET")
	api.HandleFunc("/runs/{id:[1-9][0-9]*}/stop", func(w http.ResponseWriter, r *http.Request) {
		respond.Ok(w, runner.Stop(id(r)))
	}).Methods("POST")
	api.HandleFunc("/items", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("size"))
		run, _ := strconv.ParseInt(q.Get("run"), 10, 64)
		if page < 1 || page > 100000000 {
			page = 1
		}
		if size < 1 || size > 100 {
			size = 10
		}
		f := store.Filter{Q: q.Get("q"), From: q.Get("from"), Until: q.Get("until"), Run: run}
		if _, _, err := f.Where(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		items := []store.Item{}
		total, err := db.Items(r.Context(), f, size, (page-1)*size, func(it store.Item) error { items = append(items, it); return nil })
		if err != nil {
			fail(w, err)
			return
		}
		respond.Ok(w, map[string]any{"items": items, "total": total})
	}).Methods("GET")
	api.HandleFunc("/items/{id:[1-9][0-9]*}", func(w http.ResponseWriter, r *http.Request) {
		var result store.Item
		_, err := db.Items(r.Context(), store.Filter{IDs: []int64{id(r)}}, 0, 0, func(it store.Item) error { result = it; return nil })
		if err != nil {
			fail(w, err)
			return
		}
		if result.ID == 0 {
			http.NotFound(w, r)
			return
		}
		respond.Ok(w, result)
	}).Methods("GET")
	api.HandleFunc("/items/export", export(db)).Methods("POST")
	root.PathPrefix("/api/").Handler(http.NotFoundHandler())
	root.PathPrefix("/").Handler(web.Handler()).Methods("GET", "HEAD")
	return http.MaxBytesHandler(root, 1<<20)
}

func safeCSV(s string) string {
	v := strings.TrimSpace(s)
	if len(v) > 0 && strings.ContainsAny(v[:1], "=+-@") {
		return "'" + s
	}
	return s
}

func export(db store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var f struct {
			store.Filter
			Format string `json:"format"`
		}
		if request.Parse(r, &f) != nil || (f.Format != "csv" && f.Format != "txt") || len(f.IDs) > 100 {
			http.Error(w, "导出参数无效", 400)
			return
		}
		if _, _, err := f.Where(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename=scrapio."+f.Format)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		cw := csv.NewWriter(w)
		cw.UseCRLF = true
		started := false
		if f.Format == "csv" {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		}
		_, err := db.Items(r.Context(), f.Filter, 0, 0, func(it store.Item) error {
			if f.Format == "txt" {
				started = true
				_, err := io.WriteString(w, it.Links[0]+"\r\n")
				return err
			}
			if !started {
				started = true
				if _, err := io.WriteString(w, "\ufeff"); err != nil {
					return err
				}
				if err := cw.Write([]string{"编号", "标题", "演员", "来源", "来源地址", "采集时间", "优选链接", "全部链接"}); err != nil {
					return err
				}
			}
			return cw.Write([]string{safeCSV(it.Number), safeCSV(it.Title), safeCSV(it.Actors), safeCSV(it.Origin), it.URL, it.Created.In(time.FixedZone("CST", 8*3600)).Format(time.DateTime), it.Links[0], strings.Join(it.Links, "\n")})
		})
		cw.Flush()
		if err == nil {
			err = cw.Error()
		}
		if err != nil {
			if started {
				panic(http.ErrAbortHandler)
			}
			w.Header().Del("Content-Disposition")
			fail(w, err)
		}
	}
}
