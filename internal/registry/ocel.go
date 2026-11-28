package registry

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/ocel"
)

// DefaultExport ist der Ort, an den der Export ohne Angabe geschrieben wird.
//
// Bewusst nicht unter `.gewerk/`: §4.4 hält fest, dass SQLite in Git nicht
// diffbar ist, und genau deshalb ist es das Lese- und nicht das Schreibformat.
// Eine Datei, die neben der Config läge, würde früher oder später eingecheckt.
const DefaultExport = "ocel"

func doOcelExport(c *Ctx, a Args) (any, error) {
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	format := a.Str("format")
	if format == "" {
		format = ocel.FormatJSON
	}
	// Gegen *alle* Formate des Standards geprüft, nicht nur gegen die
	// eingebauten: ein nicht eingebautes soll den Bauhinweis bekommen statt
	// "unbekannt". Den gibt der Schreiber selbst.
	known := false
	for _, f := range ocel.AllFormats() {
		known = known || f == format
	}
	if !known {
		return nil, &engine.Error{
			Code:    engine.CodeInternal,
			Message: fmt.Sprintf("unbekanntes Format %q", format),
			Hint:    "bekannt: " + strings.Join(ocel.AllFormats(), ", "),
		}
	}

	out := a.Str("out")
	if out == "" {
		out = DefaultExport + "." + format
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(c.Project.Root, out)
	}
	res, err := ocel.Write(ocel.Project(evs), out, format)
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeInternal, Message: err.Error()}
	}
	return res, nil
}

func ocelHuman(val any) string {
	r := val.(*ocel.Result)
	var b strings.Builder
	fmt.Fprintf(&b, "%s  (%s)\n", r.Path, r.Format)
	fmt.Fprintf(&b, "  %d Ereignisse in %d Typen: %s\n",
		r.Events, len(r.EventTypes), strings.Join(r.EventTypes, ", "))
	fmt.Fprintf(&b, "  %d Objekte in %d Typen: %s\n",
		r.Objects, len(r.ObjectTypes), strings.Join(r.ObjectTypes, ", "))
	fmt.Fprintf(&b, "  %d Ereignis-Objekt-Beziehungen, %d Objekt-Objekt-Beziehungen\n",
		r.Relations, r.ObjectRelations)
	if r.Skipped > 0 {
		fmt.Fprintf(&b, "  %d Ereignisse ohne auswertbaren Zeitstempel übergangen\n", r.Skipped)
	}
	b.WriteString("\nEine Projektion, kein zweiter Schreibpfad: der Export wird verworfen\n" +
		"und neu gebaut, nie fortgeschrieben. Er gehört nicht ins Repo — SQLite ist\n" +
		"in Git nicht diffbar, und genau darum ist das Log JSONL.\n")
	return b.String()
}
