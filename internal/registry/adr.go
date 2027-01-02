package registry

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/meander-ai/gewerk/internal/adr"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/workspace"
)

// ADRListView ist die Antwort von adr.list.
type ADRListView struct {
	Documents []*adr.Document     `json:"documents"`
	Timeline  []adr.TimelineEntry `json:"timeline"`
}

// ADRView ist die Antwort von adr.show. Outgoing enthält auch Verweise aus dem
// Fließtext, Incoming die Quellen, die auf diese ADR verweisen.
type ADRView struct {
	Document *adr.Document `json:"document"`
	Outgoing []adr.Link    `json:"outgoing"`
	Incoming []adr.Link    `json:"incoming"`
	History  adr.History   `json:"history"`
}

func init() {
	commands = append(commands,
		Command{
			Name:         "adr.list",
			Summary:      "listet Architecture Decision Records und ihre Zeitfolge",
			NeedsProject: false,
			AgentVisible: false,
			Args: []Arg{
				{Name: "q", Type: TypeStr, Desc: "Volltextsuche; mehrere Begriffe werden mit UND verknüpft"},
				{Name: "status", Type: TypeStr, Desc: "Status; Groß-/Kleinschreibung wird ignoriert"},
				{Name: "topic", Type: TypeStr, Desc: "Thema aus dem Feld Betrifft"},
				{Name: "from", Type: TypeStr, Desc: "Datum von YYYY-MM-DD (inklusiv)"},
				{Name: "to", Type: TypeStr, Desc: "Datum bis YYYY-MM-DD (inklusiv)"},
			},
			Effect: func(c *Ctx, a Args) (any, error) {
				return adrList(c, a)
			},
			Human: adrListHuman,
		},
		Command{
			Name:         "adr.show",
			Summary:      "zeigt eine ADR mit Verweisen und Git-Änderungsverlauf",
			Args:         []Arg{{Name: "adr", Type: TypeStr, Required: true, Desc: "Kennung, etwa 0014 oder der Dateiname"}},
			NeedsProject: false,
			AgentVisible: false,
			Effect: func(c *Ctx, a Args) (any, error) {
				return adrShow(c, a.Str("adr"))
			},
			Human: adrShowHuman,
		},
	)
}

func adrList(c *Ctx, a Args) (*ADRListView, error) {
	docs, err := loadADR(adrRoot(c))
	if err != nil {
		return nil, err
	}
	filtered, err := adr.FilterDocuments(docs, adr.Filter{
		Query: a.Str("q"), Status: a.Str("status"), Topic: a.Str("topic"),
		From: a.Str("from"), To: a.Str("to"),
	})
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeADRInvalid, Message: err.Error(),
			Hint: "Datumsfilter verwenden das Format YYYY-MM-DD und von darf nicht nach bis liegen"}
	}
	return &ADRListView{Documents: filtered, Timeline: adr.Timeline(filtered)}, nil
}

func adrShow(c *Ctx, ref string) (*ADRView, error) {
	docs, err := loadADR(adrRoot(c))
	if err != nil {
		return nil, err
	}
	doc, err := adr.Find(docs, ref)
	if err != nil {
		if errors.Is(err, adr.ErrNotFound) {
			return nil, &engine.Error{
				Code: engine.CodeNoSuchADR, Message: fmt.Sprintf("keine ADR %q", ref),
				Hint: "`gewerk adr list` zeigt die vorhandenen Kennungen",
			}
		}
		return nil, err
	}
	return &ADRView{
		Document: doc, Outgoing: doc.References, Incoming: doc.Incoming,
		History: adr.ReadHistory(doc.Root, doc.Path),
	}, nil
}

func loadADR(root string) ([]*adr.Document, error) {
	docs, err := adr.Load(root)
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeADRInvalid, Message: err.Error(),
			Hint: "ADR-Dateien stehen unter docs/adr und folgen dem Markdown-Kopf der vorhandenen Einträge"}
	}
	return docs, nil
}

// adrRoot löst den Ort der ADR-Dateien auf. Repo-gebundene Projekte finden
// docs/adr über findDir ab dem Projekt-Root; zentrale Projekte (ADR 0036)
// haben ihre ADRs im verknüpften Workspace — derselbe Befund, den der
// Permit-Käfig mit der Registry-Auflösung gelöst hat: Ohne sie zeigte die
// ADR-Seite in `gewerk ui` und im Desktop für zentrale Projekte leer.
// GEWERK_WORKSPACE (Runner, Worktree) hat Vorrang, dann die
// Registry-Verknüpfung, sonst der übergebene Root. Die ADR-Kommandos brauchen
// kein Projekt (NeedsProject false); ihr Root ist dann das Arbeitsverzeichnis,
// und findDir wandert wie bisher aufwärts.
func adrRoot(c *Ctx) string {
	if ws := os.Getenv("GEWERK_WORKSPACE"); ws != "" {
		return ws
	}
	if ws := workspace.WorkspaceFor(c.Root); ws != "" {
		return ws
	}
	return c.Root
}

func adrListHuman(value any) string {
	list := value.(*ADRListView)
	var b strings.Builder
	for _, doc := range list.Documents {
		fmt.Fprintf(&b, "%s  %s  %s  %s\n", doc.ID, doc.Date, doc.Status, doc.Title)
	}
	if len(list.Documents) == 0 {
		b.WriteString("Keine ADRs unter docs/adr.\n")
	}
	return b.String()
}

func adrShowHuman(value any) string {
	view := value.(*ADRView)
	doc := view.Document
	var b strings.Builder
	fmt.Fprintf(&b, "ADR %s — %s\n", doc.ID, doc.Title)
	for _, field := range doc.Metadata {
		fmt.Fprintf(&b, "  %-12s %s\n", field.Key, field.Value)
	}
	for _, link := range view.Outgoing {
		fmt.Fprintf(&b, "  verweis      %s → ADR %s (%s)\n", link.Relation, link.ID, link.Title)
	}
	for _, link := range view.Incoming {
		fmt.Fprintf(&b, "  verwiesen von ADR %s (%s)\n", link.ID, link.Title)
	}
	b.WriteString("\n")
	b.WriteString(doc.Source)
	if !strings.HasSuffix(doc.Source, "\n") {
		b.WriteByte('\n')
	}
	if view.History.Available && len(view.History.Entries) > 0 {
		b.WriteString("\nÄnderungsverlauf:\n")
		for _, commit := range view.History.Entries {
			fmt.Fprintf(&b, "  %s  %s  %s\n", commit.Date, commit.Hash, commit.Subject)
		}
	}
	return b.String()
}
