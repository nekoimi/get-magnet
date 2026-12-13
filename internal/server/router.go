package server

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/api"
	"github.com/nekoimi/get-magnet/internal/api/auth"
	"github.com/nekoimi/get-magnet/internal/api/middleware"
	"github.com/nekoimi/get-magnet/internal/api/user"
	"github.com/nekoimi/get-magnet/internal/collect"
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
	return http.MaxBytesHandler(root, 1<<20)
}
