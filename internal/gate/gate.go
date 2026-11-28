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
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/proc"
)

// Timeout begrenzt die Laufzeit eines Gates. Ein hängendes Gate blockiert
// sonst jeden Übergang und damit das Board. Bewusst keine Config-Option: die
// gehört in den Meilenstein, der sie braucht (§10.2). Variable statt
// Konstante allein, damit Tests den Pfad erreichen können.
var Timeout = 10 * time.Minute

// Request ist die Eingabe eines Gates (§4.3).
type Request struct {
	Task any    `json:"task"`
	From string `json:"from"`
	To   string `json:"to"`
	// Workspace ist, wo der Code liegt — unter Isolation der Worktree des
	// Laufs, der übergibt (ADR 0013). Dort läuft ein `cmd`-Gate: `go test`
	// an der Wurzel prüfte den alten Stand, nicht die Arbeit.
	Workspace string `json:"workspace"`
	// Root ist, wo der Zustand liegt: Aufgaben, Artefakte, Log. Bleibt bei
	// Isolation die Projektwurzel.
	Root         string        `json:"root"`
	EventLogTail []event.Event `json:"event_log_tail"`

	// Transition ist die Kante, an der geprüft wird. Ein Quorum-Gate braucht
	// sie, weil der Fanout dort steht und nicht am Gate.
	Transition config.Transition `json:"-"`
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
	switch g.Type {
	case config.GateTypeCmd:
		return runCmd(g, req)
	case config.GateTypeArtifact:
		return runArtifact(g, req)
	case config.GateTypeQuorum:
		return runQuorum(g, req.Transition, req)
	case config.GateTypeSchema:
		return runSchema(g, req)
	}
	return Result{}, fmt.Errorf("gate %q: Typ %q wird nicht unterstützt", g.ID(), g.Type)
}

func runCmd(g config.Gate, req Request) (Result, error) {

	// Das Gate läuft, wo der Code liegt; seine Skripte liegen aber unter
	// .gewerk/ an der Wurzel. Im Worktree zeigte `sh .gewerk/gates/x.sh` auf
	// die eingecheckte Kopie — veraltet oder gar nicht da. Dieselbe Falle wie
	// bei Runnern, dieselbe Lösung: ${root} (ADR 0013).
	out, err := proc.Run(proc.Call{
		Name:    "gate " + strconv.Quote(g.ID()),
		Command: expandPaths(g.Run, req),
		Dir:     req.Workspace,
		Stdin:   req,
		Env: map[string]string{
			"GEWERK_TASK":      taskID(req.Task),
			"GEWERK_FROM":      req.From,
			"GEWERK_TO":        req.To,
			"GEWERK_GATE":      g.ID(),
			"GEWERK_ROOT":      req.root(),
			"GEWERK_WORKSPACE": req.Workspace,
		},
		Timeout: Timeout,
	})
	if err != nil {
		// Nicht startbar oder Zeitüberschreitung: das Gate selbst ist kaputt,
		// nicht die Aufgabe.
		return Result{}, err
	}

	res := Result{Gate: g.ID()}
	if out.OK() {
		res.Pass = true
		res.Reason = "ok"
		return res, nil
	}
	res.Pass = false
	res.Reason = fmt.Sprintf("`%s` endete mit Exitcode %d", g.Run, out.ExitCode)
	if tail := out.Tail(20); tail != "" {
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

// root ist der Ort des Zustands. Fehlt er, ist es der Arbeitsbereich — ohne
// Isolation sind beide dasselbe, und so bleibt eine Anfrage, die nur
// `workspace` kennt, gültig.
func (r Request) root() string {
	if r.Root != "" {
		return r.Root
	}
	return r.Workspace
}

// expandPaths setzt ${root} und ${workspace} in die Befehlszeile eines Gates
// oder Routers ein — wie runner.expandPaths für Runner.
func expandPaths(cmd string, req Request) string {
	cmd = strings.ReplaceAll(cmd, "${root}", req.root())
	return strings.ReplaceAll(cmd, "${workspace}", req.Workspace)
}
