// Package ui embeds the built React UI assets. A committed placeholder
// index.html keeps the embed valid on fresh clones; `make ui-build`
// replaces it with the real build output.
package ui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed dist/*
var dist embed.FS

// FileServer returns a handler serving embedded UI assets with SPA fallback.
func FileServer() http.Handler {
	// fs.Sub only fails on invalid path syntax; "dist" is always valid.
	sub, _ := fs.Sub(dist, "dist")

	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleanPath := path.Clean(r.URL.Path)
		if cleanPath == "." {
			cleanPath = "/"
		}

		// For SPA routes, serve the index unless the path looks like an
		// asset. Rewriting to "/" (not "/index.html") avoids FileServer's
		// canonical redirect, which would loop back here forever.
		if !strings.Contains(path.Base(cleanPath), ".") {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}

		fileServer.ServeHTTP(w, r)
	})
}
