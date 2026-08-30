package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tabelle ist ein Board als Routing-Tabelle: aus `doing` führen drei Kanten
// mit fallendem Anspruch, die letzte ohne Gate als Auffang.
const tabelle = `{
  "board": {"states": ["backlog", "doing", "blocked", "review", "done"]},
  "transitions": [
    {"from": "backlog", "to": "doing"},
    {"from": "doing", "to": "review", "gates": [{"name": "tests", "run": "test -f TESTS"}]},
    {"from": "doing", "to": "blocked", "gates": [{"name": "frage", "run": "test -f FRAGE"}]},
    {"from": "doing", "to": "done"},
    {"from": "blocked", "to": "doing"},
    {"from": "review", "to": "doing"},
    {"from": "review", "to": "done", "requireHuman": true}
  ]
}`

// inDoing legt eine Aufgabe an und stellt sie nach `doing`.
func inDoing(t *testing.T, cfg string) *Project {
	t.Helper()
	p := setup(t, cfg)
	if _, err := p.Create("1", "Test", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("1", "doing", "", Human()); err != nil {
		t.Fatal(err)
	}
	return p
}

func touch(t *testing.T, root, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestErsteOffeneKanteGewinnt ist die Aussage von Teil A: die Reihenfolge in
// `transitions` ist die Routing-Tabelle, erste passende Zeile gewinnt.
func TestErsteOffeneKanteGewinnt(t *testing.T) {
	p := inDoing(t, tabelle)

	// Nichts erfüllt: nur der Auffang ohne Gate bleibt.
	res, err := p.Advance("1", "", Human())
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "done" {
		t.Fatalf("ziel = %q, erwartet done (die Kante ohne Gate)", res.To)
	}
	if len(res.Route.Skipped) != 2 {
		t.Fatalf("verworfen = %+v, erwartet zwei", res.Route.Skipped)
	}
	if res.Route.By != "kanten-reihenfolge" {
		t.Fatalf("by = %q", res.Route.By)
	}

	// Jetzt die erste Zeile erfüllen — sie muss die späteren schlagen.
	p = inDoing(t, tabelle)
	touch(t, p.Root, "TESTS")
	touch(t, p.Root, "FRAGE")
	res, err = p.Advance("1", "", Human())
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "review" {
		t.Fatalf("ziel = %q, erwartet review", res.To)
	}
	if len(res.Route.Skipped) != 0 {
		t.Fatalf("es wurde etwas verworfen, obwohl die erste Zeile passte: %+v", res.Route.Skipped)
	}

	// Und die mittlere Zeile, wenn die erste zubleibt.
	p = inDoing(t, tabelle)
	touch(t, p.Root, "FRAGE")
	res, err = p.Advance("1", "", Human())
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "blocked" {
		t.Fatalf("ziel = %q, erwartet blocked", res.To)
	}
}

// TestKeineKanteOffenNenntJedenGrund: "kein Weg" allein ließe den Aufrufer
// raten, ob er etwas reparieren kann oder ob das Board klemmt.
func TestKeineKanteOffenNenntJedenGrund(t *testing.T) {
	cfg := strings.Replace(tabelle, `{"from": "doing", "to": "done"},`, "", 1)
	p := inDoing(t, cfg)

	_, err := p.Advance("1", "", Human())
	if err == nil {
		t.Fatal("ein Zug gelang, obwohl jede Kante zu war")
	}
	if got := code(t, err); got != CodeNoRoute {
		t.Fatalf("code = %s, erwartet %s", got, CodeNoRoute)
	}
	for _, want := range []string{"review", "tests", "blocked", "frage"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("die Meldung nennt %q nicht:\n%s", want, err)
		}
	}
}

// TestNacharbeitWaehltAdvanceNichtVonSelbst hält die Regel fest, ohne die
// `advance` in der ausgelieferten Vorlage aus `review` zurück nach `doing`
// liefe — bloß weil diese Kante in der Datei weiter oben steht.
func TestNacharbeitWaehltAdvanceNichtVonSelbst(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Test", Human()); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"ready", "doing", "review"} {
		if _, err := p.Move("1", to, "", Human()); err != nil {
			t.Fatal(err)
		}
	}
	// In der Vorlage steht `review -> doing` vor `review -> done`.
	res, err := p.Advance("1", "", Human())
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "done" {
		t.Fatalf("ziel = %q — die Rückwärtskante hat gewonnen", res.To)
	}
}

// TestAgentBekommtDenEchtenGrund: bleibt vorwärts nur ein Übergang, den ein
// Mensch auslösen muss, ist das keine kaputte Route, sondern das Ende der
// Zuständigkeit des Agenten.
func TestAgentBekommtDenEchtenGrund(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Test", Human()); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"ready", "doing", "review"} {
		if _, err := p.Move("1", to, "", Human()); err != nil {
			t.Fatal(err)
		}
	}
	_, err := p.Advance("1", "", Actor{Name: "dev", Role: "dev"})
	if err == nil {
		t.Fatal("der Agent kam durch requireHuman hindurch")
	}
	if got := code(t, err); got != CodeRequiresHuman {
		t.Fatalf("code = %s, erwartet %s", got, CodeRequiresHuman)
	}
}

// router legt ein Router-Skript an und trägt es für `doing` ein.
func withRouter(t *testing.T, body string) *Project {
	t.Helper()
	cfg := strings.Replace(tabelle, `"transitions": [`,
		`"routers": {"doing": {"run": "sh routers/urteil.sh"}},
  "transitions": [`, 1)
	p := inDoing(t, cfg)
	if err := os.MkdirAll(filepath.Join(p.Root, "routers"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "routers", "urteil.sh"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestRouterEntscheidetUeberDieTabelleHinweg ist Teil B: ein Router wählt ein
// Ziel, das die Kantenreihenfolge nie gewählt hätte.
func TestRouterEntscheidetUeberDieTabelleHinweg(t *testing.T) {
	// Ohne Router liefe das auf `done` hinaus — die Kante ohne Gate.
	p := withRouter(t, `echo '{"pass": true, "next": "blocked", "reason": "offene Frage"}'`)
	// Das Gate an der gewählten Kante muss trotzdem bestehen; hier geht es um
	// die Wahl, nicht um den Türsteher (der hat einen eigenen Test).
	touch(t, p.Root, "FRAGE")
	res, err := p.Advance("1", "", Human())
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "blocked" {
		t.Fatalf("ziel = %q, erwartet blocked", res.To)
	}
	if res.Route.By != "router" || res.Route.Reason != "offene Frage" {
		t.Fatalf("route = %+v", res.Route)
	}
}

// TestRouterDarfZurueckschicken: Nacharbeit ist genau die Entscheidung, für
// die es einen Router gibt. Was `advance` von selbst nicht wählt, darf er.
func TestRouterDarfZurueckschicken(t *testing.T) {
	cfg := strings.Replace(tabelle, `"transitions": [`,
		`"routers": {"review": {"run": "sh routers/urteil.sh"}},
  "transitions": [`, 1)
	p := setup(t, cfg)
	if _, err := p.Create("1", "Test", Human()); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(p.Root, "routers"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "routers", "urteil.sh"),
		[]byte(`echo '{"pass": true, "next": "doing", "reason": "abgelehnt"}'`), 0o644); err != nil {
		t.Fatal(err)
	}
	touch(t, p.Root, "TESTS") // sonst kommt die Aufgabe gar nicht erst nach review
	for _, to := range []string{"doing", "review"} {
		if _, err := p.Move("1", to, "", Human()); err != nil {
			t.Fatal(err)
		}
	}
	res, err := p.Advance("1", "", Human())
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "doing" {
		t.Fatalf("ziel = %q, erwartet doing", res.To)
	}
}

// TestRouterHaeltZurueck: `pass: false` heißt, die Spalte ist noch nicht
// fertig. Das ist ein Urteil wie jedes Gate-Urteil.
func TestRouterHaeltZurueck(t *testing.T) {
	p := withRouter(t, `echo '{"pass": false, "reason": "Kriterien nicht abgehakt"}'`)
	_, err := p.Advance("1", "", Human())
	if err == nil {
		t.Fatal("der Zug gelang trotz pass:false")
	}
	if got := code(t, err); got != CodeGateFailed {
		t.Fatalf("code = %s, erwartet %s", got, CodeGateFailed)
	}
	if !strings.Contains(err.Error(), "Kriterien nicht abgehakt") {
		t.Errorf("die Begründung fehlt: %v", err)
	}
	if mustState(t, p, "1") != "doing" {
		t.Fatal("die Aufgabe hat sich bewegt")
	}
}

// TestRouterOhneZielUeberlaesstEsDerTabelle: leeres `next` heißt nicht
// "nirgendwo", sondern "entscheide du".
func TestRouterOhneZielUeberlaesstEsDerTabelle(t *testing.T) {
	p := withRouter(t, `echo '{"pass": true, "reason": "kein Urteil"}'`)
	touch(t, p.Root, "TESTS")
	res, err := p.Advance("1", "", Human())
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "review" {
		t.Fatalf("ziel = %q, erwartet review", res.To)
	}
	if res.Route.By != "kanten-reihenfolge" {
		t.Fatalf("by = %q", res.Route.By)
	}
}

// TestGatesBleibenTuersteher: der Router entscheidet, das Gate der gewählten
// Kante darf trotzdem aufhalten — und dann wird nicht weitergesucht. Eine
// getroffene Entscheidung stillschweigend zu übergehen wäre schlimmer, als
// sie zu melden.
func TestGatesBleibenTuersteher(t *testing.T) {
	p := withRouter(t, `echo '{"pass": true, "next": "review"}'`)
	_, err := p.Advance("1", "", Human())
	if err == nil {
		t.Fatal("das Gate der gewählten Kante wurde übergangen")
	}
	if got := code(t, err); got != CodeGateFailed {
		t.Fatalf("code = %s, erwartet %s", got, CodeGateFailed)
	}
	if mustState(t, p, "1") != "doing" {
		t.Fatal("die Aufgabe ist trotz Ablehnung umgezogen")
	}
}

// TestKaputterRouterIstKeinUrteil — ADR 0004: ein Defekt sagt nichts über die
// Aufgabe. Ein kaputter Router, der als "abgelehnt" durchginge, hielte jede
// Aufgabe fest und sähe dabei aus wie eine Regel.
func TestKaputterRouterIstKeinUrteil(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"stirbt", "exit 3"},
		{"schreibt kein json", "echo hallo"},
		{"schreibt nichts", "true"},
		{"nennt ein ziel ohne kante", `echo '{"pass": true, "next": "mond"}'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := withRouter(t, tc.body)
			_, err := p.Advance("1", "", Human())
			if err == nil {
				t.Fatal("kein Fehler")
			}
			if got := code(t, err); got != CodeGateBroken {
				t.Fatalf("code = %s, erwartet %s", got, CodeGateBroken)
			}
		})
	}
}

// TestAdvanceSchreibtDenselbenWegWieMove: beide Kommandos gehen durch
// dieselbe Schreibstelle, sonst gäbe es zwei Pfade ins Log und Invariante 2
// wäre an einer Stelle zu viel zu wahren.
func TestAdvanceSchreibtDenselbenWegWieMove(t *testing.T) {
	p := inDoing(t, tabelle)
	if _, err := p.Advance("1", "fertig", Human()); err != nil {
		t.Fatal(err)
	}
	evs, err := p.Events.All()
	if err != nil {
		t.Fatal(err)
	}
	last := evs[len(evs)-1]
	if last.Attrs["from"] != "doing" || last.Attrs["to"] != "done" {
		t.Fatalf("attrs = %v", last.Attrs)
	}
	if last.Attrs["note"] != "fertig" {
		t.Fatalf("note = %v", last.Attrs["note"])
	}
	if mustState(t, p, "1") != "done" {
		t.Fatal("die Projektion kennt den Zug nicht")
	}
}

// TestAdvanceAmEndzustand: von dort führt nichts weiter, und das ist kein
// Fehler, sondern das Ergebnis.
func TestAdvanceAmEndzustand(t *testing.T) {
	p := inDoing(t, tabelle)
	if _, err := p.Advance("1", "", Human()); err != nil {
		t.Fatal(err)
	}
	_, err := p.Advance("1", "", Human())
	if err == nil {
		t.Fatal("kein Fehler am Endzustand")
	}
	if got := code(t, err); got != CodeNothingToDo {
		t.Fatalf("code = %s, erwartet %s", got, CodeNothingToDo)
	}
}
