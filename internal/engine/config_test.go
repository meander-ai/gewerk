package engine

import (
	"os"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/config"
)

// TestEintragSetzenUndEntfernen über alle vier Abschnitte, die dieselbe Form
// haben — sie werden von einer Stelle bedient und gehören von einer geprüft.
func TestEintragSetzenUndEntfernen(t *testing.T) {
	p := setup(t, mitScopes)
	for _, tc := range []struct{ section, name, spec string }{
		{"scopes", "tests", `{"read":["test/**"],"write":["test/**"]}`},
		{"bundles", "alles", `["code","briefs"]`},
		{"runners", "claude", `{"run":"sh claude.sh","timeout":"20m"}`},
		{"routers", "doing", `{"run":"sh urteil.sh"}`},
		{"states", "doing", `{"readonly":true,"grant":["briefs"]}`},
	} {
		t.Run(tc.section, func(t *testing.T) {
			res, err := p.SetEntry(tc.section, tc.name, tc.spec)
			if err != nil {
				t.Fatal(err)
			}
			if !contains(res.Names, tc.name) {
				t.Fatalf("%v enthält %q nicht", res.Names, tc.name)
			}
			p = reopen(t, p)
			if !contains(namesIn(p.Config, tc.section), tc.name) {
				t.Fatal("nach dem Neuladen weg")
			}
			if _, err := p.RemoveEntry(tc.section, tc.name); err != nil {
				t.Fatal(err)
			}
			p = reopen(t, p)
			if contains(namesIn(p.Config, tc.section), tc.name) {
				t.Fatal("nach dem Entfernen noch da")
			}
		})
	}
}

// TestBenutzterEintragBleibt: die Prüfung beim Laden fände das auch, aber sie
// zeigte auf die Rolle, die den Scope nennt, statt auf den Scope, den man
// gerade entfernt — richtig und trotzdem am falschen Ende.
func TestBenutzterEintragBleibt(t *testing.T) {
	p := setup(t, mitScopes)
	if _, err := p.SetRole("dev", rolle(t, `{"grant":["code"],"runner":"pi","commands":["next"]}`)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ section, name, want string }{
		{"scopes", "code", "rolle dev"},
		{"runners", "pi", "rolle dev"},
	} {
		_, err := p.RemoveEntry(tc.section, tc.name)
		if err == nil {
			t.Fatalf("%s/%s wurde unter der Rolle weggezogen", tc.section, tc.name)
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("die Meldung nennt %q nicht: %v", tc.want, err)
		}
	}

	// Ein Scope in einem Bundle zählt genauso.
	if _, err := p.SetEntry("bundles", "alles", `["briefs"]`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RemoveEntry("scopes", "briefs"); err == nil {
		t.Fatal("ein Scope wurde aus einem Bundle heraus entfernt")
	} else if !strings.Contains(err.Error(), "bundle alles") {
		t.Errorf("die Meldung nennt das Bundle nicht: %v", err)
	}
}

// TestUnbekannterAbschnitt nennt die bekannten.
func TestUnbekannterAbschnitt(t *testing.T) {
	p := setup(t, mitScopes)
	_, err := p.SetEntry("gibtsnicht", "x", `{}`)
	if err == nil {
		t.Fatal("angenommen")
	}
	if !strings.Contains(err.Error(), "scopes") {
		t.Errorf("die Meldung nennt die bekannten Abschnitte nicht: %v", err)
	}
}

// TestVerzweigungEntstehtNurHier ist die Lücke, die beim Durchprobieren
// auffiel: `board add --after X` hängt die Kanten von X um und baut damit
// immer eine Kette. Eine zweite Kante aus derselben Spalte — die
// Routing-Tabelle von `advance` — gibt es nur über `transition set`.
func TestVerzweigungEntstehtNurHier(t *testing.T) {
	p := setup(t, mitScopes) // backlog -> doing -> done

	if _, err := p.AddState("blockiert", "doing", ""); err != nil {
		t.Fatal(err)
	}
	p = reopen(t, p)
	// Nach dem Einfügen ist es eine Kette, keine Verzweigung.
	if _, ok := p.Config.Transition("doing", "done"); ok {
		t.Fatal("board add hat eine Verzweigung gebaut — die Annahme des Tests stimmt nicht mehr")
	}

	if _, err := p.SetTransition("doing", "done",
		`{"gates":[{"name":"trivial","run":"test -f TRIVIAL"}]}`); err != nil {
		t.Fatal(err)
	}
	p = reopen(t, p)
	tr, ok := p.Config.Transition("doing", "done")
	if !ok {
		t.Fatal("die zweite Kante fehlt")
	}
	if len(tr.Gates) != 1 || tr.Gates[0].ID() != "trivial" {
		t.Fatalf("gates = %+v", tr.Gates)
	}
	// Und aus `doing` führen jetzt zwei Wege — genau die Tabelle.
	if got := p.Config.AllowedNext("doing"); len(got) != 2 {
		t.Fatalf("allowed_next = %v", got)
	}
}

// TestKanteEntfernenUeberbrueckNicht: wer eine Kante wegnimmt, meint diesen
// Weg. Bleibt dadurch etwas unerreichbar, wird abgelehnt statt stillschweigend
// eine Ersatzkante gezogen — das überschriebe die Entscheidung des Nutzers.
func TestKanteEntfernenUeberbrueckNicht(t *testing.T) {
	p := setup(t, mitScopes)
	_, err := p.RemoveTransition("backlog", "doing")
	if err == nil {
		t.Fatal("die einzige Kante nach doing wurde entfernt")
	}
	if h := err.(*Error).Hint; !strings.Contains(h, "board remove") {
		t.Errorf("die Handlungsanweisung nennt den anderen Weg nicht: %q", h)
	}

	// Mit einer zweiten Kante geht es.
	if _, err := p.SetTransition("backlog", "done", `{}`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.SetTransition("doing", "done", `{}`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RemoveTransition("backlog", "doing"); err == nil {
		t.Fatal("doing ist jetzt unerreichbar und wurde trotzdem angenommen")
	}
}

// TestKantenaenderungLaesstDenRestInRuhe.
func TestKantenaenderungLaesstDenRestInRuhe(t *testing.T) {
	p := setup(t, mitScopes)
	// Der erste Schreibvorgang bringt `transitions` in die Hausschreibweise;
	// geprüft wird, was danach gilt. Eine handgeschriebene Fixture als
	// Maßstab zu nehmen hieße zu verlangen, dass der Formatierer jede
	// mögliche Schreibweise nachahmt.
	if _, err := p.SetTransition("backlog", "done", `{}`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RemoveTransition("backlog", "done"); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(config.Path(p.Root))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.SetTransition("backlog", "done", `{}`); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RemoveTransition("backlog", "done"); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(config.Path(p.Root))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("anlegen und entfernen heben sich nicht auf:\n--- vorher ---\n%s\n--- nachher ---\n%s",
			before, after)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// TestZustandsblockNimmtRechteWeg — die dritte Achse aus §4.6 wirkt, sobald
// sie geschrieben ist, und sie zeigt sich in `--explain` als eigene Zeile.
func TestZustandsblockNimmtRechteWeg(t *testing.T) {
	p := setup(t, mitScopes)
	if _, err := p.SetRole("dev", rolle(t, `{"grant":["code"],"commands":["next"]}`)); err != nil {
		t.Fatal(err)
	}
	access, err := p.Config.Access(config.Subject{Role: "dev", State: "doing"})
	if err != nil {
		t.Fatal(err)
	}
	if !access.CanWrite("src/x.go") {
		t.Fatal("die Rolle darf src/** von vornherein nicht schreiben")
	}

	if _, err := p.SetEntry("states", "doing", `{"readonly":true}`); err != nil {
		t.Fatal(err)
	}
	p = reopen(t, p)
	access, err = p.Config.Access(config.Subject{Role: "dev", State: "doing"})
	if err != nil {
		t.Fatal(err)
	}
	if access.CanWrite("src/x.go") {
		t.Fatal("readonly nimmt das Schreibrecht nicht")
	}
	// In einer anderen Spalte bleibt es unberührt — der Nullwert ist das
	// Universum, kein leeres Recht.
	access, err = p.Config.Access(config.Subject{Role: "dev", State: "backlog"})
	if err != nil {
		t.Fatal(err)
	}
	if !access.CanWrite("src/x.go") {
		t.Fatal("readonly wirkt über seine Spalte hinaus")
	}
}

// TestSpalteMitZustandsblockZeigtAufDenHandgriff.
//
// Die allgemeine Prüfung fände das auch, aber ihre Meldung lautete
// `states: "doing" ist keine Spalte aus board.states` — richtig, und sie
// zeigt auf das Symptom statt auf das, was zu tun ist.
func TestSpalteMitZustandsblockZeigtAufDenHandgriff(t *testing.T) {
	p := setup(t, mitScopes)
	if _, err := p.SetEntry("states", "doing", `{"readonly":true}`); err != nil {
		t.Fatal(err)
	}
	_, err := p.RemoveState("doing", "", Human())
	if err == nil {
		t.Fatal("die Spalte wurde unter ihrem states-Block weggezogen")
	}
	if !strings.Contains(err.Error(), "config remove states doing") {
		t.Errorf("die Meldung nennt den Handgriff nicht: %v", err)
	}
}

// TestGateSetzenUndEntfernen — ein Gate wird über seinen Namen adressiert,
// und der kommt aus dem Aufruf. Käme er aus der Beschreibung, änderte sich die
// Identität eines cmd-Gates, sobald jemand sein `run` bearbeitet: die Kennung
// leitet sich dort aus der Kommandozeile ab, und aus einer Änderung würde ein
// zweites Gate.
func TestGateSetzenUndEntfernen(t *testing.T) {
	p := setup(t, mitScopes)

	if _, err := p.SetGate("backlog", "doing", "tests",
		`{"type":"cmd","run":"go test ./..."}`); err != nil {
		t.Fatal(err)
	}
	p = reopen(t, p)
	tr, _ := p.Config.Transition("backlog", "doing")
	if len(tr.Gates) != 1 || tr.Gates[0].ID() != "tests" {
		t.Fatalf("gates = %+v", tr.Gates)
	}

	// Dasselbe Gate erneut setzen ersetzt, es legt kein zweites an — auch
	// wenn sich `run` geändert hat.
	if _, err := p.SetGate("backlog", "doing", "tests",
		`{"type":"cmd","run":"go test -race ./..."}`); err != nil {
		t.Fatal(err)
	}
	p = reopen(t, p)
	tr, _ = p.Config.Transition("backlog", "doing")
	if len(tr.Gates) != 1 {
		t.Fatalf("aus einer Änderung wurde ein zweites Gate: %+v", tr.Gates)
	}
	if !strings.Contains(tr.Gates[0].Run, "-race") {
		t.Fatalf("run = %q", tr.Gates[0].Run)
	}

	// Ein zweites mit eigenem Namen kommt dazu.
	if _, err := p.SetGate("backlog", "doing", "lint", `{"type":"cmd","run":"golangci-lint run"}`); err != nil {
		t.Fatal(err)
	}
	p = reopen(t, p)
	if tr, _ := p.Config.Transition("backlog", "doing"); len(tr.Gates) != 2 {
		t.Fatalf("gates = %+v", tr.Gates)
	}

	if _, err := p.RemoveGate("backlog", "doing", "tests"); err != nil {
		t.Fatal(err)
	}
	p = reopen(t, p)
	tr, _ = p.Config.Transition("backlog", "doing")
	if len(tr.Gates) != 1 || tr.Gates[0].ID() != "lint" {
		t.Fatalf("gates = %+v", tr.Gates)
	}
}

// TestUngueltigesGateWirdAbgelehnt: §4.3 kennt drei Typen, und jeder hat seine
// eigenen Pflichtfelder. Ein Gate, das nie läuft, soll nicht durchrutschen.
func TestUngueltigesGateWirdAbgelehnt(t *testing.T) {
	p := setup(t, mitScopes)
	for _, tc := range []struct{ name, spec, want string }{
		{"cmd ohne run", `{"type":"cmd"}`, "`run` fehlt"},
		{"artifact ohne datei", `{"type":"artifact"}`, "`artifact` fehlt"},
		{"quorum ohne fanout", `{"type":"quorum","artifact":"x.md"}`, "ohne `fanout`"},
		{"unbekannter typ", `{"type":"telepathie"}`, "unbekannter Gate-Typ"},
		{"kein json", `nicht json`, "kein gültiges JSON"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := p.SetGate("backlog", "doing", "x", tc.spec)
			if err == nil {
				t.Fatal("angenommen")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Fehler %q enthält nicht %q", err, tc.want)
			}
		})
	}
	// Und nichts davon ist hängengeblieben.
	if tr, _ := p.Config.Transition("backlog", "doing"); len(tr.Gates) != 0 {
		t.Fatalf("ein abgelehntes Gate steht in der Config: %+v", tr.Gates)
	}
}

// TestGateAnUnbekannterKante nennt, was es nicht gibt.
func TestGateAnUnbekannterKante(t *testing.T) {
	p := setup(t, mitScopes)
	if _, err := p.SetGate("backlog", "done", "x", `{"type":"cmd","run":"true"}`); err == nil {
		t.Fatal("angenommen")
	} else if !strings.Contains(err.Error(), "keine Kante") {
		t.Errorf("Fehler = %v", err)
	}
	if _, err := p.RemoveGate("backlog", "doing", "gibtsnicht"); err == nil {
		t.Fatal("ein Gate wurde entfernt, das es nicht gibt")
	}
}
