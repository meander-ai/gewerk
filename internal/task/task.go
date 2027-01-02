// Package task liest und schreibt Task-Dateien.
//
// HANDOVER.md §2, Invariante 1: "Der Framework besitzt das Schema. Systemfelder
// im Frontmatter ... kommen vom Framework, nicht vom Nutzer. Nutzerdaten leben
// in einem separaten `meta:`-Block."
//
// Diese Invariante wird hier durchgesetzt und nicht bloß dokumentiert: ein
// unbekanntes Feld auf oberster Ebene ist ein Fehler mit Verweis auf `meta:`.
package task

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// SchemaVersion ist die Version des Frontmatter-Vertrags (§3: schema.json).
// Sie wird in jede Task-Datei geschrieben, damit `gewerk migrate` ab Tag eins
// etwas hat, woran es sich orientieren kann (§8).
const SchemaVersion = 1

const delim = "---"

// Task ist eine Aufgabe: Systemfelder, Nutzerblock und Prosa.
type Task struct {
	ID    string `yaml:"id"`
	Title string `yaml:"title"`
	State string `yaml:"state"`
	// Assignee nennt die Rolle, die diese Aufgabe standardmäßig bearbeitet.
	// Er wirkt als Default: Eine explizit über die CLI genannte Rolle
	// (`gewerk run 104 dev-senior`) geht immer vor. Im Frontmatter steht so
	// der Agent, nicht ein Modellname — das Modell hängt an der Rolle
	// (ADR 0026) und wird über sie aufgelöst. Geprüft wird der Wert erst
	// bei der Verwendung (die Task-Datei kennt die Config nicht); eine
	// undefinierte Rolle meldet der Aufruf mit NO_SUCH_ROLE.
	Assignee string   `yaml:"assignee,omitempty"`
	KB       []string `yaml:"kb,omitempty"`
	// Grant verengt, was für diese eine Aufgabe sichtbar ist — die unterste
	// Ebene der Kaskade (ADR 0017). Sie kann nie zu weit verengen: eine
	// Schnittmenge wird durch einen weiteren Term nur kleiner.
	//
	// Ein `deny` gibt es hier bewusst nicht. §4.6 nennt deny die "echte
	// Sicherheitsgrenze, nur zentral änderbar"; über hunderte Aufgabendateien
	// verteilt wäre es keine Grenze mehr, sondern eine Suchaufgabe.
	Grant []string `yaml:"grant,omitempty"`
	// Tools verengt, womit an dieser einen Aufgabe gearbeitet wird — die
	// unterste Ebene der Werkzeug-Kaskade (ADR 0018).
	Tools []string `yaml:"tools,omitempty"`
	// Model ist das vorgesehene Modell für diese eine Aufgabe — die unterste
	// Ebene der Kaskade; sie gewinnt vor allem (ADR 0026).
	Model string `yaml:"model,omitempty"`
	// Retries ist die Zahl der Versuche für diese Aufgabe in einem Sprint-Lauf.
	// Nil heißt: die Aufgabe sagt nichts.
	Retries *int `yaml:"retries,omitempty"`
	Schema  int  `yaml:"schema"`

	// Meta gehört dem Nutzer. Das Framework liest hier nichts und schreibt
	// hier nichts — es reicht den Block unverändert durch.
	Meta map[string]any `yaml:"meta,omitempty"`

	// Body ist alles nach dem Frontmatter: die Prosa, die laut §4.8
	// abschnittsweise über die Lebenszeit der Aufgabe wächst.
	Body string `yaml:"-"`
	Path string `yaml:"-"`
}

// UnmarshalYAML setzt Invariante 1 durch und erlaubt `id: 104` wie `id: "104"`.
func (t *Task) UnmarshalYAML(node *yaml.Node) error {
	type plain Task // bricht die Rekursion
	var p plain
	if err := node.Decode(&p); err != nil {
		return err
	}
	*t = Task(p)

	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("frontmatter muss eine Zuordnung sein")
	}
	var unknown []string
	for i := 0; i+1 < len(node.Content); i += 2 {
		if key := node.Content[i].Value; !IsSystemField(key) {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf(
			"unbekannte Systemfelder im Frontmatter: %s\n"+
				"Das Frontmatter-Schema gehört dem Framework. Eigene Felder gehören unter `meta:`",
			strings.Join(unknown, ", "))
	}
	if t.Retries != nil && *t.Retries < 1 {
		return fmt.Errorf("retries muss mindestens 1 sein (ist %d)", *t.Retries)
	}
	return nil
}

// Load liest eine Task-Datei.
func Load(path string) (*Task, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("task lesen: %w", err)
	}
	front, body, err := split(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	var t Task
	if err := yaml.Unmarshal([]byte(front), &t); err != nil {
		return nil, fmt.Errorf("%s: frontmatter: %w", filepath.Base(path), err)
	}
	if t.ID == "" {
		return nil, fmt.Errorf("%s: frontmatter ohne `id`", filepath.Base(path))
	}
	t.Body = body
	t.Path = path
	return &t, nil
}

// Save schreibt die Datei zurück. Das Frontmatter wird neu erzeugt, der Body
// bleibt Byte für Byte erhalten — Prosa gehört der Datei (§6).
func (t *Task) Save() error {
	if t.Path == "" {
		return fmt.Errorf("task ohne pfad")
	}
	if t.Schema == 0 {
		t.Schema = SchemaVersion
	}
	front, err := yaml.Marshal(t)
	if err != nil {
		return fmt.Errorf("frontmatter serialisieren: %w", err)
	}
	body := t.Body
	if body != "" && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	out := delim + "\n" + string(front) + delim + "\n" + body
	if err := os.MkdirAll(filepath.Dir(t.Path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(t.Path, []byte(out), 0o644)
}

// split trennt Frontmatter und Body.
func split(raw string) (front, body string, err error) {
	s := strings.TrimLeft(raw, "\ufeff")
	if !strings.HasPrefix(s, delim+"\n") && !strings.HasPrefix(s, delim+"\r\n") {
		return "", "", fmt.Errorf("kein YAML-Frontmatter (Datei muss mit `---` beginnen)")
	}
	rest := s[len(delim):]
	rest = strings.TrimLeft(rest, "\r")
	rest = strings.TrimPrefix(rest, "\n")

	// Schlusszeile des Frontmatters suchen: `---` allein auf einer Zeile.
	lines := strings.Split(rest, "\n")
	for i, ln := range lines {
		if strings.TrimRight(ln, "\r") == delim {
			return strings.Join(lines[:i], "\n"), strings.Join(lines[i+1:], "\n"), nil
		}
	}
	return "", "", fmt.Errorf("frontmatter nicht geschlossen (`---` fehlt)")
}

var slugStrip = regexp.MustCompile(`[^a-z0-9]+`)

// Slug bildet aus einem Titel den Dateinamensanteil (§3:
// `104-oauth-refresh.md`).
func Slug(title string) string {
	s := strings.ToLower(title)
	for from, to := range map[string]string{"ä": "ae", "ö": "oe", "ü": "ue", "ß": "ss"} {
		s = strings.ReplaceAll(s, from, to)
	}
	s = slugStrip.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

// Paths nennt die Dateien, die zu einer ID gehören — nach Dateiname, wie
// `Find` sie sucht.
//
// Getrennt von `Find`, weil die Frage "gibt es dazu schon eine Datei?" keine
// geladene Aufgabe braucht und auch dann beantwortet werden muss, wenn die
// Datei nicht lädt. Wer eine Datei anlegt, muss sie stellen: eine vorhandene
// Datei zu überschreiben kostet Prosa, und die steht nirgends sonst.
func Paths(dir, id string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".md") {
			continue
		}
		if n == id+".md" || strings.HasPrefix(n, id+"-") {
			out = append(out, filepath.Join(dir, n))
		}
	}
	sort.Strings(out)
	return out
}

// FileName ist der Dateiname, den eine Aufgabe trägt (§3:
// `104-oauth-refresh.md`).
//
// Eine Quelle für beide Seiten: `Create` legt Dateien so an, `task rename`
// benennt so um, und `Find` sucht über genau diesen Präfix. Zwei Regeln
// hätten irgendwann eine Datei ergeben, die angelegt wird und nicht gefunden
// werden kann.
func FileName(id, title string) string {
	if s := Slug(title); s != "" && s != id {
		return id + "-" + s + ".md"
	}
	return id + ".md"
}

// Find sucht die Datei zu einer ID in dir. Der Dateiname trägt einen Slug, die
// ID ist der Präfix davor.
func Find(dir, id string) (*Task, error) {
	if _, err := os.ReadDir(dir); err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("task %s nicht gefunden (kein tasks-Verzeichnis)", id)
		}
		return nil, err
	}
	names := Paths(dir, id)
	switch len(names) {
	case 0:
		return nil, fmt.Errorf("task %s nicht gefunden", id)
	case 1:
		return Load(names[0])
	default:
		for i, n := range names {
			names[i] = filepath.Base(n)
		}
		return nil, fmt.Errorf("task %s ist mehrdeutig: %s", id, strings.Join(names, ", "))
	}
}
