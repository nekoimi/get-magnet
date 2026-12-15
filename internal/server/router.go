package server

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/api"
	"github.com/nekoimi/get-magnet/internal/api/auth"
	"github.com/nekoimi/get-magnet/internal/api/middleware"
	"github.com/nekoimi/get-magnet/internal/api/user"
	"github.com/nekoimi/get-magnet/internal/collect"
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/web"
)

func Router(scheduler *collect.Scheduler, configured bool) http.Handler {
	root := mux.NewRouter()
	root.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }).Methods("GET", "HEAD")
	root.HandleFunc("/api/auth/login", auth.Login).Methods("POST")
	protected := root.PathPrefix("/api").Subrouter()
	protected.Use(middleware.AuthMiddleware)
	protected.HandleFunc("/auth/logout", auth.Logout).Methods("POST")
	protected.HandleFunc("/v1/me", user.Me).Methods("GET")
	api.Register(protected, scheduler, configured)
	root.PathPrefix("/api/").Handler(http.NotFoundHandler())
	root.PathPrefix("/").Handler(web.Handler()).Methods("GET", "HEAD")
	// Only binary image uploads need more than the normal JSON request limit.
	root.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limit := int64(1 << 20)
			switch mux.CurrentRoute(r).GetName() {
			case "upload-avatar", "upload-cover":
				limit = media.MaxBytes
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, r)
		})
	})
	return root
}
