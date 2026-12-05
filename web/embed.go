// Package web embeds the built single-page app (web/build) and serves it.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:build
var buildFS embed.FS

// immutablePrefix holds the hashed assets Vite writes; a file there never
// changes under the same name.
const immutablePrefix = "/_app/immutable/"

// Handler serves the app: files of web/build as they are, and index.html for
// any other GET or HEAD path so that client routes survive a reload. Hashed
// assets are cached for a year; everything else is revalidated on each use.
// A missing file under /_app/ is a 404, not the app, so a stale asset
// reference fails visibly. Without a build it answers 503.
func Handler() http.Handler {
	files, err := fs.Sub(buildFS, "build")
	if err != nil {
		panic(err) // "build" is a valid literal path, so Sub cannot fail.
	}
	index, indexErr := fs.ReadFile(files, "index.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := path.Clean("/" + r.URL.Path)
		name := strings.TrimPrefix(p, "/")
		if name != "" && name != "index.html" {
			if st, err := fs.Stat(files, name); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, immutablePrefix) {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "no-cache")
				}
				http.ServeFileFS(w, r, files, name)
				return
			}
			if strings.HasPrefix(p, "/_app/") {
				http.NotFound(w, r)
				return
			}
		}
		if indexErr != nil {
			http.Error(w, "web app not built: run mise run web:build", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		if r.Method == http.MethodHead {
			return
		}
		w.Write(index)
	})
}
