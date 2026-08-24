package scope

import (
	"reflect"
	"strings"
	"testing"
)

func pat(glob, src string) Pattern { return Pattern{Glob: glob, Source: src} }

// probes sind die Pfade, an denen Mengengleichheit geprüft wird. Zwei Mengen
// gelten als bedeutungsgleich, wenn sie auf allen Proben dasselbe sagen.
var probes = []string{
	"docs/glossary/Token.md",
	"docs/adr/0001-runtime.md",
	"docs/ux/checkout.md",
	"brain/patterns/forms.md",
	"src/web/app.ts",
	"src/api/handler.go",
	"infra/terraform/main.tf",
	".env.local",
	"README.md",
}

func members(s Set) []string {
	var out []string
	for _, p := range probes {
		if s.Contains(p) {
			out = append(out, p)
		}
	}
	return out
}

// permute liefert alle Permutationen eines Index-Slices.
func permute(n int) [][]int {
	if n == 0 {
		return [][]int{{}}
	}
	var out [][]int
	for _, rest := range permute(n - 1) {
		for i := 0; i <= len(rest); i++ {
			p := make([]int, 0, n)
			p = append(p, rest[:i]...)
			p = append(p, n-1)
			p = append(p, rest[i:]...)
			out = append(out, p)
		}
	}
	return out
}

// axes bildet die drei Achsen aus §4.6 nach — Gewerk, Funktion, Zustand —
// und schließt zwei Achsen ein, die *nichts sagen*. Genau die sind der
// interessante Fall: eine abwesende Achse darf nicht anders wirken als eine
// anwesende, sonst wäre es eine Spezifitätsregel.
func axes() []Set {
	return []Set{
		Of(pat("docs/**", "gewerk.frontend"), pat("src/web/**", "gewerk.frontend")),
		Of(pat("docs/**", "funktion.dev"), pat("src/**", "funktion.dev")),
		Universe(), // Zustand sagt nichts
		Universe(), // Projekt sagt nichts
	}
}

// TestKommutativ ist die Eigenschaft, die Invariante 5 wörtlich fordert:
// "Auflösung ist eine Schnittmenge, kommutativ, ohne Spezifitätsregeln."
//
// Geprüft wird nicht nur Bedeutungsgleichheit, sondern Byte-Gleichheit der
// aufgelösten Menge. Wäre irgendwo im Operator ein "wenn diese Achse etwas
// gesagt hat", fiele es hier auf.
func TestKommutativ(t *testing.T) {
	a := axes()
	want := Intersect(a...)
	for _, perm := range permute(len(a)) {
		mixed := make([]Set, len(perm))
		for i, idx := range perm {
			mixed[i] = a[idx]
		}
		got := Intersect(mixed...)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Reihenfolge %v ergibt eine andere Menge:\n  %v\n  %v",
				perm, members(got), members(want))
		}
	}
}

// TestUniversumIstNeutral: eine Achse, die nichts sagt, verändert nichts.
// Das ist der Grund, warum der Nullwert das Universum ist und nicht die leere
// Menge.
func TestUniversumIstNeutral(t *testing.T) {
	a := Of(pat("docs/**", "s"))
	for _, got := range []Set{
		Intersect(a, Universe()),
		Intersect(Universe(), a),
		Intersect(Universe(), a, Universe()),
	} {
		if !reflect.DeepEqual(got, Intersect(a)) {
			t.Fatalf("Universe hat die Menge verändert: %v", members(got))
		}
	}
	if !Universe().Contains("beliebig/pfad.md") {
		t.Fatal("Universe enthält nicht alles")
	}
	if !Intersect().IsUniverse() {
		t.Fatal("Intersect() ohne Argumente ist nicht das Universum")
	}
}

// TestAssoziativ: Klammerung ist gleichgültig.
func TestAssoziativ(t *testing.T) {
	a := Of(pat("docs/**", "a"))
	b := Of(pat("docs/adr/**", "b"), pat("src/**", "b"))
	c := Of(pat("docs/adr/**", "c"), pat("brain/**", "c"))
	if !reflect.DeepEqual(Intersect(Intersect(a, b), c), Intersect(a, b, c)) {
		t.Fatal("linke Klammerung weicht ab")
	}
	if !reflect.DeepEqual(Intersect(a, Intersect(b, c)), Intersect(a, b, c)) {
		t.Fatal("rechte Klammerung weicht ab")
	}
}

// TestVerengtNur ist die andere Hälfte von Invariante 5: "Keine Ebene kann
// etwas zurückholen." Eine hinzugefügte Achse darf nie einen Pfad hinzufügen.
func TestVerengtNur(t *testing.T) {
	base := Of(pat("docs/**", "a"))
	additions := []Set{
		Universe(),
		Empty(),
		Of(pat("docs/adr/**", "b")),
		Of(pat("brain/**", "c")),
		Of(pat("**", "d")),
	}
	for _, add := range additions {
		got := Intersect(base, add)
		for _, p := range probes {
			if got.Contains(p) && !base.Contains(p) {
				t.Fatalf("Pfad %q wurde durch eine weitere Achse hinzugefügt", p)
			}
		}
	}
}

// TestLeereMengeSchluckt: wer nichts gewährt, gewährt nichts — und keine
// andere Achse kann das aufheben.
func TestLeereMengeSchluckt(t *testing.T) {
	got := Intersect(Of(pat("**", "weit")), Empty(), Universe())
	for _, p := range probes {
		if got.Contains(p) {
			t.Fatalf("Pfad %q trotz leerer Achse enthalten", p)
		}
	}
	if !got.IsEmpty() {
		t.Fatal("IsEmpty erkennt die leere Menge nicht")
	}
}

// TestSchnittmengeWirktWirklich prüft die Bedeutung, nicht nur die Form.
func TestSchnittmenge(t *testing.T) {
	frontend := Of(pat("docs/**", "gewerk.frontend"), pat("src/web/**", "gewerk.frontend"))
	dev := Of(pat("docs/adr/**", "funktion.dev"), pat("src/**", "funktion.dev"))
	got := strings.Join(members(Intersect(frontend, dev)), " ")
	want := "docs/adr/0001-runtime.md src/web/app.ts"
	if got != want {
		t.Fatalf("Schnittmenge = %q\n  erwartet   %q", got, want)
	}
}

// TestWhy liefert die Herkunftskette, die §5.3 für --explain verlangt.
func TestWhy(t *testing.T) {
	s := Intersect(
		Of(pat("docs/**", "gewerk.frontend")),
		Of(pat("docs/ux/**", "funktion.dev"), pat("docs/adr/**", "funktion.dev")),
	)
	why := s.Why("docs/ux/checkout.md")
	if len(why) != 2 {
		t.Fatalf("Why = %+v, erwartet zwei Glieder", why)
	}
	var srcs []string
	for _, p := range why {
		srcs = append(srcs, p.Source)
	}
	if strings.Join(srcs, ",") != "gewerk.frontend,funktion.dev" {
		t.Fatalf("Herkunft = %v", srcs)
	}
	if why := s.Why("brain/x.md"); why != nil {
		t.Fatalf("Why für einen nicht enthaltenen Pfad = %+v, erwartet nil", why)
	}
}

// --- deny: der andere Mechanismus ---

// TestDenyUeberstimmt: §4.6 "Bei Konflikt: überstimmt alles".
func TestDenyUeberstimmt(t *testing.T) {
	a := Access{
		Read:  Of(pat("**", "alles")),
		Write: Of(pat("**", "alles")),
		Deny:  NewDeny(pat("**/.env*", "projekt")),
	}
	if !a.CanRead("README.md") {
		t.Fatal("README ist gesperrt")
	}
	if a.CanRead(".env.local") {
		t.Fatal("deny hat den Lesezugriff nicht überstimmt")
	}
	if a.CanWrite(".env.local") {
		t.Fatal("deny hat den Schreibzugriff nicht überstimmt")
	}
}

// TestDenyWaechstNur: eine Ebene kann verbieten, keine kann zurücknehmen.
func TestDenyWaechstNur(t *testing.T) {
	projekt := NewDeny(pat(".gewerk/events/**", "projekt"))
	rolle := NewDeny(pat("infra/**", "role.frontend-dev"))
	both := Union(projekt, rolle)
	for _, p := range []string{".gewerk/events/2026-08.jsonl", "infra/terraform/main.tf"} {
		if _, blocked := both.Blocks(p); !blocked {
			t.Fatalf("%q ist nach der Vereinigung nicht gesperrt", p)
		}
	}
	// Reihenfolge ändert nichts.
	if !reflect.DeepEqual(Union(projekt, rolle), Union(rolle, projekt)) {
		t.Fatal("Union ist nicht kommutativ")
	}
}

// TestDenyNenntDasMuster: für --explain muss ablesbar sein, welches Verbot
// gegriffen hat — "deny: role.frontend-dev" in §5.3.
func TestDenyNenntDasMuster(t *testing.T) {
	d := NewDeny(pat("**/.env*", "role.frontend-dev"))
	p, blocked := d.Blocks(".env.local")
	if !blocked {
		t.Fatal("nicht gesperrt")
	}
	if p.Source != "role.frontend-dev" {
		t.Fatalf("Herkunft = %q", p.Source)
	}
}

// TestSchreibenSetztLesenVoraus: ein Pfad, der nicht gelesen werden darf,
// darf auch nicht beschrieben werden.
func TestSchreibenSetztLesenVoraus(t *testing.T) {
	a := Access{
		Read:  Of(pat("src/web/**", "s")),
		Write: Of(pat("src/**", "s")),
	}
	if a.CanWrite("src/api/handler.go") {
		t.Fatal("Schreibrecht ohne Leserecht gewährt")
	}
	if !a.CanWrite("src/web/app.ts") {
		t.Fatal("Schreibrecht fehlt, wo beides gilt")
	}
}
