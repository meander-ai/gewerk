// Package desktop macht aus den zentralen Projekten eine öffenbare App
// (ADR 0036): ein eigener Prozess, ein eigenes Fenster, eine Projekt-
// Übersicht als Einstieg.
//
// Die Hülle verändert die bestehende UI nicht. Sie beantwortet genau drei
// eigene Routen — "/" (Einstieg), "/projekte" (Übersicht) und "/open"
// (Projekt wählen) — und reicht alles andere an den ui.Server des gewählten
// Projekts durch. Board, Aufgaben, Läufe und die API bleiben damit derselbe
// Code wie unter `gewerk ui`; es gibt keinen zweiten Schreibpfad (§2,
// Invariante 3). Der Handler je Projekt wird einmal gebaut und zwischengespeichert.
package desktop

import (
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/ui"
	"github.com/meander-ai/gewerk/internal/workspace"
)

// cookieProjekt nennt das Cookie, in dem der gewählte Projektname liegt.
// Der Name statt des Pfads: Die Registry bleibt die eine Wahrheit darüber,
// wo ein Projekt liegt; ein Cookie mit Pfad wäre eine zweite, die apart
// laufen könnte.
const cookieProjekt = "gewerk_projekt"

// App ist die Desktop-Hülle um die zentralen Projekte.
type App struct {
	Home string
	Now  func() time.Time
	// NativeDialoge sagt der Übersicht, dass die App native Dialoge
	// anbietet (POST /nativ/...). Gesetzt wird es nur von der Wails-App;
	// die Chromium-Variante hat keine nativen Dialoge und zeigt den
	// Knopf deshalb nicht. Die Route selbst liegt nicht in diesem Paket,
	// damit das Hauptmodul frei von cgo-Abhängigkeiten bleibt.
	NativeDialoge bool

	mu       sync.Mutex
	handlers map[string]http.Handler // Projektwurzel → ui.Handler
}

// New baut die Hülle über der zentralen Ablage.
func New(home string, now func() time.Time) *App {
	if now == nil {
		now = time.Now
	}
	return &App{Home: home, Now: now, handlers: map[string]http.Handler{}}
}

// handler liefert den ui.Handler für eine Projektwurzel, aus dem Cache.
func (a *App) handler(root string) http.Handler {
	a.mu.Lock()
	defer a.mu.Unlock()
	if h, ok := a.handlers[root]; ok {
		return h
	}
	// Die Übersicht-URL setzt der Hülle den Projektwechsel in die
	// Navigationsleiste jedes Boards (ADR 0036). Unter `gewerk ui` bleibt
	// das Feld leer, weil es dort genau ein Projekt gibt.
	h := (&ui.Server{Root: root, Now: a.Now, UebersichtURL: "/projekte"}).Handler()
	a.handlers[root] = h
	return h
}

// rootFor löst den Wunsch des Request nach einem Projekt auf. Das Cookie
// gewinnt; ohne Cookie gilt das aktive Projekt der Registry, und ohne
// auch das das erste in der Liste. "" heißt: kein Projekt vorhanden.
func (a *App) rootFor(r *http.Request) string {
	names, reg, err := workspace.List(a.Home)
	if err != nil || len(names) == 0 {
		return ""
	}
	wunsch := ""
	if c, err := r.Cookie(cookieProjekt); err == nil {
		wunsch = c.Value
	}
	if wunsch == "" {
		if active, err := workspace.Active(a.Home); err == nil {
			wunsch = active
		}
	}
	if e, ok := reg.Projects[wunsch]; ok {
		return e.Root
	}
	// Ein Cookie auf ein gelöschtes oder umbenanntes Projekt darf nicht
	// zum Fehler werden: zurück auf das, was die Registry als aktiv führt.
	if active, err := workspace.Active(a.Home); err == nil {
		if e, ok := reg.Projects[active]; ok {
			return e.Root
		}
	}
	return reg.Projects[names[0]].Root
}

// Handler baut die Routen der Hülle.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/projekte", a.uebersicht)
	mux.HandleFunc("/open", a.open)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Nur der Einstieg gehört der Hülle: Wer noch kein Projekt gewählt
		// hat, sieht zuerst die Übersicht statt eines fremden Boards.
		if r.URL.Path == "/" {
			if _, err := r.Cookie(cookieProjekt); err != nil {
				http.Redirect(w, r, "/projekte", http.StatusSeeOther)
				return
			}
		}
		root := a.rootFor(r)
		if root == "" {
			http.Redirect(w, r, "/projekte", http.StatusSeeOther)
			return
		}
		a.handler(root).ServeHTTP(w, r)
	})
	return mux
}

// open merkt sich die Projektwahl und schickt auf das Board.
func (a *App) open(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	_, reg, err := workspace.List(a.Home)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if _, ok := reg.Projects[name]; !ok {
		http.Error(w, fmt.Sprintf("projekt %q ist nicht in der registry", name), http.StatusNotFound)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieProjekt, Value: name,
		Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/board", http.StatusSeeOther)
}

// Listen startet den Server auf einem freien Port der Loopback-Schnittstelle.
// Die Adresse 127.0.0.1 ist kein Default, sondern die Grenze: Die App ist
// lokal, und kein Board soll je auf einer öffentlichen Schnittstelle liegen.
func (a *App) Listen() (net.Listener, error) {
	return net.Listen("tcp", "127.0.0.1:0")
}

// Startseite ist der Titel der Übersicht, zugleich der Fenstertitel.
func (a *App) Startseite() string { return brand.Name }
