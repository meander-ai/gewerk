package registry

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/projectlock"
	"github.com/meander-ai/gewerk/internal/sprint"
	"github.com/meander-ai/gewerk/internal/stats"
)

// Die Schleife eines Sprints (ADR 0028).
//
// Sie ist kein Orchestrator: Sie wählt nur, *wer* als Nächstes läuft und
// *wann* Schluss ist. Wohin eine Aufgabe geht, entscheiden weiter die Gates
// und Router beim `task advance`, das der Agent in seinem Lauf selbst aufruft.
// Die Schleife bewegt keine Aufgabe.
//
// Alles, was sie entscheidet, rechnet sie aus dem Log nach: Versuche in Folge,
// Zurückstellungen, wartende Aufgaben und die Kosten. Eine Schleife, die
// abstürzt, macht beim nächsten Start dort weiter, wo das Log steht.

// Ausgänge eines Versuchs (R-B).
const (
	outcomeProgress   = "fortschritt"
	outcomeWaiting    = "wartet"
	outcomeFailed     = "gescheitert"
	outcomeNoProgress = "kein_fortschritt"
)

var errSprintClosed = errors.New("sprint geschlossen")
var errRunOpen = errors.New("offener Sprint-Lauf")

// Gründe, aus denen eine Schleife endet; so stehen sie in sprint_finished.
const (
	reasonDone          = "fertig"
	reasonIdle          = "nichts_lauffaehig"
	reasonStopped       = "angehalten"
	reasonBudget        = "kostenlimit"
	reasonBudgetUnknown = "budget_nicht_pruefbar"
	reasonError         = "fehler"
)

// LoopResult ist die Antwort von sprint.run.
type LoopResult struct {
	Sprint    string        `json:"sprint"`
	Reason    string        `json:"reason"` // wie sprint_finished
	Attempts  []LoopAttempt `json:"attempts"`
	Deferred  []string      `json:"deferred"` // in diesem Durchgang zurückgestellt
	Cost      float64       `json:"cost"`
	CostKnown bool          `json:"cost_known"`
	Currency  string        `json:"currency,omitempty"` // aus der Preistabelle
}

// LoopAttempt ist ein Versuch dieses Durchgangs.
type LoopAttempt struct {
	Task    string `json:"task"`
	Role    string `json:"role"`
	Run     string `json:"run,omitempty"`
	Outcome string `json:"outcome"`
	From    string `json:"from"`
	To      string `json:"to"`
}

// Testnaht: die Schleife ruft Läufe über diese Funktion auf (Standard: runOne).
var sprintRunOne = runOne

// inSprint sagt, ob ein Ereignis zu diesem Sprint gehört. Zurückstellungen
// tragen den Sprint als Attribut, Versuche als Relation.
func inSprint(e event.Event, name string) bool {
	if attrStr(e, "sprint") == name {
		return true
	}
	for _, r := range e.Rel {
		if r.Object == event.SprintObj(name) {
			return true
		}
	}
	return false
}

// humanMove sagt, ob ein Ereignis ein Zug ist, den ein Mensch ausgelöst hat.
func humanMove(e event.Event) bool {
	if e.Type != event.TypeTaskMoved {
		return false
	}
	a := attrStr(e, "actor")
	return engine.Actor{Name: a}.IsHuman()
}

// causalEvents bringt die für eine Aufgabe relevanten Ereignisse in ihre
// fachliche Reihenfolge. Ein sprint_attempt wird zwar erst vom Coordinator
// angehängt, gehört aber an das run_finished seines Laufs. Dadurch liegt ein
// menschlicher Zug nach run_finished auch dann nach dem Versuch, wenn er vor
// dem Anhängen des Versuchs im Log steht.
func causalEvents(evs []event.Event, name, id string) []event.Event {
	type item struct {
		ev    event.Event
		order int
		index int
	}
	type runTask struct{ run, task string }
	finished := map[runTask]int{}
	for i, e := range evs {
		if e.Type == event.TypeRunFinished {
			key := runTask{run: runOf(e), task: taskOf(e)}
			if _, exists := finished[key]; !exists {
				finished[key] = i
			}
		}
	}
	items := []item{}
	for i, e := range evs {
		relevant := false
		if e.Type == event.TypeSprintClosed {
			relevant = inSprint(e, name)
		} else if taskOf(e) == id {
			switch e.Type {
			case event.TypeSprintAttempt, event.TypeTaskDeferred, event.TypeTaskUndeferred:
				relevant = inSprint(e, name)
			case event.TypeTaskMoved, event.TypeRunStarted, event.TypeRunFinished:
				relevant = true
			}
		}
		if !relevant {
			continue
		}
		order := 2 * i
		if e.Type == event.TypeSprintAttempt {
			key := runTask{run: runOf(e), task: id}
			if j, ok := finished[key]; ok && key.run != "" && j < i {
				order = 2*j + 1
			}
		}
		items = append(items, item{ev: e, order: order, index: i})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].order == items[j].order {
			return items[i].index < items[j].index
		}
		return items[i].order < items[j].order
	})
	out := make([]event.Event, 0, len(items))
	for _, it := range items {
		out = append(out, it.ev)
	}
	return out
}

// attemptsInRow zählt die Versuche in Folge, die gescheitert sind oder keinen
// Fortschritt brachten (R-B). Der Zähler beginnt bei 0 nach einem Fortschritt,
// nach einem menschlichen Zug und wenn eine Zurückstellung endet.
func attemptsInRow(evs []event.Event, name, id string) int {
	n := 0
	for _, e := range causalEvents(evs, name, id) {
		if e.Type == event.TypeSprintClosed && inSprint(e, name) {
			n = 0
			continue
		}
		if taskOf(e) != id {
			continue
		}
		switch {
		case humanMove(e):
			n = 0
		case e.Type == event.TypeTaskUndeferred && inSprint(e, name):
			n = 0
		case e.Type == event.TypeSprintAttempt && inSprint(e, name):
			switch attrStr(e, "outcome") {
			case outcomeProgress:
				n = 0
			case outcomeFailed, outcomeNoProgress:
				n++
			}
		}
	}
	return n
}

// deferred sagt, ob die Aufgabe in diesem Sprint zurückgestellt ist (R-C).
// Ein menschlicher Zug beendet die Zurückstellung, auch ohne task_undeferred.
func deferred(evs []event.Event, name, id string) bool {
	d := false
	for _, e := range causalEvents(evs, name, id) {
		if e.Type == event.TypeSprintClosed && inSprint(e, name) {
			d = false
			continue
		}
		if taskOf(e) != id {
			continue
		}
		switch {
		case e.Type == event.TypeTaskDeferred && inSprint(e, name):
			d = true
		case e.Type == event.TypeTaskUndeferred && inSprint(e, name):
			d = false
		case humanMove(e):
			d = false
		}
	}
	return d
}

// zurueckgestelltOhneClose ist deferred ohne die Wirkung von sprint_closed:
// Es sagt, ob die Aufgabe VOR dem Schließen zurückgestellt war. sprintClose
// nutzt das, damit der Grund "geschlossen" auch dann im Log steht, wenn das
// closed-Ereignis bereits geschrieben war (Recovery nach einem Absturz).
func zurueckgestelltOhneClose(evs []event.Event, name, id string) bool {
	d := false
	for _, e := range causalEvents(evs, name, id) {
		if e.Type == event.TypeSprintClosed && inSprint(e, name) {
			continue
		}
		if taskOf(e) != id {
			continue
		}
		switch {
		case e.Type == event.TypeTaskDeferred && inSprint(e, name):
			d = true
		case e.Type == event.TypeTaskUndeferred && inSprint(e, name):
			d = false
		case humanMove(e):
			d = false
		}
	}
	return d
}

// waiting sagt, ob der letzte Versuch an der Aufgabe `wartet` ergab und sie
// sich seitdem nicht bewegt hat. Bis dahin hat niemand in der Schleife etwas
// an ihr zu tun.
func waiting(evs []event.Event, name, id string) bool {
	w := false
	for _, e := range causalEvents(evs, name, id) {
		if e.Type == event.TypeSprintClosed && inSprint(e, name) {
			w = false
			continue
		}
		if taskOf(e) != id {
			continue
		}
		switch {
		case e.Type == event.TypeSprintAttempt && inSprint(e, name):
			w = attrStr(e, "outcome") == outcomeWaiting
		case e.Type == event.TypeTaskMoved:
			w = false
		}
	}
	return w
}

// sprintSpent summiert die Kosten der Läufe, deren run_started den Sprint
// trägt (R-F), über alle Durchgänge. known ist false, wenn ein Preissatz oder
// die ganze Tabelle fehlt: unbekannt ist nicht null.
func sprintSpent(evs []event.Event, name string, table *pricing.Table) (spent float64, known bool) {
	runs := sprintRunSet(evs, name)
	if table == nil {
		return 0, false
	}
	known = true
	for _, e := range evs {
		if e.Type != event.TypeLLMRequest {
			continue
		}
		counts := false
		for _, r := range e.Rel {
			if r.Qualifier == "emitted_by" && runs[r.Object] {
				counts = true
			}
		}
		if !counts {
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

func stateRank(cfg *config.Config) map[string]int {
	rank := map[string]int{}
	for i, st := range cfg.Board.States {
		rank[st] = i
	}
	return rank
}

// onlyHumanAhead sagt, ob jede vorwärts gerichtete Kante aus der Spalte
// requireHuman trägt. Ohne Vorwärtskante gilt das nicht: dann wartet die
// Aufgabe nicht auf einen Menschen, sie steckt fest.
func onlyHumanAhead(cfg *config.Config, state string) bool {
	rank := stateRank(cfg)
	forward := 0
	for _, t := range cfg.Transitions {
		if t.From != state || rank[t.To] < rank[state] {
			continue
		}
		forward++
		if !t.RequireHuman {
			return false
		}
	}
	return forward > 0
}

// attemptOutcome bestimmt den Ausgang eines Versuchs nach R-B. Steht die
// Aufgabe danach weiter vorn, ist das Fortschritt, auch wenn der Lauf selbst
// danach scheiterte: der Zug ist geschehen, und die Gates haben ihn geprüft.
func attemptOutcome(c *Ctx, id, from, to string, runErr error) string {
	cfg := c.Project.Config
	rank := stateRank(cfg)
	if to != from && (to == cfg.Board.End || rank[to] > rank[from]) {
		return outcomeProgress
	}
	if runErr != nil {
		return outcomeFailed
	}
	if to == from {
		if onlyHumanAhead(cfg, from) {
			return outcomeWaiting
		}
		if _, ok := engine.WorkingRole(c.Project, id, from); !ok {
			return outcomeWaiting
		}
	}
	return outcomeNoProgress
}

// loopJob ist ein Lauf, den die Schleife vergeben hat.
type loopJob struct{ id, role, from string }

type loopDone struct {
	loopJob
	res        *engine.RunResult
	err        error
	run        string
	setupError bool
	// skipped heißt: die Auswahl war beim Worker-Start nicht mehr gültig;
	// es wurde kein Lauf gestartet und kein Versuch zu schreiben.
	skipped bool
}

// checkParallelIsolation ist die konservative §4.9-Regel für parallele
// Sprint-Läufe. Arbeitsrollen brauchen einen eigenen, pro Aufgabe expandierten
// Worktree-Pfad und Branch; reine Judge-Rollen arbeiten nicht in einer Spalte
// und brauchen deshalb keine Isolation.
func checkParallelIsolation(cfg *config.Config, parallel int) error {
	if parallel <= 1 {
		return nil
	}
	for _, name := range cfg.RoleNames() {
		works := false
		for _, state := range cfg.Board.States {
			if cfg.RoleActsIn(state, name) {
				works = true
				break
			}
		}
		if !works {
			continue
		}
		iso := cfg.Roles[name].Isolation
		if !validWorktreeIsolation(iso) {
			return &engine.Error{Code: engine.CodeSprintInvalid,
				Message: fmt.Sprintf("parallel > 1 braucht für Rolle %q einen eigenen Worktree-Pfad und Branch mit ${id}", name),
				Hint:    "parallel auf 1 setzen oder Isolation pro Aufgabe konfigurieren"}
		}
	}
	return nil
}

func validWorktreeIsolation(iso *config.Isolation) bool {
	if iso == nil || iso.Type != config.IsolationWorktree {
		return false
	}
	resolved := iso.Resolved()
	if !strings.Contains(resolved.Path, "${id}") || !strings.Contains(resolved.Branch, "${id}") {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(resolved.Path), "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// sprintRun ist sprint.run: die Schleife im Vordergrund, bis sie endet.
func sprintRun(c *Ctx, a Args) (any, error) {
	name := a.Str("name")
	s, err := loadSprint(c, name)
	if err != nil {
		return nil, err
	}
	if s.Closed {
		return nil, &engine.Error{Code: engine.CodeSprintInvalid,
			Message: fmt.Sprintf("Sprint %q ist geschlossen", name),
			Hint:    "für weitere Arbeit einen neuen Sprint anlegen"}
	}
	unlock, err := lockSprint(c.Root, name)
	if err != nil {
		return nil, err
	}
	defer unlock()
	unlockProject, err := lockProjectLoop(c.Root)
	if err != nil {
		return nil, err
	}
	defer unlockProject()

	// Eine Haltedatei vom letzten Mal gilt nicht für diesen Durchgang.
	stop, err := sprint.StopPath(c.Root, name)
	if err != nil {
		return nil, err
	}
	if err := os.Remove(stop); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	l := &loop{c: c, name: name, res: &LoopResult{Sprint: name, Attempts: []LoopAttempt{}, Deferred: []string{}}}
	// Beendete Läufe ohne eigenen Attempt aus einem früheren Absturz
	// rekonstruieren, bevor der neue Durchgang sein Startereignis schreibt.
	if _, err := l.recoverAttempts(); err != nil {
		if errors.Is(err, errRunOpen) {
			return nil, &engine.Error{Code: engine.CodeSprintRunning,
				Message: err.Error(),
				Hint:    "offenen Runner und Prozessgruppe prüfen, bevor der Sprint neu startet"}
		}
		if errors.Is(err, errSprintClosed) {
			return nil, &engine.Error{Code: engine.CodeSprintInvalid,
				Message: fmt.Sprintf("Sprint %q ist geschlossen", name)}
		}
		return nil, err
	}
	var parallel int
	var budget float64
	var budgetSet bool
	sprintRel := []event.Rel{{Object: event.SprintObj(name), Qualifier: "subject"}}
	err = func() error {
		unlock, lockErr := projectlock.LockState(c.Root)
		if lockErr != nil {
			return lockErr
		}
		defer unlock()
		current, loadErr := loadSprint(c, name)
		if loadErr != nil {
			return loadErr
		}
		if current.Closed {
			return errSprintClosed
		}
		cfg := c.Project.Config
		retries, _ := cfg.RetriesFor(current.Retries, "", nil)
		parallel = cfg.ParallelFor(current.Parallel)
		if err := checkParallelIsolation(cfg, parallel); err != nil {
			return err
		}
		budget, budgetSet = cfg.BudgetFor(current.Budget)
		started := map[string]any{"retries": retries, "parallel": parallel}
		_, appendErr := c.Project.Events.Append(event.TypeSprintStarted, started, sprintRel)
		return appendErr
	}()
	if err != nil {
		if errors.Is(err, errSprintClosed) {
			return nil, &engine.Error{Code: engine.CodeSprintInvalid,
				Message: fmt.Sprintf("Sprint %q ist geschlossen", name)}
		}
		return nil, err
	}

	reason, runErr := l.run(stop, parallel, budget, budgetSet)
	l.res.Reason = reason
	if _, err := c.Project.Events.Append(event.TypeSprintFinished,
		map[string]any{"reason": reason}, sprintRel); err != nil {
		return nil, err
	}
	if runErr != nil {
		return nil, runErr
	}
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	table, err := pricing.Load(c.Root)
	if err != nil {
		if budgetSet {
			// Mit gesetztem Limit ist eine unlesbare Tabelle dasselbe wie
			// ein fehlender Preissatz: nicht prüfbar, nicht null.
			l.res.CostKnown = false
			return l.res, nil
		}
		return nil, err
	}
	l.res.Cost, l.res.CostKnown = sprintSpent(evs, name, table)
	if table != nil {
		l.res.Currency = table.Currency
	}
	return l.res, nil
}

// lockSprint nimmt die Sperre der Schleife. flock gibt sie mit dem Prozess
// frei, auch wenn er abstürzt; die Datei bleibt liegen. Sie zu löschen hieße,
// dass die nächste Schleife eine andere Datei sperrt als die laufende.
func lockSprint(root, name string) (func(), error) {
	p, err := sprint.LockPath(root, name)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(sprint.Dir(root), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("sperre %s: %w", p, err)
		}
		msg := fmt.Sprintf("für Sprint %q läuft schon eine Schleife", name)
		if raw, rerr := os.ReadFile(p); rerr == nil && strings.TrimSpace(string(raw)) != "" {
			msg += fmt.Sprintf(" (PID %s)", strings.TrimSpace(string(raw)))
		}
		return nil, &engine.Error{Code: engine.CodeSprintRunning, Message: msg,
			Hint: fmt.Sprintf("`%s sprint stop %s` hält sie vor dem nächsten Lauf an", brand.Name, name)}
	}
	if err := f.Truncate(0); err == nil {
		_, _ = f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	}
	return func() { f.Close() }, nil
}

// lockProjectLoop serialisiert Schleifen über alle Sprints eines Projekts.
// Die einzelne Sprint-Sperre bleibt zusätzlich für dieselbe Schleife zuständig.
func lockProjectLoop(root string) (func(), error) {
	unlock, err := projectlock.TryLoop(root)
	if errors.Is(err, projectlock.ErrBusy) {
		return nil, &engine.Error{Code: engine.CodeSprintRunning,
			Message: "in diesem Projekt läuft schon eine Sprint-Schleife",
			Hint:    "zuerst die laufende Schleife anhalten oder abwarten"}
	}
	return unlock, err
}

// loop hält den Zustand eines Durchgangs. Nur die Goroutine von run liest und
// schreibt ihn; die Worker reichen ihr Ergebnis über einen Kanal zurück.
type loop struct {
	c    *Ctx
	name string
	res  *LoopResult
}

// run vergibt Läufe, bis ein Grund zum Aufhören da ist. Läuft dann noch
// etwas, wartet sie es ab und schreibt dessen Versuch; abgebrochen wird kein
// Lauf (R-E).
func (l *loop) run(stop string, parallel int, budget float64, budgetSet bool) (string, error) {
	results := make(chan loopDone, parallel)
	inflight := map[string]bool{}
	var reason string
	var fatal error
	for {
		if reason == "" && fatal == nil {
			reason, fatal = l.halt(stop, budget, budgetSet)
		}
		if reason == "" && fatal == nil && len(inflight) < parallel {
			job, allEnd, err := l.next(inflight)
			switch {
			case errors.Is(err, errSprintClosed):
				reason = reasonStopped
			case err != nil:
				fatal = err
			case job != nil:
				go l.work(*job, l.c.Root, l.c.Actor, l.c.Now, results)
				continue
			case len(inflight) == 0 && allEnd:
				reason = reasonDone
			case len(inflight) == 0:
				reason = reasonIdle
			}
		}
		if len(inflight) == 0 {
			if fatal != nil && reason == "" {
				reason = reasonError
			}
			return reason, fatal
		}
		d := <-results
		delete(inflight, d.id)
		if d.skipped {
			// Kein Lauf gestartet; die Aufgabe wird im nächsten Durchgang
			// neu ausgewählt, mit ihrem dann aktuellen Zustand.
			continue
		}
		if err := l.record(d); err != nil && fatal == nil {
			fatal = err
		}
	}
}

// runStartedSince findet den gewöhnlichen Lauf, der während eines
// sprintRunOne-Aufrufs begonnen hat. Ältere Läufe derselben Aufgabe werden
// durch die Ausgangsposition ausgeschlossen.
func runStartedSince(evs []event.Event, before int, id, role, sprintName string) string {
	if before < 0 || before > len(evs) {
		before = 0
	}
	run := ""
	for _, e := range evs[before:] {
		if e.Type == event.TypeRunStarted && taskOf(e) == id &&
			attrStr(e, "role") == role && attrStr(e, "sprint") == sprintName &&
			attrStr(e, "kind") == "" {
			run = runOf(e)
		}
	}
	return run
}

// work führt einen Lauf mit eigener Projektinstanz aus. Die
// Worker-Goroutine liest bewusst nicht l.c: die Schleifen-Goroutine erneuert
// l.c.Project in jeder Runde von next, und ein gemeinsamer Zugriff wäre ein
// Datenrace.
func (l *loop) work(j loopJob, root string, actor engine.Actor, now func() time.Time, out chan<- loopDone) {
	d := loopDone{loopJob: j}
	p, err := engine.Open(root, now)
	if err != nil {
		d.err, d.setupError = err, true
		out <- d
		return
	}
	wc := &Ctx{Root: root, Project: p, Actor: actor, Now: now}
	// Revalidierung beim Worker-Start mit frischer Instanz: zwischen der
	// Auswahl in `next` und dem Start kann ein Zug die Aufgabe in eine andere
	// Spalte gebracht oder die Config geändert haben. Unter der
	// Zustands-Sperre nachprüfen, ob Sprint, Spalte und Rolle noch stimmen;
	// andernfalls den Lauf auslassen, statt mit veralteter Auswahl zu starten.
	skipped, err := l.revalidateJob(wc, j)
	if err != nil {
		d.err, d.setupError = err, true
		out <- d
		return
	}
	if skipped {
		d.skipped = true
		out <- d
		return
	}
	previous, err := p.Events.All()
	if err != nil {
		d.err, d.setupError = err, true
		out <- d
		return
	}
	d.res, d.err = sprintRunOne(wc, j.id, j.role, l.name)
	if d.err != nil && d.res == nil {
		var e *engine.Error
		if errors.As(d.err, &e) && e.Code == engine.CodeStateChanged {
			// Der Startpfad hat die veraltete Auswahl unter der
			// Zustands-Sperre verworfen; es wurde kein Lauf gestartet und
			// kein Versuch zu schreiben.
			d.skipped = true
			out <- d
			return
		}
		evs, err := p.Events.All()
		if err != nil {
			d.err, d.setupError = err, true
			out <- d
			return
		}
		d.run = runStartedSince(evs, len(previous), j.id, j.role, l.name)
		d.setupError = d.run == ""
	}
	out <- d
}

// revalidateJob prüft unter der Zustands-Sperre, ob ein ausgewählter Job beim
// Worker-Start noch gültig ist. skipped=true heißt: der Lauf soll nicht
// starten, weil Sprint, Spalte oder Rolle sich seit der Auswahl geändert
// haben. fc ist die frische Projektinstanz des Workers.
func (l *loop) revalidateJob(fc *Ctx, j loopJob) (skipped bool, err error) {
	unlock, err := projectlock.LockState(fc.Root)
	if err != nil {
		return false, err
	}
	defer unlock()
	s, err := loadSprint(fc, l.name)
	if err != nil {
		return false, err
	}
	if s.Closed {
		return true, nil
	}
	evs, err := fc.Project.Events.All()
	if err != nil {
		return false, err
	}
	board := projection.Project(evs)
	t, ok := board.Task(j.id)
	if !ok || t.State != j.from {
		return true, nil
	}
	if deferred(evs, l.name, j.id) || waiting(evs, l.name, j.id) {
		return true, nil
	}
	role, ok := engine.WorkingRole(fc.Project, j.id, j.from)
	if !ok || role != j.role {
		return true, nil
	}
	return false, nil
}

// halt prüft vor jedem neuen Lauf die Haltedatei und das Budget.
func (l *loop) halt(stop string, budget float64, budgetSet bool) (string, error) {
	if _, err := os.Stat(stop); err == nil {
		return reasonStopped, nil
	}
	if !budgetSet {
		return "", nil
	}
	evs, err := l.c.Project.Events.All()
	if err != nil {
		return "", err
	}
	table, err := pricing.Load(l.c.Root)
	if err != nil {
		if budgetSet {
			return reasonBudgetUnknown, nil
		}
		return "", err
	}
	spent, known := sprintSpent(evs, l.name, table)
	switch {
	case !known:
		return reasonBudgetUnknown, nil
	case spent >= budget:
		return reasonBudget, nil
	}
	return "", nil
}

// next sucht den nächsten Lauf: die erste Aufgabe des Sprints in
// Dateireihenfolge, die nicht fertig, nicht zurückgestellt, nicht wartend und
// nicht schon in Arbeit ist und für die eine Rolle Arbeit hat. allEnd sagt,
// ob alle Aufgaben im Endzustand stehen.
func (l *loop) next(inflight map[string]bool) (job *loopJob, allEnd bool, err error) {
	unlock, err := projectlock.LockState(l.c.Root)
	if err != nil {
		return nil, false, err
	}
	defer unlock()
	// Frische Projektinstanz für diese Runde: Config-Änderungen während des
	// Laufs sollen die Auswahl treffen, wie Sprint-Datei und Log, die jede
	// Runde neu gelesen werden. Nur die Schleifen-Goroutine schreibt
	// l.c.Project; die Worker-Goroutinen lesen es nicht mehr.
	fresh, err := engine.Open(l.c.Root, l.c.Now)
	if err != nil {
		return nil, false, err
	}
	l.c.Project = fresh
	// Die Datei wird jedes Mal neu gelesen: Wer während des Laufs eine
	// Aufgabe hinzufügt oder umstellt, soll das wirken sehen. Board und
	// Retry-Stand kommen aus demselben Log-Snapshot.
	s, err := loadSprint(l.c, l.name)
	if err != nil {
		return nil, false, err
	}
	if s.Closed {
		return nil, false, errSprintClosed
	}
	evs, err := l.c.Project.Events.All()
	if err != nil {
		return nil, false, err
	}
	board := projection.Project(evs)
	end := l.c.Project.Config.Board.End
	allEnd = true
	for _, id := range s.Tasks {
		t, ok := board.Task(id)
		if !ok {
			allEnd = false
			continue
		}
		if t.State == end {
			continue
		}
		allEnd = false
		if job != nil || inflight[id] || deferred(evs, l.name, id) {
			continue
		}
		// Auch ein Absturz zwischen sprint_attempt und task_deferred darf
		// keinen weiteren Lauf auslösen. Die Schwelle wird daher schon bei
		// der Kandidatenauswahl aus dem Log rekonstruiert.
		if ev, recovered, err := l.deferIfExhaustedLocked(evs, s, id, t.State); err != nil {
			return nil, false, err
		} else if recovered {
			evs = append(evs, ev)
			continue
		}
		if waiting(evs, l.name, id) {
			continue
		}
		if role, ok := engine.WorkingRole(l.c.Project, id, t.State); ok {
			job = &loopJob{id: id, role: role, from: t.State}
		}
	}
	if job != nil {
		// Die Auswahl ist der Dispatch-Zeitpunkt. Close oder ein späteres
		// Entfernen betrifft nur künftige Läufe, nicht diesen bereits
		// reservierten Worker.
		inflight[job.id] = true
	}
	return job, allEnd, nil
}

// retryLimit löst die Versuchsschwelle für eine Aufgabe in ihrer Spalte auf.
func (l *loop) retryLimit(s *sprint.Sprint, id, state string) int {
	return retriesForTask(l.c, s, id, state)
}

// retryState liefert die Spalte des letzten Versuchs, der zum aktuellen
// Fehlerzähler beiträgt. Bei der Wiederaufnahme ist das nicht notwendigerweise
// die aktuelle Board-Spalte.
func retryState(evs []event.Event, name, id, fallback string) string {
	state := fallback
	for _, e := range causalEvents(evs, name, id) {
		if e.Type != event.TypeSprintAttempt || !inSprint(e, name) {
			continue
		}
		switch attrStr(e, "outcome") {
		case outcomeFailed, outcomeNoProgress:
			if from := attrStr(e, "from"); from != "" {
				state = from
			}
		}
	}
	return state
}

// deferIfExhausted prüft und schreibt eine fehlende Zurückstellung unter
// der Zustands-Sperre. So kann ein menschlicher Zug zwischen Snapshot und
// Append nicht übersehen werden.
func (l *loop) deferIfExhausted(id, state string) (event.Event, bool, error) {
	unlock, err := projectlock.LockState(l.c.Root)
	if err != nil {
		return event.Event{}, false, err
	}
	defer unlock()
	evs, err := l.c.Project.Events.All()
	if err != nil {
		return event.Event{}, false, err
	}
	s, err := loadSprint(l.c, l.name)
	if err != nil {
		return event.Event{}, false, err
	}
	return l.deferIfExhaustedLocked(evs, s, id, state)
}

// deferIfExhaustedLocked ist die Version für bereits gehaltene Zustands-Sperre.
func (l *loop) deferIfExhaustedLocked(evs []event.Event, s *sprint.Sprint, id, state string) (event.Event, bool, error) {
	if s.Closed || deferred(evs, l.name, id) {
		return event.Event{}, false, nil
	}
	state = retryState(evs, l.name, id, state)
	n := attemptsInRow(evs, l.name, id)
	if n < l.retryLimit(s, id, state) {
		return event.Event{}, false, nil
	}
	ev, err := l.c.Project.Events.Append(event.TypeTaskDeferred,
		map[string]any{"sprint": l.name, "attempts": n},
		[]event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"},
			{Object: event.SprintObj(l.name), Qualifier: "sprint"}})
	if err != nil {
		return event.Event{}, false, err
	}
	l.res.Deferred = append(l.res.Deferred, id)
	return ev, true, nil
}

// recoverAttempts rekonstruiert beendete Läufe, deren sprint_attempt nach
// einem Absturz nie geschrieben wurde. Offene Läufe bleiben unangetastet:
// ohne Liveness-Nachweis darf kein Neustart einen lebenden Runner als
// abgestürzt behandeln.
func (l *loop) recoverAttempts() ([]event.Event, error) {
	unlock, err := projectlock.LockState(l.c.Root)
	if err != nil {
		return nil, err
	}
	defer unlock()
	evs, err := l.c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	current, err := loadSprint(l.c, l.name)
	if err != nil {
		return nil, err
	}
	if current.Closed {
		return nil, errSprintClosed
	}
	for _, start := range evs {
		if start.Type != event.TypeRunStarted || attrStr(start, "sprint") != l.name || attrStr(start, "kind") != "" {
			continue
		}
		id, run := taskOf(start), runOf(start)
		from, role := attrStr(start, "state"), attrStr(start, "role")
		if id == "" || run == "" || from == "" || role == "" {
			continue
		}
		// Zuerst die Offenheit prüfen: ein Lauf ohne run_finished ist offen,
		// auch wenn bereits ein sprint_attempt dafür steht — etwa wenn das
		// Schreiben von run_finished nach einem Absturz fehlschlug. Erst wenn
		// der Lauf beendet ist, zählt der Attempt-Shortcut.
		var finished event.Event
		found := false
		for _, e := range evs {
			if e.Type == event.TypeRunFinished && runOf(e) == run && taskOf(e) == id && !found {
				finished, found = e, true
			}
		}
		if !found {
			return nil, fmt.Errorf("%w: %s an Aufgabe %s", errRunOpen, run, id)
		}
		exists := false
		for _, e := range evs {
			if e.Type == event.TypeSprintAttempt && inSprint(e, l.name) &&
				taskOf(e) == id && runOf(e) == run {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		var runErr error
		if ok, _ := finished.Attrs["ok"].(bool); !ok {
			message := attrStr(finished, "error")
			if message == "" {
				message = "Lauf ohne erfolgreiche Abschaltung"
			}
			runErr = errors.New(message)
		}
		_, to := runState(evs, id, run, from)
		if to == "" {
			to = from
		}
		outcome := attemptOutcome(l.c, id, from, to, runErr)
		attrs := map[string]any{"task": id, "role": role, "run": run, "outcome": outcome,
			"from": from, "to": to}
		if runErr != nil {
			attrs["error"] = runErr.Error()
		}
		rel := []event.Rel{
			{Object: event.TaskObj(id), Qualifier: "subject"},
			{Object: event.SprintObj(l.name), Qualifier: "sprint"},
			{Object: event.RunObj(run), Qualifier: "run"},
		}
		ev, err := l.c.Project.Events.Append(event.TypeSprintAttempt, attrs, rel)
		if err != nil {
			return nil, err
		}
		evs = append(evs, ev)
	}
	return evs, nil
}

// runState bestimmt Start und Ende eines Laufs aus dessen eigenen
// Ereignissen. Ein späterer menschlicher Zug liegt hinter run_finished und
// wird deshalb nicht als Fortschritt dieses Laufs gewertet.
func runState(evs []event.Event, id, run, fallback string) (from, to string) {
	from, to = fallback, fallback
	active := false
	for _, e := range evs {
		if e.Type == event.TypeRunStarted && runOf(e) == run && taskOf(e) == id {
			active = true
			if state := attrStr(e, "state"); state != "" {
				from, to = state, state
			}
			continue
		}
		if !active {
			continue
		}
		if e.Type == event.TypeTaskMoved && taskOf(e) == id {
			// Menschliche Züge gehören nie zum Agentenlauf. Bei neuen
			// Events unterscheidet die Run-Relation auch fremde Agenten-
			// Läufe; ohne Relation gilt der Fallback für ältere Events.
			if humanMove(e) || (runOf(e) != "" && runOf(e) != run) {
				continue
			}
			if state := attrStr(e, "to"); state != "" {
				to = state
			}
		}
		if e.Type == event.TypeRunFinished && runOf(e) == run && taskOf(e) == id {
			break
		}
	}
	return from, to
}

// record schreibt den Versuch und stellt die Aufgabe zurück, wenn ihr die
// Versuche ausgegangen sind.
func (l *loop) record(d loopDone) error {
	p := l.c.Project
	evs, err := p.Events.All()
	if err != nil {
		return err
	}
	if d.setupError {
		if d.err != nil {
			return d.err
		}
		return errors.New("Lauf ohne Start oder Setup-Ergebnis")
	}
	run := ""
	if d.res != nil {
		run = d.res.Run
	} else if d.run != "" {
		run = d.run
	}
	if run == "" {
		// Ein gescheiterter Lauf liefert kein Ergebnis; seine Kennung steht
		// im Log.
		run = lastRun(evs, l.name, d.id)
	}
	from, to := d.from, d.from
	if run != "" {
		from, to = runState(evs, d.id, run, d.from)
	} else if d.res != nil && d.res.State != "" {
		to = d.res.State
	}
	outcome := attemptOutcome(l.c, d.id, from, to, d.err)
	attrs := map[string]any{"task": d.id, "role": d.role, "run": run, "outcome": outcome,
		"from": from, "to": to}
	if d.err != nil {
		attrs["error"] = d.err.Error()
	}
	rel := []event.Rel{
		{Object: event.TaskObj(d.id), Qualifier: "subject"},
		{Object: event.SprintObj(l.name), Qualifier: "sprint"},
	}
	if run != "" {
		rel = append(rel, event.Rel{Object: event.RunObj(run), Qualifier: "run"})
	}
	if _, err := p.Events.Append(event.TypeSprintAttempt, attrs, rel); err != nil {
		return err
	}
	l.res.Attempts = append(l.res.Attempts, LoopAttempt{Task: d.id, Role: d.role, Run: run,
		Outcome: outcome, From: from, To: to})
	if outcome != outcomeFailed && outcome != outcomeNoProgress {
		return nil
	}

	_, _, err = l.deferIfExhausted(d.id, from)
	return err
}

// lastRun ist der gewöhnliche Lauf des Sprints an der Aufgabe, der nach dem
// letzten Versuch begann. Scheiterte ein Lauf, bevor er run_started schrieb,
// ist das leer; ein älterer Lauf gehört zu einem früheren Versuch.
// Richterläufe tragen den Sprint ebenfalls, zählen hier aber nicht.
func lastRun(evs []event.Event, name, id string) string {
	run := ""
	for _, e := range causalEvents(evs, name, id) {
		if taskOf(e) != id {
			continue
		}
		switch {
		case e.Type == event.TypeSprintAttempt && inSprint(e, name):
			run = ""
		case e.Type == event.TypeRunStarted && attrStr(e, "sprint") == name && attrStr(e, "kind") == "":
			run = runOf(e)
		}
	}
	return run
}

var loopReasons = map[string]string{
	reasonDone:          "alle Aufgaben stehen im Endzustand",
	reasonIdle:          "keine Aufgabe ist mehr lauffähig",
	reasonStopped:       "angehalten",
	reasonBudget:        "das Kostenlimit ist erreicht",
	reasonBudgetUnknown: "das Budget ist nicht prüfbar, ein Preissatz fehlt",
	reasonError:         "interner Fehler",
}

func loopHuman(v any) string {
	r := v.(*LoopResult)
	var b strings.Builder
	fmt.Fprintf(&b, "Sprint %s endet: %s.\n", r.Sprint, loopReasons[r.Reason])
	for _, a := range r.Attempts {
		fmt.Fprintf(&b, "  %-8s %-10s %s -> %s  %s\n", a.Task, a.Role, a.From, a.To, a.Outcome)
	}
	fmt.Fprintf(&b, "%s", zahlwort(len(r.Attempts), "Ein Versuch", "%d Versuche"))
	if len(r.Deferred) > 0 {
		fmt.Fprintf(&b, ", zurückgestellt: %s", strings.Join(r.Deferred, ", "))
	}
	if r.CostKnown {
		fmt.Fprintf(&b, ", Kosten des Sprints %.4f %s", r.Cost, r.Currency)
	}
	b.WriteString(".\n")
	return b.String()
}

func init() {
	commands = append(commands, Command{
		Name:    "sprint.run",
		Summary: "arbeitet einen Sprint im Vordergrund ab, bis nichts mehr läuft",
		Args:    []Arg{{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Sprints"}},
		// Läufe startet ein Mensch (§4.8). Ein Agent, der die Schleife
		// starten dürfte, wäre ein Orchestrator.
		AgentVisible: false,
		NeedsProject: true,
		CLIOnly:      true,
		Effect:       sprintRun,
		Human:        loopHuman,
	})
}
