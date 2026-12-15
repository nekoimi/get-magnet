package api

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/model"
)

var color = regexp.MustCompile("^#[a-fA-F0-9]{6}$")

func (h handler) categories(api *mux.Router) {
	const path = "/categories/{id:[1-9][0-9]{0,17}}"
	api.HandleFunc("/categories", func(w http.ResponseWriter, r *http.Request) {
		cs, e := h.db.Categories(r.Context())
		result(w, cs, e)
	}).Methods("GET")
	save := func(w http.ResponseWriter, r *http.Request) {
		var c model.Category
		if !parse(w, r, &c) {
			return
		}
		c.ID = id(r)
		c.Name = strings.TrimSpace(c.Name)
		if c.Order < 0 || c.Order > 99999 || c.Name == "" || len([]rune(c.Name)) > 50 || len([]rune(c.Description)) > 500 || (c.Color != "" && !color.MatchString(c.Color)) {
			http.Error(w, "请检查分类名称、颜色和描述", 400)
			return
		}
		n, e := h.db.SaveCategory(r.Context(), c)
		result(w, n, e)
	}
	api.HandleFunc("/categories", save).Methods("POST")
	api.HandleFunc(path, save).Methods("PUT")
	api.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		result(w, true, h.db.DeleteCategory(r.Context(), id(r), 0))
	}).Methods("DELETE")
	api.HandleFunc(path+"/move", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Target int64 `json:"category_id"`
		}
		if !parse(w, r, &req) {
			return
		}
		if req.Target <= 0 || req.Target == id(r) {
			http.Error(w, "请选择其他分类", 400)
			return
		}
		result(w, true, h.db.DeleteCategory(r.Context(), id(r), req.Target))
	}).Methods("POST")
}
