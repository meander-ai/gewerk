package ui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"path"
	"strings"

	"github.com/easyt1ger/gewerk/internal/brand"
	"github.com/easyt1ger/gewerk/internal/config"
	"github.com/easyt1ger/gewerk/internal/engine"
	"github.com/easyt1ger/gewerk/internal/projection"
	"github.com/easyt1ger/gewerk/internal/registry"
	"github.com/easyt1ger/gewerk/internal/task"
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

//go:embed rolle.html
var rolleHTML string

var rolleTmpl = page("rolle", rolleHTML)

// rolleData ist, was die Rollenseite anzeigt.
type rolleData struct {
	chrome
	Role  string
	Spec  string
	Brief *engine.Brief
	// BriefDir ist das Verzeichnis der Beschreibungsdatei — für den Vorschlag,
	// welcher Scope fehlt.
	BriefDir  string
	HasTasks  bool
	Bausteine []string
}

// rolle zeigt eine Rolle zum Bearbeiten: ihre Beschreibung und ihr JSON.
//
// Zwei Textfelder statt eines Formulars mit zwanzig Eingaben. Ein Formular
// müsste jedes Feld der Rolle kennen und liefe der Config hinterher, sobald
// eines dazukommt; das JSON ist ohnehin die kanonische Form (ADR 0002), und
// wer es hier sieht, kann es aus der Datei kopieren und umgekehrt.
func (s *Server) rolle(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/rolle/")
	d := rolleData{chrome: s.chrome("team"), Role: name, Bausteine: layerBeispiele}
	if name == "" {
		http.Redirect(w, r, "/team", http.StatusSeeOther)
		return
	}

	cmd, _ := registry.Lookup("team")
	ctx, err := s.context(cmd)
	if err != nil {
		d.Err = err.Error()
		renderPage(w, rolleTmpl, d)
		return
	}
	spec, ok := ctx.Project.Config.Roles[name]
	if !ok {
		d.Err = fmt.Sprintf("%q ist keine Rolle dieses Projekts", name)
		renderPage(w, rolleTmpl, d)
		return
	}
	// Eingerückt, damit es sich im Textfeld bearbeiten lässt — die
	// Hausschreibweise der Config gilt für die Datei, nicht für ein Eingabefeld.
	if raw, err := json.MarshalIndent(spec, "", "  "); err == nil {
		d.Spec = string(raw)
	}
	if b, err := ctx.Project.ReadBrief(name); err == nil {
		d.Brief = b
		d.BriefDir = path.Dir(b.Path)
	}
	if board, err := ctx.Project.Board(); err == nil {
		d.HasTasks = len(board.Tasks()) > 0
	}
	renderPage(w, rolleTmpl, d)
}

// layerBeispiele sind die Layer-Typen aus §4.7 in ihrer Schreibweise. Sie
// stehen als Gedächtnisstütze auf der Seite: den Namen eines Layers
// nachzuschlagen ist der einzige Grund, die Doku zu öffnen.
var layerBeispiele = []string{
	`{"type": "kb", "paths": ["docs/**"]}`,
	`{"type": "workflow"}`,
	`{"type": "roleBrief", "path": "roles/NAME.md"}`,
	`{"type": "taskSections", "sections": ["Beschreibung"]}`,
	`{"type": "taskRefs"}`,
	`{"type": "lastRejection"}`,
}

//go:embed aufgabe.html
var aufgabeHTML string

var aufgabeTmpl = page("aufgabe", aufgabeHTML)

// aufgabeData ist, was die Aufgabenseite anzeigt.
type aufgabeData struct {
	chrome
	ID       string
	Title    string
	State    string
	Path     string
	Drift    string
	Roles    []string
	Sections []abschnitt
}

// abschnitt ist ein Abschnitt samt der Frage, wer ihn eigentlich liest.
type abschnitt struct {
	Name string
	Body string
	// Present unterscheidet einen leeren Abschnitt von einem, den es nicht
	// gibt — §4.8 lässt beides zu, und der Prompt weist sie verschieden aus.
	Present bool
	// Wanted nennt die Rollen, deren `taskSections`-Layer ihn anfordert.
	// Ohne diese Angabe schriebe man Prosa, ohne zu wissen, ob sie jemals in
	// einem Prompt landet.
	Wanted []string
}

// aufgabe zeigt die Prosa einer Aufgabe zum Bearbeiten.
//
// Aufgeführt werden nicht nur die Abschnitte, die in der Datei stehen, sondern
// auch die, die eine Rolle anfordert und die noch fehlen. Genau die sind der
// Grund, warum ein Prompt dünn bleibt, und in der Datei sieht man sie nicht:
// sie sind ja nicht da.
func (s *Server) aufgabe(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/aufgabe/")
	d := aufgabeData{chrome: s.chrome("board"), ID: id}
	if id == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	cmd, _ := registry.Lookup("task.show")
	ctx, err := s.context(cmd)
	if err != nil {
		d.Err = err.Error()
		renderPage(w, aufgabeTmpl, d)
		return
	}
	view, err := cmd.Effect(ctx, registry.Args{"task": id})
	if err != nil {
		d.Err = err.Error()
		renderPage(w, aufgabeTmpl, d)
		return
	}
	tv, ok := view.(*registry.TaskView)
	if !ok {
		d.Err = "unerwartete Antwort von task.show"
		renderPage(w, aufgabeTmpl, d)
		return
	}
	d.Title, d.State, d.Path = tv.Title, tv.State, tv.Path
	if tv.CachedState != tv.State {
		d.Drift = fmt.Sprintf("Das Frontmatter steht auf %q, das Log auf %q — das Log gilt.",
			tv.CachedState, tv.State)
	}

	t, err := task.Find(ctx.Project.TasksDir(), id)
	if err != nil {
		d.Err = err.Error()
		renderPage(w, aufgabeTmpl, d)
		return
	}
	d.Roles = ctx.Project.Config.RoleNames()
	d.Sections = abschnitteVon(t, ctx.Project.Config)
	renderPage(w, aufgabeTmpl, d)
}

// abschnitteVon führt zusammen, was in der Datei steht, und was die Rollen
// anfordern — in dieser Reihenfolge, damit die Datei die Ordnung vorgibt.
func abschnitteVon(t *task.Task, cfg *config.Config) []abschnitt {
	wanted := map[string][]string{}
	for _, role := range cfg.RoleNames() {
		for _, l := range cfg.Roles[role].Layers {
			if l.Type != config.LayerTaskSections {
				continue
			}
			for _, name := range l.Sections {
				wanted[strings.ToLower(name)] = append(wanted[strings.ToLower(name)], role)
			}
		}
	}

	var out []abschnitt
	seen := map[string]bool{}
	for _, s := range task.Sections(t.Body) {
		key := strings.ToLower(s.Name)
		seen[key] = true
		out = append(out, abschnitt{Name: s.Name, Body: strings.Trim(s.Body, "\n"),
			Present: true, Wanted: wanted[key]})
	}
	for _, role := range cfg.RoleNames() {
		for _, l := range cfg.Roles[role].Layers {
			if l.Type != config.LayerTaskSections {
				continue
			}
			for _, name := range l.Sections {
				if key := strings.ToLower(name); !seen[key] {
					seen[key] = true
					out = append(out, abschnitt{Name: name, Wanted: wanted[key]})
				}
			}
		}
	}
	return out
}
