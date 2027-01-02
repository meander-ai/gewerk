package ui

import (
	_ "embed"
	"net/http"
	"strconv"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/registry"
)

//go:embed board.html
var boardHTML string

//go:embed boardtask.html
var boardTaskHTML string

//go:embed mobileboard.html
var mobileBoardHTML string

//go:embed boardrecovery.html
var boardRecoveryHTML string

var boardTmpl = page("board", boardHTML+boardTaskHTML+mobileBoardHTML+boardRecoveryHTML)

// boardData ist, was die Seite anzeigt.
type boardData struct {
	chrome
	Columns []registry.Column
	Fanout  map[string]*registry.FanoutView
	// Moves nennt je Aufgabe die erlaubten Ziele — die Knöpfe der Seite
	// entstehen daraus und nicht aus einer festen Liste.
	Moves map[string][]string
	// Start und End dürfen nicht entfallen (§4.2: genau einer von jedem).
	// Die Seite blendet die Knöpfe aus, statt sie anzubieten und den Server
	// nein sagen zu lassen.
	Start string
	End   string
	// States ist die Spaltenfolge — das Ziel, das beim Abräumen zur Wahl
	// steht.
	States []string
	// Stranded sind Aufgaben in Spalten, die board.states nicht mehr kennt.
	Stranded []engine.StrandedColumn
	// NextID ist eine freie Kennung als Vorschlag für das Anlegen-Formular.
	NextID string
}

// board rendert das Board unter /board; die Startseite / gehört den Sprints
// (R-G, Task 6).
//
// Es liest über dasselbe Kommando wie die CLI (`board.show`) und schreibt
// überhaupt nicht: jeder Knopf ruft eine der erzeugten Routen auf. Die Seite
// kennt kein Kommando beim Namen außer dem, das sie anzeigt.
func (s *Server) board(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/board" {
		http.NotFound(w, r)
		return
	}
	d := boardData{chrome: s.chrome(r, "board", true), Moves: map[string][]string{}}
	// Das Board trägt seit der Design-System-Überarbeitung den Pilot-Scope
	// (Penpot "04 Seiten" → "Board · Desktop"/"Board · Recovery"); der mobile
	// Scope "board" bleibt davon unberührt (TestMobileScopeNurStartUndBoard).
	d.Pilot = true
	s.enableMobile(&d.chrome, "board")

	cmd, ok := registry.Lookup("board.show")
	if !ok {
		d.Err = "board.show fehlt in der Registry"
		render(w, d)
		return
	}
	ctx, err := s.context(cmd)
	if err != nil {
		d.Err = err.Error()
		render(w, d)
		return
	}
	data, err := cmd.Effect(ctx, registry.Args{})
	if err != nil {
		d.Err = err.Error()
		render(w, d)
		return
	}
	bv, ok := data.(*registry.BoardView)
	if !ok {
		d.Err = "unerwartete Antwort von board.show"
		render(w, d)
		return
	}
	d.Columns, d.Fanout, d.Stranded = bv.Columns, bv.Fanout, bv.Stranded
	d.NextID = nextID(bv.Columns, bv.Stranded)
	d.Start = ctx.Project.Config.Board.Start
	d.End = ctx.Project.Config.Board.End
	d.States = ctx.Project.Config.Board.States
	for _, col := range bv.Columns {
		for _, t := range col.Tasks {
			d.Moves[t.ID] = ctx.Project.Config.AllowedNext(col.State)
		}
	}
	render(w, d)
}

func render(w http.ResponseWriter, d boardData) { renderPage(w, boardTmpl, d) }

// boardTaskDaten speist die Aufgabenkarten des Boards: das Partial boardTask
// (boardtask.html) für die Desktop-Spalten und das Partial mobileBoardTask
// (mobileboard.html) für das mobile Board. Produktion und Fixture-Generator
// (cmd/fixtures) setzen dieselben Felder; die Karten behalten die Verhaltens-
// haken der Seite (Klasse task und data-task für taskOf, move/advance-
// Aufrufsignaturen, Kontext-Link).
type boardTaskDaten struct {
	Task   *projection.Task
	State  string
	Brand  string
	Moves  []string
	Fanout *registry.FanoutView
	End    string
}

// boardTaskData baut die Kartendaten im Template aus der Spalte und den
// seitengenauen Maps, damit das Partial ohne Zugriff auf die umgebende
// Seite rendert (gleiches Muster wie sprintTaskRow in sprints.go). Dieselben
// Daten speisen boardTask und mobileBoardTask.
func boardTaskData(t *projection.Task, state, brandName string, moves map[string][]string, fanout map[string]*registry.FanoutView, end string) boardTaskDaten {
	return boardTaskDaten{Task: t, State: state, Brand: brandName,
		Moves: moves[t.ID], Fanout: fanout[t.ID], End: end}
}

// mobileBoardColumnDaten speist das Partial mobileBoardColumn
// (mobileboard.html) für eine Spalte des mobilen Boards. Die Karte je Aufgabe
// entsteht daraus über boardTaskData wie in der Desktop-Spalte.
type mobileBoardColumnDaten struct {
	State  string
	Tasks  []*projection.Task
	Brand  string
	Moves  map[string][]string
	Fanout map[string]*registry.FanoutView
	End    string
}

// mobileBoardColumnData baut die Spaltendaten im Template aus der Spalte und
// den Seitendaten, damit das Partial ohne Zugriff auf die umgebende Seite
// rendert. state spiegelt col.State (die Range-Variable des Originals).
func mobileBoardColumnData(col registry.Column, state string, d boardData) mobileBoardColumnDaten {
	return mobileBoardColumnDaten{State: state, Tasks: col.Tasks, Brand: d.Brand,
		Moves: d.Moves, Fanout: d.Fanout, End: d.End}
}

// nextID schlägt die nächste freie Zahl vor.
//
// Kein Zwang und keine Vergabe — §2 lässt die Kennung dem Menschen. Aber wer
// eine Aufgabe anlegt, soll nicht erst nachsehen müssen, welche Nummer frei
// ist.
func nextID(cols []registry.Column, stranded []engine.StrandedColumn) string {
	high := 0
	consider := func(ts []*projection.Task) {
		for _, t := range ts {
			if n, err := strconv.Atoi(t.ID); err == nil && n > high {
				high = n
			}
		}
	}
	for _, c := range cols {
		consider(c.Tasks)
	}
	for _, c := range stranded {
		consider(c.Tasks)
	}
	return strconv.Itoa(high + 1)
}
