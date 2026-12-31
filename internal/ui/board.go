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

var boardTmpl = page("board", boardHTML)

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
