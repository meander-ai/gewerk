// Package ocel projiziert das Event-Log auf das OCEL-2.0-Modell und schreibt
// es in eines der Standardformate.
//
// HANDOVER.md §4.4 legt die Richtung fest:
//
//	Schreibpfad: eigenes JSONL (append-only, git-diffbar).
//	Lesepfad: Konverter als reine Projektion.
//	OCEL nicht als Schreibformat verwenden — JSON/XML sind Dokumente,
//	SQLite ist in Git nicht diffbar.
//
// Der Export ist also eine Einbahnstraße: aus dem Log heraus, nie hinein. Er
// erzeugt nichts, was nicht schon im Log steht, und wird verworfen und neu
// gebaut statt fortgeschrieben.
//
// Das Modell hier ist formatfrei. Die Serialisierung nach JSON oder SQLite
// sind zwei Sichten darauf — dasselbe Verhältnis wie zwischen render.Blocks
// und render.Markdown (ADR 0005).
package ocel

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/event"
)

// Epoch ist der Zeitstempel für Anfangswerte von Objektattributen.
//
// Die Spezifikation ist dabei ausdrücklich: "rows possessing the smallest
// feasible timestamp, specifically 1970-01-01 00:00 UTC — which equates to 0
// in Definition 2 — correspond to the initial values of all the attributes for
// a given object."
const Epoch = "1970-01-01T00:00:00.000Z"

// TimeLayout ist das Zeitformat des Exports (ISO 8601).
//
// Millisekunden, weil das Log sie führt: ohne sie wäre die Reihenfolge zweier
// Ereignisse in derselben Sekunde verloren — und genau daran hängt die Frage,
// in welcher Spalte eine Aufgabe bei einem Aufruf stand.
const TimeLayout = "2006-01-02T15:04:05.000Z"

// Attributtypen der Spezifikation: "Valid types are string, time, integer,
// float, and boolean."
const (
	TypeString  = "string"
	TypeTime    = "time"
	TypeInteger = "integer"
	TypeFloat   = "float"
	TypeBoolean = "boolean"
)

// AttrDef beschreibt ein Attribut eines Typs.
type AttrDef struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Type ist ein Ereignis- oder Objekttyp.
type Type struct {
	Name       string    `json:"name"`
	Attributes []AttrDef `json:"attributes"`
}

// Attr ist ein Attributwert eines Ereignisses.
type Attr struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

// ObjAttr ist ein Attributwert eines Objekts zu einem Zeitpunkt.
type ObjAttr struct {
	Name  string `json:"name"`
	Time  string `json:"time"`
	Value any    `json:"value"`
}

// Rel ist eine Beziehung zu einem Objekt.
type Rel struct {
	ObjectID  string `json:"objectId"`
	Qualifier string `json:"qualifier"`
}

// Event ist ein Ereignis im OCEL-Modell.
type Event struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Time          string `json:"time"`
	Attributes    []Attr `json:"attributes"`
	Relationships []Rel  `json:"relationships,omitempty"`
}

// Object ist ein Objekt samt seiner Attributgeschichte.
type Object struct {
	ID            string    `json:"id"`
	Type          string    `json:"type"`
	Attributes    []ObjAttr `json:"attributes"`
	Relationships []Rel     `json:"relationships,omitempty"`
}

// Log ist das projizierte OCEL-Modell.
type Log struct {
	ObjectTypes []Type   `json:"objectTypes"`
	EventTypes  []Type   `json:"eventTypes"`
	Objects     []Object `json:"objects"`
	Events      []Event  `json:"events"`

	// Skipped zählt Ereignisse ohne auswertbaren Zeitstempel. Sie werden
	// gezählt, nicht geraten.
	Skipped int `json:"-"`
}

// Objekttypen aus §4.4. Der Typ steckt im Präfix der Objekt-Kennung.
var objectPrefixes = []string{"task", "role", "run", "gate", "artifact", "context"}

type typeAttrs struct {
	kinds map[string]string
	order []string
}

func (t *typeAttrs) note(name string, v any) {
	k := kindOf(v)
	if cur, ok := t.kinds[name]; ok {
		t.kinds[name] = widen(cur, k)
		return
	}
	if t.kinds == nil {
		t.kinds = map[string]string{}
	}
	t.kinds[name] = k
	t.order = append(t.order, name)
}

func (t *typeAttrs) defs() []AttrDef {
	names := append([]string(nil), t.order...)
	sort.Strings(names)
	out := make([]AttrDef, 0, len(names))
	for _, n := range names {
		out = append(out, AttrDef{Name: n, Type: t.kinds[n]})
	}
	return out
}

type objectDraft struct {
	typ     string
	initial map[string]any
	history []ObjAttr
	// rels sind Beziehungen zu anderen Objekten (O2O).
	rels []Rel
}

// Project bildet das Log auf das OCEL-Modell ab. Reine Funktion.
func Project(evs []event.Event) *Log {
	log := &Log{}

	eventAttrs := map[string]*typeAttrs{}
	objectAttrs := map[string]*typeAttrs{}
	drafts := map[string]*objectDraft{}
	seenRel := map[string]bool{}

	for _, ev := range evs {
		at, ok := parseTime(ev.Time)
		if !ok {
			log.Skipped++
			continue
		}
		stamp := at.Format(TimeLayout)

		ea := eventAttrs[ev.Type]
		if ea == nil {
			ea = &typeAttrs{}
			eventAttrs[ev.Type] = ea
		}
		out := Event{ID: ev.ID, Type: ev.Type, Time: stamp}
		for _, k := range sortedAttrKeys(ev.Attrs) {
			v := scalar(ev.Attrs[k])
			ea.note(k, v)
			out.Attributes = append(out.Attributes, Attr{Name: k, Value: v})
		}

		for _, r := range ev.Rel {
			typ, ok := objectType(r.Object)
			if !ok {
				continue
			}
			if drafts[r.Object] == nil {
				drafts[r.Object] = &objectDraft{typ: typ, initial: map[string]any{}}
			}
			key := ev.ID + "\x00" + r.Object + "\x00" + r.Qualifier
			if seenRel[key] {
				continue
			}
			seenRel[key] = true
			out.Relationships = append(out.Relationships, Rel{ObjectID: r.Object, Qualifier: r.Qualifier})
		}
		log.Events = append(log.Events, out)

		recordHistory(drafts, objectAttrs, ev, stamp)
	}

	for _, id := range sortedDraftIDs(drafts) {
		d := drafts[id]
		oa := objectAttrs[d.typ]
		if oa == nil {
			oa = &typeAttrs{}
			objectAttrs[d.typ] = oa
		}
		obj := Object{ID: id, Type: d.typ}
		for _, k := range sortedAttrKeys(d.initial) {
			v := d.initial[k]
			oa.note(k, v)
			obj.Attributes = append(obj.Attributes, ObjAttr{Name: k, Time: Epoch, Value: v})
		}
		obj.Attributes = append(obj.Attributes, d.history...)
		obj.Relationships = d.rels
		log.Objects = append(log.Objects, obj)
	}

	log.EventTypes = typesOf(eventAttrs)
	log.ObjectTypes = typesOf(objectAttrs)
	return log
}

// recordHistory hält fest, wie sich Objektattribute über die Zeit ändern.
//
// Hier zahlt sich §4.4 aus: "Die Board-Spalte ist kein Objekt, sondern ein
// zeitveränderliches Attribut von task. Nur so ist auswertbar, welche Spalte
// beim Request aktiv war." Im Export wird daraus die Attributgeschichte des
// Objekts — und die Frage bleibt auch dort beantwortbar.
func recordHistory(drafts map[string]*objectDraft, attrs map[string]*typeAttrs, ev event.Event, at string) {
	subject := relObject(ev, "subject")
	if subject == "" {
		return
	}
	d := drafts[subject]
	if d == nil {
		return
	}
	set := func(kv map[string]any) {
		for _, k := range sortedAttrKeys(kv) {
			d.initial[k] = scalar(kv[k])
		}
	}
	change := func(name string, v any) {
		val := scalar(v)
		if val == nil {
			return
		}
		d.history = append(d.history, ObjAttr{Name: name, Time: at, Value: val})
		a := attrs[d.typ]
		if a == nil {
			a = &typeAttrs{}
			attrs[d.typ] = a
		}
		a.note(name, val)
	}

	switch ev.Type {
	case event.TypeTaskCreated:
		set(map[string]any{"title": ev.Attrs["title"], "state": ev.Attrs["state"]})
	case event.TypeTaskMoved:
		change("state", ev.Attrs["to"])
	case event.TypeRunStarted:
		set(map[string]any{
			"role": ev.Attrs["role"], "runner": ev.Attrs["runner"],
			"started_in": ev.Attrs["state"],
		})
		// Objekt-zu-Objekt: ein Lauf ist an seine Aufgabe gebunden, und zwar
		// dauerhaft — nicht nur im Augenblick des Starts. Genau dafür führt
		// §4.4 `run` und `task` als getrennte Objekttypen. Als reine
		// Ereignisbeziehung ginge verloren, dass die Bindung über den ganzen
		// Lauf gilt.
		for _, r := range ev.Rel {
			if r.Qualifier == "works_on" {
				d.rels = append(d.rels, Rel{ObjectID: r.Object, Qualifier: r.Qualifier})
			}
		}
	case event.TypeRunFinished:
		change("finished", at)
	}
}

func typesOf(m map[string]*typeAttrs) []Type {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]Type, 0, len(names))
	for _, n := range names {
		defs := m[n].defs()
		if defs == nil {
			defs = []AttrDef{}
		}
		out = append(out, Type{Name: n, Attributes: defs})
	}
	return out
}

func relObject(ev event.Event, qualifier string) string {
	for _, r := range ev.Rel {
		if r.Qualifier == qualifier {
			return r.Object
		}
	}
	return ""
}

func objectType(id string) (string, bool) {
	for _, p := range objectPrefixes {
		if strings.HasPrefix(id, p+"-") {
			return p, true
		}
	}
	if i := strings.Index(id, "-"); i > 0 {
		return id[:i], true
	}
	return "", false
}

func parseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

// scalar bringt einen Attributwert in eine Form, die ein Attribut aufnimmt.
// Was kein Skalar ist — etwa die Beweisliste eines Gates — wird als JSON
// abgelegt, statt es zu verlieren.
func scalar(v any) any {
	switch t := v.(type) {
	case nil, string, bool, int, int64, float64:
		return t
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(raw)
}

func kindOf(v any) string {
	switch v.(type) {
	case bool:
		return TypeBoolean
	case int, int64:
		return TypeInteger
	case float64:
		return TypeFloat
	}
	return TypeString
}

// widen bestimmt den Typ, der beide Werte fasst. Ein Attribut kann über die
// Ereignisse hinweg verschiedene Typen tragen; dann muss der Typ beides
// aufnehmen, sonst ginge einer der Werte verloren.
func widen(a, b string) string {
	if a == b {
		return a
	}
	if (a == TypeInteger && b == TypeFloat) || (a == TypeFloat && b == TypeInteger) {
		return TypeFloat
	}
	return TypeString
}

func sortedAttrKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if v == nil {
			continue
		}
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedDraftIDs(m map[string]*objectDraft) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
