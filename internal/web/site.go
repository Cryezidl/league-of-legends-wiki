package web

import (
	"embed"
	"net/http"
)

//go:embed index.html assets
var files embed.FS

func Register(mux *http.ServeMux) {
	for _, pattern := range []string{
		"GET /{$}", "GET /catalog", "GET /timeline", "GET /characters",
		"GET /regions", "GET /items", "GET /universes", "GET /articles/{slug}", "GET /editorial",
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, files, "index.html")
		})
	}
	mux.Handle("GET /assets/", http.FileServerFS(files))
}
