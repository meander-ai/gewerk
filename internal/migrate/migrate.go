// Package migrate führt Task-Dateien und Config von einer Schemaversion auf
// die aktuelle.
//
// HANDOVER.md §8: "Ab Tag eins mitlaufen lassen: `gewerk migrate`. Der
// Frontmatter-Vertrag wird sich ändern, und wenn Nutzer das Log schon in Git
// haben, ist eine nicht-migrierbare Version das Ende des Projekts."
//
// Deshalb steht hier ein vollständiger Weg und nicht nur ein Platzhalter,
// obwohl es heute genau eine Schemaversion gibt: die Schritte sind Daten, die
// Reihenfolge ist N -> N+1, und jedes Dokument trägt seine eigene Version. Ein
// Schritt, der dazukommt, ist ein Eintrag in einer Liste — nicht ein neues
// Kommando.
//
// Das Event-Log wird nicht angefasst. Es ist append-only (Invariante 2); eine
// Formatänderung dort ist Sache der Leser, nicht eines Schreibers. §4.4 legt
// das schon fest: unbekannte Event-Typen übergeht die Projektion, statt zu
// scheitern.
package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/task"
)

// TaskStep führt eine Task-Datei von einer Schemaversion zur nächsten.
//
// Gearbeitet wird auf `task.Front` und nicht auf `task.Task`: der
// `meta:`-Block gehört dem Nutzer (§2, Invariante 1) und wird unverändert
// durchgereicht. Ein Schritt, der durch die Struktur ginge, schriebe die Datei
// neu und sortierte ihn dabei um.
//
// Apply nennt in Worten, was es geändert hat. Diese Worte sind die trockene
// Vorschau: was im Bericht steht, hat derselbe Code erzeugt, der auch
// schreibt — eine Vorschau, die ein zweiter Codepfad erzeugt, sagt irgendwann
// etwas anderes als der Schreiber.
type TaskStep struct {
	From, To int
	Apply    func(*task.Front) ([]string, error)
}

// ConfigStep führt die Config von einer Version zur nächsten.
type ConfigStep struct {
	From, To int
	Apply    func(*config.Doc) ([]string, error)
}

// Steps sind die ausgelieferten Schritte.
//
// Zwei Listen und nicht eine: `config.Version` und `task.SchemaVersion` sind
// zwei Konstanten, und eine Änderung am Frontmatter-Vertrag muss die Config
// nicht berühren. Eine gemeinsame Zählung hieße, bei jeder Änderung beide
// Dokumente anzufassen, auch wenn nur eines sich ändert.
var (
	TaskSteps = []TaskStep{
		{From: 0, To: 1, Apply: taskSchemaFeldErgaenzen},
	}
	ConfigSteps = []ConfigStep{
		{From: 0, To: 1, Apply: configVersionFeldErgaenzen},
	}
)

// taskSchemaFeldErgaenzen ist der Schritt von "ohne Version" auf 1.
//
// Eine von Hand angelegte Task-Datei trägt kein `schema`. Das Framework
// schreibt es in jede Datei, die durch seine Hand geht; fehlt es, ist die
// Datei nie durch eine gegangen. Damit ist 0 keine erfundene Version, sondern
// die Angabe "unversioniert" — und dieser Schritt macht aus ihr eine Angabe.
func taskSchemaFeldErgaenzen(f *task.Front) ([]string, error) {
	if err := f.Set("schema", 1); err != nil {
		return nil, err
	}
	return []string{"`schema: 1` ergänzt"}, nil
}

// configVersionFeldErgaenzen ist derselbe Schritt für die Config.
func configVersionFeldErgaenzen(d *config.Doc) ([]string, error) {
	d.SetVersion(1)
	return []string{"`version: 1` ergänzt"}, nil
}

// Options sagt, womit migriert wird. Von außen gesetzt, damit ein Test eigene
// Schritte einsetzen kann: solange es nur eine Version gibt, ist das der
// einzige Weg, den Weg von N auf N+1 zu prüfen — und geprüft werden muss er,
// bevor er gebraucht wird.
type Options struct {
	TaskSteps    []TaskStep
	ConfigSteps  []ConfigStep
	TaskTarget   int
	ConfigTarget int
	// Write heißt: die Dateien wirklich schreiben.
	Write bool
}

// Default sind die ausgelieferten Schritte und die aktuellen Versionen.
func Default() Options {
	return Options{
		TaskSteps: TaskSteps, ConfigSteps: ConfigSteps,
		TaskTarget: task.SchemaVersion, ConfigTarget: config.Version,
	}
}

// DocPlan ist, was mit einem Dokument geschieht.
type DocPlan struct {
	Path string `json:"path"`
	ID   string `json:"id,omitempty"`
	From int    `json:"from"`
	To   int    `json:"to"`
	// Changes nennt die Handgriffe, in der Reihenfolge der Schritte.
	Changes []string `json:"changes"`
	// Done sagt, dass geschrieben wurde.
	Done bool `json:"done,omitempty"`
}

// Gründe, aus denen ein Dokument nicht migriert werden kann.
//
// Die Unterscheidung ist bedeutungstragend und nicht Buchhaltung: gegen ein zu
// neues Dokument hilft nur ein neueres Programm, gegen alles andere hilft das
// nicht. Ohne die Angabe müsste der Bericht beide Fälle gleich beantworten und
// stünde in der Hälfte davon falsch.
const (
	// BlockedTooNew: das Dokument ist neuer als dieses Programm.
	BlockedTooNew = "too_new"
	// BlockedNoPath: es gibt keine Kette von Schritten bis zum Ziel.
	BlockedNoPath = "no_path"
	// BlockedUnreadable: die Datei lässt sich nicht lesen.
	BlockedUnreadable = "unreadable"
	// BlockedStepFailed: ein Schritt ist gescheitert.
	BlockedStepFailed = "step_failed"
	// BlockedInvalidResult: das Ergebnis des Schrittes lädt nicht.
	BlockedInvalidResult = "invalid_result"
)

// Blocked ist ein Dokument, das nicht migriert werden kann.
type Blocked struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	From   int    `json:"from"`
	To     int    `json:"to"`
	Reason string `json:"reason"`
}

// AllTooNew sagt, ob jedes blockierte Dokument neuer ist als dieses Programm —
// der eine Fall, gegen den ein neueres Binary hilft.
func (p *Plan) AllTooNew() bool {
	if len(p.Blocked) == 0 {
		return false
	}
	for _, b := range p.Blocked {
		if b.Kind != BlockedTooNew {
			return false
		}
	}
	return true
}

// Plan ist die Antwort von `migrate`: was sich ändern würde, oder was sich
// geändert hat.
type Plan struct {
	Root string `json:"root"`
	// Config und Tasks führen nur die Dokumente, an denen etwas zu tun ist.
	Config *DocPlan  `json:"config,omitempty"`
	Tasks  []DocPlan `json:"tasks,omitempty"`
	// Checked zählt alles Betrachtete, auch das schon Aktuelle.
	Checked int       `json:"checked"`
	Blocked []Blocked `json:"blocked,omitempty"`
	Written bool      `json:"written"`
	// Versions nennt die Zielversionen, gegen die geprüft wurde.
	TaskTarget   int `json:"task_target"`
	ConfigTarget int `json:"config_target"`
}

// Pending zählt die Dokumente, die noch zu migrieren sind.
func (p *Plan) Pending() int {
	n := 0
	if p.Config != nil && !p.Config.Done {
		n++
	}
	for _, t := range p.Tasks {
		if !t.Done {
			n++
		}
	}
	return n
}

// Done zählt die migrierten Dokumente.
func (p *Plan) Done() int {
	n := 0
	if p.Config != nil && p.Config.Done {
		n++
	}
	for _, t := range p.Tasks {
		if t.Done {
			n++
		}
	}
	return n
}

// Open zählt, was nach diesem Lauf offen bleibt.
func (p *Plan) Open() int { return p.Pending() + len(p.Blocked) }

// Run plant die Migration und führt sie aus, wenn Write gesetzt ist.
//
// Die Reihenfolge ist: lesen, Schritte anwenden, Ergebnis mit dem richtigen
// Leser prüfen, erst dann schreiben. Jedes Dokument für sich — das ist keine
// Transaktion, sondern der Grund, warum jedes seine eigene Version trägt: ein
// Lauf, der auf halber Strecke abbricht, lässt die geschriebenen Dateien auf
// der neuen und die übrigen auf der alten Version stehen, und der nächste Lauf
// nimmt genau die übrigen.
func Run(root string, o Options) (*Plan, error) {
	p := &Plan{Root: root, Written: o.Write,
		TaskTarget: o.TaskTarget, ConfigTarget: o.ConfigTarget}

	if err := runConfig(root, o, p); err != nil {
		return nil, err
	}
	if err := runTasks(root, o, p); err != nil {
		return nil, err
	}
	return p, nil
}

func runConfig(root string, o Options, p *Plan) error {
	doc, err := config.LoadDoc(root)
	if err != nil {
		return err
	}
	p.Checked++
	from := doc.Version()
	path := relTo(root, doc.Path())

	if from > o.ConfigTarget {
		p.Blocked = append(p.Blocked, Blocked{Path: path, Kind: BlockedTooNew, From: from, To: o.ConfigTarget,
			Reason: fmt.Sprintf("version %d ist neuer als dieses Programm (%d)", from, o.ConfigTarget)})
		return nil
	}
	steps := configPath(o.ConfigSteps, from, o.ConfigTarget)
	if steps == nil && from != o.ConfigTarget {
		p.Blocked = append(p.Blocked, Blocked{Path: path, Kind: BlockedNoPath, From: from, To: o.ConfigTarget,
			Reason: fmt.Sprintf("kein Schritt führt von version %d nach %d", from, o.ConfigTarget)})
		return nil
	}
	if len(steps) == 0 {
		return nil
	}

	plan := &DocPlan{Path: path, From: from, To: o.ConfigTarget}
	for _, s := range steps {
		changes, err := s.Apply(doc)
		if err != nil {
			p.Blocked = append(p.Blocked, Blocked{Path: path, Kind: BlockedStepFailed, From: s.From, To: s.To,
				Reason: "schritt fehlgeschlagen: " + err.Error()})
			return nil
		}
		plan.Changes = append(plan.Changes, changes...)
		doc.SetVersion(s.To)
	}
	if err := doc.Validate(); err != nil {
		p.Blocked = append(p.Blocked, Blocked{Path: path, Kind: BlockedInvalidResult, From: from, To: o.ConfigTarget,
			Reason: "das Ergebnis lädt nicht: " + firstLine(err.Error())})
		return nil
	}
	if o.Write {
		if err := doc.Save(); err != nil {
			return err
		}
		plan.Done = true
	}
	p.Config = plan
	return nil
}

func runTasks(root string, o Options, p *Plan) error {
	dir := filepath.Join(root, brand.Dir, "tasks")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("tasks lesen: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		path := filepath.Join(dir, name)
		p.Checked++
		front, body, err := task.LoadFront(path)
		if err != nil {
			p.Blocked = append(p.Blocked, Blocked{Path: relTo(root, path),
				Kind: BlockedUnreadable, Reason: firstLine(err.Error())})
			continue
		}
		if plan := migrateTask(root, path, front, body, o, p); plan != nil {
			p.Tasks = append(p.Tasks, *plan)
		}
	}
	return nil
}

// migrateTask wendet die Schritte auf eine Datei an. Gibt nil zurück, wenn
// nichts zu tun oder nichts möglich ist; der zweite Fall steht dann in
// p.Blocked.
func migrateTask(root, path string, front *task.Front, body string, o Options, p *Plan) *DocPlan {
	rel := relTo(root, path)
	from := schemaOf(front)
	if from < 0 {
		p.Blocked = append(p.Blocked, Blocked{Path: rel, Kind: BlockedUnreadable, To: o.TaskTarget,
			Reason: "`schema` ist keine Zahl"})
		return nil
	}
	if from > o.TaskTarget {
		p.Blocked = append(p.Blocked, Blocked{Path: rel, Kind: BlockedTooNew, From: from, To: o.TaskTarget,
			Reason: fmt.Sprintf("schema %d ist neuer als dieses Programm (%d)", from, o.TaskTarget)})
		return nil
	}
	steps := taskPath(o.TaskSteps, from, o.TaskTarget)
	if steps == nil && from != o.TaskTarget {
		p.Blocked = append(p.Blocked, Blocked{Path: rel, Kind: BlockedNoPath, From: from, To: o.TaskTarget,
			Reason: fmt.Sprintf("kein Schritt führt von schema %d nach %d", from, o.TaskTarget)})
		return nil
	}
	if len(steps) == 0 {
		return nil
	}

	plan := &DocPlan{Path: rel, From: from, To: o.TaskTarget}
	if id, ok := front.Value("id"); ok {
		plan.ID = strings.Trim(id, `"`)
	}
	for _, s := range steps {
		changes, err := s.Apply(front)
		if err != nil {
			p.Blocked = append(p.Blocked, Blocked{Path: rel, Kind: BlockedStepFailed, From: s.From, To: s.To,
				Reason: "schritt fehlgeschlagen: " + err.Error()})
			return nil
		}
		plan.Changes = append(plan.Changes, changes...)
		if err := front.Set("schema", s.To); err != nil {
			p.Blocked = append(p.Blocked, Blocked{Path: rel, Kind: BlockedStepFailed, From: s.From, To: s.To,
				Reason: err.Error()})
			return nil
		}
	}
	// Invariante 1 gilt auch für das Ergebnis eines Schrittes: ein erfundenes
	// Systemfeld fällt hier auf und nicht beim nächsten Laden.
	if err := front.Validate(); err != nil {
		p.Blocked = append(p.Blocked, Blocked{Path: rel, Kind: BlockedInvalidResult, From: from, To: o.TaskTarget,
			Reason: "das Ergebnis lädt nicht: " + firstLine(err.Error())})
		return nil
	}
	if o.Write {
		if err := task.WriteFront(path, front, body); err != nil {
			p.Blocked = append(p.Blocked, Blocked{Path: rel, Kind: BlockedStepFailed, From: from, To: o.TaskTarget,
				Reason: err.Error()})
			return nil
		}
		plan.Done = true
	}
	return plan
}

// schemaOf liest die Version einer Task-Datei. Fehlt das Feld, ist sie 0;
// steht dort keine Zahl, ist sie -1 und die Datei ein Fall für den Menschen.
func schemaOf(f *task.Front) int {
	raw, ok := f.Value("schema")
	if !ok || strings.TrimSpace(raw) == "" {
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return -1
	}
	return v
}

// taskPath sucht die Kette von Schritten von `from` nach `to`.
//
// Jeder Schritt führt um genau eine Version weiter; eine Lücke heißt, dass es
// keinen Weg gibt. Das ist mit Absicht streng: ein Schritt, der zwei Versionen
// überspringt, hat eine dazwischen nicht bedacht, und das fällt sonst erst
// beim Nutzer auf.
func taskPath(steps []TaskStep, from, to int) []TaskStep {
	var out []TaskStep
	for at := from; at < to; {
		next := -1
		for i, s := range steps {
			if s.From == at && s.To == at+1 {
				next = i
				break
			}
		}
		if next < 0 {
			return nil
		}
		out = append(out, steps[next])
		at = steps[next].To
	}
	return out
}

func configPath(steps []ConfigStep, from, to int) []ConfigStep {
	var out []ConfigStep
	for at := from; at < to; {
		next := -1
		for i, s := range steps {
			if s.From == at && s.To == at+1 {
				next = i
				break
			}
		}
		if next < 0 {
			return nil
		}
		out = append(out, steps[next])
		at = steps[next].To
	}
	return out
}

func relTo(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil {
		return r
	}
	return path
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}
