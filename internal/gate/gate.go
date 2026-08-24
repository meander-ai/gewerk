// Package gate führt Gates aus.
//
// HANDOVER.md §4.3: "Ein Gate ist ein Prozess, kein Plugin. Damit muss das
// Framework nichts über Sprachen, Frameworks oder Modelle wissen."
//
//	stdin:  { task, from, to, workspace, event_log_tail }
//	stdout: { pass: bool, reason: string, evidence?: [...] }
//	exit:   0 = Gate hat entschieden, !=0 = Gate selbst ist kaputt
package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/easyt1ger/gewerk/internal/config"
	"github.com/easyt1ger/gewerk/internal/event"
)

// Timeout begrenzt die Laufzeit eines Gates. Ein hängendes Gate blockiert
// sonst jeden Übergang und damit das Board. Bewusst keine Config-Option: die
// gehört in den Meilenstein, der sie braucht (§10.2). Variable statt
// Konstante allein, damit Tests den Pfad erreichen können.
var Timeout = 10 * time.Minute

// Request ist die Eingabe eines Gates (§4.3).
type Request struct {
	Task         any           `json:"task"`
	From         string        `json:"from"`
	To           string        `json:"to"`
	Workspace    string        `json:"workspace"`
	EventLogTail []event.Event `json:"event_log_tail"`
}

// TailSize ist die Anzahl Events, die ein Gate im `event_log_tail` sieht.
const TailSize = 20

// Result ist die Ausgabe eines Gates (§4.3).
type Result struct {
	Pass     bool   `json:"pass"`
	Reason   string `json:"reason"`
	Evidence []any  `json:"evidence,omitempty"`

	// Gate ist der Name aus der Config, gefüllt vom Runner.
	Gate string `json:"gate"`
}

// Run führt ein Gate aus.
//
// Zur Auslegung von `cmd`: §4.3 sagt für das rohe Protokoll "exit 0 = Gate hat
// entschieden, !=0 = Gate selbst ist kaputt". Für `cmd` gilt das ausdrücklich
// *nicht* — dort ist der Exitcode das Urteil, denn `npm test` gibt kein JSON
// aus und ein Fehlschlag ist kein Defekt des Gates, sondern seine Antwort.
// §4.3 nennt `cmd` "deterministisch, Shell"; es ist ein eingebauter Adapter
// auf Shell-Konventionen, kein Protokoll-Gate. Sobald `exec` dazukommt, gilt
// dort das Protokoll wörtlich.
func Run(g config.Gate, req Request) (Result, error) {
	if g.Type != config.GateTypeCmd {
		return Result{}, fmt.Errorf("gate %q: Typ %q wird nicht unterstützt", g.ID(), g.Type)
	}

	stdin, err := json.Marshal(req)
	if err != nil {
		return Result{}, fmt.Errorf("gate %q: eingabe serialisieren: %w", g.ID(), err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", g.Run)
	cmd.Dir = req.Workspace
	cmd.Stdin = bytes.NewReader(stdin)
	// Task-Bezug auch in die Umgebung, damit ein Shell-Gate ihn ohne
	// JSON-Parsing greifen kann.
	cmd.Env = append(os.Environ(),
		"GEWERK_TASK="+taskID(req.Task),
		"GEWERK_FROM="+req.From,
		"GEWERK_TO="+req.To,
		"GEWERK_GATE="+g.ID(),
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	runErr := cmd.Run()
	res := Result{Gate: g.ID()}

	if ctx.Err() == context.DeadlineExceeded {
		// Ein Timeout ist ein Defekt des Gates, kein Urteil.
		return Result{}, fmt.Errorf("gate %q: nach %s abgebrochen", g.ID(), Timeout)
	}
	if runErr == nil {
		res.Pass = true
		res.Reason = "ok"
		return res, nil
	}
	var ee *exec.ExitError
	if !errors.As(runErr, &ee) {
		// Konnte gar nicht starten (Shell fehlt, Verzeichnis weg): das Gate
		// selbst ist kaputt, nicht die Aufgabe.
		return Result{}, fmt.Errorf("gate %q: %w", g.ID(), runErr)
	}
	res.Pass = false
	res.Reason = fmt.Sprintf("`%s` endete mit Exitcode %d", g.Run, ee.ExitCode())
	if tail := lastLines(out.String(), 20); tail != "" {
		res.Evidence = []any{tail}
	}
	return res, nil
}

func taskID(t any) string {
	if m, ok := t.(map[string]any); ok {
		if s, ok := m["id"].(string); ok {
			return s
		}
	}
	type ider interface{ TaskID() string }
	if v, ok := t.(ider); ok {
		return v.TaskID()
	}
	return ""
}

// lastLines gibt die letzten n nicht-leeren Zeilen zurück. Gate-Ausgaben
// landen im Event-Log; die vollständige Ausgabe eines Testlaufs gehört dort
// nicht hinein, die letzten Zeilen mit der Fehlermeldung schon.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	var keep []string
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			keep = append(keep, l)
		}
	}
	if len(keep) > n {
		keep = keep[len(keep)-n:]
	}
	return strings.Join(keep, "\n")
}
