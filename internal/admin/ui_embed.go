package admin

import (
	"io/fs"
	"net/http"
	"strings"

	"pubsub-router/internal/uiassets"
)

// RegisterUI adds a static file handler to mux that serves the embedded
// React SPA for all non-API paths. Call this AFTER RegisterRoutes so that
// API routes take priority.
func (s *Server) RegisterUI(mux *http.ServeMux) {
	sub, err := fs.Sub(uiassets.FS, "dist")
	if err != nil {
		s.logger.Error("ui embed sub", "error", err)
		return
	}
	fileServer := http.FileServer(http.FS(sub))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Static assets (JS, CSS, images) have a dot in the last path segment.
		// Everything else that isn't an API path is the SPA shell.
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if _, statErr := fs.Stat(sub, path); statErr != nil {
			// Path not in embedded FS → serve index.html for client-side routing.
			http.ServeFileFS(w, r, sub, "index.html")
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
