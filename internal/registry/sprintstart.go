package registry

// Task 4: Start, Halt, Wiederaufnahme und der Stand eines Sprints.
//
// `sprint.start` startet die Schleife losgelöst als eigenen Prozess; die
// Schleife selbst bleibt `sprint.run` (Task 3), das nur im Vordergrund läuft
// und CLIOnly ist. `sprint.stop` legt die Haltedatei an (R-E),
// `sprint.retry` hebt eine Zurückstellung auf, `sprint.show` legt den Stand
// aus dem Log nach — alles Lesbares kommt aus dem Event-Log, nichts wird
// doppelt gebucht.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/projectlock"
	"github.com/meander-ai/gewerk/internal/sprint"
	"github.com/meander-ai/gewerk/internal/stats"
	"github.com/meander-ai/gewerk/internal/task"
)

// spawnLoop ist die Testnaht: startet `<exe> sprint run <name>` losgelöst.
// Der Standard startet das eigene Binary; Tests ersetzen die Naht durch eine
// Attrappe, die die Sperre hält.
var spawnLoop = func(root, name string) (pid int, err error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	return spawnLoopExe(exe, root, name)
}

// spawnLoopExe startet die Schleife mit einem gegebenen Binary losgelöst:
// neue Prozessgruppe (Setsid), stdin von /dev/null, stdout/stderr an das
// Schleifen-Log. Ein Wait in einer Goroutine holt das Kind ab, wenn es
// ended — ohne Wait bliebe es bei einem langlebigen Parent (etwa dem
// UI-Server) als Zombie stehen, und kill(pid, 0) meldete es dauerhaft als
// laufend. Stirbt der Parent vorher, geht das Kind zu init und wird dort
// reappt; die Schleife läuft in beiden Fällen weiter.
func spawnLoopExe(exe, root, name string) (pid int, err error) {
	logPath, err := sprint.LogPath(root, name)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(sprint.Dir(root), 0o755); err != nil {
		return 0, err
	}
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return 0, err
	}
	defer log.Close()
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		return 0, err
	}
	defer devNull.Close()
	cmd := exec.Command(exe, "-C", root, "sprint", "run", name)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdin = devNull
	cmd.Stdout = log
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid = cmd.Process.Pid
	go func() { _ = cmd.Wait() }()
	return pid, nil
}

// sprintRunning meldet, ob für den Sprint schon eine Schleife läuft. Die
// Schleife notiert ihre PID in der Sperrdatei (lockSprint); die Probe liest
// sie und prüft den Prozess mit Signal 0. So nimmt keine Probe eine Sperre
// an und kann weder sich selbst noch den Start der Schleife behindern — der
// klassische Nachteil von try-lock-Probes entfällt. Ein veralteter
// PID-Eintrag kann durch PID-Wiederverwendung konservativ als laufend
// gelten; die exklusive Sperre von lockSprint bleibt die eigentliche
// gegenseitige Ausschließung.
func sprintRunning(root, name string) (pid int, running bool) {
	p, err := sprint.LockPath(root, name)
	if err != nil {
		return 0, false
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return 0, false // keine Sperrdatei → keine Schleife
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || n <= 0 {
		return 0, false
	}
	if err := syscall.Kill(n, 0); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return 0, false // Prozess ended, die Datei ist veraltet
		}
		return n, true // EPERM und anderes: der Prozess existiert
	}
	return n, true
}

// SprintTaskView ist der Stand einer Aufgabe in einem Sprint.
type SprintTaskView struct {
	Task, Title, State string
	Status             string  `json:"status"`   // "fertig" | "läuft" | "wartet" | "zurückgestellt" | "bereit" | "wartet auf Mensch"
	Attempts           int     `json:"attempts"` // in Folge erfolglos
	Retries            int     `json:"retries"`
	Runs               int     `json:"runs"` // Läufe dieses Sprints an der Aufgabe
	LastRun            string  `json:"last_run,omitempty"`
	Cost               float64 `json:"cost"`
	// CostKnown ist false, wenn ein Preissatz fehlt: unbekannt ist nicht null.
	CostKnown bool `json:"cost_known"`
}

// SprintView ist die Antwort von sprint.show und sprint.start.
type SprintView struct {
	Name              string
	Open              bool
	Closed            bool
	Running           bool
	PID               int    `json:"pid,omitempty"`
	Started           string `json:"started,omitempty"`  // letztes sprint_started
	Finished          string `json:"finished,omitempty"` // letztes sprint_finished, falls nach Started
	Reason            string `json:"reason,omitempty"`
	Retries, Parallel int
	Budget            float64 `json:"budget,omitempty"`
	BudgetSet         bool    `json:"budget_set"`
	Cost              float64 `json:"cost"`
	CostKnown         bool    `json:"cost_known"`
	Currency          string  `json:"currency,omitempty"`
	Tasks             []SprintTaskView
	Start, End, Note  string
}

// StopView ist die Antwort von sprint.stop.
type StopView struct {
	Name    string `json:"name"`
	Running bool   `json:"running"` // ob zum Zeitpunkt des Stops eine Schleife lief
}

// sprintStart startet die Schleife losgelöst. Prüft unter der Zustands-Sperre,
// dass der Sprint offen ist; die Sperre bleibt bis der Start bestätigt ist,
// damit zwei Starts nie zwei Schleifen auslösen. Die Schleife hält ihre
// Sperre, bevor sie die Zustands-Sperre braucht — das Warten auf sie
// blockiert also niemanden dauerhaft.
func sprintStart(c *Ctx, a Args) (any, error) {
	name := a.Str("name")
	unlock, err := projectlock.LockState(c.Root)
	if err != nil {
		return nil, err
	}
	defer unlock()
	s, err := loadSprint(c, name)
	if err != nil {
		return nil, err
	}
	if s.Closed {
		return nil, &engine.Error{Code: engine.CodeSprintInvalid,
			Message: fmt.Sprintf("Sprint %q ist geschlossen", name),
			Hint:    "für weitere Arbeit einen neuen Sprint anlegen"}
	}
	b, err := c.Project.Board()
	if err != nil {
		return nil, err
	}
	if !sprintOpen(b, c.Project.Config, s) {
		return nil, &engine.Error{Code: engine.CodeSprintInvalid,
			Message: fmt.Sprintf("Sprint %q ist nicht offen: alle Aufgaben stehen im Endzustand", name),
			Hint:    "eine Aufgabe zurückziehen oder einen neuen Sprint anlegen"}
	}
	if pid, running := sprintRunning(c.Root, name); running {
		return nil, &engine.Error{Code: engine.CodeSprintRunning,
			Message: fmt.Sprintf("für Sprint %q läuft schon eine Schleife (PID %d)", name, pid),
			Hint:    fmt.Sprintf("`gewerk sprint stop %s` hält sie vor dem nächsten Lauf an", name)}
	}
	// Eine Schleife eines anderen Sprints blockiert den Start ebenfalls.
	unlockLoop, err := projectlock.TryLoop(c.Root)
	if errors.Is(err, projectlock.ErrBusy) {
		return nil, &engine.Error{Code: engine.CodeSprintRunning,
			Message: "in diesem Projekt läuft schon eine Sprint-Schleife",
			Hint:    "zuerst die laufende Schleife anhalten oder abwarten"}
	}
	if err != nil {
		return nil, err
	}
	unlockLoop()
	if _, err := spawnLoop(c.Root, name); err != nil {
		return nil, err
	}
	// Bis zu 2 s warten, bis die Schleife ihre Sperre hält. Die Sperre ist
	// das Ready-Signal des Plans: Ein späterer Fehler des Kindes (etwa ein
	// offener Lauf nach R-H oder das Projekt-Lock eines anderen Sprints)
	// steht dann im Schleifen-Log und ist über sprint.show sichtbar — ein
	// losgelöster Start kann keinen Start-Erfolg nachträglich bestätigen.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, running := sprintRunning(c.Root, name); running {
			return showSprint(c, name)
		}
		if time.Now().After(deadline) {
			lp, _ := sprint.LogPath(c.Root, name)
			return nil, &engine.Error{Code: engine.CodeSprintRunning,
				Message: fmt.Sprintf("die Schleife für Sprint %q ist nicht gestartet", name),
				Hint:    "das Protokoll liegt in " + lp}
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// sprintStop legt die Haltedatei an. Läuft keine Schleife, ist das ein
// Hinweis, kein Fehler: die Schleife entfernt die Datei beim nächsten Start
// ohnehin (R-E).
func sprintStop(c *Ctx, a Args) (any, error) {
	name := a.Str("name")
	if _, err := loadSprint(c, name); err != nil {
		return nil, err
	}
	p, err := sprint.StopPath(c.Root, name)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(sprint.Dir(c.Root), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		return nil, err
	}
	_, running := sprintRunning(c.Root, name)
	return &StopView{Name: name, Running: running}, nil
}

// sprintRetry hebt die Zurückstellung einer Aufgabe auf: task_undeferred mit
// dem Grund `retry`. Der Versuchszaehler beginnt damit bei 0 (R-B).
func sprintRetry(c *Ctx, a Args) (any, error) {
	unlock, err := projectlock.LockState(c.Root)
	if err != nil {
		return nil, err
	}
	defer unlock()
	name, id := a.Str("name"), a.Str("task")
	s, err := loadSprint(c, name)
	if err != nil {
		return nil, err
	}
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	if !deferred(evs, name, id) {
		return nil, &engine.Error{Code: engine.CodeSprintInvalid,
			Message: fmt.Sprintf("Aufgabe %s ist in Sprint %q nicht zurückgestellt", id, name),
			Hint:    "`gewerk sprint show " + name + "` zeigt den Stand der Aufgaben"}
	}
	if _, err := c.Project.Events.Append(event.TypeTaskUndeferred,
		map[string]any{"sprint": name, "reason": "retry"},
		[]event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"},
			{Object: event.SprintObj(name), Qualifier: "sprint"}}); err != nil {
		return nil, err
	}
	return s, nil
}

func sprintShow(c *Ctx, a Args) (any, error) {
	return showSprint(c, a.Str("name"))
}

// sprintTimes liest started, finished und reason eines Sprints aus dem Log:
// das letzte sprint_started und, falls danach, das letzte sprint_finished.
// Ein neuer Start setzt das Ergebnis zurück.
func sprintTimes(evs []event.Event, name string) (started, finished, reason string) {
	for _, e := range evs {
		if !inSprint(e, name) {
			continue
		}
		switch e.Type {
		case event.TypeSprintStarted:
			started, finished, reason = e.Time, "", ""
		case event.TypeSprintFinished:
			if started != "" {
				finished, reason = e.Time, attrStr(e, "reason")
			}
		}
	}
	return started, finished, reason
}

// showSprint baut den Stand eines Sprints vollständig aus dem Log nach.
func showSprint(c *Ctx, name string) (*SprintView, error) {
	s, err := loadSprint(c, name)
	if err != nil {
		return nil, err
	}
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	b := projection.Project(evs)
	cfg := c.Project.Config
	pid, running := sprintRunning(c.Root, name)
	retries, _ := cfg.RetriesFor(s.Retries, "", nil)
	budget, budgetSet := cfg.BudgetFor(s.Budget)
	v := &SprintView{Name: name, Open: sprintOpen(b, cfg, s), Closed: s.Closed, Running: running, PID: pid,
		Retries: retries, Parallel: cfg.ParallelFor(s.Parallel),
		Budget: budget, BudgetSet: budgetSet,
		Start: s.Start, End: s.End, Note: s.Note, Tasks: []SprintTaskView{}}
	v.Started, v.Finished, v.Reason = sprintTimes(evs, name)
	table, terr := pricing.Load(c.Root)
	if terr != nil {
		// Eine kaputte oder fehlende Tabelle macht die Kosten nicht
		// prüfbar — die View bleibt lesbar, die Kosten bleiben unbekannt.
		table = nil
	}
	v.Cost, v.CostKnown = sprintSpent(evs, name, table)
	if table != nil {
		v.Currency = table.Currency
	}
	runs := sprintRunSet(evs, name)
	for _, id := range s.Tasks {
		tv := SprintTaskView{Task: id}
		if t, ok := b.Task(id); ok {
			tv.Title, tv.State = t.Title, t.State
		}
		tv.Status = taskStatus(c, evs, s, id, tv.State)
		tv.Attempts = attemptsInRow(evs, name, id)
		tv.Retries = retriesForTask(c, s, id, tv.State)
		for _, e := range evs {
			if e.Type == event.TypeRunStarted && attrStr(e, "sprint") == name && taskOf(e) == id {
				tv.Runs++
				tv.LastRun = runOf(e)
			}
		}
		tv.Cost, tv.CostKnown = taskCost(evs, runs, id, table)
		v.Tasks = append(v.Tasks, tv)
	}
	return v, nil
}

// taskStatus bestimmt den Status einer Aufgabe im Sprint. Die Reihenfolge
// folgt dem Plan: Endzustand, offener Lauf, Zurückstellung, Warten, bereit.
func taskStatus(c *Ctx, evs []event.Event, s *sprint.Sprint, id, state string) string {
	cfg := c.Project.Config
	if state == cfg.Board.End {
		return "fertig"
	}
	if openRun(evs, s.Name, id) {
		return "läuft"
	}
	if deferred(evs, s.Name, id) {
		return "zurückgestellt"
	}
	if waiting(evs, s.Name, id) {
		if onlyHumanAhead(cfg, state) {
			return "wartet auf Mensch"
		}
		return "wartet"
	}
	return "bereit"
}

// openRun sagt, ob an der Aufgabe ein Lauf dieses Sprints ohne run_finished
// steht — der Status „läuft“.
func openRun(evs []event.Event, name, id string) bool {
	open := map[string]bool{}
	for _, e := range evs {
		switch e.Type {
		case event.TypeRunStarted:
			if attrStr(e, "sprint") == name && taskOf(e) == id {
				if r := runOf(e); r != "" {
					open[r] = true
				}
			}
		case event.TypeRunFinished:
			if r := runOf(e); r != "" {
				delete(open, r)
			}
		}
	}
	return len(open) > 0
}

// sprintRunSet sammelt die Kennungen der Läufe, deren run_started den Sprint
// trägt (R-F).
func sprintRunSet(evs []event.Event, name string) map[string]bool {
	runs := map[string]bool{}
	for _, e := range evs {
		if e.Type == event.TypeRunStarted && attrStr(e, "sprint") == name {
			if id := runOf(e); id != "" {
				runs[event.RunObj(id)] = true
			}
		}
	}
	return runs
}

// taskCost summiert die Kosten der Sprint-Läufe, die einer Aufgabe
// zugerechnet sind. known ist false, wenn ein Preissatz fehlt.
func taskCost(evs []event.Event, runs map[string]bool, id string, table *pricing.Table) (spent float64, known bool) {
	if table == nil {
		return 0, false
	}
	known = true
	for _, e := range evs {
		if e.Type != event.TypeLLMRequest {
			continue
		}
		emitted, charged := false, false
		for _, r := range e.Rel {
			if r.Qualifier == "emitted_by" && runs[r.Object] {
				emitted = true
			}
			if r.Qualifier == "charged_to" && r.Object == event.TaskObj(id) {
				charged = true
			}
		}
		if !emitted || !charged {
			continue
		}
		amount, missing := stats.EventCost(e, table)
		if len(missing) > 0 {
			known = false
			continue
		}
		spent += amount
	}
	return spent, known
}

// retriesForTask löst die Versuchsschwelle für eine Aufgabe in ihrer Spalte
// auf (Projekt → Sprint → Spalte → Aufgabe, ADR 0026).
func retriesForTask(c *Ctx, s *sprint.Sprint, id, state string) int {
	var taskRetries *int
	if tk, err := task.Find(c.Project.TasksDir(), id); err == nil {
		taskRetries = tk.Retries
	}
	limit, _ := c.Project.Config.RetriesFor(s.Retries, state, taskRetries)
	return limit
}

func sprintStatusWord(s *SprintView) string {
	switch {
	case s.Running:
		return fmt.Sprintf("läuft (PID %d)", s.PID)
	case s.Closed:
		return "geschlossen"
	case !s.Open:
		return "alle Aufgaben sind fertig"
	default:
		return "offen"
	}
}

func sprintStartHuman(v any) string {
	s := v.(*SprintView)
	return fmt.Sprintf("Sprint %s: %s\n", s.Name, sprintStatusWord(s))
}

func sprintStopHuman(v any) string {
	s := v.(*StopView)
	if s.Running {
		return fmt.Sprintf("Haltedatei für Sprint %q gelegt; die Schleife hält vor dem nächsten Lauf an.\n", s.Name)
	}
	return fmt.Sprintf("keine Schleife läuft für Sprint %q; die Haltedatei wird beim nächsten Start entfernt.\n", s.Name)
}

func sprintShowHuman(v any) string {
	s := v.(*SprintView)
	var b strings.Builder
	fmt.Fprintf(&b, "Sprint %s: %s\n", s.Name, sprintStatusWord(s))
	if s.Started != "" {
		fmt.Fprintf(&b, "  gestartet %s", s.Started)
		if s.Finished != "" {
			fmt.Fprintf(&b, ", beendet %s (%s)", s.Finished, s.Reason)
		}
		b.WriteString("\n")
	}
	if s.CostKnown {
		fmt.Fprintf(&b, "  Kosten %.4f %s\n", s.Cost, s.Currency)
	}
	for _, t := range s.Tasks {
		fmt.Fprintf(&b, "  %-8s %-12s %-18s Versuche %d/%d  %s\n",
			t.Task, t.State, t.Status, t.Attempts, t.Retries, t.Title)
	}
	return b.String()
}

func init() {
	nameArg := Arg{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Sprints, a-z, 0-9 und -"}
	taskArg := Arg{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe"}
	commands = append(commands,
		Command{Name: "sprint.start", Summary: "startet die Schleife eines Sprints losgelöst",
			Args: []Arg{nameArg}, NeedsProject: true, AgentVisible: false,
			Effect: sprintStart, Human: sprintStartHuman},
		Command{Name: "sprint.stop", Summary: "legt die Haltedatei an, damit die Schleife vor dem nächsten Lauf anhält",
			Args: []Arg{nameArg}, NeedsProject: true, AgentVisible: false,
			Effect: sprintStop, Human: sprintStopHuman},
		Command{Name: "sprint.retry", Summary: "hebt die Zurückstellung einer Aufgabe auf",
			Args: []Arg{nameArg, taskArg}, NeedsProject: true, AgentVisible: false,
			Effect: sprintRetry, Human: sprintHuman},
		Command{Name: "sprint.show", Summary: "zeigt den Stand eines Sprints",
			Args: []Arg{nameArg}, NeedsProject: true, AgentVisible: false,
			Effect: sprintShow, Human: sprintShowHuman},
	)
}
