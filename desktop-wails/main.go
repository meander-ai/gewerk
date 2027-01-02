// Command gewerk-desktop ist die native Standalone-App (ADR 0036).
//
// Sie ist ein eigenes Modul mit eigener go.mod, damit die Wails-
// Abhängigkeiten (cgo, webkit2gtk) nicht das Hauptmodul und seine
// Testlandschaft mitziehen. Der Modulname liegt unter dem Präfix des
// Hauptmoduls, damit die internal-Importe regelkonform bleiben; die
// replace-Direktive bindet das Hauptmodul aus dem Elternverzeichnis ein.
//
// Architektur: Wails liefert das Fenster (System-Webview, unter Linux
// webkit2gtk), die Oberfläche kommt unverändert vom bestehenden
// localhost-Server der Hülle aus internal/desktop. Der Grund ist
// erfahren, nicht geraten: Über wails:// lädt die Webview Ressourcen
// über absolute Pfade zwar korrekt, folgt aber keinen HTTP-Redirects.
// Die bestehende UI ist für HTTP gebaut (Redirects, htmx, SSE) und soll
// es bleiben — statt sie auf wails:// umzubiegen, navigiert eine kleine
// Brücke die Webview beim Start auf den localhost-Server. Dort läuft
// alles exakt wie in der Chromium-Variante, nur das Fenster ist nativ.
// Dieselbe Server-Schicht kann später auch native Wails-Bindings
// ergänzen, ohne die Oberfläche anzufassen.
//
// Bauen (webkit2gtk-4.1 auf diesem System; das Tag "production" setzt
// sonst das wails CLI, hier steht es ausdrücklich dabei):
//
//	go build -tags "webkit2_41 production" -o gewerk-desktop .
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/desktop"
	"github.com/meander-ai/gewerk/internal/workspace"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

// statusLog ist eine optionale Diagnose: Mit GEWERK_DESKTOP_LOG=1 schreibt
// jede Anfrage Methode, Pfad und Status nach stderr. Gehängt ist sie am
// localhost-Server, somit zeigt sie die echten Requests der Oberfläche.
func statusLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		fmt.Fprintf(os.Stderr, "%s %s -> %d location=%q\n",
			r.Method, r.URL.Path, sw.status, w.Header().Get("Location"))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func main() {
	// Dieselbe Neutralisierung wie in der Chromium-Variante: Geerbtes
	// GEWERK_ROOT/GEWERK_WORKSPACE würde alle Projekte auf einen Ort
	// lenken (ADR 0036).
	desktop.NeutralisiereUmgebung()

	home, err := workspace.Home()
	if err != nil {
		fmt.Fprintln(os.Stderr, "zentrale ablage:", err)
		os.Exit(1)
	}
	app := desktop.New(home, nil)
	// Diese Binary bietet native Dialoge; die Übersicht rendert deshalb
	// den Knopf „Code verknüpfen“ (die Chromium-Variante lässt das Feld
	// leer und zeigt ihn nicht).
	app.NativeDialoge = true
	nativ := &nativeAPI{home: home}

	// Der Oberflächen-Server: derselbe Handler wie in der
	// Chromium-Variante, auf der Loopback-Schnittstelle mit freiem Port.
	// Vorangestellt ist allein der Mux für die nativen Endpunkte; alles
	// andere fällt unverändert an die Hülle durch.
	handler := app.Handler()
	if os.Getenv("GEWERK_DESKTOP_LOG") != "" {
		handler = statusLog(handler)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/nativ/workspace-dialog", nativ.workspaceDialog)
	mux.HandleFunc("/nativ/update", nativ.update)
	mux.Handle("/", handler)
	handler = mux
	ln, err := app.Listen()
	if err != nil {
		fmt.Fprintln(os.Stderr, "server:", err)
		os.Exit(1)
	}
	defer ln.Close()
	srv := &http.Server{Handler: handler}
	defer srv.Close()
	go func() { _ = srv.Serve(ln) }()
	base := fmt.Sprintf("http://%s", ln.Addr())
	fmt.Fprintf(os.Stderr, "App läuft auf %s/ (Projekte: %s/projekte)\n", base, base)

	// Die Brücke: Der erste Request erreicht die Webview über wails://.
	// Statt eines HTTP-Redirects (den die Webview dort nicht folgt)
	// navigiert ein Einzeiler per JavaScript auf den localhost-Server —
	// inklusive Pfad und Query, damit auch direkte Einstiege funktionieren.
	bridge := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target := base + r.URL.Path
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		js, _ := json.Marshal(target)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<!doctype html><meta charset=\"utf-8\"><title>%s</title><script>location.replace(%s)</script>", brand.Name, js)
	})

	err = wails.Run(&options.App{
		Title:  brand.Name,
		Width:  1280,
		Height: 800,
		AssetServer: &assetserver.Options{
			Handler: bridge,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup: func(ctx context.Context) {
			// Ab hier darf der native Dialog den Fenster-Kontext
			// benutzen; vorher antwortet der Endpunkt mit 503.
			nativ.setContext(ctx)
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "app:", err)
		os.Exit(1)
	}
}
