package gate

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/proc"
)

// RouteRequest ist, was ein Router auf stdin sieht.
//
// Dieselbe Form wie bei einem Gate, mit zwei Unterschieden. `to` ist leer —
// es gibt noch kein Ziel, das ist ja gerade die Frage. Dafür steht
// `allowed_next` darin: ohne die Liste könnte ein Router nur raten, welche
// Spalten überhaupt zur Wahl stehen, und ein geratener Name wäre ein Defekt,
// den er nicht verschuldet hat.
type RouteRequest struct {
	Request
	AllowedNext []string `json:"allowed_next"`
}

// RouteResult ist das Urteil eines Routers.
//
// §4.3 nennt als stdout `{ pass, reason, evidence? }`. `next` kommt hier dazu
// und ist der ganze Unterschied zwischen einem Gate und einem Router: ein Gate
// beantwortet "darf 104 von doing nach review", ein Router beantwortet "wohin
// mit 104, jetzt wo doing fertig ist".
type RouteResult struct {
	Pass     bool   `json:"pass"`
	Reason   string `json:"reason"`
	Evidence []any  `json:"evidence,omitempty"`
	// Next nennt die Zielspalte. Leer heißt ausdrücklich nicht "nirgendwo",
	// sondern "entscheide du" — dann greift die Kantenreihenfolge.
	Next string `json:"next,omitempty"`

	// Router ist die Spalte, an der er hängt; gefüllt vom Aufrufer.
	Router string `json:"router"`
}

// RouteTimeout ist die Vorgabe, wenn die Config keine nennt.
const RouteTimeout = 5 * time.Minute

// Route fragt den Router einer Spalte.
//
// Der Vertrag ist §4.3 wörtlich, und das ist der Unterschied zu `cmd`: dort
// ist der Exitcode das Urteil und stdout nur Beweismaterial (ADR 0004). Hier
// trägt stdout die Antwort, und ein Exitcode != 0 ist ein Defekt. ADR 0004
// hat diesen Fall offengelassen — "sobald ein Typ dazukommt, der stdout
// auswertet, gilt für ihn das Protokoll wörtlich".
//
// Ein Router, der nichts als eine Zeile Unsinn schreibt, ist deshalb kaputt
// und nicht etwa ablehnend. Ein kaputter Router, der als "abgelehnt" durchgeht,
// hielte jede Aufgabe im Board fest und sähe dabei aus wie eine Regel.
func Route(state string, r config.Router, req RouteRequest) (RouteResult, error) {
	timeout := RouteTimeout
	if r.Timeout != "" {
		d, err := time.ParseDuration(r.Timeout)
		if err != nil {
			return RouteResult{}, fmt.Errorf("router %q: `timeout` %q ist keine Dauer: %w", state, r.Timeout, err)
		}
		timeout = d
	}

	// Ein Router entscheidet über den Weg einer Aufgabe, nicht über ihren
	// Code — er läuft an der Wurzel, wo Zustand und seine Skripte liegen.
	// Wer den Code braucht, findet ihn unter ${workspace}.
	out, err := proc.Run(proc.Call{
		Name:    "router " + strconv.Quote(state),
		Command: expandPaths(r.Run, req.Request),
		Dir:     req.root(),
		Stdin:   req,
		Env: map[string]string{
			"GEWERK_TASK":         taskID(req.Task),
			"GEWERK_FROM":         req.From,
			"GEWERK_ALLOWED_NEXT": strings.Join(req.AllowedNext, ","),
			"GEWERK_GATE":         state,
			"GEWERK_ROOT":         req.root(),
			"GEWERK_WORKSPACE":    req.Workspace,
		},
		Timeout: timeout,
	})
	if err != nil {
		return RouteResult{}, err
	}
	if !out.OK() {
		return RouteResult{}, fmt.Errorf("router %q endete mit Exitcode %d: %s",
			state, out.ExitCode, out.Tail(20))
	}

	res := RouteResult{Router: state}
	body := strings.TrimSpace(string(out.Stdout))
	if body == "" {
		return RouteResult{}, fmt.Errorf("router %q hat nichts geschrieben; erwartet wird {\"pass\": ..., \"next\": ...}", state)
	}
	if err := json.Unmarshal([]byte(body), &res); err != nil {
		return RouteResult{}, fmt.Errorf("router %q: stdout ist kein Urteil nach §4.3 (%w): %s",
			state, err, out.Tail(5))
	}
	res.Router = state
	res.Next = strings.TrimSpace(res.Next)
	return res, nil
}
