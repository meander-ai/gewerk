package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

// width ist die Spalte, bis zu der ein Wert auf seiner Zeile bleiben darf.
// Die längste Zeile der ausgelieferten Vorlage misst 71 Zeichen.
const width = 80

// Save schreibt die genannten Einträge zurück nach `.gewerk/config.json`.
//
// `keys` ist Absicht und keine Bequemlichkeit: ein Kommando, das Rollen ändert,
// soll `board` nicht anfassen können, auch nicht versehentlich. Was nicht
// genannt ist, bleibt Zeichen für Zeichen stehen.
//
// Geschrieben wird über eine Nachbardatei und `rename` — ein abgebrochener
// Schreibvorgang darf keine halbe Config hinterlassen, sonst lädt das Projekt
// hinterher überhaupt nicht mehr.
func (c *Config) Save(root string, keys ...string) error {
	path := Path(root)
	raw, err := c.marshalOnto(path, keys)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return fmt.Errorf("config schreiben: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("config schreiben: %w", err)
	}
	return nil
}

// Marshal serialisiert die Config in der Schreibweise der Vorlage.
//
// `json.MarshalIndent` täte es inhaltlich auch, bricht aber jede Liste auf eine
// Zeile pro Eintrag um: aus sechs Spalten in einer Zeile werden acht Zeilen, aus
// sieben Übergängen dreißig, aus einem Rollenblock das Dreifache. Die Config ist
// eine Datei, die Menschen im Editor pflegen (ADR 0002) — sie soll nach einem
// `board add` aussehen wie vorher, nur mit der neuen Spalte.
//
// Der Preis ist der Formatierer unten. Er ist die Umkehrung von `Load` und wird
// von einem Test darauf festgenagelt: die ausgelieferte Vorlage muss ihn
// byteweise unverändert durchlaufen.
func (c *Config) Marshal() ([]byte, error) {
	out := *c
	out.Board = c.writableBoard()

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// Dieselbe Begründung wie in der CLI: die Config wird nicht in HTML
	// eingebettet, und `>` ist für niemanden lesbarer als `>`.
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		return nil, fmt.Errorf("config serialisieren: %w", err)
	}
	n, err := parseJSON(buf.Bytes())
	if err != nil {
		return nil, err
	}
	return []byte(renderRoot(n) + "\n"), nil
}

// marshalOnto schreibt die Config über die vorhandene Datei, ohne mehr zu
// berühren als nötig.
//
// `Marshal` allein reichte nicht: es serialisiert die Struktur, und damit
// bekämen `roles`, `scopes` und `runners` die Reihenfolge der Go-Felder und die
// sortierte Reihenfolge der Map-Schlüssel. Wer sein Team in der Reihenfolge
// aufgeschrieben hat, in der es arbeitet, fände es nach einem `board add`
// alphabetisch sortiert wieder — eine Änderung an einer Stelle, nach der nie
// gefragt wurde.
//
// Deshalb wird die vorhandene Datei gelesen und in ihr werden genau zwei
// Einträge ersetzt: `board` und `transitions`. Alles andere behält seinen Platz.
// Ist die Datei nicht lesbar, bleibt die vollständige Form als Rückfall.
func (c *Config) marshalOnto(path string, keys []string) ([]byte, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf("config schreiben: kein Eintrag genannt")
	}
	prev, err := os.ReadFile(path)
	if err != nil {
		return c.Marshal()
	}
	root, err := parseJSON(prev)
	if err != nil || root.kind != 'o' {
		return c.Marshal()
	}
	root.markVerbatim()

	for _, key := range keys {
		val, empty, err := c.member(key)
		if err != nil {
			return nil, err
		}
		if empty {
			// Die letzte Rolle entfernt heißt: `roles` gehört aus der Datei,
			// nicht als leere Klammer stehengelassen.
			root.remove(`"` + key + `"`)
			continue
		}
		n, err := toNode(val)
		if err != nil {
			return nil, err
		}
		root.set(`"`+key+`"`, n)
	}
	return []byte(renderRoot(root) + "\n"), nil
}

// member liefert den Wert eines Eintrags und sagt, ob er leer ist.
func (c *Config) member(key string) (any, bool, error) {
	switch key {
	case "board":
		return c.writableBoard(), false, nil
	case "transitions":
		return c.Transitions, len(c.Transitions) == 0, nil
	case "deny":
		return c.Deny, len(c.Deny) == 0, nil
	case "scopes":
		return c.Scopes, len(c.Scopes) == 0, nil
	case "bundles":
		return c.Bundles, len(c.Bundles) == 0, nil
	case "states":
		return c.States, len(c.States) == 0, nil
	case "roles":
		return c.Roles, len(c.Roles) == 0, nil
	case "runners":
		return c.Runners, len(c.Runners) == 0, nil
	case "routers":
		return c.Routers, len(c.Routers) == 0, nil
	case "toolsets":
		return c.Toolsets, len(c.Toolsets) == 0, nil
	}
	return nil, false, fmt.Errorf("config schreiben: %q ist kein Eintrag der Config", key)
}

// canonical ist die Reihenfolge der Einträge, wie die Config sie deklariert.
// Ein Eintrag, den es in der Datei noch nicht gab, kommt an seinen Platz und
// nicht ans Ende — sonst wanderte `bundles` hinter `roles`, bloß weil es
// später entstanden ist.
var canonical = []string{
	`"$schema"`, `"version"`, `"board"`, `"transitions"`, `"deny"`, `"scopes"`,
	`"bundles"`, `"states"`, `"toolsets"`, `"roles"`, `"gewerke"`, `"runners"`, `"routers"`,
}

// set ersetzt einen Eintrag an seinem Platz oder fügt ihn an seiner Stelle ein.
func (n *node) set(key string, val *node) {
	// Was ersetzt wird, wird neu gesetzt — der alte Wortlaut gilt nicht mehr.
	n.verbatim = false
	for i := range n.obj {
		if n.obj[i].key == key {
			n.obj[i].val = val
			return
		}
	}
	at := len(n.obj)
	if rank := indexOfKey(canonical, key); rank >= 0 {
		for i, m := range n.obj {
			if r := indexOfKey(canonical, m.key); r < 0 || r > rank {
				at = i
				break
			}
		}
	}
	n.obj = append(n.obj, member{})
	copy(n.obj[at+1:], n.obj[at:])
	n.obj[at] = member{key: key, val: val}
}

func indexOfKey(list []string, key string) int {
	for i, k := range list {
		if k == key {
			return i
		}
	}
	return -1
}

// remove nimmt einen Eintrag heraus, falls es ihn gibt.
func (n *node) remove(key string) {
	for i := range n.obj {
		if n.obj[i].key == key {
			n.verbatim = false
			n.obj = append(n.obj[:i], n.obj[i+1:]...)
			return
		}
	}
}

func toNode(v any) (*node, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("config serialisieren: %w", err)
	}
	return parseJSON(buf.Bytes())
}

// writableBoard ist das Board, wie es in die Datei gehört.
//
// Was der Nutzer weggelassen hat, bleibt weggelassen — §4.2 leitet Start und
// Ende ohne Angabe aus der Reihenfolge ab. Weicht die Angabe davon ab, muss sie
// stehen bleiben, sonst läse das nächste Laden etwas anderes.
func (c *Config) writableBoard() Board {
	b := c.Board
	if n := len(b.States); n > 0 {
		if !c.startWritten && b.Start == b.States[0] {
			b.Start = ""
		}
		if !c.endWritten && b.End == b.States[n-1] {
			b.End = ""
		}
	}
	return b
}

// node ist ein JSON-Wert in der Reihenfolge, in der er geschrieben wurde.
//
// Der Umweg über eine eigene Darstellung statt über `map[string]any` hat genau
// einen Grund: Go sortiert die Schlüssel einer Map beim Serialisieren. Die
// Felder der Config stünden danach alphabetisch, und aus einer Änderung an einer
// Spalte würde eine Umsortierung der ganzen Datei.
type node struct {
	kind   byte // 's' skalar, 'a' liste, 'o' objekt
	scalar string
	arr    []*node
	obj    []member

	// src ist der Wortlaut aus der vorhandenen Datei, verbatim wird gesetzt,
	// wenn er statt der formatierten Form geschrieben werden soll. Damit
	// bleibt ein Abschnitt, den das Kommando nicht anfasst, buchstäblich
	// unangetastet — auch dann, wenn seine Zeilen länger sind, als dieser
	// Formatierer sie schriebe. Der Nutzer hat sie so geschrieben.
	src      string
	verbatim bool
}

type member struct {
	key string
	val *node
}

func parseJSON(raw []byte) (*node, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return parseValue(dec, raw)
}

// markVerbatim erklärt einen ganzen Baum für unangetastet.
func (n *node) markVerbatim() {
	n.verbatim = n.src != ""
	for _, el := range n.arr {
		el.markVerbatim()
	}
	for _, m := range n.obj {
		m.val.markVerbatim()
	}
}

func parseValue(dec *json.Decoder, src []byte) (*node, error) {
	pre := dec.InputOffset()
	n, err := parseInner(dec, src)
	if err != nil {
		return nil, err
	}
	// Zwischen dem Ende des vorigen Tokens und dem Beginn dieses Wertes
	// stehen nur Trennzeichen; ein JSON-Wert fängt mit keinem davon an.
	n.src = strings.TrimLeft(string(src[pre:dec.InputOffset()]), " \t\r\n,:")
	return n, nil
}

func parseInner(dec *json.Decoder, src []byte) (*node, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		enc, err := encodeScalar(tok)
		if err != nil {
			return nil, err
		}
		return &node{kind: 's', scalar: enc}, nil
	}
	switch delim {
	case '{':
		n := &node{kind: 'o'}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return nil, err
			}
			val, err := parseValue(dec, src)
			if err != nil {
				return nil, err
			}
			enc, err := encodeScalar(key)
			if err != nil {
				return nil, err
			}
			n.obj = append(n.obj, member{key: enc, val: val})
		}
		_, err = dec.Token() // '}'
		return n, err
	case '[':
		n := &node{kind: 'a'}
		for dec.More() {
			val, err := parseValue(dec, src)
			if err != nil {
				return nil, err
			}
			n.arr = append(n.arr, val)
		}
		_, err = dec.Token() // ']'
		return n, err
	}
	return nil, fmt.Errorf("unerwartetes Zeichen %v", delim)
}

func encodeScalar(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", fmt.Errorf("config serialisieren: %w", err)
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

// renderRoot schreibt die ganze Datei.
//
// Zwei Stellen brechen immer um, auch wenn sie auf eine Zeile passten: die
// äußere Klammer und `board`. Das Board ist das erste, was man in dieser Datei
// liest; es gehört untereinander, egal wie kurz es gerade ist.
func renderRoot(n *node) string {
	return n.render("", 0, true, func(key string) bool { return key == `"board"` })
}

// render schreibt einen Wert. `used` ist die Spalte, in der er beginnt.
//
// expand erzwingt den Umbruch für diesen Wert; forceChild nennt die Schlüssel,
// deren Werte ihn erben. Der Zwang gilt jeweils eine Ebene tief — `board`
// bricht um, seine Spaltenliste nicht.
func (n *node) render(indent string, used int, expand bool, forceChild func(string) bool) string {
	if n.verbatim {
		return n.src
	}
	if !expand && n.flat() && used+utf8.RuneCountInString(n.compact()) <= width {
		return n.compact()
	}
	inner := indent + "  "
	switch n.kind {
	case 'a':
		if len(n.arr) == 0 {
			return "[]"
		}
		parts := make([]string, 0, len(n.arr))
		for _, el := range n.arr {
			parts = append(parts, inner+el.render(inner, utf8.RuneCountInString(inner), false, nil))
		}
		return "[\n" + strings.Join(parts, ",\n") + "\n" + indent + "]"
	case 'o':
		if len(n.obj) == 0 {
			return "{}"
		}
		parts := make([]string, 0, len(n.obj))
		for _, m := range n.obj {
			head := m.key + ": "
			parts = append(parts, inner+head+m.val.render(inner,
				utf8.RuneCountInString(inner+head), forceChild != nil && forceChild(m.key), nil))
		}
		return "{\n" + strings.Join(parts, ",\n") + "\n" + indent + "}"
	}
	return n.scalar
}

// compact ist die einzeilige Form.
func (n *node) compact() string {
	switch n.kind {
	case 'a':
		parts := make([]string, 0, len(n.arr))
		for _, el := range n.arr {
			parts = append(parts, el.compact())
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case 'o':
		if len(n.obj) == 0 {
			return "{}"
		}
		parts := make([]string, 0, len(n.obj))
		for _, m := range n.obj {
			parts = append(parts, m.key+": "+m.val.compact())
		}
		// Mit Innenabstand: so steht es in der Vorlage, und so unterscheidet
		// sich ein Übergang auf einen Blick von einer Liste.
		return "{ " + strings.Join(parts, ", ") + " }"
	}
	return n.scalar
}

// flat sagt, ob ein Wert überhaupt für eine Zeile in Frage kommt.
//
// Nicht die Länge entscheidet das allein: ein Objekt, das ein weiteres Objekt
// enthält, bricht immer um. Sonst schrumpfte ein handgeschriebener Rollen- oder
// Gate-Block beim ersten `board add` auf eine unlesbare Zeile — die Umkehrung
// des Fehlers, den dieser Formatierer vermeiden soll.
func (n *node) flat() bool {
	switch n.kind {
	case 'a':
		for _, el := range n.arr {
			if el.kind != 's' {
				return false
			}
		}
	case 'o':
		for _, m := range n.obj {
			if m.val.kind == 'o' || (m.val.kind == 'a' && !m.val.flat()) {
				return false
			}
		}
	}
	return true
}
