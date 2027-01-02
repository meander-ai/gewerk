package ui

import (
	_ "embed"
	"html/template"
	"net/http"
	"strings"

	"github.com/meander-ai/gewerk/internal/adr"
	"github.com/meander-ai/gewerk/internal/registry"
)

//go:embed adrs.html
var adrsHTML string

var adrsTmpl = page("adrs", adrsHTML)

type adrMetadata struct {
	Key   string
	Value template.HTML
}

// adrData hält Liste und Detail zusammen. Die Liste kommt von adr.list, die
// Detaildaten von adr.show; die Seite liest keine ADR-Datei selbst.
type adrData struct {
	chrome
	Documents    []*adr.Document
	Timeline     []adr.TimelineEntry
	Selected     *adr.Document
	SelectedID   string
	Body         template.HTML
	Metadata     []adrMetadata
	Outgoing     []adr.Link
	Incoming     []adr.Link
	History      adr.History
	CanReplace   bool
	Filter       adr.Filter
	FilterActive bool
	Graph        adrGraph
}

// adrs bedient /adr/ und /adr/<kennung>. ADR-Dateien stehen nicht im
// Event-Log; die Seite ist deshalb bewusst nicht als Live-Seite markiert.
func (s *Server) adrs(w http.ResponseWriter, r *http.Request) {
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/adr"), "/")
	if strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	d := adrData{chrome: s.chrome(r, "adr", false), SelectedID: id,
		Documents: []*adr.Document{}, Timeline: []adr.TimelineEntry{}}
	// Die ADR-Seiten tragen seit der Design-System-Migration den
	// Pilot-Scope (Penpot "04 Seiten" → "ADR-Liste · Desktop" und
	// "ADR-Detail · Desktop"). Muster B wie bei Einstellungen, Probleme,
	// Aufgabe und Läufe: Die Bestands-Klassen, Stil-Blöcke und
	// JS-Haken bleiben wegen der dichten Pins unverändert
	// (class="adr-eintrag on", die adr-graph-Klassen des SVG, die
	// Formular-Haken und createADR/editADR/replaceADR); die Gestaltung
	// kommt über die body.pilot.adr-Overrides in app.css, scoped über die
	// seitenspezifische body-Klasse "adr" aus chrome.html.
	d.Pilot = true
	args := registry.Args{}
	if id == "" {
		query := r.URL.Query()
		d.Filter = adr.Filter{Query: query.Get("q"), Status: query.Get("status"),
			Topic: query.Get("topic"), From: query.Get("from"), To: query.Get("to")}
		d.FilterActive = !d.Filter.Empty()
		for _, key := range []string{"q", "status", "topic", "from", "to"} {
			if value := query.Get(key); value != "" {
				args[key] = value
			}
		}
	}
	data, _, err := s.run("adr.list", args)
	if err != nil {
		d.Err = err.Error()
		renderPage(w, adrsTmpl, d)
		return
	}
	list, ok := data.(*registry.ADRListView)
	if !ok {
		d.Err = "unerwartete Antwort von adr.list"
		renderPage(w, adrsTmpl, d)
		return
	}
	d.Documents, d.Timeline = list.Documents, list.Timeline
	if id == "" {
		renderPage(w, adrsTmpl, d)
		return
	}

	data, _, err = s.run("adr.show", registry.Args{"adr": id})
	if err != nil {
		d.Err = err.Error()
		renderPage(w, adrsTmpl, d)
		return
	}
	view, ok := data.(*registry.ADRView)
	if !ok {
		d.Err = "unerwartete Antwort von adr.show"
		renderPage(w, adrsTmpl, d)
		return
	}
	d.Selected = view.Document
	d.SelectedID = view.Document.ID
	d.CanReplace = !view.Document.IsReplaced()
	d.Outgoing, d.Incoming, d.History = view.Outgoing, view.Incoming, view.History
	d.Graph = buildADRGraph(view.Document, view.Outgoing, view.Incoming)
	d.Body = renderADRMarkdown(view.Document.Body, d.Documents)
	for _, field := range view.Document.Metadata {
		d.Metadata = append(d.Metadata, adrMetadata{Key: field.Key, Value: renderADRInline(field.Value, d.Documents)})
	}
	renderPage(w, adrsTmpl, d)
}
