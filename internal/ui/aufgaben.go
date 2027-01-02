package ui

import (
	_ "embed"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/registry"
	"github.com/meander-ai/gewerk/internal/task"
)

//go:embed aufgaben.html
var aufgabenHTML string

//go:embed verlauf.html
var verlaufHTML string

//go:embed kontext.html
var kontextHTML string

//go:embed kontextshell.html
var kontextshellHTML string

var aufgabenTmpl = page("aufgaben", aufgabenHTML+verlaufHTML+kontextHTML+kontextshellHTML)

// aufgabenData ist die Aufgabenansicht: links die Liste, rechts eine Aufgabe.
//
// Dieselbe Form wie die Einstellungen, und aus demselben Grund: die Liste ist
// der Ort, an dem man sucht, und rechts steht, was man gefunden hat. Der
// Kontext ist dabei kein eigener Reiter der Navigation mehr — er ist eine
// Sicht *auf eine Aufgabe*, und ohne Aufgabe gibt es ihn nicht.
type aufgabenData struct {
	chrome
	Spalten []registry.Column
	NextID  string

	// Ab hier nur gesetzt, wenn eine Aufgabe gewählt ist.
	Task       bool
	ID         string
	Title      string
	State      string
	Path       string
	Drift      string
	Moves      []string
	CanAdvance bool
	// Assignee ist die Default-Rolle aus dem Frontmatter; AssigneeUnknown
	// meint einen von Hand geschriebenen Namen, den die Config nicht kennt —
	// das Feld zeigt ihn als eigene Option, statt ihn still zu verlieren.
	Assignee        string
	AssigneeUnknown bool

	Tab      string
	Sections []abschnitt

	// Verlauf: links die Zeitleiste, rechts der gewählte Lauf.
	History *registry.HistoryView
	Lauf    *registry.RunView
	LaufID  string
	Dauer   string
	Laeufe  int

	Roles   []string
	Role    string
	Explain bool
	Format  string
	Desktop bool
	View    *registry.ContextView
	Report  string

	Messages     []kontextMessage
	MessageCount int
	BlockCount   int
	Tokens       int
	StableTokens int
	KB           *registry.KBSuggestView
	KBError      string
	TakeoverMode string
	Takeover     kontextTakeover
}

// aufgaben bedient die Liste und die einzelne Aufgabe.
func (s *Server) aufgaben(w http.ResponseWriter, r *http.Request) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/aufgabe"), "/")
	d := aufgabenData{ID: id, Tab: "verlauf"}
	switch r.URL.Query().Get("tab") {
	case "kontext":
		d.Tab = "kontext"
	case "text":
		d.Tab = "text"
	}
	// KB-Vorschläge enthalten aufwendigeren Kontextvergleiche und werden on
	// demand geladen. Eine SSE-Erneuerung des gesamten Main-Bereichs würde sie
	// bei jedem Log-Ereignis wiederholen und zugleich die Auswahl verwerfen.
	d.chrome = s.chrome(r, "aufgaben", d.Tab != "kontext")
	// Die Aufgabenseite trägt seit der Design-System-Überarbeitung für alle
	// Reiter den Pilot-Scope (Penpot "04 Seiten" → "Aufgabe · Desktop"); der
	// Kontext behält seinen eigenen Scope daneben. Die Gestaltung der
	// Bestands-Klassen (.zwei/.liste/.inhalt/.reiter/.abschnitt) kommt über
	// body.pilot-Overrides in app.css, die Verhaltens-Haken des Markups
	// (titel/data-alt, textarea[data-section], reiter class="on") bleiben
	// unverändert.
	d.Pilot = true

	board, ctx, err := s.run("board.show", registry.Args{})
	if err != nil {
		d.Err = err.Error()
		renderPage(w, aufgabenTmpl, d)
		return
	}
	bv, _ := board.(*registry.BoardView)
	d.Spalten = bv.Columns
	for _, c := range bv.Stranded {
		d.Spalten = append(d.Spalten, registry.Column{State: c.State + " (gestrandet)", Tasks: c.Tasks})
	}
	d.NextID = nextID(bv.Columns, bv.Stranded)
	cfg := ctx.Project.Config
	d.Roles = cfg.RoleNames()
	if id == "" {
		renderPage(w, aufgabenTmpl, d)
		return
	}

	view, err := s.runWith(ctx, "task.show", registry.Args{"task": id})
	if err != nil {
		d.Err = err.Error()
		renderPage(w, aufgabenTmpl, d)
		return
	}
	tv, ok := view.(*registry.TaskView)
	if !ok {
		d.Err = "unerwartete Antwort von task.show"
		renderPage(w, aufgabenTmpl, d)
		return
	}
	d.Task = true
	d.Title, d.State, d.Path, d.Moves = tv.Title, tv.State, tv.Path, tv.AllowedNext
	d.CanAdvance = tv.State != cfg.Board.End && !tv.Stranded
	d.Assignee = tv.Assignee
	d.AssigneeUnknown = tv.Assignee != "" && !slices.Contains(d.Roles, tv.Assignee)
	if tv.CachedState != tv.State {
		d.Drift = "Das Frontmatter steht auf " + tv.CachedState + ", das Log auf " + tv.State + " — das Log gilt."
	}

	if d.Tab == "verlauf" {
		s.verlauf(ctx, &d, r.URL.Query().Get("lauf"))
		renderPage(w, aufgabenTmpl, d)
		return
	}

	if d.Tab == "text" {
		t, err := task.Find(ctx.Project.TasksDir(), id)
		if err != nil {
			d.Err = err.Error()
		} else {
			d.Sections = abschnitteVon(t, cfg)
		}
		renderPage(w, aufgabenTmpl, d)
		return
	}

	// Der Kontext erhält erst nach erfolgreich geladener Aufgabe seinen
	// eigenen Penpot-Scope. Die übrigen Reiter bleiben unverändert. Der
	// mobile Scope wird wie bei den anderen Ansichten serverseitig gesetzt;
	// die CSS-Mediaquery entscheidet über die tatsächliche Darstellung.
	d.Pilot = true
	d.Kontext = true
	d.Desktop = r.URL.Query().Get("desktop") == "1"
	if !d.Desktop {
		d.Mobile = "context"
	}
	s.loadKontext(ctx, &d, r)
	renderPage(w, aufgabenTmpl, d)
}

// verlauf lädt die Zeitleiste und den gewählten Lauf.
//
// Ohne ?lauf= gilt der jüngste Lauf der Aufgabe. Die Kennung aus der URL geht
// ungeprüft an run.show; ob sie ein Laufverzeichnis meint, entscheidet
// engine.RunDir — die Seite liest keine Datei selbst.
func (s *Server) verlauf(ctx *registry.Ctx, d *aufgabenData, lauf string) {
	data, err := s.runWith(ctx, "task.history", registry.Args{"task": d.ID})
	if err != nil {
		d.Err = err.Error()
		return
	}
	hv, ok := data.(*registry.HistoryView)
	if !ok {
		d.Err = "unerwartete Antwort von task.history"
		return
	}
	d.History = hv
	for _, e := range hv.Entries {
		if e.Kind == "run" {
			d.Laeufe++
		}
	}
	if lauf == "" {
		for _, e := range hv.Entries {
			if e.Kind == "run" && e.Run != "" {
				lauf = e.Run
			}
		}
	}
	if lauf == "" {
		return
	}
	d.LaufID = lauf
	data, err = s.runWith(ctx, "run.show", registry.Args{"run": lauf})
	if err != nil {
		d.Err = err.Error()
		return
	}
	rv, ok := data.(*registry.RunView)
	if !ok {
		d.Err = "unerwartete Antwort von run.show"
		return
	}
	if rv.Task != d.ID {
		d.Err = fmt.Sprintf("Lauf %s gehört zu Aufgabe %s, nicht zu %s", lauf, rv.Task, d.ID)
		return
	}
	d.Lauf = rv
	d.Dauer = dauerVon(rv)
}

// runWith führt ein Kommando in einem schon geöffneten Projekt aus.
//
// Eine Seite, die drei Kommandos braucht, soll das Projekt nicht dreimal
// öffnen — jedes Öffnen liest die Config und faltet das Log.
func (s *Server) runWith(ctx *registry.Ctx, name string, args registry.Args) (any, error) {
	cmd, ok := registry.Lookup(name)
	if !ok {
		return nil, errNoCommand(name)
	}
	return cmd.Effect(ctx, args)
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
				k := strings.ToLower(name)
				wanted[k] = append(wanted[k], role)
			}
		}
	}
	var out []abschnitt
	seen := map[string]bool{}
	for _, s := range task.Sections(t.Body) {
		k := strings.ToLower(s.Name)
		seen[k] = true
		out = append(out, abschnitt{Name: s.Name, Body: strings.Trim(s.Body, "\n"),
			Present: true, Wanted: wanted[k]})
	}
	for _, role := range cfg.RoleNames() {
		for _, l := range cfg.Roles[role].Layers {
			if l.Type != config.LayerTaskSections {
				continue
			}
			for _, name := range l.Sections {
				if k := strings.ToLower(name); !seen[k] {
					seen[k] = true
					out = append(out, abschnitt{Name: name, Wanted: wanted[k]})
				}
			}
		}
	}
	return out
}

// abschnitt ist ein Abschnitt samt der Frage, wer ihn eigentlich liest.
type abschnitt struct {
	Name string
	Body string
	// Present unterscheidet einen leeren Abschnitt von einem, den es nicht
	// gibt — §4.8 lässt beides zu, und der Prompt weist sie verschieden aus.
	Present bool
	// Wanted nennt die Rollen, deren `taskSections`-Layer ihn anfordert.
	Wanted []string
}
