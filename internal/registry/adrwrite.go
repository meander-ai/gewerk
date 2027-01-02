package registry

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/adr"
	"github.com/meander-ai/gewerk/internal/engine"
)

// ADRMutationView ist die Antwort der schreibenden ADR-Kommandos. Previous ist
// nur bei adr.replace gesetzt und enthält die nun als ersetzt markierte ADR.
type ADRMutationView struct {
	Document *adr.Document `json:"document"`
	Previous *adr.Document `json:"previous,omitempty"`
}

func init() {
	commands = append(commands,
		Command{
			Name:         "adr.create",
			Summary:      `legt eine neue ADR an, optional mit Verweisen „Folgt aus“`,
			NeedsProject: false,
			AgentVisible: false,
			Args: []Arg{
				{Name: "title", Type: TypeStr, Required: true, Desc: "Titel der neuen ADR"},
				{Name: "id", Type: TypeStr, Desc: "freie numerische Kennung; ohne Angabe die nächste freie"},
				{Name: "status", Type: TypeStr, Desc: "Status (Standard: vorgeschlagen)"},
				{Name: "date", Type: TypeStr, Desc: "Datum YYYY-MM-DD (Standard: heute)"},
				{Name: "body", Type: TypeStr, Desc: "Markdown-Rumpf"},
				{Name: "follows", Type: TypeStr, Desc: "kommagetrennte ADR-Kennungen"},
			},
			Effect: adrCreate,
			Human:  adrMutationHuman,
		},
		Command{
			Name:         "adr.edit",
			Summary:      "ändert eine ADR oder ergänzt einen datierten Nachtrag",
			NeedsProject: false,
			AgentVisible: false,
			Args: []Arg{
				{Name: "adr", Type: TypeStr, Required: true, Desc: "Kennung der zu ändernden ADR"},
				{Name: "title", Type: TypeStr, Desc: "neuer Titel"},
				{Name: "status", Type: TypeStr, Desc: "neuer Status"},
				{Name: "date", Type: TypeStr, Desc: "neues Datum YYYY-MM-DD; leer entfernt das Datum"},
				{Name: "body", Type: TypeStr, Desc: "neuer Markdown-Rumpf"},
				{Name: "append", Type: TypeStr, Desc: "Text für einen neuen Nachtragsabschnitt"},
			},
			Effect: adrEdit,
			Human:  adrMutationHuman,
		},
		Command{
			Name:         "adr.replace",
			Summary:      "legt eine Ersatz-ADR an und markiert die bisherige als ersetzt",
			NeedsProject: false,
			AgentVisible: false,
			Args: []Arg{
				{Name: "adr", Type: TypeStr, Required: true, Desc: "Kennung der zu ersetzenden ADR"},
				{Name: "title", Type: TypeStr, Required: true, Desc: "Titel der Ersatz-ADR"},
				{Name: "id", Type: TypeStr, Desc: "freie Kennung der Ersatz-ADR"},
				{Name: "status", Type: TypeStr, Desc: "Status der Ersatz-ADR"},
				{Name: "date", Type: TypeStr, Desc: "Datum der Ersatz-ADR YYYY-MM-DD"},
				{Name: "body", Type: TypeStr, Desc: "Markdown-Rumpf der Ersatz-ADR"},
				{Name: "follows", Type: TypeStr, Desc: `weitere kommagetrennte Verweise „Folgt aus“`},
			},
			Effect: adrReplace,
			Human:  adrMutationHuman,
		},
	)
}

func adrCreate(c *Ctx, a Args) (any, error) {
	doc, err := adr.Create(adrRoot(c), adr.CreateInput{
		ID: a.Str("id"), Title: a.Str("title"), Status: a.Str("status"),
		Date: a.Str("date"), Body: a.Str("body"), Follows: adrFollows(a),
	}, adrNow(c))
	if err != nil {
		return nil, adrMutationError(err)
	}
	return &ADRMutationView{Document: doc}, nil
}

func adrEdit(c *Ctx, a Args) (any, error) {
	doc, err := adr.Edit(adrRoot(c), a.Str("adr"), adr.EditInput{
		Title: optionalADRString(a, "title"), Status: optionalADRString(a, "status"),
		Date: optionalADRString(a, "date"), Body: optionalADRString(a, "body"),
		Append: a.Str("append"),
	}, adrNow(c))
	if err != nil {
		return nil, adrMutationError(err)
	}
	return &ADRMutationView{Document: doc}, nil
}

func adrReplace(c *Ctx, a Args) (any, error) {
	replacement, previous, err := adr.Replace(adrRoot(c), a.Str("adr"), adr.CreateInput{
		ID: a.Str("id"), Title: a.Str("title"), Status: a.Str("status"),
		Date: a.Str("date"), Body: a.Str("body"), Follows: adrFollows(a),
	}, adrNow(c))
	if err != nil {
		return nil, adrMutationError(err)
	}
	return &ADRMutationView{Document: replacement, Previous: previous}, nil
}

func optionalADRString(a Args, name string) *string {
	value, ok := a[name]
	if !ok {
		return nil
	}
	return &value
}

func adrFollows(a Args) []string {
	raw := a.Str("follows")
	if raw == "" {
		return nil
	}
	var out []string
	for _, ref := range strings.Split(raw, ",") {
		if ref = strings.TrimSpace(ref); ref != "" {
			out = append(out, ref)
		}
	}
	return out
}

func adrNow(c *Ctx) time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func adrMutationError(err error) error {
	switch {
	case errors.Is(err, adr.ErrNotFound):
		return &engine.Error{Code: engine.CodeNoSuchADR, Message: err.Error(),
			Hint: "`gewerk adr list` zeigt die vorhandenen Kennungen"}
	case errors.Is(err, adr.ErrExists):
		return &engine.Error{Code: engine.CodeADRExists, Message: err.Error(),
			Hint: "wähle eine freie numerische Kennung oder lasse das ID-Feld leer"}
	case errors.Is(err, adr.ErrAlreadyReplaced):
		return &engine.Error{Code: engine.CodeADRConflict, Message: err.Error(),
			Hint: "öffne die verknüpfte Ersatz-ADR statt eine zweite Ersatzkette anzulegen"}
	default:
		return &engine.Error{Code: engine.CodeADRInvalid, Message: err.Error(),
			Hint: "Titel, Status und Datum müssen in einer Zeile stehen; Datum verwendet YYYY-MM-DD"}
	}
}

func adrMutationHuman(value any) string {
	mutation := value.(*ADRMutationView)
	var b strings.Builder
	fmt.Fprintf(&b, "ADR %s gespeichert: %s\n", mutation.Document.ID, mutation.Document.Title)
	if mutation.Previous != nil {
		fmt.Fprintf(&b, "Bisherige ADR %s als ersetzt markiert; beide Dateien sind verknüpft.\n", mutation.Previous.ID)
	}
	return b.String()
}
