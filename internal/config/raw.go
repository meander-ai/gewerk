package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Doc ist die Config als Dokument: die Datei, wie sie geschrieben wurde.
//
// `Load` ist dafür nicht brauchbar, und zwar genau dort, wo es darauf ankommt.
// Es lehnt unbekannte Felder ab (`DisallowUnknownFields`) und ergänzt
// Vorgabewerte beim Prüfen — eine Config einer älteren Version fällt damit
// durch, bevor ein Migrationsschritt sie anfassen könnte, und eine fehlende
// `version` sieht hinterher aus wie die aktuelle.
//
// Ein Dokument kennt deshalb nur die Einträge der obersten Ebene und sonst
// nichts. Geschrieben wird über dieselbe Maschinerie wie in `write.go` (ADR
// 0015): was ein Schritt nicht anfasst, bleibt Zeichen für Zeichen stehen.
type Doc struct {
	path string
	root *node
}

// LoadDoc liest die Config eines Projekts als Dokument, ohne sie zu prüfen.
func LoadDoc(root string) (*Doc, error) {
	path := Path(root)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("keine Config unter %s", path)
		}
		return nil, fmt.Errorf("config lesen: %w", err)
	}
	n, err := parseJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("config lesen (%s): %w", path, err)
	}
	if n.kind != 'o' {
		return nil, fmt.Errorf("config lesen (%s): die oberste Ebene ist kein Objekt", path)
	}
	n.markVerbatim()
	return &Doc{path: path, root: n}, nil
}

// Path ist der Ort der Datei.
func (d *Doc) Path() string { return d.path }

// Version liest den Eintrag `version`. Fehlt er, ist die Version 0 — eine
// Config, die nie eine getragen hat.
//
// Das ist der Unterschied zu `Load`, das eine fehlende Version als die
// aktuelle liest: für `migrate` ist "steht nicht drin" eine Angabe und nicht
// dasselbe wie "steht auf 1".
func (d *Doc) Version() int {
	m, ok := d.root.get(`"version"`)
	if !ok || m.kind != 's' {
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(m.scalar))
	if err != nil {
		return 0
	}
	return v
}

// SetVersion schreibt die Version an ihren Platz.
func (d *Doc) SetVersion(v int) {
	d.root.set(`"version"`, &node{kind: 's', scalar: strconv.Itoa(v)})
}

// Has sagt, ob es einen Eintrag der obersten Ebene gibt.
func (d *Doc) Has(key string) bool {
	_, ok := d.root.get(`"` + key + `"`)
	return ok
}

// Rename gibt einem Eintrag der obersten Ebene einen neuen Namen und lässt
// seinen Wert unberührt. Der häufigste Handgriff einer Schemaänderung.
func (d *Doc) Rename(from, to string) bool {
	m, ok := d.root.get(`"` + from + `"`)
	if !ok {
		return false
	}
	d.root.remove(`"` + from + `"`)
	d.root.set(`"`+to+`"`, m)
	return true
}

// Remove nimmt einen Eintrag der obersten Ebene heraus.
func (d *Doc) Remove(key string) bool {
	if _, ok := d.root.get(`"` + key + `"`); !ok {
		return false
	}
	d.root.remove(`"` + key + `"`)
	return true
}

// Bytes ist das Dokument, wie es in die Datei käme.
func (d *Doc) Bytes() []byte { return []byte(renderRoot(d.root) + "\n") }

// Validate prüft das Ergebnis mit demselben Leser, der es später laden muss.
//
// Ohne diese Prüfung könnte ein Migrationsschritt eine Config hinterlassen,
// die das Programm nicht mehr öffnet — und §8 nennt eine nicht migrierbare
// Version "das Ende des Projekts".
func (d *Doc) Validate() error {
	var c Config
	dec := json.NewDecoder(bytes.NewReader(d.Bytes()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return err
	}
	return c.normalizeAndValidate()
}

// Save schreibt das Dokument über eine Nachbardatei zurück.
func (d *Doc) Save() error {
	tmp := d.path + ".tmp"
	if err := os.WriteFile(tmp, d.Bytes(), 0o644); err != nil {
		return fmt.Errorf("config schreiben: %w", err)
	}
	if err := os.Rename(tmp, d.path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("config schreiben: %w", err)
	}
	return nil
}

// get findet einen Eintrag.
func (n *node) get(key string) (*node, bool) {
	for _, m := range n.obj {
		if m.key == key {
			return m.val, true
		}
	}
	return nil, false
}
