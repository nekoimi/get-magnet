package api

import (
	"database/sql"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/store"
)

func (h handler) images(api *mux.Router) {
	for path, kind := range map[string]string{"/actors/avatars": store.AvatarJob, "/items/covers": store.CoverJob} {
		api.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			var req store.ImageRequest
			if !parse(w, r, &req) {
				return
			}
			if kind == store.CoverJob && !h.configured {
				http.Error(w, "请先配置远程浏览器", 400)
				return
			}
			req.AVBaseOnly = !h.configured
			h.normalize(&req.Filter)
			n, err := h.Runner.EnqueueImages(r.Context(), kind, req, 0)
			if err == nil && n == 0 {
				err = errors.New("当前范围没有可补全的图片")
			}
			result(w, n, err)
		}).Methods("POST")
	}
	for path, avatar := range map[string]bool{"/items/{id:[1-9][0-9]*}/cover": false, "/actors/{id:[1-9][0-9]*}/avatar": true} {
		name := "upload-cover"
		if avatar {
			name = "upload-avatar"
		}
		api.HandleFunc(path, h.serveImage(avatar)).Methods("GET")
		api.HandleFunc(path+"/selection", func(w http.ResponseWriter, r *http.Request) {
			state, e := h.db.ImageSelection(r.Context(), id(r), avatar)
			result(w, state, e)
		}).Methods("GET")
		api.HandleFunc(path, h.changeImage(avatar)).Methods("PUT").Name(name)
		api.HandleFunc(path+"/selection", h.changeImage(avatar)).Methods("PATCH")
	}
}

func (h handler) changeImage(avatar bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, key := r.Context(), id(r)
		var req struct {
			Action   string `json:"action"`
			Revision string `json:"revision"`
		}
		upload := r.Method == http.MethodPut
		if upload {
			req.Action, req.Revision = "upload", r.URL.Query().Get("revision")
		} else {
			if !parse(w, r, &req) {
				return
			}
			if req.Action != "auto" && req.Action != "pin" {
				http.Error(w, "无效的图片操作", 400)
				return
			}
		}
		state, e := h.db.ImageSelection(ctx, key, avatar)
		if e != nil {
			result(w, nil, e)
			return
		}
		if state.Revision != req.Revision {
			http.Error(w, store.ErrImageChanged.Error(), 409)
			return
		}
		var asset media.Asset
		if upload || (req.Action == "pin" && state.Current.Legacy) {
			if h.Runner.Media == nil {
				http.Error(w, "图片存储未配置", 503)
				return
			}
			var data []byte
			if upload {
				data, e = io.ReadAll(r.Body)
				var limit *http.MaxBytesError
				if errors.As(e, &limit) {
					http.Error(w, "图片不能超过 8 MB", 413)
					return
				}
			} else {
				data, e = h.db.ActorAvatar(ctx, key)
			}
			if e != nil {
				http.Error(w, "无法读取图片", 400)
				return
			}
			asset, e = h.Runner.Media.SaveUpload(data, avatar)
			if e != nil {
				if errors.Is(e, media.ErrInvalid) {
					http.Error(w, e.Error(), 400)
					return
				}
				log.Printf("保存图片失败: %v", e)
				http.Error(w, "无法保存图片，请检查图片目录", 500)
				return
			}
		}
		e = h.db.ChangeImage(ctx, key, avatar, req.Revision, req.Action, asset)
		if errors.Is(e, store.ErrImageChanged) {
			http.Error(w, e.Error(), 409)
			return
		}
		result(w, true, e)
	}
}

func (h handler) serveImage(avatar bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Vary", "Authorization")
		w.Header().Set("Cache-Control", "private, no-cache")
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "private, max-age=86400")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		hash, e := h.db.ImageFile(r.Context(), id(r), avatar, r.URL.Query().Get("auto") == "1")
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			fail(w, e)
			return
		}
		if hash != "" && h.Runner.Media != nil {
			thumb := !avatar && r.URL.Query().Get("size") == "thumb"
			f, err := h.Runner.Media.Open(hash, avatar, thumb)
			if err == nil {
				defer f.Close()
				if thumb {
					hash += "-thumb"
				}
				w.Header().Set("ETag", `"`+hash+`"`)
				w.Header().Set("Content-Type", "image/jpeg")
				http.ServeContent(w, r, "image.jpg", time.Time{}, f)
				return
			}
		}
		if avatar && hash == "" {
			png, err := h.db.ActorAvatar(r.Context(), id(r))
			if err == nil {
				w.Header().Set("Content-Type", "image/png")
				w.Write(png)
				return
			}
			if !errors.Is(err, sql.ErrNoRows) {
				fail(w, err)
				return
			}
		}
		http.NotFound(w, r)
	}
}
