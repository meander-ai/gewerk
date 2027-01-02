package ui

import (
	"embed"
	"net/http"
	"strings"
)

// Skripte und Styles liegen im Binär, nicht im Netz: die UI ist lokal und soll
// ohne Verbindung funktionieren. Herkunft und Prüfsummen stehen in
// static/HERKUNFT.md.
//
//go:embed static/*.js static/*.mjs static/*.css
var staticFS embed.FS

// staticHandler liefert eingebettete Dateien mit festem Content-Type. Das
// Pilot-Stylesheet wird nicht lang gecacht, damit Designänderungen nach einem
// Binary-Wechsel nicht an einer alten Browserkopie scheitern.
func staticHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/static/")
		if name == "" || strings.Contains(name, "/") {
			http.NotFound(w, r)
			return
		}
		raw, err := staticFS.ReadFile("static/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		switch {
		case strings.HasSuffix(name, ".js"), strings.HasSuffix(name, ".mjs"):
			// .mjs sind die gemeinsamen ES-Module (kb-interactive.mjs,
			// sprint-actions.mjs); Browser akzeptieren sie nur mit einem
			// JavaScript-MIME-Type.
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "max-age=86400")
		case strings.HasSuffix(name, ".css"):
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
		default:
			http.NotFound(w, r)
			return
		}
		w.Write(raw)
	})
}
