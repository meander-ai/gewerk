package registry

import (
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/snapshot"
)

func init() {
	commands = append(commands, Command{
		Name:    "event.compact",
		Summary: "baut den abgeleiteten Board-Snapshot für den Lesepfad neu; --write schreibt",
		Args: []Arg{
			{Name: "write", Type: TypeFlag, Desc: "den Snapshot wirklich schreiben; ohne Flag nur Bericht, keine Schreibzugriffe"},
		},
		NeedsProject: true,
		// Wie `reconcile`, `migrate` und `adopt` ist dies ein
		// Wartungskommando für Menschen. Ein Agent, der den Lesepfad-Cache
		// neu bauen dürfte, bekäme keinen fachlichen Gewinn — der Snapshot
		// ist abgeleitet und ändert kein Ereignis.
		AgentVisible: false,
		// Bewusst nicht CLIOnly: die vorhandenen Wartungskommandos
		// (`reconcile`, `migrate`, `adopt`, `pricing.update`) sind es
		// ebenfalls nicht, und der Snapshot ist eine abgeleitete, beim
		// Lesen verifizierte Cache-Datei — über HTTP aufrufbar ist er
		// nicht mächtiger als `reconcile --write`, das ins Log selbst
		// schreibt.
		Effect: doEventCompact,
		Human:  eventCompactHuman,
	})
}

// doEventCompact baut den Board-Snapshot. Trocken ist der Standard, wie bei
// den anderen Wartungskommandos: ohne --write passiert kein Schreibzugriff.
func doEventCompact(c *Ctx, a Args) (any, error) {
	return snapshot.Compact(c.Root, c.Project.Events, a.Flag("write"))
}

// eventCompactHuman rendert den Bericht. Die Monatsdateien werden mit
// Ereigniszahl und letzter Event-ID genannt, damit der Leser sieht, was der
// Cursor abdeckt.
func eventCompactHuman(v any) string {
	rep := v.(*snapshot.Report)
	var b strings.Builder
	for _, f := range rep.Files {
		fmt.Fprintf(&b, "%s  %s, %d Bytes  zuletzt %s\n",
			f.Name, zahlwort(f.Events, "1 Event", "%d Events"), f.Bytes, f.LastID)
	}
	fmt.Fprintf(&b, "%s aus %s (%d Bytes) gelesen, %s projiziert.\n",
		zahlwort(rep.Events, "1 Event", "%d Events"),
		zahlwort(len(rep.Files), "einer Monatsdatei", "%d Monatsdateien"),
		rep.Bytes,
		zahlwort(rep.Tasks, "einer Aufgabe", "%d Aufgaben"))
	fmt.Fprintf(&b, "snapshot  %s\n", rep.Path)
	switch {
	case rep.Written:
		fmt.Fprintf(&b, "geschrieben. Die Monatsdateien sind unverändert; der snapshot ist ableitbar und jederzeit löschbar.\n")
	case rep.Current:
		b.WriteString("bereits aktuell — nichts geschrieben.\n")
	default:
		fmt.Fprintf(&b, "nichts geschrieben. Mit `%s event compact --write` den snapshot schreiben.\n", brand.Name)
	}
	return b.String()
}
