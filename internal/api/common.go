package api

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/collect"
	"github.com/nekoimi/get-magnet/internal/pkg/request"
	"github.com/nekoimi/get-magnet/internal/pkg/respond"
	"github.com/nekoimi/get-magnet/internal/store"
)

type handler struct {
	*collect.Scheduler
	db         store.Store
	configured bool
}

func Register(api *mux.Router, s *collect.Scheduler, configured bool) {
	h := handler{s, s.Runner.DB, configured}
	h.tasks(api)
	h.categories(api)
	h.runs(api)
	h.films(api)
	h.items(api)
	h.images(api)
	h.translation(api)
	h.actors(api)
	h.series(api)
}

func number(s string) int64 {
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil || n < 0 {
		return 0
	}
	return n
}

func id(r *http.Request) int64 { return number(mux.Vars(r)["id"]) }

func pagination(r *http.Request) (int, int) {
	p := number(r.URL.Query().Get("page"))
	n := number(r.URL.Query().Get("size"))
	if p < 1 || p > 100000000 {
		p = 1
	}
	if n < 1 || n > 100 {
		n = 10
	}
	return int(n), int(n * (p - 1))
}

func parse[T any](w http.ResponseWriter, r *http.Request, t *T) bool {
	if request.Parse(r, t) != nil {
		http.Error(w, "请检查提交参数", 400)
		return false
	}
	return true
}

func result(w http.ResponseWriter, v any, err error) {
	var pg *pq.Error
	switch {
	case err == nil:
		respond.Ok(w, v)
	case errors.Is(err, sql.ErrNoRows):
		http.Error(w, "记录不存在或不可修改，请刷新", 404)
	case errors.Is(err, store.ErrRevision), errors.Is(err, store.ErrInUse), errors.Is(err, store.ErrActorInUse), errors.Is(err, store.ErrActorConflict):
		http.Error(w, err.Error(), 409)
	case errors.As(err, &pg):
		switch pg.Code {
		case "23505":
			http.Error(w, "名称已存在", 409)
		case "23503":
			http.Error(w, "请检查分类及关联资料", 409)
		default:
			fail(w, err)
		}
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		fail(w, err)
	default:
		http.Error(w, err.Error(), 400)
	}
}

func fail(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "数据库操作失败，请重试", 500)
}
