package config

import (
	"fmt"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/scope"
)

// Level benennt eine Ebene der Kaskade.
//
// Die Reihenfolge ist die Leseordnung — allgemein nach speziell — und zugleich
// die Reihenfolge, in der die Ebenen ihren Beitrag zum Prompt leisten.
const (
	LevelBoard  = "board"
	LevelGewerk = "gewerk"
	LevelState  = "spalte"
	LevelRole   = "rolle"
	LevelTask   = "aufgabe"
)

// Levels in Kaskadenreihenfolge.
func Levels() []string {
	return []string{LevelBoard, LevelGewerk, LevelState, LevelRole, LevelTask}
}

// Subject ist, wofür aufgelöst wird: eine Aufgabe in einer Spalte, bearbeitet
// von einer Rolle.
//
// Die Aufgabe steht hier, weil sie die unterste Ebene der Kaskade ist. Sie
// darf verengen — `grant` in ihrem Frontmatter —, und sie kann das nie zu
// weit tun: eine Schnittmenge wird durch einen weiteren Term nur kleiner.
type Subject struct {
	Role  string
	State string
	// TaskGrant ist `grant` aus dem Task-Frontmatter. Leer heißt: die Aufgabe
	// sagt nichts und verengt nicht.
	TaskGrant []string
	// TaskTools ist `tools` aus dem Task-Frontmatter, dieselbe Rolle für die
	// Werkzeug-Achse.
	TaskTools []string
}

// Access löst die Rechte für die ganze Kaskade auf.
//
// Eine Regel, und sie steht in einem Satz: **nur die Rolle gewährt; Board,
// Gewerk, Spalte und Aufgabe verengen nur.** Der Grund steht in §4.6 — für
// `scope` ist der Standard "eng", und das gilt für die Achse, die etwas
// zuteilt. Eine Spalte, die nichts sagt, will nichts wegnehmen; sie ist das
// Universum, und ein Universum verengt keine Schnittmenge.
//
// Invariante 5 verlangt Kommutativität ohne Spezifitätsregeln. Deshalb gibt es
// hier keine Fallunterscheidung "welche Ebene sticht": es werden Terme
// aneinandergehängt, und scope.Intersect bringt sie in kanonische Ordnung.
// Die Reihenfolge der Ebenen ist Leseordnung, nicht Vorrang.
func (c *Config) Access(subject Subject) (scope.Access, error) {
	role, ok := c.Roles[subject.Role]
	if !ok {
		return scope.Access{}, fmt.Errorf("rolle %q ist nicht definiert", subject.Role)
	}

	reads := []scope.Set{}
	writes := []scope.Set{}
	// narrow hängt eine Ebene an, sofern sie etwas sagt. Sagt sie nichts,
	// wird gar nichts angehängt — das ist dasselbe wie Universe, nur ohne
	// einen leeren Term, der später in jeder Erklärung auftauchte.
	narrow := func(grant []string, quelle string) error {
		if len(grant) == 0 {
			return nil
		}
		r, w, err := c.resolveGrant(grant, quelle)
		if err != nil {
			return fmt.Errorf("%s: %w", quelle, err)
		}
		reads = append(reads, scope.Of(r...))
		writes = append(writes, scope.Of(w...))
		return nil
	}

	// Die Rolle als einzige gewährende Achse. Ohne `grant` sieht sie nichts.
	if len(role.Grant) == 0 {
		reads = append(reads, scope.Empty())
		writes = append(writes, scope.Empty())
	} else if err := narrow(role.Grant, "role."+subject.Role); err != nil {
		return scope.Access{}, err
	}

	if err := narrow(c.Board.Grant, "board"); err != nil {
		return scope.Access{}, err
	}
	// Nur die *zuständigen* Gewerke, wie beim Prompt auch. Ein Gewerk, das
	// für eine andere Spalte gilt, hat hier nichts zu sagen — weder als Text
	// noch als Einschränkung. Sonst verengte eine Rolle in zwei Gewerken sich
	// überall auf den Schnitt beider, auch dort, wo keines zuständig ist.
	gewerke := c.GewerkeFor(subject.Role, subject.State)
	for _, g := range gewerke {
		if err := narrow(c.Gewerke[g].Grant, "gewerk."+g); err != nil {
			return scope.Access{}, err
		}
	}
	if err := narrow(subject.TaskGrant, "task"); err != nil {
		return scope.Access{}, err
	}

	writeExtra := []scope.Set{}
	if st, ok := c.States[subject.State]; ok {
		if err := narrow(st.Grant, "state."+subject.State); err != nil {
			return scope.Access{}, err
		}
		if st.Readonly {
			// Kein Sonderfall im Operator, sondern ein weiterer Term: die
			// leere Menge schneidet alles weg. Damit bleibt die Auflösung
			// eine Schnittmenge und wird keine Fallunterscheidung.
			writeExtra = append(writeExtra, scope.Empty())
		}
	}

	denies := []scope.Deny{c.denySet(), denyOf(role.Deny, "role."+subject.Role)}
	for _, g := range gewerke {
		denies = append(denies, denyOf(c.Gewerke[g].Deny, "gewerk."+g))
	}
	denies = append(denies, c.siblingDeny(subject.State, subject.Role), runsDeny())

	return scope.Access{
		Read:  scope.Intersect(reads...),
		Write: scope.Intersect(append(writes, writeExtra...)...),
		Deny:  scope.Union(denies...),
	}, nil
}

// Revalidate prüft eine von außen zusammengesetzte Config.
//
// Gebraucht dort, wo ein Kommando ein einzelnes Feld setzt statt einen ganzen
// Abschnitt — geprüft wird trotzdem das Ganze, denn ein Feld für sich sagt
// nichts darüber, ob die Config danach noch lädt.
func (c *Config) Revalidate() error { return c.normalizeAndValidate() }

// GewerkeOf nennt die Gewerke einer Rolle, sortiert.
//
// Mehrere sind erlaubt: ein Agent kann in zwei Gewerken stehen. Die Wirkung
// ist dieselbe wie bei jeder anderen Ebene — beide verengen, keines gewährt.
func (c *Config) GewerkeOf(role string) []string {
	var out []string
	for name, g := range c.Gewerke {
		for _, r := range g.Roles {
			if r == role {
				out = append(out, name)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// GewerkeIn nennt die Gewerke, die für eine Spalte zuständig sind, sortiert.
func (c *Config) GewerkeIn(state string) []string {
	var out []string
	for name, g := range c.Gewerke {
		for _, s := range g.States {
			if s == state {
				out = append(out, name)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// GewerkeFor nennt die Gewerke, über die eine Rolle in dieser Spalte zum Zug
// kommt — der Schnitt aus beidem.
//
// Nur diese tragen zum Prompt bei. Ein Gewerk, in dem die Rolle zwar steht,
// das aber für eine ganz andere Spalte zuständig ist, hat hier nichts zu
// sagen; sein Text gehörte sonst in einen Kontext, in dem er nicht gilt.
func (c *Config) GewerkeFor(role, state string) []string {
	inState := map[string]bool{}
	for _, g := range c.GewerkeIn(state) {
		inState[g] = true
	}
	var out []string
	for _, g := range c.GewerkeOf(role) {
		if inState[g] {
			out = append(out, g)
		}
	}
	return out
}

// validateGewerke prüft die Gewerke gegen den Rest der Config.
func (c *Config) validateGewerke() error {
	for _, name := range sortedKeys(c.Gewerke) {
		g := c.Gewerke[name]
		where := "gewerk " + name
		if len(g.Roles) == 0 && len(g.States) == 0 {
			return fmt.Errorf("%s: weder Rollen noch Spalten — dann gibt es nichts zu gruppieren", where)
		}
		for _, r := range g.Roles {
			if _, ok := c.Roles[r]; !ok {
				return fmt.Errorf("%s: die Rolle %q gibt es nicht (bekannt: %s)",
					where, r, strings.Join(c.RoleNames(), ", "))
			}
		}
		for _, s := range g.States {
			if !c.HasState(s) {
				return fmt.Errorf("%s: %q ist keine Spalte aus board.states", where, s)
			}
		}
		if _, _, err := c.resolveGrant(g.Grant, where); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		for _, d := range g.Deny {
			if err := checkGlob(d); err != nil {
				return fmt.Errorf("%s: deny: %w", where, err)
			}
		}
		if err := checkBrief(where, g.Brief); err != nil {
			return err
		}
	}
	return nil
}

// checkBrief prüft einen Prompt-Beitrag: ein Pfad im Projekt, kein Ausbruch.
func checkBrief(where, path string) error {
	p := strings.TrimSpace(path)
	if p == "" {
		return nil
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, "..") {
		return fmt.Errorf("%s: `brief` %q muss relativ zum Projekt liegen und darf nicht hinausführen", where, p)
	}
	return nil
}

// ModelChoice ist das vorgesehene Modell und woher es stammt.
type ModelChoice struct {
	Model string `json:"model,omitempty"`
	Level string `json:"level,omitempty"` // LevelBoard | LevelGewerk | LevelState | LevelRole | LevelTask; leer, wenn nirgends gesetzt
	From  string `json:"from,omitempty"`  // Name des Gewerks/der Spalte/der Rolle
}

// Standardwerte der Sprint-Läufe, wo weder Projekt noch Sprint etwas sagen.
const DefaultRetries, DefaultParallel = 3, 1

// Ebenen, die nur Sprint-Werte kennen. Die übrigen Namen stehen oben.
const (
	LevelSprint  = "sprint"
	LevelProject = "projekt"
	LevelDefault = "standard"
)

// SprintDefaults sind die Werte für Sprint-Läufe auf Projektebene.
type SprintDefaults struct {
	Retries  *int     `json:"retries,omitempty"`  // nil → 3
	Budget   *float64 `json:"budget,omitempty"`   // nil → kein Limit; in der Währung der Preistabelle
	Parallel *int     `json:"parallel,omitempty"` // nil → 1
}

// validateSprint prüft die Werte, die beim Laden feststehen: Versuche und
// Parallelität mindestens 1, ein gesetztes Budget größer als 0.
func (c *Config) validateSprint() error {
	if err := CheckSprintValues(c.Sprint.Retries, c.Sprint.Parallel, c.Sprint.Budget); err != nil {
		return fmt.Errorf("sprint: %w", err)
	}
	for _, name := range sortedKeys(c.States) {
		if r := c.States[name].Retries; r != nil && *r < 1 {
			return fmt.Errorf("states.%s: retries muss mindestens 1 sein (ist %d)", name, *r)
		}
	}
	return nil
}

// CheckSprintValues prüft dieselben Grenzen für Config und Sprint-Datei.
func CheckSprintValues(retries, parallel *int, budget *float64) error {
	if retries != nil && *retries < 1 {
		return fmt.Errorf("retries muss mindestens 1 sein (ist %d)", *retries)
	}
	if parallel != nil && *parallel < 1 {
		return fmt.Errorf("parallel muss mindestens 1 sein (ist %d)", *parallel)
	}
	if budget != nil && !(*budget > 0) {
		return fmt.Errorf("budget muss größer als 0 sein (ist %v)", *budget)
	}
	return nil
}

// RetriesFor löst die Zahl der Versuche auf: Aufgabe vor Spalte vor Sprint
// vor Projekt vor dem Standard. Die zweite Antwort nennt die Ebene.
func (c *Config) RetriesFor(sprintRetries *int, state string, taskRetries *int) (n int, level string) {
	if taskRetries != nil {
		return *taskRetries, LevelTask
	}
	if st, ok := c.States[state]; ok && st.Retries != nil {
		return *st.Retries, LevelState
	}
	if sprintRetries != nil {
		return *sprintRetries, LevelSprint
	}
	if c.Sprint.Retries != nil {
		return *c.Sprint.Retries, LevelProject
	}
	return DefaultRetries, LevelDefault
}

// ParallelFor löst die Parallelität auf: Sprint vor Projekt vor 1, mindestens 1.
func (c *Config) ParallelFor(sprintParallel *int) int {
	n := DefaultParallel
	switch {
	case sprintParallel != nil:
		n = *sprintParallel
	case c.Sprint.Parallel != nil:
		n = *c.Sprint.Parallel
	}
	if n < 1 {
		n = 1
	}
	return n
}

// BudgetFor löst das Budget auf: Sprint vor Projekt; set ist false ohne Limit.
func (c *Config) BudgetFor(sprintBudget *float64) (budget float64, set bool) {
	if sprintBudget != nil {
		return *sprintBudget, true
	}
	if c.Sprint.Budget != nil {
		return *c.Sprint.Budget, true
	}
	return 0, false
}

// ModelFor löst das vorgesehene Modell auf.
//
// Hier gilt eine andere Regel als bei den Rechten: **die speziellere Ebene
// gewinnt** — Aufgabe vor Rolle vor Spalte vor Gewerk vor Board. Ein Modell ist ein Wert,
// kein Recht; Schnittmengen gäbe es nicht, und „enger" hätte keine Bedeutung.
// Invariante 5 betrifft nur Berechtigungen. Siehe ADR 0026.
//
// Nur Gewerke können sich widersprechen, denn nur dort kann mehr als eine
// Ebene-Angabe zugleich gelten. Das ist ein Fehler, kein stiller Gewinner —
// aber nur, wenn keine speziellere Ebene entscheidet.
//
// taskModel ist `model` aus dem Frontmatter der Aufgabe; leer heißt, die
// Aufgabe sagt nichts. Die Aufgabe ist die speziellste Ebene und gewinnt vor
// allem.
func (c *Config) ModelFor(role, state, taskModel string) (ModelChoice, error) {
	if taskModel != "" {
		return ModelChoice{Model: taskModel, Level: LevelTask}, nil
	}
	if r, ok := c.Roles[role]; ok && r.Model != "" {
		return ModelChoice{Model: r.Model, Level: LevelRole, From: role}, nil
	}
	if st, ok := c.States[state]; ok && st.Model != "" {
		return ModelChoice{Model: st.Model, Level: LevelState, From: state}, nil
	}
	var first, firstName string
	for _, g := range c.GewerkeFor(role, state) {
		m := c.Gewerke[g].Model
		if m == "" {
			continue
		}
		if first == "" {
			first, firstName = m, g
			continue
		}
		if m != first {
			return ModelChoice{}, fmt.Errorf("mehrdeutig: gewerk %s sagt %s, gewerk %s sagt %s",
				firstName, first, g, m)
		}
	}
	if first != "" {
		return ModelChoice{Model: first, Level: LevelGewerk, From: firstName}, nil
	}
	if c.Board.Model != "" {
		return ModelChoice{Model: c.Board.Model, Level: LevelBoard}, nil
	}
	return ModelChoice{}, nil
}
