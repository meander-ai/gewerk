// Package config lädt und prüft die Projektdefinition.
//
// HANDOVER.md §4.1: der kanonische Eingang ist JSON ("alles Weitere im System
// arbeitet ausschließlich mit dem JSON"). Siehe docs/adr/0002.
//
// Die Prüfungen setzen §4.2 durch — "v1 bewusst dumm". Was das Dokument dort
// ausschließt, wird hier abgelehnt statt stillschweigend erlaubt.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
)

// Version ist der aktuelle Config-Vertrag.
const Version = 1

// Config ist die Projektdefinition.
type Config struct {
	Schema      string       `json:"$schema,omitempty"`
	Version     int          `json:"version"`
	Board       Board        `json:"board"`
	Transitions []Transition `json:"transitions"`

	// Ab M2. Alle optional: eine Config aus M1 lädt unverändert weiter, und
	// der Vertrag bleibt damit additiv statt migrationspflichtig (§8).
	Deny    []string              `json:"deny,omitempty"`
	Scopes  map[string]Scope      `json:"scopes,omitempty"`
	Bundles map[string][]string   `json:"bundles,omitempty"`
	States  map[string]StateScope `json:"states,omitempty"`
	Roles   map[string]Role       `json:"roles,omitempty"`

	// Ab M3.
	Runners map[string]Runner `json:"runners,omitempty"`

	// Routers beantworten die Frage, die eine Kante nicht beantworten kann:
	// wohin, wenn die Arbeit in dieser Spalte getan ist. Sie hängen deshalb
	// an der Spalte, nicht an einem Übergang — zu dem Zeitpunkt ist noch
	// keiner gewählt. Siehe ADR 0016.
	Routers map[string]Router `json:"routers,omitempty"`

	// Gewerke gruppieren Agenten und ordnen sie Spalten zu (ADR 0017).
	Gewerke map[string]Gewerk `json:"gewerke,omitempty"`

	// Toolsets sind benannte Werkzeugmengen — was `scopes` für Pfade sind
	// (ADR 0018).
	Toolsets map[string]Toolset `json:"toolsets,omitempty"`

	// Sprint sind die Vorgaben für Sprint-Läufe auf Projektebene (ADR 0026).
	// omitzero, damit ein leerer Abschnitt beim Zurückschreiben nicht auftaucht.
	Sprint SprintDefaults `json:"sprint,omitzero"`

	// Ob `start` und `end` in der Datei standen. Gebraucht beim
	// Zurückschreiben (siehe write.go): eine Angabe, die der Nutzer
	// weggelassen hat, soll nicht plötzlich in seiner Datei auftauchen,
	// nur weil `board add` einmal darüber gelaufen ist.
	startWritten, endWritten bool
}

// Toolset ist eine benannte Menge von Werkzeugen.
//
// Die Namen sind für gewerk **undurchsichtig**: `read`, `bash`, `mcp:github`,
// `skill:review` sind Zeichenketten und sonst nichts. Welches Harness sie
// versteht, geht das Framework nichts an — ADR 0008 hält Runner-Wissen aus dem
// Kern heraus, und für Werkzeuge gilt dasselbe.
type Toolset struct {
	Tools []string `json:"tools,omitempty"`
	// Bash sind erlaubte Kommandozeilen für eine gewährte Shell. Muster sind
	// Tokenlisten; `*` als letztes Token heißt "beliebig viele weitere".
	//
	// Das ist eine Einengung, kein Käfig: wer `bash` gewährt, gewährt einen
	// Prozess mit den Rechten des Nutzers. Der Käfig für die Shell heißt
	// Container (ADR 0018).
	Bash []string `json:"bash,omitempty"`
}

// Gewerk ist eine Gruppe von Agenten, die für bestimmte Spalten zuständig ist.
//
// Die Ebene zwischen Board und Agent: das Board hat Spalten, die Spalten sind
// Gewerken zugeordnet, die Gewerke bestehen aus Agenten. Damit beantwortet ein
// Gewerk zwei Fragen auf einmal — wer hier arbeitet, und was hier gilt.
//
// Achtung auf den Begriff: HANDOVER.md §4.6 nennt eine Gruppe von *Scopes*
// „Gewerk"; die heißt in dieser Config `bundles`. Siehe ADR 0017.
type Gewerk struct {
	// Roles nennt die Agenten, die zu diesem Gewerk gehören.
	Roles []string `json:"roles,omitempty"`
	// States nennt die Spalten, für die es zuständig ist. Dort findet `next`
	// Arbeit für seine Rollen.
	States []string `json:"states,omitempty"`
	// Grant verengt, was seine Rollen sehen. Ohne Angabe: keine
	// Einschränkung — ein Gewerk gewährt nicht, es schneidet.
	Grant []string `json:"grant,omitempty"`
	// Deny ergänzt die Sperrliste für seine Rollen.
	Deny []string `json:"deny,omitempty"`
	// Tools verengt, womit seine Rollen in diesen Spalten arbeiten.
	Tools []string `json:"tools,omitempty"`
	// Brief ist sein Beitrag zum Prompt.
	Brief string `json:"brief,omitempty"`
	// Model ist das vorgesehene Modell für seine Rollen in seinen Spalten.
	// Ein Wert, kein Recht: er überschreibt, siehe ADR 0026.
	Model string `json:"model,omitempty"`
}

// Router entscheidet beim Verlassen einer Spalte über das Ziel (§4.2: "Wer
// Verzweigung braucht, schreibt ein Gate, das die Entscheidung trifft").
//
// Anders als ein `cmd`-Gate ist ein Router immer ein Protokoll-Prozess nach
// §4.3: sein stdout ist das Urteil, nicht bloß Beweismaterial. ADR 0004 hat
// genau diesen Fall offengelassen — "sobald ein Typ dazukommt, der stdout
// auswertet, gilt für ihn das Protokoll wörtlich". Deshalb trägt ein Router
// auch kein `type`: es gäbe nur eines.
type Router struct {
	Run string `json:"run"`
	// Timeout als Dauer, etwa "5m". Leer heißt: der Vorgabewert.
	Timeout string `json:"timeout,omitempty"`
}

// Board ist die Spaltenfolge. §4.2: genau ein Start- und ein Endzustand.
type Board struct {
	States []string `json:"states"`
	Start  string   `json:"start,omitempty"`
	End    string   `json:"end,omitempty"`
	// Brief ist der Beitrag des Boards zum Prompt — was für jede Aufgabe und
	// jede Rolle gilt. Die stabilste Stelle der Kaskade und deshalb ihr
	// Anfang (ADR 0017).
	Brief string `json:"brief,omitempty"`
	// Grant verengt projektweit. Ohne Angabe: keine Einschränkung.
	Grant []string `json:"grant,omitempty"`
	// Tools verengt projektweit, welche Werkzeuge zur Verfügung stehen.
	Tools []string `json:"tools,omitempty"`
	// Model ist das vorgesehene Modell projektweit — der allgemeinste Wert
	// der Kaskade (ADR 0026).
	Model string `json:"model,omitempty"`
}

// Transition ist ein Kantenpaar plus Gates — laut §4.2 ausdrücklich "mehr
// nicht".
type Transition struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Assign string `json:"assign,omitempty"`
	// Fanout nennt Rollen, die vor diesem Übergang jede für sich ein
	// Ergebnis schreiben (§4.9). Die Ausgangsspalte bekommt damit
	// Teilzustände — "2 von 3" —, sie wird nicht zu drei Spalten.
	Fanout []string `json:"fanout,omitempty"`
	Gates  []Gate   `json:"gates,omitempty"`
	// RequireHuman markiert Übergänge, die ein Mensch auslösen muss (§4.1).
	RequireHuman bool `json:"requireHuman,omitempty"`
}

// Gate ist eine Bedingung an einem Übergang.
//
// M1 kennt genau einen Typ, `cmd` (§8). Weitere Typen aus §4.3 (schema, judge,
// quorum) kommen mit späteren Meilensteinen; unbekannte Typen werden hier
// abgelehnt statt ignoriert, damit eine Config nicht durchrutscht, deren Gate
// nie läuft.
type Gate struct {
	Name string `json:"name,omitempty"`
	Type string `json:"type"`
	Run  string `json:"run,omitempty"`
	// Artifact ist der Dateiname im Artefaktverzeichnis der Aufgabe,
	// für Gates vom Typ `artifact`.
	Artifact string `json:"artifact,omitempty"`
	// Sections sind die Abschnitte, die darin stehen müssen.
	Sections []string `json:"sections,omitempty"`

	// Require gilt für `quorum`: "all" oder eine Zahl.
	Require string `json:"require,omitempty"`
	// BlockOn gilt für `quorum`: "any_reject" oder leer.
	BlockOn string `json:"blockOn,omitempty"`
	// Reject ist die Zeichenkette, an der ein ablehnendes Ergebnis erkannt
	// wird.
	Reject string `json:"reject,omitempty"`

	// Role ist für `judge` die urteilende Rolle. Sie muss eine andere sein
	// als die, die in der Ausgangsspalte arbeitet (§4.3).
	Role string `json:"role,omitempty"`
	// Accept ist für `judge` die Zeichenkette eines zustimmenden Urteils.
	// Wie `reject` aus der Config, nicht aus dem Code: eine feste
	// Zeichenkette wäre eine Sprachannahme über fremde Projekte (ADR 0012).
	Accept string `json:"accept,omitempty"`
	// Budget begrenzt für `judge` die Summe, die Richterläufe dieses Gates
	// für eine Aufgabe kosten dürfen — in der Währung der Preistabelle.
	// Null heißt: kein Budget (§9).
	Budget float64 `json:"budget,omitempty"`
}

// Die unterstützten Gate-Typen.
const (
	// GateTypeCmd ist eine Shell-Zeile, deren Exitcode das Urteil ist.
	GateTypeCmd = "cmd"
	// GateTypeArtifact prüft die Ergebnisdatei eines Laufs (§4.8).
	GateTypeArtifact = "artifact"
	// GateTypeQuorum fasst die Ergebnisdateien mehrerer Perspektiven
	// zusammen (§4.3, §4.9).
	GateTypeQuorum = "quorum"
	// GateTypeJudge startet den Lauf einer anderen Rolle und lässt sie
	// urteilen (§4.3, ADR 0024).
	GateTypeJudge = "judge"
	// GateTypeSchema prüft die Struktur der Aufgabendatei (§4.3).
	GateTypeSchema = "schema"
)

// RolePlaceholder steht im Artefaktnamen eines Fanouts für die Rolle.
// Dieselbe Schreibweise wie `${id}` in §4.6.
const RolePlaceholder = "${role}"

// RequireAll heißt: jede Rolle des Fanouts muss geliefert haben.
const RequireAll = "all"

// BlockOnAnyReject heißt: eine einzige Ablehnung hält den Übergang auf.
const BlockOnAnyReject = "any_reject"

// checkRequire prüft die Quorum-Schwelle.
func checkRequire(require string, fanout int) error {
	if require == "" || require == RequireAll {
		return nil
	}
	n, err := strconv.Atoi(require)
	if err != nil {
		return fmt.Errorf("`require` ist weder %q noch eine Zahl: %q", RequireAll, require)
	}
	if n < 1 {
		return fmt.Errorf("`require` muss mindestens 1 sein")
	}
	if n > fanout {
		return fmt.Errorf("`require` ist %d, aber der Fanout hat nur %d Rollen", n, fanout)
	}
	return nil
}

// Needed sagt, wie viele Ergebnisse dieses Gate verlangt.
//
// "all" heißt: jede Rolle, die *heute* im Fanout steht. Die Config ist der
// Vertrag, die Dateien auf der Platte sind ihr Niederschlag — wird eine Rolle
// aus dem Fanout entfernt, sinkt die Schwelle sofort. Andernfalls hinge das
// Urteil an einer Vorgeschichte, die in der Config nicht sichtbar ist.
func (g Gate) Needed(fanout int) int {
	if g.Require == "" || g.Require == RequireAll {
		return fanout
	}
	n, err := strconv.Atoi(g.Require)
	if err != nil || n < 1 {
		return fanout
	}
	return n
}

// ArtifactFor setzt die Rolle in den Artefaktnamen ein.
func (g Gate) ArtifactFor(role string) string {
	return strings.ReplaceAll(g.Artifact, RolePlaceholder, role)
}

// ID liefert den Namen, unter dem das Gate in Events und Fehlern auftaucht.
func (g Gate) ID() string {
	if g.Name != "" {
		return g.Name
	}
	if g.Type == GateTypeArtifact {
		return slug(g.Artifact)
	}
	if g.Type == GateTypeQuorum {
		// Der Platzhalter gehört nicht in den Namen: das Gate steht für alle
		// Perspektiven zusammen, nicht für eine.
		return slug(strings.ReplaceAll(g.Artifact, RolePlaceholder, ""))
	}
	if g.Type == GateTypeJudge {
		return slug("judge-" + g.Role)
	}
	if g.Type == GateTypeSchema {
		return slug("schema-" + strings.Join(g.Sections, "-"))
	}
	return slug(g.Run)
}

// Load liest die Config unterhalb von root.
func Load(root string) (*Config, error) {
	path := Path(root)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("keine Config unter %s — `%s init` ausführen", path, brand.Name)
		}
		return nil, fmt.Errorf("config lesen: %w", err)
	}
	var c Config
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("config lesen (%s): %w", filepath.Base(path), err)
	}
	if err := c.normalizeAndValidate(); err != nil {
		return nil, fmt.Errorf("config ungültig (%s): %w", filepath.Base(path), err)
	}
	return &c, nil
}

// Path ist der Ort der Config innerhalb eines Projekts.
func Path(root string) string { return filepath.Join(root, brand.Dir, "config.json") }

func (c *Config) normalizeAndValidate() error {
	if c.Version == 0 {
		c.Version = Version
	}
	if c.Version > Version {
		return fmt.Errorf("config-version %d ist neuer als dieses Programm (%d) — `%s` aktualisieren",
			c.Version, Version, brand.Name)
	}
	if len(c.Board.States) < 2 {
		return fmt.Errorf("board.states braucht mindestens zwei Zustände")
	}
	seen := map[string]bool{}
	for _, s := range c.Board.States {
		if s == "" {
			return fmt.Errorf("board.states enthält einen leeren Zustand")
		}
		if seen[s] {
			return fmt.Errorf("board.states enthält %q doppelt", s)
		}
		seen[s] = true
	}
	// §4.2: genau ein Start- und ein Endzustand. Ohne Angabe sind das der
	// erste und der letzte Eintrag — die Spaltenfolge ist ohnehin geordnet.
	c.startWritten = c.Board.Start != ""
	c.endWritten = c.Board.End != ""
	if c.Board.Start == "" {
		c.Board.Start = c.Board.States[0]
	}
	if c.Board.End == "" {
		c.Board.End = c.Board.States[len(c.Board.States)-1]
	}
	if !seen[c.Board.Start] {
		return fmt.Errorf("board.start %q ist kein Zustand in board.states", c.Board.Start)
	}
	if !seen[c.Board.End] {
		return fmt.Errorf("board.end %q ist kein Zustand in board.states", c.Board.End)
	}
	if c.Board.Start == c.Board.End {
		return fmt.Errorf("board.start und board.end sind beide %q", c.Board.Start)
	}

	edge := map[string]bool{}
	hasOut := map[string]bool{}
	hasIn := map[string]bool{}
	for i := range c.Transitions {
		t := &c.Transitions[i]
		where := fmt.Sprintf("transitions[%d] (%s -> %s)", i, t.From, t.To)
		if !seen[t.From] {
			return fmt.Errorf("%s: %q ist kein Zustand in board.states", where, t.From)
		}
		if !seen[t.To] {
			return fmt.Errorf("%s: %q ist kein Zustand in board.states", where, t.To)
		}
		// §4.2: "keine Schleifen im Übergang".
		if t.From == t.To {
			return fmt.Errorf("%s: Übergang auf sich selbst", where)
		}
		// §4.2: "Genau ein ... Endzustand". Ein Endzustand mit ausgehender
		// Kante ist keiner.
		if t.From == c.Board.End {
			return fmt.Errorf("%s: der Endzustand %q darf keinen ausgehenden Übergang haben",
				where, c.Board.End)
		}
		seenRole := map[string]bool{}
		for _, r := range t.Fanout {
			if seenRole[r] {
				return fmt.Errorf("%s: `fanout` nennt %q doppelt", where, r)
			}
			seenRole[r] = true
		}

		key := t.From + "\x00" + t.To
		if edge[key] {
			return fmt.Errorf("%s: doppelt definiert", where)
		}
		edge[key] = true
		hasOut[t.From] = true
		hasIn[t.To] = true

		gnames := map[string]bool{}
		for j := range t.Gates {
			g := &t.Gates[j]
			if g.Type == "" {
				g.Type = GateTypeCmd
			}
			switch g.Type {
			case GateTypeCmd:
				if strings.TrimSpace(g.Run) == "" {
					return fmt.Errorf("%s: gates[%d]: `run` fehlt", where, j)
				}
				if g.Artifact != "" || len(g.Sections) != 0 {
					return fmt.Errorf("%s: gates[%d]: `artifact`/`sections` gehören zum Typ %q", where, j, GateTypeArtifact)
				}
			case GateTypeQuorum:
				if len(t.Fanout) == 0 {
					return fmt.Errorf("%s: gates[%d]: `quorum` ohne `fanout` — es gäbe nichts zusammenzufassen", where, j)
				}
				if strings.TrimSpace(g.Artifact) == "" {
					return fmt.Errorf("%s: gates[%d]: `artifact` fehlt", where, j)
				}
				if len(t.Fanout) > 1 && !strings.Contains(g.Artifact, RolePlaceholder) {
					// Ohne Platzhalter schrieben alle Perspektiven in
					// dieselbe Datei und überschrieben einander.
					return fmt.Errorf("%s: gates[%d]: `artifact` braucht %s, sonst teilen sich die Perspektiven eine Datei",
						where, j, RolePlaceholder)
				}
				if strings.ContainsAny(strings.ReplaceAll(g.Artifact, RolePlaceholder, ""), "/\\") ||
					strings.Contains(g.Artifact, "..") {
					return fmt.Errorf("%s: gates[%d]: `artifact` ist ein Dateiname, kein Pfad", where, j)
				}
				if err := checkRequire(g.Require, len(t.Fanout)); err != nil {
					return fmt.Errorf("%s: gates[%d]: %w", where, j, err)
				}
				if g.BlockOn != "" && g.BlockOn != BlockOnAnyReject {
					return fmt.Errorf("%s: gates[%d]: `blockOn` kennt nur %q", where, j, BlockOnAnyReject)
				}
				if g.BlockOn != "" && strings.TrimSpace(g.Reject) == "" {
					return fmt.Errorf("%s: gates[%d]: `blockOn` braucht `reject` — woran sonst wäre eine Ablehnung zu erkennen",
						where, j)
				}
				if g.Run != "" || len(g.Sections) > 0 {
					return fmt.Errorf("%s: gates[%d]: `run`/`sections` gehören zu anderen Typen", where, j)
				}
			case GateTypeSchema:
				if len(g.Sections) == 0 {
					return fmt.Errorf("%s: gates[%d]: `schema` braucht `sections` — welche Abschnitte die Aufgabe tragen muss", where, j)
				}
				if g.Run != "" || g.Artifact != "" || g.Role != "" || g.Require != "" || g.BlockOn != "" || g.Reject != "" || g.Accept != "" {
					return fmt.Errorf("%s: gates[%d]: `schema` kennt nur `sections`", where, j)
				}
			case GateTypeJudge:
				if strings.TrimSpace(g.Role) == "" {
					return fmt.Errorf("%s: gates[%d]: `judge` braucht `role` — wer urteilt", where, j)
				}
				if strings.TrimSpace(g.Accept) == "" || strings.TrimSpace(g.Reject) == "" {
					return fmt.Errorf("%s: gates[%d]: `judge` braucht `accept` und `reject` — woran sonst wäre das Urteil zu erkennen", where, j)
				}
				if strings.Contains(g.Accept, g.Reject) || strings.Contains(g.Reject, g.Accept) {
					// "BESTANDEN" in "NICHT BESTANDEN": jedes Nein wäre
					// auch ein Ja.
					return fmt.Errorf("%s: gates[%d]: `accept` und `reject` dürfen einander nicht enthalten", where, j)
				}
				if g.Budget < 0 {
					return fmt.Errorf("%s: gates[%d]: `budget` ist negativ", where, j)
				}
				if g.Run != "" || g.Artifact != "" || len(g.Sections) > 0 || g.Require != "" || g.BlockOn != "" {
					return fmt.Errorf("%s: gates[%d]: `run`, `artifact`, `sections`, `require`, `blockOn` gehören zu anderen Typen — "+
						"der Richter schreibt seine eigene Datei je Lauf", where, j)
				}
			case GateTypeArtifact:
				if strings.TrimSpace(g.Artifact) == "" {
					return fmt.Errorf("%s: gates[%d]: `artifact` fehlt", where, j)
				}
				if strings.ContainsAny(g.Artifact, "/\\") || strings.Contains(g.Artifact, "..") {
					// Der Name adressiert eine Datei im Artefaktverzeichnis
					// der Aufgabe, keinen Pfad. Alles andere führte aus
					// diesem Verzeichnis heraus.
					return fmt.Errorf("%s: gates[%d]: `artifact` ist ein Dateiname, kein Pfad", where, j)
				}
				if g.Run != "" {
					return fmt.Errorf("%s: gates[%d]: `run` gehört zum Typ %q", where, j, GateTypeCmd)
				}
				if g.Require != "" || g.BlockOn != "" {
					return fmt.Errorf("%s: gates[%d]: `require`/`blockOn` gehören zum Typ %q", where, j, GateTypeQuorum)
				}
			default:
				return fmt.Errorf("%s: gates[%d]: unbekannter Gate-Typ %q (bekannt: %q, %q, %q)",
					where, j, g.Type, GateTypeCmd, GateTypeArtifact, GateTypeQuorum)
			}
			id := g.ID()
			if id == "" {
				return fmt.Errorf("%s: gates[%d]: Name lässt sich nicht aus `run` ableiten — `name` setzen", where, j)
			}
			// Gate-Namen landen in Events und Fehlern; doppelte Namen an
			// derselben Kante machen beides mehrdeutig.
			if gnames[id] {
				return fmt.Errorf("%s: gates[%d]: Name %q doppelt — `name` setzen", where, j, id)
			}
			gnames[id] = true
		}
	}

	// Eine Spalte, die niemand erreichen oder verlassen kann, ist fast immer
	// ein Tippfehler und sonst toter Ballast.
	var dangling []string
	for _, s := range c.Board.States {
		if s != c.Board.Start && !hasIn[s] {
			dangling = append(dangling, fmt.Sprintf("%q ist nicht erreichbar (kein Übergang führt hin)", s))
		}
		if s != c.Board.End && !hasOut[s] {
			dangling = append(dangling, fmt.Sprintf("%q ist eine Sackgasse (kein Übergang führt weg)", s))
		}
	}
	if len(dangling) > 0 {
		sort.Strings(dangling)
		return fmt.Errorf("board unvollständig:\n  - %s", strings.Join(dangling, "\n  - "))
	}
	if err := c.validateSprint(); err != nil {
		return err
	}
	if err := c.validateRoles(); err != nil {
		return err
	}
	for _, h := range c.shadowHints() {
		fmt.Fprintf(os.Stderr, "hinweis: %s\n", h)
	}
	return nil
}

// shadowHints nennt Kanten, die eine spätere Kante derselben Spalte
// überschatten: eine Vorwärtskante ohne Gates, die in der Datei vor einer
// Vorwärtskante mit Gates aus demselben Ausgang steht. `advance` probiert in
// Deklarationsreihenfolge — die erste Kante, deren Gates alle bestehen,
// gewinnt, und eine Kante ohne Gates besteht immer. Wer die Auffang-Kante vor
// die gatterte stellt, umgeht das Gate still. Die Reihenfolge ist die
// Routing-Tabelle und bleibt unangetastet; der Hinweis macht die Falle
// sichtbar, statt die Semantik zu ändern.
func (c *Config) shadowHints() []string {
	rank := map[string]int{}
	for i, s := range c.Board.States {
		rank[s] = i
	}
	var hints []string
	for i := range c.Transitions {
		t := &c.Transitions[i]
		if len(t.Gates) > 0 || rank[t.To] < rank[t.From] {
			continue
		}
		for j := i + 1; j < len(c.Transitions); j++ {
			u := &c.Transitions[j]
			if u.From != t.From || len(u.Gates) == 0 || rank[u.To] < rank[u.From] {
				continue
			}
			hints = append(hints, fmt.Sprintf(
				"transitions[%d] (%s -> %s) hat keine Gates und steht vor transitions[%d] (%s -> %s) mit Gates — `advance` nimmt zuerst %s -> %s und wertet das Gate nie aus; die gatterte Kante zuerst stellen",
				i, t.From, t.To, j, u.From, u.To, t.From, t.To))
			break
		}
	}
	return hints
}

// Transition sucht die Kante von -> nach.
func (c *Config) Transition(from, to string) (*Transition, bool) {
	for i := range c.Transitions {
		if c.Transitions[i].From == from && c.Transitions[i].To == to {
			return &c.Transitions[i], true
		}
	}
	return nil, false
}

// AllowedNext listet die von state erreichbaren Zustände, in Spaltenfolge.
// Die Reihenfolge kommt aus board.states, nicht aus der Reihenfolge der
// Übergänge — damit ist sie stabil und für Menschen vorhersagbar.
func (c *Config) AllowedNext(state string) []string {
	rank := map[string]int{}
	for i, s := range c.Board.States {
		rank[s] = i
	}
	var out []string
	for _, t := range c.Transitions {
		if t.From == state {
			out = append(out, t.To)
		}
	}
	sort.Slice(out, func(i, j int) bool { return rank[out[i]] < rank[out[j]] })
	return out
}

// HasState sagt, ob state eine Spalte des Boards ist.
func (c *Config) HasState(state string) bool {
	for _, s := range c.Board.States {
		if s == state {
			return true
		}
	}
	return false
}

var slugStrip = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(slugStrip.ReplaceAllString(strings.ToLower(s), "-"), "-")
}
