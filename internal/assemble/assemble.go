// Package assemble sammelt alles ein, was der Renderer braucht.
//
// Die Arbeitsteilung ist der Punkt: hier passiert jede Unreinheit — Dateien
// lesen, Verzeichnis durchlaufen, Event-Log befragen —, und was
// herauskommt, ist eine Eingabe, aus der internal/render byte-identisch
// dasselbe erzeugt (§2, Invariante 4).
package assemble

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/render"
	"github.com/meander-ai/gewerk/internal/scope"
	"github.com/meander-ai/gewerk/internal/task"
)

// MaxDocBytes begrenzt, wie groß eine einzelne Datei sein darf, die in den
// Kontext wandert. Eine versehentlich erfasste Protokolldatei würde sonst den
// ganzen Prompt sprengen; --explain weist die Ablehnung aus.
const MaxDocBytes = 256 * 1024

// Tree ist der einmal durchlaufene Dateibaum, in lexikalischer Reihenfolge.
//
// Einmal durchlaufen und dann für jedes Muster wiederverwendet: das ist
// schneller und, wichtiger, es gibt genau eine Reihenfolge, an der sich alles
// Weitere ausrichtet.
type Tree struct {
	Root  string
	Files []string
	// Symlinks sind die übersprungenen Verweise. Sie werden mitgeführt,
	// damit --explain sie melden kann, statt sie verschwinden zu lassen.
	Symlinks []string
}

// skipDirs sind Verzeichnisse, die nie zum Kontext beitragen und deren
// Durchlauf teuer wäre.
var skipDirs = map[string]bool{".git": true, "node_modules": true, "vendor": true}

// Walk liest den Dateibaum.
func Walk(root string) (*Tree, error) {
	var files, links []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			// Symlinks werden nicht verfolgt: sie könnten aus dem Projekt
			// hinausführen und damit an jeder Sperre vorbei. Gemeldet werden
			// sie trotzdem.
			links = append(links, rel)
			return nil
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("dateibaum lesen: %w", err)
	}
	sort.Strings(files)
	sort.Strings(links)
	return &Tree{Root: root, Files: files, Symlinks: links}, nil
}

// Match liefert alle Dateien, auf die eines der Muster passt, sortiert.
func (t *Tree) Match(patterns []scope.Pattern) []string {
	var out []string
	for _, f := range t.Files {
		for _, p := range patterns {
			if p.Match(f) {
				out = append(out, f)
				break
			}
		}
	}
	return out
}

// Request ist die Frage an assemble.
type Request struct {
	Tree   *Tree
	Config *config.Config
	Task   *task.Task
	State  string
	Role   string
	Events []event.Event
}

// Result trägt die Renderer-Eingabe und den Erklärbericht.
type Result struct {
	Input   render.Input
	Explain *Report
	Access  scope.Access
}

// Build sammelt alles ein.
func Build(req Request) (*Result, error) {
	role, ok := req.Config.Roles[req.Role]
	if !ok {
		return nil, fmt.Errorf("rolle %q ist nicht definiert (bekannt: %s)",
			req.Role, strings.Join(req.Config.RoleNames(), ", "))
	}
	access, err := req.Config.Access(config.Subject{
		Role: req.Role, State: req.State, TaskGrant: req.Task.Grant,
	})
	if err != nil {
		return nil, err
	}

	rep := &Report{Task: req.Task.ID, Role: req.Role, State: req.State,
		cfg: req.Config, roleRead: req.Config.RoleRead(req.Role),
		Cascade: cascadeLines(req.Config, req.Role, req.State, req.Task.Grant)}
	in := render.Input{
		Role: req.Role,
		Task: render.Task{
			ID:       req.Task.ID,
			Title:    req.Task.Title,
			Sections: Sections(req.Task.Body),
		},
		Workflow: workflowOf(req.Config, req.State),
	}

	seen := map[string]bool{}

	// Die Kaskade zuerst: Board, dann die zuständigen Gewerke, dann die
	// Spalte — allgemein nach speziell (ADR 0017). Sie ist nicht Teil von
	// `layers`, weil sie nicht der Rolle gehört: eine Aufgabe *ist* in einer
	// Spalte, ein Agent *ist* in seinem Gewerk. Wäre der Beitrag der Spalte
	// pro Rolle abwählbar, könnte eine Rolle die Regeln ihrer Spalte
	// stillschweigend überhören.
	for _, k := range cascade(req.Config, req.Role, req.State) {
		l := render.Layer{Type: k.kind}
		l.Docs = collect(req.Tree, patternsOf([]string{k.path}, k.source), access, rep, seen)
		if len(l.Docs) > 0 {
			in.Layers = append(in.Layers, l)
		}
	}

	for _, spec := range role.Layers {
		l := render.Layer{Type: spec.Type}
		switch spec.Type {
		case config.LayerKB:
			l.Docs = collect(req.Tree, patternsOf(spec.Paths, "layer.kb"), access, rep, seen)
		case config.LayerRoleBrief:
			l.Docs = collect(req.Tree, patternsOf([]string{spec.Path}, "layer.roleBrief"), access, rep, seen)
		case config.LayerTaskRefs:
			l.Docs = collect(req.Tree, taskRefPatterns(req.Tree, req.Task.KB), access, rep, seen)
		case config.LayerTaskSections:
			l.Sections = spec.Sections
		case config.LayerRejection:
			l.Rejection = lastRejection(req.Config, req.Events, req.Task.ID)
		case config.LayerTaskArtifacts:
			l.Docs = collectArtifacts(req.Tree, req.Task.ID, spec.Paths, access, rep, seen)
		}
		in.Layers = append(in.Layers, l)
	}

	rep.finish(req.Config, req.Tree, access, req.State)

	// Beide Summen kommen aus denselben gerenderten Blöcken. Die
	// Dateizeilen oben zählen nur Dokumente; ein Workflow-Block etwa ist
	// keine Datei und wäre sonst in der Gesamtsumme verschwunden, während er
	// im stabilen Anteil auftaucht — dann wäre "davon" größer als das Ganze.
	blocks := render.Blocks(in)
	rep.Tokens = 0
	for i, b := range blocks {
		rep.Tokens += b.Tokens()
		if i < render.StablePrefix(blocks) {
			rep.StableTokens += b.Tokens()
		}
	}

	return &Result{Input: in, Explain: rep, Access: access}, nil
}

// cascadeLines beschreibt, welche Ebene was beigetragen hat.
//
// Der Bericht beantwortete bisher "warum ist diese Datei drin". Seit der
// Kaskade fehlt die andere Hälfte: *wer* hat hier eingeschränkt. Bei fünf
// Ebenen ist das die erste Frage, wenn ein Prompt zu dünn ist.
func cascadeLines(c *config.Config, role, state string, taskGrant []string) []CascadeLine {
	var out []CascadeLine
	say := func(level, note string) {
		out = append(out, CascadeLine{Level: level, Note: note})
	}
	teile := func(grant []string, brief string) string {
		var t []string
		if len(grant) > 0 {
			t = append(t, "verengt auf "+strings.Join(grant, ", "))
		}
		if brief != "" {
			t = append(t, "Prompt: "+brief)
		}
		if len(t) == 0 {
			return "—"
		}
		return strings.Join(t, " · ")
	}

	say(config.LevelBoard, teile(c.Board.Grant, c.Board.Brief))
	gewerke := c.GewerkeFor(role, state)
	if len(gewerke) == 0 {
		say(config.LevelGewerk, "keins für diese Spalte zuständig")
	}
	for _, g := range gewerke {
		say(config.LevelGewerk, g+": "+teile(c.Gewerke[g].Grant, c.Gewerke[g].Brief))
	}
	st := c.States[state]
	note := teile(st.Grant, st.Brief)
	if st.Readonly {
		if note == "—" {
			note = "schreibgeschützt"
		} else {
			note += " · schreibgeschützt"
		}
	}
	say(config.LevelState, state+": "+note)
	if g := c.Roles[role].Grant; len(g) > 0 {
		say(config.LevelRole, role+": gewährt "+strings.Join(g, ", "))
	} else {
		say(config.LevelRole, role+": gewährt nichts — ohne `grant` bleibt jeder Layer leer")
	}
	say(config.LevelTask, teile(taskGrant, ""))
	return out
}

// cascadeBrief ist ein Prompt-Beitrag einer Ebene oberhalb der Rolle.
type cascadeBrief struct {
	kind   string
	path   string
	source string
}

// cascade sammelt die Beiträge von Board, Gewerk und Spalte.
//
// Nur die Gewerke, die *hier* zuständig sind: eines, in dem die Rolle zwar
// steht, das aber für eine andere Spalte gilt, hat in diesem Kontext nichts zu
// sagen. Sein Text stünde sonst in einem Prompt, in dem er nicht gilt.
func cascade(c *config.Config, role, state string) []cascadeBrief {
	var out []cascadeBrief
	if p := c.Board.Brief; p != "" {
		out = append(out, cascadeBrief{render.KindBoardBrief, p, "board"})
	}
	for _, g := range c.GewerkeFor(role, state) {
		if p := c.Gewerke[g].Brief; p != "" {
			out = append(out, cascadeBrief{render.KindGewerkBrief, p, "gewerk." + g})
		}
	}
	if st, ok := c.States[state]; ok && st.Brief != "" {
		out = append(out, cascadeBrief{render.KindStateBrief, st.Brief, "state." + state})
	}
	return out
}

// collect löst Muster zu Dokumenten auf und hält im Bericht fest, was
// aufgenommen und was verworfen wurde.
func collect(t *Tree, pats []scope.Pattern, access scope.Access, rep *Report, seen map[string]bool) []render.Doc {
	var docs []render.Doc
	for _, f := range t.Match(pats) {
		if seen[f] {
			continue
		}
		seen[f] = true

		src := ""
		for _, p := range pats {
			if p.Match(f) {
				src = p.Source
				break
			}
		}
		if pat, blocked := access.Deny.Blocks(f); blocked {
			rep.add(Entry{Path: f, Mark: MarkOut, Reason: "deny: " + pat.Source})
			continue
		}
		if !access.Read.Contains(f) {
			rep.add(Entry{Path: f, Mark: MarkOut, Reason: rep.reasonOut(f)})
			continue
		}
		content, err := readDoc(filepath.Join(t.Root, f))
		if err != nil {
			rep.add(Entry{Path: f, Mark: MarkOut, Reason: err.Error()})
			continue
		}
		docs = append(docs, render.Doc{Path: f, Content: content})
		rep.add(Entry{
			Path:   f,
			Mark:   MarkIn,
			Reason: src + " -> " + strings.Join(sources(access.Read.Why(f)), " + "),
			Tokens: render.EstimateTokens(content),
		})
	}
	return docs
}

// collectArtifacts sammelt Ergebnisdateien der eigenen Aufgabe (§4.8).
//
// Anders als collect fragt es den Scope nicht: diese Dateien liegen in keinem
// Scope einer Rolle, und sie sind kein Wissen, das man kuratiert, sondern die
// Übergabe — ohne sie startet der nächste Lauf blind. `deny` gilt trotzdem
// und zuerst. Damit hält auch die Sperre gegen Ankereffekte (ADR 0012): eine
// Perspektive, die `review.*.md` anfordert, bekommt die Befunde der anderen
// nicht.
func collectArtifacts(t *Tree, id string, names []string, access scope.Access, rep *Report, seen map[string]bool) []render.Doc {
	var pats []scope.Pattern
	for _, n := range names {
		pats = append(pats, scope.Pattern{
			Glob:   brand.Dir + "/tasks/" + id + "/" + n,
			Source: "layer.taskArtifacts",
		})
	}
	var docs []render.Doc
	for _, f := range t.Match(pats) {
		if seen[f] {
			continue
		}
		seen[f] = true
		if pat, blocked := access.Deny.Blocks(f); blocked {
			rep.add(Entry{Path: f, Mark: MarkOut, Reason: "deny: " + pat.Source})
			continue
		}
		content, err := readDoc(filepath.Join(t.Root, f))
		if err != nil {
			rep.add(Entry{Path: f, Mark: MarkOut, Reason: err.Error()})
			continue
		}
		docs = append(docs, render.Doc{Path: f, Content: content})
		rep.add(Entry{Path: f, Mark: MarkIn,
			Reason: "layer.taskArtifacts -> eigene Aufgabe",
			Tokens: render.EstimateTokens(content)})
	}
	return docs
}

func sources(ps []scope.Pattern) []string {
	out := make([]string, 0, len(ps))
	seen := map[string]bool{}
	for _, p := range ps {
		if !seen[p.Source] {
			seen[p.Source] = true
			out = append(out, p.Source)
		}
	}
	return out
}

func readDoc(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("nicht lesbar")
	}
	if st.Size() > MaxDocBytes {
		return "", fmt.Errorf("zu groß: %d KiB (Grenze %d KiB)", st.Size()/1024, MaxDocBytes/1024)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("nicht lesbar")
	}
	return string(raw), nil
}

func patternsOf(globs []string, source string) []scope.Pattern {
	out := make([]scope.Pattern, 0, len(globs))
	for _, g := range globs {
		if strings.TrimSpace(g) == "" {
			continue
		}
		out = append(out, scope.Pattern{Glob: g, Source: source})
	}
	return out
}

// taskRefPatterns löst die `kb:`-Einträge des Frontmatters auf (§4.7,
// Priorität 1).
//
// Ein Eintrag ist ein Muster relativ zur Projektwurzel. Trifft er nichts und
// trägt keine Endung, wird zusätzlich `.md` versucht — das ist die einzige
// Bequemlichkeit, damit `docs/glossary/Refresh-Token` genügt.
func taskRefPatterns(t *Tree, refs []string) []scope.Pattern {
	var out []scope.Pattern
	for _, r := range refs {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		p := scope.Pattern{Glob: r, Source: "task.kb[]"}
		if len(t.Match([]scope.Pattern{p})) == 0 && filepath.Ext(r) == "" {
			p.Glob = r + ".md"
		}
		out = append(out, p)
	}
	return out
}

// Sections zerlegt den Body einer Task-Datei in Abschnitte (§4.8).
// Sections zerlegt den Rumpf in Abschnitte.
//
// Die Regel, was ein Abschnitt ist, steht in internal/task — dort wird sie
// auch geschrieben. Zwei Auslegungen desselben Formats liefen auseinander,
// sobald eine von beiden sich ändert.
func Sections(body string) []render.Section {
	secs := task.Sections(body)
	out := make([]render.Section, 0, len(secs))
	for _, s := range secs {
		out = append(out, render.Section{Name: s.Name, Body: s.Body})
	}
	return out
}

func workflowOf(c *config.Config, state string) render.Workflow {
	w := render.Workflow{
		States:      c.Board.States,
		Current:     state,
		AllowedNext: c.AllowedNext(state),
	}
	for _, to := range w.AllowedNext {
		if tr, ok := c.Transition(state, to); ok {
			for _, g := range tr.Gates {
				w.Gates = append(w.Gates, to+": "+g.ID())
			}
		}
	}
	return w
}

// lastRejection findet heraus, ob die Aufgabe rückwärts in ihre jetzige
// Spalte gekommen ist (§4.7).
func lastRejection(c *config.Config, evs []event.Event, id string) *render.Rejection {
	rank := map[string]int{}
	for i, s := range c.Board.States {
		rank[s] = i
	}
	var last *event.Event
	for i := range evs {
		if evs[i].Type != event.TypeTaskMoved {
			continue
		}
		for _, r := range evs[i].Rel {
			if r.Qualifier == "subject" && r.Object == event.TaskObj(id) {
				last = &evs[i]
			}
		}
	}
	if last == nil {
		return nil
	}
	from, _ := last.Attrs["from"].(string)
	to, _ := last.Attrs["to"].(string)
	// Nur ein Rückwärtsschritt ist eine Rückweisung.
	if rank[to] >= rank[from] {
		return nil
	}
	note, _ := last.Attrs["note"].(string)
	return &render.Rejection{From: from, To: to, Note: note}
}
