package config

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/prompt"
	"github.com/meander-ai/gewerk/internal/scope"
)

// Scope ist eine benannte Pfadmenge.
//
// §4.6: "benannte Scopes wie Utility-Classes, flach und kombinierbar". Flach
// heißt: ein Scope verweist nie auf einen anderen. Wer kombinieren will, legt
// ein Bundle an.
type Scope struct {
	Read  []string `json:"read,omitempty"`
	Write []string `json:"write,omitempty"`
}

// StateScope ist die dritte Achse aus §4.6 — der Zustand.
//
// Was hier fehlt, ist keine Einschränkung: der Nullwert wirkt als Universum
// und lässt die anderen Achsen unberührt (siehe internal/scope).
type StateScope struct {
	// Readonly nimmt in diesem Zustand jedes Schreibrecht. §5.3 zeigt die
	// Wirkung als eigene Zeile: "!! schreibgeschuetzt: state=review".
	Readonly bool `json:"readonly,omitempty"`
	// Grant verengt zusätzlich, was überhaupt sichtbar ist.
	Grant []string `json:"grant,omitempty"`
	// Tools verengt, womit in dieser Spalte gearbeitet wird. In `review`
	// nur zu lesen ist damit eine Angabe an der Spalte, nicht an jeder Rolle.
	Tools []string `json:"tools,omitempty"`
	// Brief ist der Beitrag dieser Spalte zum Prompt — was hier gilt,
	// unabhängig davon, wer gerade darin arbeitet.
	Brief string `json:"brief,omitempty"`
	// Model ist das vorgesehene Modell in dieser Spalte (ADR 0026).
	Model string `json:"model,omitempty"`
	// Retries ist die Zahl der Versuche je Aufgabe in dieser Spalte (ADR 0026).
	Retries *int `json:"retries,omitempty"`
}

// LayerSpec ist ein Baustein des gerenderten Kontexts (§4.7).
type LayerSpec struct {
	Type     string   `json:"type"`
	Paths    []string `json:"paths,omitempty"`
	Path     string   `json:"path,omitempty"`
	Sections []string `json:"sections,omitempty"`
}

// Die Layer-Typen aus §4.7.
const (
	LayerKB           = "kb"
	LayerWorkflow     = "workflow"
	LayerRoleBrief    = "roleBrief"
	LayerTaskSections = "taskSections"
	LayerTaskRefs     = "taskRefs"
	LayerRejection    = "lastRejection"
	// LayerTaskArtifacts rendert Ergebnisdateien der eigenen Aufgabe — die
	// Übergabe aus §4.8. `paths` sind Dateinamen im Artefaktverzeichnis.
	LayerTaskArtifacts = "taskArtifacts"
)

// Role ist eine Rolle.
type Role struct {
	// Grant nennt Scopes oder Bundles. Innerhalb von Grant werden sie
	// *vereinigt* — die Rolle bekommt alle. Verengt wird erst zwischen den
	// Achsen (Rolle gegen Zustand), siehe scope.Intersect.
	Grant []string `json:"grant,omitempty"`
	// Deny ergänzt die projektweite Sperrliste. Es gibt keine Gegenrichtung:
	// §4.6 — deny ist "nur zentral änderbar" und "überstimmt alles".
	Deny   []string    `json:"deny,omitempty"`
	Layers []LayerSpec `json:"layers,omitempty"`

	// Model ist das vorgesehene Modell dieser Rolle — die speziellste Ebene
	// und damit die, die gewinnt (ADR 0026).
	Model string `json:"model,omitempty"`

	// Runner nennt den Adapter, mit dem `gewerk run` diese Rolle ausführt.
	Runner string `json:"runner,omitempty"`
	// Isolation bestimmt, worin ein Lauf dieser Rolle arbeitet. Ohne Angabe:
	// im Projekt selbst. §4.9 nennt `readonly()` den Standard — wer nicht
	// schreibt, braucht keine Isolation.
	Isolation *Isolation `json:"isolation,omitempty"`
	// Commands ist die *gewerk*-Kommandofläche der Rolle (§4.6) — welche
	// Kommandos dieses Programms sie aufrufen darf. Nicht zu verwechseln mit
	// `Tools`: das sind die Werkzeuge ihres Agenten.
	Commands []string `json:"commands,omitempty"`
	// Tools nennt die Werkzeugmengen, die diese Rolle bekommt. Als einzige
	// Ebene der Kaskade *gewährt* sie; alle anderen verengen nur. Leer heißt
	// deshalb: keine Werkzeuge (ADR 0018).
	Tools []string `json:"tools,omitempty"`
}

// Isolation beschreibt die Ausführungsumgebung einer Rolle (§4.9).
type Isolation struct {
	Type string `json:"type"`
	// Path ist der Ort des Worktrees, ${id} wird eingesetzt.
	Path string `json:"path,omitempty"`
	// Branch ist der Zweig, ${id} wird eingesetzt.
	Branch string `json:"branch,omitempty"`
	// Base ist der Ausgangspunkt des Zweigs. Leer heißt HEAD.
	Base string `json:"base,omitempty"`
}

// IsolationWorktree ist der einzige Typ neben "keiner".
const IsolationWorktree = "worktree"

// Vorgaben, falls die Config sie offenlässt.
const (
	DefaultWorktreePath   = ".worktrees/${id}"
	DefaultWorktreeBranch = "task/${id}"
)

// Resolved füllt die Vorgaben auf.
func (i *Isolation) Resolved() Isolation {
	out := *i
	if out.Path == "" {
		out.Path = DefaultWorktreePath
	}
	if out.Branch == "" {
		out.Branch = DefaultWorktreeBranch
	}
	return out
}

// Runner ist ein Agenten-Adapter (§7).
type Runner struct {
	Run string `json:"run"`
	// Timeout als Dauer, etwa "30m". Leer heißt: der Vorgabewert.
	Timeout string `json:"timeout,omitempty"`
	// ContextFormat wählt die Serialisierung, die dieser Adapter bekommt.
	// Leer und "markdown" bedeuten den bisherigen Markdown-Pfad;
	// "messages" schickt stattdessen die strukturierte Message-Liste (ADR 0033).
	ContextFormat string `json:"context_format,omitempty"`
}

// MayRun sagt, ob eine Rolle ein Kommando aufrufen darf.
//
// Fällt die Rolle weg oder ist sie unbekannt, ist die Antwort nein. §4.6
// verlangt Verengung; eine unbekannte Rolle darf nicht mehr dürfen als eine
// bekannte mit leerer Liste.
func (c *Config) MayRun(roleName, command string) bool {
	r, ok := c.Roles[roleName]
	if !ok {
		return false
	}
	for _, allowed := range r.Commands {
		if allowed == command {
			return true
		}
	}
	return false
}

// RunnerFor liefert den Adapter einer Rolle.
func (c *Config) RunnerFor(roleName string) (string, Runner, error) {
	r, ok := c.Roles[roleName]
	if !ok {
		return "", Runner{}, fmt.Errorf("rolle %q ist nicht definiert", roleName)
	}
	if r.Runner == "" {
		return "", Runner{}, fmt.Errorf("rolle %q hat keinen `runner`", roleName)
	}
	run, ok := c.Runners[r.Runner]
	if !ok {
		return "", Runner{}, fmt.Errorf("rolle %q verweist auf den Runner %q, den es nicht gibt", roleName, r.Runner)
	}
	return r.Runner, run, nil
}

// RoleActsIn sagt, ob eine Rolle in dieser Spalte etwas zu tun hat.
//
// `assign` bindet an die *ausgehende* Kante: `{"from":"ready","to":"doing",
// "assign":"dev"}` heißt "diesen Übergang führt der dev aus", nicht "wer in
// doing landet, gehört dem dev".
//
// §4.1 zeigt `assign` ohne zu sagen, an welchem Ende es hängt. Entschieden
// wird es durch §8: das Erfolgskriterium von M3 lautet, dass eine Aufgabe
// "ohne menschliches Zutun von `ready` nach `review`" läuft. Unter der anderen
// Lesart wäre in `ready` niemand zuständig und das Kriterium unerreichbar.
// Siehe docs/adr/0007.
//
// Bewusst ein Prädikat und keine Funktion "die zuständige Rolle": aus einer
// Spalte können mehrere Kanten mit verschiedenen Rollen führen — aus `ready`
// etwa der Analyst nach `design` und der Entwickler nach `doing`. Das ist
// nicht mehrdeutig, sondern schlicht Arbeit für beide.
func (c *Config) RoleActsIn(state, role string) bool {
	// Der Regelfall seit ADR 0017: die Spalte gehört einem Gewerk, und die
	// Rolle steht darin. `assign` an der Kante bleibt daneben gültig — es
	// war der Weg vor den Gewerken und ist der feinere von beiden.
	for _, g := range c.GewerkeIn(state) {
		for _, r := range c.Gewerke[g].Roles {
			if r == role {
				return true
			}
		}
	}
	for _, t := range c.Transitions {
		if t.From != state {
			continue
		}
		if t.Assign == role {
			return true
		}
		// Eine Perspektive im Fanout handelt ebenfalls in dieser Spalte —
		// §4.9: sie arbeiten *in* der Spalte, nicht in eigenen.
		for _, r := range t.Fanout {
			if r == role {
				return true
			}
		}
	}
	return false
}

// StatesFor nennt die Spalten, in denen eine Rolle etwas zu tun hat.
func (c *Config) StatesFor(role string) []string {
	var out []string
	for _, s := range c.Board.States {
		if c.RoleActsIn(s, role) {
			out = append(out, s)
		}
	}
	return out
}

// resolveGrant löst Scope- und Bundle-Namen zu Mustern auf.
func (c *Config) resolveGrant(names []string, source string) (read, write []scope.Pattern, err error) {
	var expand func(name string, via string, depth int) error
	expand = func(name, via string, depth int) error {
		if depth > 1 {
			// Bundles enthalten Scopes, nicht andere Bundles. §4.6 verlangt
			// "flach"; Verschachtelung brächte Reihenfolge- und Zyklusfragen
			// zurück, die das flache Modell gerade vermeidet.
			return fmt.Errorf("%s: Bundles dürfen keine anderen Bundles enthalten", via)
		}
		if s, ok := c.Scopes[name]; ok {
			label := via + " -> scope." + name
			for _, g := range s.Read {
				read = append(read, scope.Pattern{Glob: g, Source: label})
			}
			for _, g := range s.Write {
				// Schreibrecht setzt Leserecht voraus.
				write = append(write, scope.Pattern{Glob: g, Source: label})
				read = append(read, scope.Pattern{Glob: g, Source: label})
			}
			return nil
		}
		if b, ok := c.Bundles[name]; ok {
			for _, inner := range b {
				if err := expand(inner, "bundle:"+name, depth+1); err != nil {
					return err
				}
			}
			return nil
		}
		return fmt.Errorf("%q ist weder ein Scope noch ein Bundle", name)
	}
	for _, n := range names {
		if err := expand(n, source, 0); err != nil {
			return nil, nil, err
		}
	}
	return read, write, nil
}

// Access löst die Berechtigung einer Rolle in einem Zustand auf.
//
// Die Auflösung ist eine Schnittmenge über die Achsen (§2, Invariante 5).
// Achsen, die nichts sagen, tragen das Universum bei und wirken damit nicht —
// das ist keine Sonderbehandlung im Operator, sondern der Nullwert von

// siblingDeny sperrt die Befunde der anderen Perspektiven eines Fanouts.
//
// §4.9 nennt es den konkreten Qualitätsvorteil des orchestratorfreien
// Ansatzes: "Jeder Reviewer bekommt seine Perspektive gerendert **ohne** die
// Befunde der anderen. Sonst Ankereffekte — drei Varianten desselben
// Arguments statt drei Perspektiven."
//
// Bewusst über `deny` und nicht über eine Scope-Verengung. §4.6 nennt deny
// "nur zentral änderbar" und "überstimmt alles" — genau das ist hier
// verlangt: wer seinen Scope weitstellt, weil ihm Kontext fehlt, darf die
// Nachbarbefunde damit nicht versehentlich wieder hereinlassen. Es gibt auch
// keinen Schalter dafür; die Sperre ist nicht verhandelbar.
//
// Das Muster deckt alle Aufgaben ab, nicht nur die gerade bearbeitete: die
// Befunde einer *anderen* Aufgabe wären derselbe Ankereffekt.
func (c *Config) siblingDeny(state, roleName string) scope.Deny {
	siblings := c.SiblingArtifacts(state, roleName)
	if len(siblings) == 0 {
		return scope.Deny{}
	}
	ps := make([]scope.Pattern, 0, len(siblings))
	for _, name := range siblings {
		ps = append(ps, scope.Pattern{
			Glob:   brand.Dir + "/tasks/**/" + name,
			Source: "fanout: fremde Perspektive",
		})
	}
	return scope.NewDeny(ps...)
}

// runsDeny sperrt die Laufaufzeichnung für jeden Agenten.
//
// Transcript, prompt.md und messages.json eines Laufs enthalten, was andere
// Rollen nicht sehen dürfen: die Befunde der Nachbarperspektiven eines
// Fanouts und Pfade, die deren `deny` sperrt. Wer sie lesen könnte, umginge beides. Wie
// siblingDeny ist das nicht verhandelbar — es gibt keinen Schalter, und
// weitere Scopes öffnen es nicht. Die CLI (`gewerk usage --transcript`, die
// Kontextdatei des Runners) liest sie ohne Erlaubnisfrage und bleibt davon
// unberührt.
func runsDeny() scope.Deny {
	return scope.NewDeny(scope.Pattern{
		Glob:   brand.Dir + "/runs/**",
		Source: "laufaufzeichnung",
	})
}

func (c *Config) denySet() scope.Deny { return denyOf(c.Deny, "projekt") }

func denyOf(globs []string, source string) scope.Deny {
	ps := make([]scope.Pattern, 0, len(globs))
	for _, g := range globs {
		ps = append(ps, scope.Pattern{Glob: g, Source: source})
	}
	return scope.NewDeny(ps...)
}

// ScopeOwners sagt, welche Scopes ein Pfad berühren würde — auch solche, die
// die fragende Rolle nicht hat.
//
// §5.3 verlangt für eine verworfene Datei den Grund: "brain/patterns/forms.md
// -- nicht in scope (analysis-only)". Dafür muss rückwärts gesucht werden:
// welcher Scope *würde* diesen Pfad hereinlassen. Ohne das ließe sich nur
// sagen, dass die Datei fehlt, nicht warum.
func (c *Config) ScopeOwners(path string) []string {
	var out []string
	for name, s := range c.Scopes {
		for _, g := range append(append([]string{}, s.Read...), s.Write...) {
			if ok, err := doublestar.Match(g, path); err == nil && ok {
				out = append(out, name)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// BundlesWith nennt die Bundles, die einen Scope enthalten — für dieselbe
// Erklärung eine Ebene höher.
func (c *Config) BundlesWith(scopeName string) []string {
	var out []string
	for name, members := range c.Bundles {
		for _, m := range members {
			if m == scopeName {
				out = append(out, name)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// RoleNames liefert die Rollennamen, sortiert.
func (c *Config) RoleNames() []string {
	out := make([]string, 0, len(c.Roles))
	for n := range c.Roles {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// validateRoles prüft den Teil der Config, der zu M2 gehört.
func (c *Config) validateRoles() error {
	// Ein Name, der Scope *und* Bundle ist, macht jedes grant mehrdeutig.
	for name := range c.Bundles {
		if _, clash := c.Scopes[name]; clash {
			return fmt.Errorf("%q ist zugleich Scope und Bundle — Namen müssen eindeutig sein", name)
		}
	}
	for _, g := range c.Deny {
		if err := checkGlob(g); err != nil {
			return fmt.Errorf("deny: %w", err)
		}
	}
	for _, name := range sortedKeys(c.Scopes) {
		s := c.Scopes[name]
		if len(s.Read) == 0 && len(s.Write) == 0 {
			return fmt.Errorf("scope %q ist leer", name)
		}
		for _, g := range append(append([]string{}, s.Read...), s.Write...) {
			if err := checkGlob(g); err != nil {
				return fmt.Errorf("scope %q: %w", name, err)
			}
		}
	}
	for _, name := range sortedKeys(c.Bundles) {
		if len(c.Bundles[name]) == 0 {
			return fmt.Errorf("bundle %q ist leer", name)
		}
		for _, m := range c.Bundles[name] {
			if _, ok := c.Scopes[m]; !ok {
				return fmt.Errorf("bundle %q verweist auf %q, das kein Scope ist", name, m)
			}
		}
	}
	for _, name := range sortedKeys(c.States) {
		if !c.HasState(name) {
			return fmt.Errorf("states: %q ist keine Spalte aus board.states", name)
		}
		if _, _, err := c.resolveGrant(c.States[name].Grant, "state."+name); err != nil {
			return fmt.Errorf("states.%s: %w", name, err)
		}
		if err := checkBrief("states."+name, c.States[name].Brief); err != nil {
			return err
		}
	}
	if err := checkBrief("board", c.Board.Brief); err != nil {
		return err
	}
	if _, _, err := c.resolveGrant(c.Board.Grant, "board"); err != nil {
		return fmt.Errorf("board: %w", err)
	}
	for _, name := range sortedKeys(c.Routers) {
		if !c.HasState(name) {
			return fmt.Errorf("routers: %q ist keine Spalte aus board.states", name)
		}
		if name == c.Board.End {
			return fmt.Errorf("routers.%s: der Endzustand hat keine ausgehende Kante, über die zu entscheiden wäre", name)
		}
		if strings.TrimSpace(c.Routers[name].Run) == "" {
			return fmt.Errorf("routers.%s: `run` fehlt", name)
		}
		if d := c.Routers[name].Timeout; d != "" {
			if _, err := time.ParseDuration(d); err != nil {
				return fmt.Errorf("routers.%s: `timeout` %q ist keine Dauer (etwa \"5m\"): %w", name, d, err)
			}
		}
	}
	for _, name := range sortedKeys(c.Runners) {
		if strings.TrimSpace(c.Runners[name].Run) == "" {
			return fmt.Errorf("runner %q: `run` fehlt", name)
		}
		if d := c.Runners[name].Timeout; d != "" {
			if _, err := time.ParseDuration(d); err != nil {
				return fmt.Errorf("runner %q: `timeout` %q ist keine Dauer (etwa \"30m\"): %w", name, d, err)
			}
		}
		if format := c.Runners[name].ContextFormat; !prompt.ValidFormat(format) {
			return fmt.Errorf("runner %q: unbekanntes `context_format` %q (bekannt: %q, %q)",
				name, format, prompt.FormatMarkdown, prompt.FormatMessages)
		}
	}
	if len(c.Roles) > 0 {
		for i, t := range c.Transitions {
			for _, r := range t.Fanout {
				if _, ok := c.Roles[r]; !ok {
					return fmt.Errorf("transitions[%d] (%s -> %s): `fanout` nennt die Rolle %q, die es nicht gibt",
						i, t.From, t.To, r)
				}
			}
			// Wie fanout muss auch assign eine definierte Rolle nennen: eine
			// Zuweisung ins Leere fände nie Arbeit, ohne dass irgendwo etwas
			// fehlschlüge — die Kante würde trotzdem gewählt.
			if t.Assign != "" {
				if _, ok := c.Roles[t.Assign]; !ok {
					return fmt.Errorf("transitions[%d] (%s -> %s): `assign` nennt die Rolle %q, die es nicht gibt",
						i, t.From, t.To, t.Assign)
				}
			}
		}
	}
	if err := c.validateGewerke(); err != nil {
		return err
	}
	if err := c.validateToolsets(); err != nil {
		return err
	}
	if err := c.validateJudges(); err != nil {
		return err
	}
	for _, name := range c.RoleNames() {
		r := c.Roles[name]
		if r.Runner != "" {
			if _, ok := c.Runners[r.Runner]; !ok {
				return fmt.Errorf("rolle %q: Runner %q ist nicht definiert", name, r.Runner)
			}
		}
		if iso := r.Isolation; iso != nil {
			if iso.Type != IsolationWorktree {
				return fmt.Errorf("rolle %q: isolation.type %q ist unbekannt (bekannt: %q)",
					name, iso.Type, IsolationWorktree)
			}
			for _, f := range []struct{ label, v string }{{"path", iso.Path}, {"branch", iso.Branch}} {
				if f.v != "" && (filepath.IsAbs(f.v) || strings.Contains(f.v, "..")) {
					return fmt.Errorf("rolle %q: isolation.%s muss relativ zum Projekt liegen und darf nicht hinausführen",
						name, f.label)
				}
			}
		}
		for _, cmd := range r.Commands {
			if !knownCommand(cmd) {
				return fmt.Errorf("rolle %q: %q ist kein Kommando", name, cmd)
			}
		}
		if _, _, err := c.resolveGrant(r.Grant, "role."+name); err != nil {
			return fmt.Errorf("rolle %q: %w", name, err)
		}
		for _, g := range r.Deny {
			if err := checkGlob(g); err != nil {
				return fmt.Errorf("rolle %q: deny: %w", name, err)
			}
		}
		if err := validateLayers(name, r.Layers); err != nil {
			return err
		}
	}
	return nil
}

func validateLayers(role string, layers []LayerSpec) error {
	for i, l := range layers {
		where := fmt.Sprintf("rolle %q: layers[%d]", role, i)
		switch l.Type {
		case LayerKB:
			if len(l.Paths) == 0 {
				return fmt.Errorf("%s: `kb` braucht `paths`", where)
			}
			for _, g := range l.Paths {
				if err := checkGlob(g); err != nil {
					return fmt.Errorf("%s: %w", where, err)
				}
			}
		case LayerRoleBrief:
			if strings.TrimSpace(l.Path) == "" {
				return fmt.Errorf("%s: `roleBrief` braucht `path`", where)
			}
		case LayerTaskSections:
			if len(l.Sections) == 0 {
				return fmt.Errorf("%s: `taskSections` braucht `sections`", where)
			}
		case LayerTaskArtifacts:
			if len(l.Paths) == 0 {
				return fmt.Errorf("%s: `taskArtifacts` braucht `paths` — Dateinamen im Artefaktverzeichnis der Aufgabe", where)
			}
			for _, g := range l.Paths {
				if err := checkGlob(g); err != nil {
					return fmt.Errorf("%s: %w", where, err)
				}
				// Ein Name, kein Pfad: sonst führte `../2/umsetzung.md` in
				// eine fremde Aufgabe.
				if strings.ContainsAny(g, `/\`) || strings.Contains(g, "..") {
					return fmt.Errorf("%s: `taskArtifacts`: %q ist ein Pfad; erlaubt sind Dateinamen der eigenen Aufgabe", where, g)
				}
			}
		case LayerWorkflow, LayerTaskRefs, LayerRejection:
			// ohne Argumente
		case "":
			return fmt.Errorf("%s: `type` fehlt", where)
		default:
			return fmt.Errorf("%s: unbekannter Layer-Typ %q", where, l.Type)
		}
	}
	return nil
}

func checkGlob(g string) error {
	if strings.TrimSpace(g) == "" {
		return fmt.Errorf("leeres Muster")
	}
	if !doublestar.ValidatePattern(g) {
		return fmt.Errorf("ungültiges Muster %q", g)
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// RoleWritePatterns liefert die Schreibmuster einer Rolle, bevor die
// Zustands-Achse sie verengt.
//
// Genau diese Reihenfolge braucht §5.3: erst die Gewährung zeigen, dann in
// einer Folgezeile, dass der Zustand sie zurückgenommen hat. Nach der
// Schnittmenge wäre das Muster verschwunden und die Erklärung ginge verloren.
func (c *Config) RoleWritePatterns(roleName string) []scope.Pattern {
	role, ok := c.Roles[roleName]
	if !ok {
		return nil
	}
	_, write, err := c.resolveGrant(role.Grant, "role."+roleName)
	if err != nil {
		return nil
	}
	sort.Slice(write, func(i, j int) bool {
		if write[i].Glob != write[j].Glob {
			return write[i].Glob < write[j].Glob
		}
		return write[i].Source < write[j].Source
	})
	return write
}

// RoleRead liefert das Leseset einer Rolle, bevor die Zustands-Achse es
// verengt.
//
// Wird für die Begründung in `context --explain` gebraucht: eine Datei, die
// die Rolle grundsätzlich sehen dürfte und die erst der Zustand wegnimmt,
// braucht eine andere Auskunft als eine, die der Rolle nie gehörte. Ohne die
// Unterscheidung schiebt der Bericht es auf den Grant, und der Leser sucht
// den Fehler an der falschen Stelle.
func (c *Config) RoleRead(roleName string) scope.Set {
	role, ok := c.Roles[roleName]
	if !ok || len(role.Grant) == 0 {
		return scope.Empty()
	}
	read, _, err := c.resolveGrant(role.Grant, "role."+roleName)
	if err != nil {
		return scope.Empty()
	}
	return scope.Of(read...)
}

// knownCommand wird von der Registry gesetzt. Die Config kann nicht direkt auf
// sie zugreifen — die Registry braucht die Config —, deshalb dieser Haken.
// Ohne ihn ließe sich ein Tippfehler in `commands` erst zur Laufzeit
// bemerken, und dann als stille Verweigerung.
var knownCommand = func(string) bool { return true }

// SetCommandCheck hinterlegt die Prüfung. Wird beim Start einmal aufgerufen.
func SetCommandCheck(f func(string) bool) {
	if f != nil {
		knownCommand = f
	}
}

// FanoutIn liefert die Übergänge aus einer Spalte, die einen Fanout tragen.
//
// §4.9: "`review` ist eine Spalte mit Teilzuständen ('2 von 3'), nicht drei
// Spalten." Die Perspektiven arbeiten also *in* der Spalte, nicht in eigenen.
func (c *Config) FanoutIn(state string) []Transition {
	var out []Transition
	for _, t := range c.Transitions {
		if t.From == state && len(t.Fanout) > 0 {
			out = append(out, t)
		}
	}
	return out
}

// FanoutRole sucht den Übergang, in dessen Fanout die Rolle steht.
func (c *Config) FanoutRole(state, role string) (Transition, bool) {
	for _, t := range c.FanoutIn(state) {
		for _, r := range t.Fanout {
			if r == role {
				return t, true
			}
		}
	}
	return Transition{}, false
}

// QuorumGate liefert das Quorum-Gate eines Übergangs, falls es eines gibt.
func (t Transition) QuorumGate() (Gate, bool) {
	for _, g := range t.Gates {
		if g.Type == GateTypeQuorum {
			return g, true
		}
	}
	return Gate{}, false
}

// SiblingArtifacts nennt die Artefakte der *anderen* Perspektiven eines
// Fanouts.
//
// §4.9 begründet, warum das gebraucht wird: "Jeder Reviewer bekommt seine
// Perspektive gerendert **ohne** die Befunde der anderen. Sonst Ankereffekte —
// drei Varianten desselben Arguments statt drei Perspektiven. Das ist der
// konkrete Qualitätsvorteil des orchestratorfreien Ansatzes."
//
// Die Liste wird zur Sperrliste, nicht zu einer Scope-Verengung: §4.6 nennt
// deny "nur zentral änderbar" und "überstimmt alles". Wer seinen Scope
// weitstellt, darf die Nachbarbefunde damit nicht versehentlich wieder
// hereinlassen.
func (c *Config) SiblingArtifacts(state, role string) []string {
	t, ok := c.FanoutRole(state, role)
	if !ok {
		return nil
	}
	g, ok := t.QuorumGate()
	if !ok {
		return nil
	}
	var out []string
	for _, other := range t.Fanout {
		if other == role {
			continue
		}
		out = append(out, g.ArtifactFor(other))
	}
	sort.Strings(out)
	return out
}

// validateJudges prüft, was ein judge-Gate über Rollen voraussetzt.
//
// §4.3: das Urteil kommt „zwingend von einer **anderen** Rolle als der
// ausführenden". Hier wird geprüft, was die Config darüber sagt; zur Laufzeit
// prüft die Engine noch einmal gegen den Akteur.
func (c *Config) validateJudges() error {
	// Die Kennung eines judge-Gates trägt sein Budget und seinen Namen im Log.
	// Zwei Gates mit derselben Kennung an verschiedenen Kanten teilten sich
	// beides still — dann wäre es kein Budget „je Gate" mehr.
	ids := map[string]string{}
	for i, t := range c.Transitions {
		for j, g := range t.Gates {
			if g.Type != GateTypeJudge {
				continue
			}
			where := fmt.Sprintf("transitions[%d] (%s -> %s): gates[%d]", i, t.From, t.To, j)
			if prev, dup := ids[g.ID()]; dup {
				return fmt.Errorf("%s: die Kennung %q trägt schon %s — ein `name` trennt die beiden, sonst teilen sie Budget und Log", where, g.ID(), prev)
			}
			ids[g.ID()] = where
			r, ok := c.Roles[g.Role]
			if !ok {
				return fmt.Errorf("%s: `judge` nennt die Rolle %q, die es nicht gibt", where, g.Role)
			}
			if r.Isolation != nil {
				// Er urteilt über den Stand dessen, der übergibt. Ein eigener
				// Worktree zeigte ihm einen anderen.
				return fmt.Errorf("%s: die urteilende Rolle %q trägt `isolation` — sie bekäme einen eigenen Worktree statt des Stands, über den sie urteilt", where, g.Role)
			}
			if c.RoleActsIn(t.From, g.Role) {
				return fmt.Errorf("%s: %q arbeitet selbst in %q und kann darüber nicht urteilen (§4.3)", where, g.Role, t.From)
			}
			for _, cmd := range r.Commands {
				// Ein Richter, der übergibt, entschiede selbst, wohin die
				// Arbeit geht — und ein `advance` aus seinem Lauf heraus
				// liefe wieder durch dieses Gate.
				if cmd == "task.move" || cmd == "task.advance" {
					return fmt.Errorf("%s: die urteilende Rolle %q darf %q nicht führen — ein Richter übergibt nicht", where, g.Role, cmd)
				}
			}
		}
	}
	return nil
}
