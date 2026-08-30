package ui

import (
	_ "embed"
	"html/template"
	"net/http"

	"github.com/easyt1ger/gewerk/internal/brand"
	"github.com/easyt1ger/gewerk/internal/projection"
	"github.com/easyt1ger/gewerk/internal/registry"
)

//go:embed chrome.html
var chromeHTML string

//go:embed team.html
var teamHTML string

//go:embed kontext.html
var kontextHTML string

var (
	teamTmpl    = page("team", teamHTML)
	kontextTmpl = page("kontext", kontextHTML)
)

// page baut eine Seite über dem gemeinsamen Gerüst.
//
// Kopf, Navigation und Stil stehen einmal in chrome.html. Drei Seiten mit drei
// Kopien davon liefen binnen einer Änderung auseinander, und die Abweichung
// fiele erst dem Nutzer auf.
func page(name, body string) *template.Template {
	return template.Must(template.New(name).Parse(chromeHTML + body))
}

// chrome ist, was jede Seite für Kopf und Navigation braucht.
type chrome struct {
	Brand string
	Root  string
	Nav   string
	Err   string
}

func (s *Server) chrome(nav string) chrome {
	return chrome{Brand: brand.Name, Root: s.Root, Nav: nav}
}

// run führt ein Kommando der Registry aus und gibt seine Antwort zurück.
//
// Auch die lesenden Seiten gehen durch die Registry und nicht an ihr vorbei.
// §5.1 nennt die Routen der UI ein Erzeugnis derselben Quelle; eine Seite, die
// sich ihre Daten selbst zusammensucht, wäre die zweite Wahrheit, die
// Invariante 3 ausschließt.
func (s *Server) run(name string, args registry.Args) (any, *registry.Ctx, error) {
	cmd, ok := registry.Lookup(name)
	if !ok {
		return nil, nil, errNoCommand(name)
	}
	ctx, err := s.context(cmd)
	if err != nil {
		return nil, nil, err
	}
	data, err := cmd.Effect(ctx, args)
	if err != nil {
		return nil, ctx, err
	}
	return data, ctx, nil
}

type errNoCommand string

func (e errNoCommand) Error() string { return string(e) + " fehlt in der Registry" }

// teamData ist, was die Team-Seite anzeigt.
type teamData struct {
	chrome
	Team *registry.TeamView
}

func (s *Server) team(w http.ResponseWriter, r *http.Request) {
	d := teamData{chrome: s.chrome("team"), Team: &registry.TeamView{}}
	data, _, err := s.run("team", registry.Args{})
	if err != nil {
		d.Err = err.Error()
	} else if v, ok := data.(*registry.TeamView); ok {
		d.Team = v
	}
	renderPage(w, teamTmpl, d)
}

// kontextData ist, was die Kontext-Seite anzeigt.
type kontextData struct {
	chrome
	Tasks   []*projection.Task
	Roles   []string
	Task    string
	Role    string
	Explain bool
	View    *registry.ContextView
	// Report ist der gerenderte --explain-Bericht. Er entsteht im Handler und
	// nicht in der Vorlage: die Vorlage soll keine Berichte formatieren.
	Report string
}

// kontext zeigt den gerenderten Prompt einer Aufgabe für eine Rolle.
//
// Die Frage nach jedem schiefgelaufenen Lauf ist "was hat er eigentlich
// gesehen". Sie im Browser zu beantworten statt im Terminal ist der ganze
// Zweck dieser Seite — gerendert wird über dasselbe Kommando wie in der CLI.
func (s *Server) kontext(w http.ResponseWriter, r *http.Request) {
	d := kontextData{chrome: s.chrome("kontext")}
	d.Task = r.URL.Query().Get("task")
	d.Role = r.URL.Query().Get("role")
	d.Explain = r.URL.Query().Get("explain") != ""

	board, ctx, err := s.run("board.show", registry.Args{})
	if err != nil {
		d.Err = err.Error()
		renderPage(w, kontextTmpl, d)
		return
	}
	if bv, ok := board.(*registry.BoardView); ok {
		for _, col := range bv.Columns {
			d.Tasks = append(d.Tasks, col.Tasks...)
		}
		for _, col := range bv.Stranded {
			d.Tasks = append(d.Tasks, col.Tasks...)
		}
	}
	d.Roles = ctx.Project.Config.RoleNames()

	// Ohne Auswahl die erste Aufgabe und die erste Rolle — die Seite soll
	// etwas zeigen, nicht ein leeres Formular.
	if d.Task == "" && len(d.Tasks) > 0 {
		d.Task = d.Tasks[0].ID
	}
	if d.Role == "" && len(d.Roles) > 0 {
		d.Role = d.Roles[0]
	}
	if d.Task == "" || d.Role == "" {
		renderPage(w, kontextTmpl, d)
		return
	}

	args := registry.Args{"task": d.Task, "role": d.Role}
	if d.Explain {
		args["explain"] = "true"
	}
	data, _, err := s.run("context", args)
	if err != nil {
		d.Err = err.Error()
		renderPage(w, kontextTmpl, d)
		return
	}
	if v, ok := data.(*registry.ContextView); ok {
		d.View = v
		if v.Explain != nil {
			d.Report = v.Explain.Text()
		}
	}
	renderPage(w, kontextTmpl, d)
}

func renderPage(w http.ResponseWriter, t *template.Template, d any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.Execute(w, d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
