//go:build !sqlite

package ocel

import "fmt"

const sqliteAvailable = false

// writeSQLite gibt es in diesem Binary nicht. Die Meldung nennt den Ausweg,
// statt nur zu verweigern (§5.2: Fehler mit Handlungsanweisung).
func writeSQLite(_ *Log, _ string) error {
	return fmt.Errorf(
		"dieses Binary kann kein SQLite schreiben\n" +
			"  mit `go build -tags sqlite ./cmd/gewerk` neu bauen — das Binary wird dabei etwa doppelt so groß,\n" +
			"  oder `--format json` verwenden: dasselbe Modell, dasselbe OCEL 2.0")
}
