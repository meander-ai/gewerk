// Package scope löst Berechtigungen auf.
//
// HANDOVER.md §2, Invariante 5: "Berechtigungen verengen sich nur. Auflösung
// ist eine Schnittmenge, kommutativ, ohne Spezifitätsregeln. Keine Ebene kann
// etwas zurückholen."
//
// Der Satz "ohne Spezifitätsregeln" bestimmt die ganze Bauform. Eine Achse,
// die nichts sagt, darf nicht anders behandelt werden als eine, die etwas
// sagt — sonst hinge das Ergebnis daran, *ob* eine Ebene gesprochen hat, und
// genau das ist eine Spezifitätsregel. Deshalb ist der Nullwert von Set das
// Universum, und Intersect ist eine Faltung ohne eine einzige
// Fallunterscheidung.
//
// §4.6 trennt außerdem scharf zwischen zwei Mechanismen, die nie derselbe
// sein dürfen:
//
//	scope — Relevanz, Kontextkuration.  Schnittmenge, verengt.
//	deny  — echte Sicherheitsgrenze.    Vereinigung, überstimmt alles.
//
// Deshalb sind es hier zwei Typen, Set und Deny, und nicht zwei Aufrufe
// desselben.
package scope

import (
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// Pattern ist ein Pfadmuster mit seiner Herkunft.
//
// Die Herkunft wird mitgeführt, weil §5.3 sie verlangt: "berechnetes Ergebnis
// plus jede Regel, die mitgesprochen hat, mit Verwerfungsgrund". Ohne sie
// ließe sich nicht sagen, *warum* eine Datei im Kontext liegt.
type Pattern struct {
	Glob   string
	Source string
}

func (p Pattern) key() string { return p.Glob + "\x00" + p.Source }

// Match sagt, ob das Muster auf einen Pfad passt. Pfade sind immer relativ zur
// Projektwurzel und mit Schrägstrichen geschrieben.
func (p Pattern) Match(path string) bool {
	ok, err := doublestar.Match(p.Glob, path)
	// Ein fehlerhaftes Muster passt auf nichts. Es wird beim Laden der Config
	// abgelehnt; hier still zu scheitern ist die sichere Richtung.
	return err == nil && ok
}

// Set ist eine Menge von Pfaden, dargestellt als Konjunktion von Musterlisten:
// ein Pfad gehört dazu, wenn er in *jeder* Liste auf mindestens ein Muster
// passt.
//
// Diese Darstellung ist gewählt, weil sich die Schnittmenge zweier Globmengen
// nicht wieder als Globmenge schreiben lässt — wohl aber die Frage nach der
// Zugehörigkeit eines konkreten Pfades. Genau die wird gebraucht.
//
// Der Nullwert (keine Terme) ist das Universum: keine Bedingung, alle Pfade
// gehören dazu. Damit ist Universe das neutrale Element von Intersect.
type Set struct {
	terms [][]Pattern
}

// Universe ist die Menge aller Pfade — der Nullwert.
func Universe() Set { return Set{} }

// Empty ist die leere Menge: ein Term ohne Muster, auf den nichts passt.
//
// Unterscheidet sich absichtlich von Universe. §4.6 nennt als Standard für
// scope "eng": eine Rolle, die nichts gewährt, gewährt nichts. Welche Achse
// welchen Standard hat, entscheidet der Aufrufer beim Bau — nicht der
// Operator.
func Empty() Set { return Set{terms: [][]Pattern{{}}} }

// Of baut eine Menge aus einer Alternativenliste: ein Pfad gehört dazu, wenn
// er auf mindestens eines der Muster passt.
func Of(patterns ...Pattern) Set {
	return Set{terms: [][]Pattern{canonTerm(patterns)}}
}

// Intersect faltet beliebig viele Mengen zur Schnittmenge.
//
// Die Faltung enthält bewusst keine Fallunterscheidung: kein "wenn diese
// Menge leer ist", kein "wenn diese Achse etwas gesagt hat". Sie hängt die
// Terme aneinander und bringt sie in eine kanonische Reihenfolge. Damit ist
// das Ergebnis nicht nur bedeutungsgleich, sondern für jede Permutation der
// Argumente byte-gleich — was die Kommutativität testbar macht, statt sie nur
// zu behaupten.
func Intersect(sets ...Set) Set {
	var terms [][]Pattern
	for _, s := range sets {
		terms = append(terms, s.terms...)
	}
	return Set{terms: canonTerms(terms)}
}

// Contains sagt, ob ein Pfad in der Menge liegt.
func (s Set) Contains(path string) bool {
	for _, term := range s.terms {
		if !matchAny(term, path) {
			return false
		}
	}
	return true
}

// Why liefert je Term das Muster, das den Pfad hineingelassen hat — die
// Herkunftskette für `context --explain`. Liegt der Pfad nicht in der Menge,
// ist das Ergebnis leer.
func (s Set) Why(path string) []Pattern {
	out := make([]Pattern, 0, len(s.terms))
	for _, term := range s.terms {
		p, ok := firstMatch(term, path)
		if !ok {
			return nil
		}
		out = append(out, p)
	}
	return out
}

// IsUniverse sagt, ob die Menge alle Pfade enthält.
func (s Set) IsUniverse() bool { return len(s.terms) == 0 }

// IsEmpty sagt, ob die Menge nachweislich leer ist, weil ein Term keine
// Muster hat. Eine Menge kann auch ohne das leer sein (zwei Terme, die sich
// ausschließen); das festzustellen hieße, Globs zu schneiden, und wird nicht
// gebraucht.
func (s Set) IsEmpty() bool {
	for _, term := range s.terms {
		if len(term) == 0 {
			return true
		}
	}
	return false
}

func matchAny(term []Pattern, path string) bool {
	_, ok := firstMatch(term, path)
	return ok
}

func firstMatch(term []Pattern, path string) (Pattern, bool) {
	for _, p := range term {
		if p.Match(path) {
			return p, true
		}
	}
	return Pattern{}, false
}

// canonTerm sortiert und entdoppelt eine Alternativenliste. Die Reihenfolge
// innerhalb eines Terms ist bedeutungslos (es ist ein Oder), also darf sie
// normiert werden.
func canonTerm(ps []Pattern) []Pattern {
	out := append([]Pattern(nil), ps...)
	sort.Slice(out, func(i, j int) bool { return out[i].key() < out[j].key() })
	seen := map[string]bool{}
	k := 0
	for _, p := range out {
		if !seen[p.key()] {
			seen[p.key()] = true
			out[k] = p
			k++
		}
	}
	return out[:k]
}

// canonTerms bringt die Terme selbst in eine feste Reihenfolge und entdoppelt
// sie. Auch hier ist die Reihenfolge bedeutungslos (es ist ein Und).
func canonTerms(terms [][]Pattern) [][]Pattern {
	out := make([][]Pattern, 0, len(terms))
	seen := map[string]bool{}
	for _, t := range terms {
		ct := canonTerm(t)
		key := termKey(ct)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, ct)
	}
	sort.Slice(out, func(i, j int) bool { return termKey(out[i]) < termKey(out[j]) })
	if len(out) == 0 {
		return nil
	}
	return out
}

func termKey(t []Pattern) string {
	var b strings.Builder
	for _, p := range t {
		b.WriteString(p.key())
		b.WriteByte('\x01')
	}
	return b.String()
}

// Deny ist die Sicherheitsgrenze — der andere Mechanismus.
//
// §4.6: deny ist "projektweit", "nur zentral änderbar" und "überstimmt alles".
// Deshalb ist es eine *Vereinigung*: jede Ebene kann verbieten, keine kann ein
// Verbot zurücknehmen. Ein Set kann das nicht leisten, und beide über
// denselben Typ laufen zu lassen wäre genau der Fehler, vor dem §4.6 warnt —
// dann lockerte jemand eine Regel wegen zu wenig Kontext und lockerte dabei
// versehentlich eine echte Grenze.
type Deny struct {
	patterns []Pattern
}

// NewDeny baut eine Verbotsliste.
func NewDeny(patterns ...Pattern) Deny { return Deny{patterns: canonTerm(patterns)} }

// Union fügt Verbote hinzu. Es gibt bewusst keine Gegenoperation.
func Union(denies ...Deny) Deny {
	var all []Pattern
	for _, d := range denies {
		all = append(all, d.patterns...)
	}
	return Deny{patterns: canonTerm(all)}
}

// Blocks sagt, ob ein Pfad verboten ist, und nennt das Muster.
func (d Deny) Blocks(path string) (Pattern, bool) { return firstMatch(d.patterns, path) }

// Access ist die aufgelöste Berechtigung einer Rolle in einem Zustand.
type Access struct {
	Read  Set
	Write Set
	Deny  Deny
}

// CanRead sagt, ob ein Pfad in den Kontext darf.
func (a Access) CanRead(path string) bool {
	if _, blocked := a.Deny.Blocks(path); blocked {
		return false
	}
	return a.Read.Contains(path)
}

// CanWrite sagt, ob ein Pfad beschrieben werden darf.
func (a Access) CanWrite(path string) bool {
	if _, blocked := a.Deny.Blocks(path); blocked {
		return false
	}
	return a.Write.Contains(path) && a.Read.Contains(path)
}
