package registry

import (
	"fmt"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/sprint"
	"github.com/meander-ai/gewerk/internal/task"
)

// Arten von Problemen. Die Zahl dahinter ist die Schwere: je kleiner, desto
// eher sollte ein Mensch hinsehen.
const (
	ProblemDeferred      = "deferred"       // Schwere 1
	ProblemRunFailed     = "run_failed"     // Schwere 2
	ProblemBudgetLimit   = "budget_limit"   // Schwere 3
	ProblemGateRejected  = "gate_rejected"  // Schwere 4
	ProblemToolDenied    = "tool_denied"    // Schwere 5
	ProblemModelMismatch = "model_mismatch" // Schwere 6
	ProblemModelConflict = "model_conflict" // Schwere 6 — Konfiguration, keine Aufgabe
	// Assignee ohne definierte Rolle: Konfiguration an der Aufgabe. `run`
	// ohne Rollenangabe scheitert daran laut, `next` und die Schleife fallen
	// still zurück — deshalb gehört es in die Liste.
	ProblemAssigneeUnknown = "assignee_unknown" // Schwere 6
	ProblemDrift           = "drift"            // Schwere 7
)

// Severity-Werte der Arten, an einer Stelle.
const (
	severityDeferred        = 1
	severityRunFailed       = 2
	severityBudgetLimit     = 3
	severityGateRejected    = 4
	severityToolDenied      = 5
	severityModelMismatch   = 6
	severityModelConflict   = 6
	severityAssigneeUnknown = 6
	severityDrift           = 7
)

// Problem ist etwas, das ein Mensch ansehen sollte.
type Problem struct {
	Kind     string `json:"kind"`
	Severity int    `json:"severity"`
	Task     string `json:"task,omitempty"`
	Sprint   string `json:"sprint,omitempty"`
	Run      string `json:"run,omitempty"`
	Role     string `json:"role,omitempty"`
	State    string `json:"state,omitempty"`
	Gate     string `json:"gate,omitempty"`
	At       string `json:"at,omitempty"`
	Count    int    `json:"count"`
	Summary  string `json:"summary"`
}

// ProblemsView ist die Antwort von `problems`.
type ProblemsView struct {
	Problems []Problem `json:"problems"` // nie nil
}

// sprintNameOf liest den Sprint eines Ereignisses: Zurückstellungen tragen
// ihn als Attribut, die Sprint-Ereignisse als Relation.
func sprintNameOf(e event.Event) string {
	if s := attrStr(e, "sprint"); s != "" {
		return s
	}
	for _, r := range e.Rel {
		if name, ok := strings.CutPrefix(r.Object, "sprint-"); ok {
			return name
		}
	}
	return ""
}

// problemRun sammelt, was das Log über einen Lauf sagt.
type problemRun struct {
	task, role, state, planned string
	calls                      []RunCall
	last                       event.Event // der jüngste llm_request
	lastIdx                    int
}

// problems liest das Log einmal und sagt, was davon noch offen ist.
//
// Offen heißt: die Aufgabe steht nicht im Endzustand und seit dem Problem hat
// sie sich nicht bewegt. Ein Zug ist die Antwort des Menschen auf das, was ihn
// gestört hat; danach zählt nur noch Neues. Drift und Konfiguration haben
// keinen Zeitpunkt im Log und gelten, solange der Befund besteht.
func problems(c *Ctx) (*ProblemsView, error) {
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	// Einmal lesen, einmal falten: Board und Drift arbeiten auf demselben
	// Stand, und das Log wird nicht ein zweites Mal gelesen.
	board := projection.Project(evs)
	end := c.Project.Config.Board.End

	lastMove := map[string]int{}
	for i, e := range evs {
		if e.Type == event.TypeTaskMoved {
			if id := taskOf(e); id != "" {
				lastMove[id] = i
			}
		}
	}
	open := func(task string, idx int) bool {
		if t, ok := board.Task(task); ok && t.State == end {
			return false
		}
		if m, ok := lastMove[task]; ok && m > idx {
			return false
		}
		return true
	}

	out := []Problem{}
	runs := map[string]*problemRun{}
	var runOrder []string
	type key struct{ a, b string }
	gates := map[key]*Problem{}
	denied := map[key]*Problem{}
	deniedTool := map[key]string{}

	for i, e := range evs {
		switch e.Type {
		case event.TypeRunStarted:
			run := runOf(e)
			if run == "" {
				continue
			}
			if runs[run] == nil {
				runOrder = append(runOrder, run)
			}
			runs[run] = &problemRun{task: taskOf(e), role: attrStr(e, "role"), state: attrStr(e, "state"),
				planned: attrStr(e, "model_planned")}
		case event.TypeLLMRequest:
			if r := runs[runOf(e)]; r != nil {
				// Ohne Preistabelle: hier zählen nur Modell und Anbieter, und eine
				// kaputte pricing.json soll die Probleme nicht verdecken.
				r.calls = append(r.calls, callFrom(e, nil))
				r.last, r.lastIdx = e, i
			}
		case event.TypeRunFinished:
			if ok, _ := e.Attrs["ok"].(bool); ok {
				continue
			}
			run := runOf(e)
			r := runs[run]
			if r == nil {
				r = &problemRun{task: taskOf(e)}
			}
			task := taskOf(e)
			if task == "" {
				task = r.task
			}
			if task == "" || !open(task, i) {
				continue
			}
			out = append(out, Problem{Kind: ProblemRunFailed, Severity: severityRunFailed,
				Task: task, Run: run, Role: r.role, State: r.state, At: e.Time, Count: 1,
				Summary: firstLineOf(attrStr(e, "error"))})
		case event.TypeGateEvaluated:
			if pass, _ := e.Attrs["pass"].(bool); pass {
				continue
			}
			task, gate := taskOf(e), attrStr(e, "gate")
			if task == "" || !open(task, i) {
				continue
			}
			k := key{task, gate}
			p := gates[k]
			if p == nil {
				p = &Problem{Kind: ProblemGateRejected, Severity: severityGateRejected, Task: task, Gate: gate,
					State: attrStr(e, "from")}
				gates[k] = p
			}
			p.Count++
			p.At = e.Time
			p.Summary = firstLineOf(attrStr(e, "reason"))
		case event.TypeToolDenied:
			task, run := taskOf(e), runOf(e)
			if task == "" || !open(task, i) {
				continue
			}
			k := key{task, run}
			p := denied[k]
			if p == nil {
				p = &Problem{Kind: ProblemToolDenied, Severity: severityToolDenied, Task: task, Run: run,
					Role: attrStr(e, "role"), State: attrStr(e, "state")}
				denied[k] = p
			}
			p.Count++
			p.At = e.Time
			what := attrStr(e, "tool")
			if path := attrStr(e, "path"); path != "" {
				what += " " + path
			}
			deniedTool[k] = what
		}
	}
	for _, p := range gates {
		out = append(out, *p)
	}
	for k, p := range denied {
		p.Summary = deniedTool[k] + " abgelehnt"
		out = append(out, *p)
	}

	// Zurückstellungen (Schwere 1): offen, solange deferred() gilt (R-C) —
	// ein menschlicher Zug, sprint retry oder das Schließen des Sprints
	// beenden sie. Kandidaten kommen aus den task_deferred-Ereignissen;
	// der Zeitstempel der letzten Zurückstellung steht im Problem.
	type deferKey struct{ sprint, task string }
	candidates := map[deferKey]string{}
	for _, e := range evs {
		if e.Type == event.TypeTaskDeferred {
			if s := sprintNameOf(e); s != "" {
				if id := taskOf(e); id != "" {
					candidates[deferKey{s, id}] = e.Time
				}
			}
		}
	}
	for k, at := range candidates {
		if !deferred(evs, k.sprint, k.task) {
			continue
		}
		n := attemptsInRow(evs, k.sprint, k.task)
		out = append(out, Problem{Kind: ProblemDeferred, Severity: severityDeferred,
			Task: k.task, Sprint: k.sprint, At: at, Count: 1,
			Summary: fmt.Sprintf("zurückgestellt nach %s im Sprint %s",
				zahlwort(n, "einem Versuch", "%d Versuchen"), k.sprint)})
	}

	// Kostenlimit (Schwere 3): offen, wenn der letzte Abschluss des Sprints
	// das Limit meldet und danach kein sprint_started und kein sprint_closed
	// folgte. Ein Neustart oder Close nimmt das Problem aus der Liste.
	type finishState struct {
		reason string
		at     string
		open   bool
	}
	finishes := map[string]*finishState{}
	for _, e := range evs {
		name := sprintNameOf(e)
		if name == "" {
			continue
		}
		switch e.Type {
		case event.TypeSprintStarted, event.TypeSprintClosed:
			if f := finishes[name]; f != nil {
				f.open = false
			}
		case event.TypeSprintFinished:
			finishes[name] = &finishState{reason: attrStr(e, "reason"), at: e.Time, open: true}
		}
	}
	if len(finishes) > 0 {
		// Kaputte Preise verdecken die Probleme nicht: Kosten bleiben dann
		// unbekannt und die Summary ohne Zahlen.
		table, _ := pricing.Load(c.Root)
		for name, f := range finishes {
			if !f.open || (f.reason != reasonBudget && f.reason != reasonBudgetUnknown) {
				continue
			}
			p := Problem{Kind: ProblemBudgetLimit, Severity: severityBudgetLimit,
				Sprint: name, At: f.at, Count: 1, Summary: "Kostenlimit nicht prüfbar"}
			if f.reason == reasonBudget {
				p.Summary = "Kostenlimit erreicht"
				if s, err := sprint.Load(c.Root, name); err == nil {
					budget, set := c.Project.Config.BudgetFor(s.Budget)
					spent, known := sprintSpent(evs, name, table)
					if set && known {
						p.Summary = fmt.Sprintf("Kostenlimit erreicht: %g von %g", spent, budget)
					}
				}
			}
			out = append(out, p)
		}
	}

	// Modellabweichung: je Lauf mit vorgesehenem Modell.
	for _, run := range runOrder {
		r := runs[run]
		if r.planned == "" || r.task == "" || len(r.calls) == 0 || !open(r.task, r.lastIdx) {
			continue
		}
		var used []string
		seen := map[string]bool{}
		for _, call := range r.calls {
			if !call.matchesModel(r.planned) && !seen[call.Model] {
				seen[call.Model] = true
				used = append(used, call.Model)
			}
		}
		if len(used) == 0 {
			continue
		}
		out = append(out, Problem{Kind: ProblemModelMismatch, Severity: severityModelMismatch,
			Task: r.task, Run: run, Role: r.role, State: r.state, At: r.last.Time, Count: 1,
			Summary: fmt.Sprintf("vorgesehen %s, benutzt %s", r.planned, strings.Join(used, ", "))})
	}

	// Konfiguration: zwei Gewerke, die sich für (Rolle, Spalte) widersprechen.
	cfg := c.Project.Config
	for _, role := range cfg.RoleNames() {
		for _, state := range cfg.Board.States {
			if !cfg.RoleActsIn(state, role) {
				continue
			}
			// Je Rolle und Spalte, ohne Aufgabe: das Modell einer Aufgabe
			// entscheidet über jeden Widerspruch darunter.
			if _, err := cfg.ModelFor(role, state, ""); err != nil {
				out = append(out, Problem{Kind: ProblemModelConflict, Severity: severityModelConflict,
					Role: role, State: state, Count: 1, Summary: err.Error()})
			}
		}
	}

	// Assignee ohne definierte Rolle: Die Aufgabe benennt einen Agenten, den
	// es nicht gibt. Aufgaben im Endzustand sind damit durch, die bleiben
	// außen vor; eine fehlende Task-Datei meldet der Drift bereits.
	for _, t := range board.Tasks() {
		if t.State == end {
			continue
		}
		tk, err := task.Find(c.Project.TasksDir(), t.ID)
		if err != nil || tk.Assignee == "" {
			continue
		}
		if _, ok := cfg.Roles[tk.Assignee]; ok {
			continue
		}
		out = append(out, Problem{Kind: ProblemAssigneeUnknown, Severity: severityAssigneeUnknown,
			Task: t.ID, State: t.State, Count: 1,
			Summary: fmt.Sprintf("assignee %q ist keine definierte Rolle (bekannt: %s)",
				tk.Assignee, strings.Join(cfg.RoleNames(), ", "))})
	}

	// Drift: gegen das Board von oben; ReconcileWith schreibt nichts.
	rep, err := c.Project.ReconcileWith(board)
	if err != nil {
		return nil, err
	}
	for _, f := range rep.Findings {
		if f.Fixed {
			continue
		}
		out = append(out, Problem{Kind: ProblemDrift, Severity: severityDrift, Task: f.Task, Count: 1,
			Summary: strings.TrimSpace(f.Kind + " " + f.Detail)})
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch {
		case a.Severity != b.Severity:
			return a.Severity < b.Severity
		case a.At != b.At:
			return a.At > b.At
		case a.Task != b.Task:
			return a.Task < b.Task
		case a.Sprint != b.Sprint:
			return a.Sprint < b.Sprint
		case a.Run != b.Run:
			return a.Run < b.Run
		case a.Role != b.Role:
			return a.Role < b.Role
		case a.State != b.State:
			return a.State < b.State
		}
		return a.Gate < b.Gate
	})
	return &ProblemsView{Problems: out}, nil
}

func problemsHuman(v any) string {
	ps := v.(*ProblemsView).Problems
	if len(ps) == 0 {
		return "keine Probleme\n"
	}
	var b strings.Builder
	for _, p := range ps {
		subject := p.Kind
		if p.Task != "" {
			subject += " " + p.Task
		}
		if p.Run != "" {
			subject += " (lauf " + p.Run + ")"
		}
		if p.Task == "" && p.Role != "" {
			subject += " " + p.Role + "/" + p.State
		}
		line := fmt.Sprintf("%d  %s", p.Severity, subject)
		if p.Count > 1 {
			line += fmt.Sprintf("  %dx", p.Count)
		}
		fmt.Fprintf(&b, "%s  %s\n", line, p.Summary)
	}
	return b.String()
}
