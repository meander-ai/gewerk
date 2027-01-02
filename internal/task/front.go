package task

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Front ist das Frontmatter einer Task-Datei in der Schreibweise, in der es in
// der Datei steht.
//
// Es gibt es neben `Task`, weil `Save()` die Datei neu erzeugt: `yaml.Marshal`
// sortiert die Schlüssel einer Map, wirft Kommentare weg und rückt mit vier
// Leerzeichen ein. Für den `meta:`-Block ist das zu viel. §2, Invariante 1:
// "Nutzerdaten leben in einem separaten `meta:`-Block" — er gehört dem Nutzer,
// und ein Kommando, das ein Systemfeld anfasst, hat dort nichts umzusortieren.
//
// Dieselbe Begründung wie bei `internal/config/write.go` und ADR 0015: wer eine
// Datei ändert, nach deren Inhalt nicht gefragt wurde, ändert genau die Zeile,
// um die es geht.
//
// Deshalb ist dies kein YAML-Baum, sondern eine Liste von Zeilen mit einem
// Zeiger darauf, welche Zeile welchen Schlüssel der obersten Ebene trägt. Alles
// andere wird durchgereicht, Byte für Byte.
type Front struct {
	items []fitem
}

// fitem ist entweder ein Schlüssel der obersten Ebene samt seinen Folgezeilen
// oder eine Zeile ohne Schlüssel (Kommentar, Leerzeile).
type fitem struct {
	key   string
	lines []string
}

// keyLine erkennt einen Schlüssel der obersten Ebene: Spalte 0, keine
// Einrückung. YAML erlaubt mehr als das als Schlüssel; was `Load` akzeptiert,
// ist aber durch `UnmarshalYAML` auf eine kurze Liste von Systemfeldern
// begrenzt, und `meta` ist der einzige Block darunter.
var keyLine = regexp.MustCompile(`^([A-Za-z_$][A-Za-z0-9_$.-]*):(\s.*)?$`)

// Canonical ist die Reihenfolge der Systemfelder. Ein Feld, das ein Schritt
// ergänzt, kommt an seinen Platz und nicht ans Ende.
//
// Zugleich die Liste der Felder, die das Framework besitzt (§2, Invariante 1).
// Eine Quelle für beides, weil sonst `UnmarshalYAML` ein Feld ablehnte, das
// `task import` für ein Systemfeld hält — oder umgekehrt eines unter `meta:`
// schöbe, das der Vertrag selbst führt.
var Canonical = []string{"id", "title", "state", "assignee", "kb", "grant", "tools", "model", "retries", "schema", "meta"}

// IsSystemField sagt, ob ein Feld der obersten Ebene dem Framework gehört.
func IsSystemField(key string) bool { return index(Canonical, key) >= 0 }

// ParseFront liest Frontmatter und Body einer Task-Datei, ohne YAML zu
// deuten.
func ParseFront(raw string) (*Front, string, error) {
	front, body, err := split(raw)
	if err != nil {
		return nil, "", err
	}
	f := &Front{}
	for _, ln := range strings.Split(front, "\n") {
		m := keyLine.FindStringSubmatch(strings.TrimRight(ln, "\r"))
		if m == nil {
			f.append(ln)
			continue
		}
		f.items = append(f.items, fitem{key: m[1], lines: []string{ln}})
	}
	return f, body, nil
}

// append hängt eine Zeile ohne eigenen Schlüssel an.
//
// Eingerückte Zeilen gehören zum Feld darüber — das ist sein Wert. Ein
// Kommentar oder eine Leerzeile in Spalte 0 gehört keinem: ein Kommentar steht
// über dem, was er erklärt, und bleibt deshalb eine Zeile für sich. Sonst
// schöbe ein eingefügtes Feld sich zwischen den Kommentar und sein Feld.
func (f *Front) append(ln string) {
	bare := strings.TrimRight(ln, "\r")
	if trimmed := strings.TrimLeft(bare, " \t"); trimmed == "" || len(trimmed) == len(bare) && strings.HasPrefix(trimmed, "#") {
		f.items = append(f.items, fitem{lines: []string{ln}})
		return
	}
	if n := len(f.items); n > 0 && f.items[n-1].key != "" {
		f.items[n-1].lines = append(f.items[n-1].lines, ln)
		return
	}
	f.items = append(f.items, fitem{lines: []string{ln}})
}

// LoadFront liest eine Datei als Frontmatter und Body.
func LoadFront(path string) (*Front, string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("task lesen: %w", err)
	}
	f, body, err := ParseFront(string(raw))
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return f, body, nil
}

// Has sagt, ob ein Feld im Frontmatter steht.
func (f *Front) Has(key string) bool {
	_, ok := f.find(key)
	return ok
}

// Keys nennt die Felder der obersten Ebene in Dateireihenfolge.
func (f *Front) Keys() []string {
	var out []string
	for _, it := range f.items {
		if it.key != "" {
			out = append(out, it.key)
		}
	}
	return out
}

// Value liefert den Wert, der auf derselben Zeile wie der Schlüssel steht.
//
// Für ein Feld, dessen Wert als Block darunter steht (`meta:`, eine Liste),
// ist er leer. Das genügt: gelesen werden hier Systemfelder mit Skalarwert —
// `state` und `schema` —, und ein Block an dieser Stelle wäre ohnehin ein
// Fehler, den `Load` meldet.
func (f *Front) Value(key string) (string, bool) {
	i, ok := f.find(key)
	if !ok {
		return "", false
	}
	_, val, _ := strings.Cut(f.items[i].lines[0], ":")
	return strings.TrimSpace(val), true
}

// Set schreibt einen Skalarwert. Das Feld behält seinen Platz; ein Feld, das
// es noch nicht gab, kommt an seine Stelle in Canonical.
//
// Ein vorhandener Blockwert wird dabei ersetzt, nicht ergänzt — ein Skalar hat
// keine Folgezeilen.
func (f *Front) Set(key string, v any) error {
	enc, err := EncodeScalar(v)
	if err != nil {
		return err
	}
	line := key + ": " + enc
	if i, ok := f.find(key); ok {
		f.items[i].lines = []string{line}
		return nil
	}
	f.insert(key, []string{line})
	return nil
}

// Rename gibt einem Feld einen neuen Namen und lässt seinen Wert, seine
// Folgezeilen und seinen Platz unberührt.
//
// Das ist der Handgriff, den eine Schemaänderung am häufigsten braucht. Der
// Platz bleibt mit Absicht: der Nutzer hat die Datei so geschrieben, und ein
// umbenanntes Feld ist kein neues.
func (f *Front) Rename(from, to string) bool {
	i, ok := f.find(from)
	if !ok {
		return false
	}
	_, val, _ := strings.Cut(f.items[i].lines[0], ":")
	f.items[i].key = to
	f.items[i].lines[0] = to + ":" + val
	return true
}

// MoveToMeta verschiebt ein Feld der obersten Ebene samt seinem Wert unter
// `meta:`.
//
// Der Handgriff, mit dem eine Karte aus einem fremden Board in den Vertrag
// kommt: §2, Invariante 1 lässt eigene Felder nur unter `meta:` zu, und eine
// Datei mit einem Feld daneben lädt überhaupt nicht. Verschoben wird der
// Wortlaut — Zeilenumbrüche, Listen, verschachtelte Zuordnungen und
// Kommentare bleiben, nur um die Einrückung des Blocks versetzt.
//
// Kommentarzeilen unmittelbar über dem Feld ziehen mit: ein Kommentar steht
// über dem, was er erklärt, und bliebe sonst über etwas anderem stehen.
func (f *Front) MoveToMeta(key string) error {
	if key == metaKey {
		return fmt.Errorf("`meta` ist selbst das Ziel")
	}
	if !f.Has(key) {
		return fmt.Errorf("%s steht nicht im Frontmatter", key)
	}
	indent, err := f.metaIndent()
	if err != nil {
		return err
	}
	// Den Zielblock vor allem anderen anlegen: er verschiebt die Indizes,
	// und ein Index, der vor dem Einfügen ermittelt wurde, zeigt danach auf
	// die falsche Zeile. Angehängt und nicht einsortiert — `meta` steht in
	// Canonical zuletzt, und was hier noch dahinter liegt, sind die
	// Fremdfelder, die gerade umziehen.
	if !f.Has(metaKey) {
		f.items = append(f.items, fitem{key: metaKey, lines: []string{metaKey + ":"}})
	}
	mi, _ := f.find(metaKey)
	// Ein Feld, das es unter `meta:` schon gibt, wird nicht überschrieben.
	// Welcher der beiden Werte gilt, kann nur der Autor sagen.
	if f.metaHas(mi, indent, key) {
		return fmt.Errorf("`meta:` führt `%s` bereits", key)
	}
	i, _ := f.find(key)
	from := i
	for from > 0 && isBareComment(f.items[from-1]) {
		from--
	}
	moved := make([]string, 0, 4)
	for _, it := range f.items[from : i+1] {
		moved = append(moved, it.lines...)
	}
	for _, ln := range moved {
		if strings.TrimSpace(ln) == "" {
			f.items[mi].lines = append(f.items[mi].lines, ln)
			continue
		}
		f.items[mi].lines = append(f.items[mi].lines, indent+ln)
	}
	f.items = append(f.items[:from], f.items[i+1:]...)
	return nil
}

const metaKey = "meta"

// metaIndent ist die Einrückung, mit der die Felder unter `meta:` stehen.
//
// Nicht fest zwei Leerzeichen: YAML verlangt, dass alle Felder einer Zuordnung
// gleich weit eingerückt sind. Wer seinen Block mit vier Leerzeichen
// geschrieben hat, bekäme von einer festen Zwei eine Datei, die nicht mehr
// lädt — und das ist der Fehler, den dieses Kommando beseitigen soll.
func (f *Front) metaIndent() (string, error) {
	i, ok := f.find(metaKey)
	if !ok {
		return "  ", nil
	}
	if v, _ := f.Value(metaKey); v != "" {
		return "", fmt.Errorf("`meta:` trägt einen Wert (%s) und keine Zuordnung", v)
	}
	for _, ln := range f.items[i].lines[1:] {
		trimmed := strings.TrimLeft(ln, " \t")
		if trimmed == "" {
			continue
		}
		return ln[:len(ln)-len(trimmed)], nil
	}
	// `meta:` steht da, aber leer.
	return "  ", nil
}

// metaHas sagt, ob unter `meta:` schon ein Feld dieses Namens steht.
func (f *Front) metaHas(mi int, indent, key string) bool {
	for _, ln := range f.items[mi].lines[1:] {
		rest, ok := cutPrefix(strings.TrimRight(ln, "\r"), indent)
		if !ok {
			continue
		}
		if name, _, found := strings.Cut(rest, ":"); found && name == key {
			return true
		}
	}
	return false
}

func cutPrefix(s, prefix string) (string, bool) {
	if !strings.HasPrefix(s, prefix) {
		return s, false
	}
	return s[len(prefix):], true
}

// isBareComment gilt für eine Kommentarzeile in Spalte 0.
func isBareComment(it fitem) bool {
	if it.key != "" || len(it.lines) != 1 {
		return false
	}
	return strings.HasPrefix(strings.TrimRight(it.lines[0], "\r"), "#")
}

// Foreign nennt die Felder der obersten Ebene, die das Framework nicht kennt.
func (f *Front) Foreign() []string {
	var out []string
	for _, it := range f.items {
		if it.key != "" && !IsSystemField(it.key) {
			out = append(out, it.key)
		}
	}
	return out
}

// Remove nimmt ein Feld samt seinen Folgezeilen heraus.
func (f *Front) Remove(key string) bool {
	i, ok := f.find(key)
	if !ok {
		return false
	}
	f.items = append(f.items[:i], f.items[i+1:]...)
	return true
}

func (f *Front) find(key string) (int, bool) {
	for i, it := range f.items {
		if it.key == key {
			return i, true
		}
	}
	return 0, false
}

// insert setzt ein neues Feld an seine Stelle in Canonical.
//
// Kommentarzeilen unmittelbar vor dem Feld, vor dem eingefügt wird, bleiben
// bei diesem Feld: ein Kommentar steht über dem, was er erklärt.
func (f *Front) insert(key string, lines []string) {
	at := len(f.items)
	if rank := index(Canonical, key); rank >= 0 {
		for i, it := range f.items {
			if it.key == "" {
				continue
			}
			if r := index(Canonical, it.key); r < 0 || r > rank {
				at = i
				for at > 0 && f.items[at-1].key == "" {
					at--
				}
				break
			}
		}
	}
	f.items = append(f.items, fitem{})
	copy(f.items[at+1:], f.items[at:])
	f.items[at] = fitem{key: key, lines: lines}
}

func index(list []string, key string) int {
	for i, k := range list {
		if k == key {
			return i
		}
	}
	return -1
}

// String ist das Frontmatter ohne die Begrenzer.
func (f *Front) String() string {
	var lines []string
	for _, it := range f.items {
		lines = append(lines, it.lines...)
	}
	return strings.Join(lines, "\n")
}

// Document setzt Frontmatter und Body zur Datei zusammen.
func (f *Front) Document(body string) string {
	if body != "" && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return delim + "\n" + f.String() + "\n" + delim + "\n" + body
}

// Validate prüft das Frontmatter gegen Invariante 1: Systemfelder gehören dem
// Framework, alles andere unter `meta:`.
//
// Geprüft wird der Text, nicht die Datei — ein Schritt, der etwas kaputt
// macht, soll das sagen, bevor geschrieben wird.
func (f *Front) Validate() error {
	var t Task
	if err := yaml.Unmarshal([]byte(f.String()), &t); err != nil {
		return err
	}
	if t.ID == "" {
		return fmt.Errorf("frontmatter ohne `id`")
	}
	return nil
}

// WriteFront schreibt Frontmatter und Body über eine Nachbardatei zurück.
//
// Wie `config.Save`: ein abgebrochener Schreibvorgang darf keine halbe Datei
// hinterlassen. Bei einer Task-Datei steht sonst die Prosa auf dem Spiel, und
// die ist das einzige im System, was nicht aus dem Log wiederherstellbar ist.
func WriteFront(path string, f *Front, body string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(f.Document(body)), 0o644); err != nil {
		return fmt.Errorf("task schreiben: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("task schreiben: %w", err)
	}
	return nil
}

// EncodeScalar schreibt einen Wert so, wie YAML ihn liest. Nötig für die
// Anführungszeichen: `id: 104` wäre eine Zahl, `id: "104"` ist die Kennung.
func EncodeScalar(v any) (string, error) {
	raw, err := yaml.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("wert serialisieren: %w", err)
	}
	s := strings.TrimRight(string(raw), "\n")
	if strings.Contains(s, "\n") {
		return "", fmt.Errorf("%v ist kein Skalar", v)
	}
	return s, nil
}
