package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/gate"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/runner"
)

// NextView ist die Antwort von `next`.
//
// §5.2: "Einstiegskommando ist `gewerk next --role=dev --json` — gibt *einen*
// Task plus gerenderten Kontext. Nicht `list`. Der Agent bekommt eine
// Arbeitsanweisung, keine Auswahl."
type NextView struct {
	Task  string `json:"task"`
	Title string `json:"title"`
	Role  string `json:"role"`
	State string `json:"state"`

	Context string `json:"context"`
	Tokens  int    `json:"tokens"`

	AllowedNext []string          `json:"allowed_next"`
	Artifacts   []runner.Artifact `json:"artifacts,omitempty"`
	Commands    []string          `json:"commands,omitempty"`

	// Waiting sagt, seit wann die Aufgabe in dieser Spalte liegt.
	Waiting string `json:"waiting_since,omitempty"`

	// Fanout beschreibt den Teilzustand einer Spalte mit mehreren
	// Perspektiven (§4.9: "eine Spalte mit Teilzuständen, nicht drei
	// Spalten").
	Fanout *FanoutView `json:"fanout,omitempty"`
}

// FanoutView ist der Stand der Perspektiven.
type FanoutView struct {
	Have  int      `json:"have"`
	Total int      `json:"total"`
	Open  []string `json:"open,omitempty"`
}

// pickNext wählt genau eine Aufgabe.
//
// Regel, in einem Satz: unter den Aufgaben, aus deren Spalte eine dieser
// Rolle zugewiesene Kante führt, die am längsten wartende; bei gleichem
// Zeitstempel die mit der kleineren Kennung.
//
// Die Gleichstandsregel ist nicht kosmetisch. Zwei Aufgaben können im selben
// Ereignisstapel in dieselbe Spalte gekommen sein und tragen dann denselben
// Zeitstempel; ohne zweites Kriterium hinge die Antwort daran, in welcher
// Reihenfolge die Projektion sie gerade liefert.
// delivered sagt, ob eine Perspektive für diese Aufgabe schon geliefert hat.
//
// §4.9: "Datei-Existenz ist der Koordinationsmechanismus, keine Sperren
// nötig." Genau darauf beruht das hier — es wird nachgesehen, nicht gesperrt.
func delivered(c *Ctx, id, state, role string) bool {
	tr, ok := c.Project.Config.FanoutRole(state, role)
	if !ok {
		return false
	}
	g, ok := tr.QuorumGate()
	if !ok {
		return false
	}
	dir := engine.ArtifactDir(c.Project.TasksDir(), id)
	raw, err := os.ReadFile(filepath.Join(dir, g.ArtifactFor(role)))
	return err == nil && strings.TrimSpace(string(raw)) != ""
}

func pickNext(board *projection.Board, cfg *config.Config, role string) *projection.Task {
	// Board.Tasks() ist bereits nach Kennung sortiert. Eine *stabile*
	// Sortierung nach Wartezeit lässt diese Ordnung als Gleichstandsregel
	// stehen.
	var cands []*projection.Task
	for _, t := range board.Tasks() {
		if cfg.RoleActsIn(t.State, role) {
			cands = append(cands, t)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].Updated < cands[j].Updated })
	return cands[0]
}

func showNext(c *Ctx, a Args) (*NextView, error) {
	roleName := a.Str("role")
	cfg := c.Project.Config
	role, ok := cfg.Roles[roleName]
	if !ok {
		return nil, &engine.Error{
			Code:    engine.CodeNoSuchRole,
			Message: fmt.Sprintf("rolle %q ist nicht definiert", roleName),
			Hint:    "bekannt: " + strings.Join(cfg.RoleNames(), ", "),
		}
	}
	board, err := c.Project.Board()
	if err != nil {
		return nil, err
	}
	pick := pickNext(board, cfg, roleName)
	// Eine Perspektive, die schon geliefert hat, ist mit dieser Aufgabe
	// fertig — auch wenn die Spalte noch auf die anderen wartet.
	for pick != nil && delivered(c, pick.ID, pick.State, roleName) {
		board.Drop(pick.ID)
		pick = pickNext(board, cfg, roleName)
	}
	if pick == nil {
		return nil, &engine.Error{
			Code:    engine.CodeNothingToDo,
			Message: fmt.Sprintf("für die Rolle %q liegt nichts an", roleName),
			Hint: fmt.Sprintf("die Rolle %q handelt in: %s", roleName,
				strings.Join(orNone(cfg.StatesFor(roleName)), ", ")),
		}
	}

	b, err := buildBundle(c, pick.ID, roleName)
	if err != nil {
		return nil, err
	}
	allowed := cfg.AllowedNext(b.State)
	return &NextView{
		Task: pick.ID, Title: b.Task.Title, Role: roleName, State: b.State,
		Context: b.Markdown, Tokens: b.Tokens,
		AllowedNext: allowed,
		Artifacts:   requiredArtifacts(c, pick.ID, b.State, roleName, allowed),
		Commands:    role.Commands,
		Waiting:     pick.Updated,
		Fanout:      fanoutView(c, pick.ID, b.State),
	}, nil
}

// fanoutView liest den Teilzustand einer Spalte ab.
func fanoutView(c *Ctx, id, state string) *FanoutView {
	trs := c.Project.Config.FanoutIn(state)
	if len(trs) == 0 {
		return nil
	}
	tr := trs[0]
	g, ok := tr.QuorumGate()
	if !ok {
		return nil
	}
	dir := engine.ArtifactDir(c.Project.TasksDir(), id)
	rel, err := filepath.Rel(c.Project.Root, dir)
	if err != nil {
		rel = dir
	}
	vs := gate.Tally(g, tr, c.Project.Root, rel)
	have, total := gate.Progress(vs)
	v := &FanoutView{Have: have, Total: total}
	for _, x := range vs {
		if !x.Present {
			v.Open = append(v.Open, x.Role)
		}
	}
	return v
}

// requiredArtifacts liest aus den Artefakt-Gates der ausgehenden Kanten ab,
// welche Ergebnisdatei ein Lauf schreiben muss (§4.8).
//
// Ohne diese Auskunft könnte der Agent die Bedingung nicht erfüllen: er
// erführe erst beim abgelehnten Übergang, was verlangt war.
func requiredArtifacts(c *Ctx, id, state, role string, allowed []string) []runner.Artifact {
	dir := engine.ArtifactDir(c.Project.TasksDir(), id)
	rel, err := filepath.Rel(c.Project.Root, dir)
	if err != nil {
		rel = dir
	}
	var out []runner.Artifact
	for _, to := range allowed {
		tr, ok := c.Project.Config.Transition(state, to)
		if !ok {
			continue
		}
		for _, g := range tr.Gates {
			switch g.Type {
			case config.GateTypeArtifact:
				out = append(out, runner.Artifact{
					Path:     filepath.ToSlash(filepath.Join(rel, g.Artifact)),
					Sections: g.Sections,
					For:      to,
				})
			case config.GateTypeQuorum:
				// Jede Perspektive schreibt ihre eigene Datei. Welche das
				// ist, hängt an der Rolle, für die gerendert wird.
				if _, mine := c.Project.Config.FanoutRole(state, role); !mine {
					continue
				}
				out = append(out, runner.Artifact{
					Path:     filepath.ToSlash(filepath.Join(rel, g.ArtifactFor(role))),
					Sections: g.Sections,
					For:      to,
				})
			}
		}
	}
	return out
}

func nextHuman(val any) string {
	v := val.(*NextView)
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s\n", v.Task, v.Title)
	fmt.Fprintf(&b, "  rolle        %s\n", v.Role)
	fmt.Fprintf(&b, "  spalte       %s\n", v.State)
	fmt.Fprintf(&b, "  weiter nach  %s\n", strings.Join(v.AllowedNext, ", "))
	if f := v.Fanout; f != nil {
		fmt.Fprintf(&b, "  perspektiven %d von %d", f.Have, f.Total)
		if len(f.Open) > 0 {
			fmt.Fprintf(&b, "  (offen: %s)", strings.Join(f.Open, ", "))
		}
		b.WriteByte('\n')
	}
	for _, art := range v.Artifacts {
		fmt.Fprintf(&b, "  zu schreiben %s  (für %s)\n", art.Path, art.For)
		if len(art.Sections) > 0 {
			fmt.Fprintf(&b, "               Abschnitte: %s\n", strings.Join(art.Sections, ", "))
		}
	}
	fmt.Fprintf(&b, "  kontext      ~%d tok\n\n", v.Tokens)
	b.WriteString(v.Context)
	fmt.Fprintf(&b, "\n(vollständige Arbeitsanweisung mit `%s next --role %s --json`)\n", brand.Name, v.Role)
	return b.String()
}

func orNone(ss []string) []string {
	if len(ss) == 0 {
		return []string{"(keiner Spalte — `assign` fehlt in allen Übergängen)"}
	}
	return ss
}
