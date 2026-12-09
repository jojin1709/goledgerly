package server

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:ui_dist
var uiDistFS embed.FS

// HasEmbeddedUI reports whether a compiled React production bundle (index.html)
// is embedded in this binary.
func HasEmbeddedUI() bool {
	_, err := fs.Stat(uiDistFS, "ui_dist/index.html")
	return err == nil
}

func spaFallbackHandler() http.Handler {
	sub, err := fs.Sub(uiDistFS, "ui_dist")
	if err != nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Never fall back to index.html for unknown /api/... routes.
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]string{
					"code":    "not_found",
					"message": "API endpoint not found",
				},
			})
			return
		}

		if !HasEmbeddedUI() {
			http.NotFound(w, r)
			return
		}

		cleanPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if cleanPath == "" || cleanPath == "." {
			serveIndexHTML(w, sub)
			return
		}

		info, statErr := fs.Stat(sub, cleanPath)
		if statErr == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}

		// Missing static asset with a file extension must return 404, not index.html.
		if path.Ext(cleanPath) != "" {
			http.NotFound(w, r)
			return
		}

		serveIndexHTML(w, sub)
	})
}

func serveIndexHTML(w http.ResponseWriter, sub fs.FS) {
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
