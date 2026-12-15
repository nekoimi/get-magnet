package web

import (
	"embed"
	"io/fs"
	"net/http"
)

// Keep a tracked placeholder so Go tests also compile before the UI build.
//
//go:embed all:dist
var resources embed.FS

func Handler() http.Handler {
	root, _ := fs.Sub(resources, "dist")
	if _, err := fs.Stat(root, "index.html"); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "Build web/ with pnpm build first", 503) })
	}
	return http.FileServerFS(root)
}
