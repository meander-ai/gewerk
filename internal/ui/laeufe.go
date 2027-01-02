package ui

import (
	_ "embed"
	"net/http"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/registry"
)

//go:embed laeufe.html
var laeufeHTML string

// Die Laufansicht ist derselbe Block wie auf der Aufgabenseite.
var laeufeTmpl = page("laeufe", laeufeHTML+verlaufHTML)

// laeufeData ist die Laufliste oder eine einzelne Laufansicht.
type laeufeData struct {
	chrome
	// Einzeln: /lauf/<id>; sonst die Liste.
	Einzeln bool
	ID      string
	Lauf    *registry.RunView
	Dauer   string

	Runs   []registry.RunSummary
	Task   string
	Role   string
	Failed bool
}

// dauerVon sagt, wie lange ein Lauf gedauert hat. Ohne Ende leer; die
// Laufansicht sagt dann "offen".
func dauerVon(rv *registry.RunView) string {
	if rv.Finished == "" {
		return ""
	}
	a, e1 := time.Parse(time.RFC3339, rv.Started)
	b, e2 := time.Parse(time.RFC3339, rv.Finished)
	if e1 != nil || e2 != nil {
		return ""
	}
	return b.Sub(a).Round(time.Second).String()
}

// laeufe bedient /lauf/ (Liste mit Filtern) und /lauf/<id>.
//
// Die Kennung aus der URL geht ungeprüft an run.show; ob sie ein
// Laufverzeichnis meint, entscheidet engine.RunDir.
func (s *Server) laeufe(w http.ResponseWriter, r *http.Request) {
	d := laeufeData{chrome: s.chrome(r, "laeufe", true),
		ID: strings.Trim(strings.TrimPrefix(r.URL.Path, "/lauf"), "/")}
	// Liste und Einzellauf tragen seit der Design-System-Überarbeitung den
	// Pilot-Scope (Penpot "04 Seiten"); Markup und Stil-Blöcke bleiben wegen
	// der dichten Pins unangetastet, die Gestaltung kommt über body.pilot-
	// Overrides in app.css.
	d.Pilot = true
	if d.ID != "" {
		d.Einzeln = true
		data, _, err := s.run("run.show", registry.Args{"run": d.ID})
		if err != nil {
			d.Err = err.Error()
		} else if rv, ok := data.(*registry.RunView); ok {
			d.Lauf, d.Dauer = rv, dauerVon(rv)
		} else {
			d.Err = "unerwartete Antwort von run.show"
		}
		renderPage(w, laeufeTmpl, d)
		return
	}

	q := r.URL.Query()
	d.Task, d.Role, d.Failed = q.Get("task"), q.Get("role"), q.Get("failed") != ""
	args := registry.Args{}
	if d.Task != "" {
		args["task"] = d.Task
	}
	if d.Role != "" {
		args["role"] = d.Role
	}
	if d.Failed {
		args["failed"] = "true"
	}
	data, _, err := s.run("run.list", args)
	if err != nil {
		d.Err = err.Error()
	} else if v, ok := data.(*registry.RunListView); ok {
		d.Runs = v.Runs
	} else {
		d.Err = "unerwartete Antwort von run.list"
	}
	renderPage(w, laeufeTmpl, d)
}
