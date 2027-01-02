package desktop

import (
	_ "embed"
	"html/template"
	"net/http"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/version"
	"github.com/meander-ai/gewerk/internal/workspace"
)

//go:embed projekte.html
var projekteHTML string

var projekteTemplate = template.Must(template.New("projekte").Parse(projekteHTML))

// projektZeile ist ein Projekt in der Übersicht.
type projektZeile struct {
	Name      string
	Workspace string
	Created   string
	Active    bool
}

// uebersicht listet die zentralen Projekte. Sie ist bewusst eine eigene,
// kleine Seite statt eines Umbaus der Board-UI: Die Hülle soll den
// bestehenden Code unverändert lassen (ADR 0036).
func (a *App) uebersicht(w http.ResponseWriter, r *http.Request) {
	names, reg, err := workspace.List(a.Home)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	active, _ := workspace.Active(a.Home)
	data := struct {
		Brand         string
		Home          string
		Version       string
		NativeDialoge bool
		Projekte      []projektZeile
	}{Brand: brand.Name, Home: a.Home, Version: version.Number, NativeDialoge: a.NativeDialoge}
	for _, name := range names {
		e := reg.Projects[name]
		data.Projekte = append(data.Projekte, projektZeile{
			Name: name, Workspace: e.Workspace, Created: e.Created,
			Active: name == active,
		})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := projekteTemplate.Execute(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
