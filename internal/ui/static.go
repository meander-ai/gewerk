package ui

import (
	"embed"
	"net/http"
	"strings"
)

// Die Skripte liegen im Binär, nicht im Netz: die UI ist lokal und soll ohne
// Verbindung funktionieren. Herkunft und Prüfsummen stehen in static/HERKUNFT.md.
//
//go:embed static/*.js
var staticFS embed.FS

// staticHandler liefert die eingebetteten Skripte mit festem Content-Type —
// nichts wird aus der Dateiendung geraten.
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
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(raw)
	})
}
