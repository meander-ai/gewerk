package ui

import (
	_ "embed"
	"html/template"
	"net/http"

	"github.com/easyt1ger/gewerk/internal/brand"
	"github.com/easyt1ger/gewerk/internal/registry"
)

//go:embed board.html
var boardHTML string

var boardTmpl = template.Must(template.New("board").Parse(boardHTML))

// boardData ist, was die Seite anzeigt.
type boardData struct {
	Brand   string
	Root    string
	Columns []registry.Column
	Fanout  map[string]*registry.FanoutView
	// Moves nennt je Aufgabe die erlaubten Ziele — die Knöpfe der Seite
	// entstehen daraus und nicht aus einer festen Liste.
	Moves map[string][]string
	Err   string
}

// board rendert das Board.
//
// Es liest über dasselbe Kommando wie die CLI (`board.show`) und schreibt
// überhaupt nicht: jeder Knopf ruft eine der erzeugten Routen auf. Die Seite
// kennt kein Kommando beim Namen außer dem, das sie anzeigt.
func (s *Server) board(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	d := boardData{Brand: brand.Name, Root: s.Root, Moves: map[string][]string{}}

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
	d.Columns, d.Fanout = bv.Columns, bv.Fanout
	for _, col := range bv.Columns {
		for _, t := range col.Tasks {
			d.Moves[t.ID] = ctx.Project.Config.AllowedNext(col.State)
		}
	}
	render(w, d)
}

func render(w http.ResponseWriter, d boardData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := boardTmpl.Execute(w, d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
