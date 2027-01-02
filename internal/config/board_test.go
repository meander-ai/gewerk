package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
)

// template ist die ausgelieferte Vorlage — dieselbe Datei, die `gewerk init`
// schreibt. Sie ist der Prüfstein für alles hier: was mit ihr funktioniert,
// funktioniert in einem frischen Projekt.
func template(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "scaffold", "templates", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestVorlageUeberstehtSchreiben ist der Test, der den Formatierer in write.go
// rechtfertigt.
//
// `board add` und `board remove` schreiben eine Datei, die dem Nutzer gehört.
// Sie dürfen daran nichts ändern außer dem, wonach gefragt wurde — und das
// lässt sich nur prüfen, indem man eine Config einmal durch Laden und
// Schreiben schickt und die Bytes vergleicht.
func TestVorlageUeberstehtSchreiben(t *testing.T) {
	raw := template(t)
	c, err := Load(write(t, string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(raw) {
		t.Errorf("die Vorlage überlebt Load+Marshal nicht unverändert.\n--- vorher ---\n%s\n--- nachher ---\n%s", raw, out)
	}
}

// TestWeggelasseneAngabenBleibenWeg: wer `start` und `end` nicht geschrieben
// hat, soll sie nach einem `board add` nicht plötzlich in der Datei finden.
func TestWeggelasseneAngabenBleibenWeg(t *testing.T) {
	c, err := Load(write(t, minimal))
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := c.WithState("mitte", "", "b")
	if err != nil {
		t.Fatal(err)
	}
	out, err := next.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"start"`) || strings.Contains(string(out), `"end"`) {
		t.Errorf("start/end stehen in der Ausgabe, obwohl sie nicht in der Eingabe standen:\n%s", out)
	}
	// Abgeleitet werden sie trotzdem, sonst wäre die Spalte an der falschen
	// Stelle eingefügt worden.
	if next.Board.Start != "a" || next.Board.End != "b" {
		t.Fatalf("start/end = %q/%q, erwartet a/b", next.Board.Start, next.Board.End)
	}
	if got := strings.Join(next.Board.States, ","); got != "a,mitte,b" {
		t.Fatalf("states = %s", got)
	}
}

// TestStartUndEndeBleibenErhalten: weicht start vom ersten Eintrag ab, muss
// die Angabe geschrieben werden — sonst leitete das nächste Laden etwas
// anderes ab.
func TestStartUndEndeBleibenErhalten(t *testing.T) {
	body := `{"version":1,"board":{"states":["a","b","c"],"start":"b","end":"a"},
	  "transitions":[{"from":"b","to":"c"},{"from":"c","to":"a"}]}`
	c, err := Load(write(t, body))
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, brand.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(root), out, 0o644); err != nil {
		t.Fatal(err)
	}
	again, err := Load(root)
	if err != nil {
		t.Fatalf("die geschriebene Config lädt nicht: %v", err)
	}
	if again.Board.Start != "b" || again.Board.End != "a" {
		t.Fatalf("start/end = %q/%q, erwartet b/a", again.Board.Start, again.Board.End)
	}
}

// TestEinfuegenUndEntfernenSindUmkehrungen ist die Aussage, an der die
// Verdrahtungsregel hängt: Eigenschaften wandern mit dem Ziel, und deshalb
// findet ein Board nach `add x` und `remove x` in seinen alten Zustand
// zurück — byteweise.
func TestEinfuegenUndEntfernenSindUmkehrungen(t *testing.T) {
	for _, tc := range []struct{ name, after, before string }{
		{"vor dem endzustand", "", "done"},
		{"hinter dem start", "backlog", ""},
		{"vor einer spalte mit mehreren eingaengen", "", "doing"},
		{"hinter einer spalte mit mehreren ausgaengen", "ready", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := template(t)
			c, err := Load(write(t, string(raw)))
			if err != nil {
				t.Fatal(err)
			}
			with, _, err := c.WithState("zwischen", tc.after, tc.before)
			if err != nil {
				t.Fatalf("WithState: %v", err)
			}
			back, _, err := with.WithoutState("zwischen")
			if err != nil {
				t.Fatalf("WithoutState: %v", err)
			}
			out, err := back.Marshal()
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != string(raw) {
				t.Errorf("hin und zurück ergibt nicht das Original.\n--- original ---\n%s\n--- zurück ---\n%s", raw, out)
			}
		})
	}
}

// TestEigenschaftenWandernMitDemZiel ist der Fall, um den es beim Standard
// geht: `board add deploy` schiebt eine Spalte vor `done`, und der einzige
// menschliche Kontrollpunkt des Boards muss weiterhin den Eintritt in `done`
// bewachen — nicht eine Spalte früher greifen.
func TestEigenschaftenWandernMitDemZiel(t *testing.T) {
	c, err := Load(write(t, string(template(t))))
	if err != nil {
		t.Fatal(err)
	}
	next, ch, err := c.WithState("deploy", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(next.Board.States, ","); got != "backlog,ready,design,doing,review,deploy,done" {
		t.Fatalf("states = %s", got)
	}
	tr, ok := next.Transition("deploy", "done")
	if !ok {
		t.Fatal("keine Kante deploy -> done")
	}
	if !tr.RequireHuman {
		t.Error("requireHuman ist nicht mit nach deploy -> done gewandert")
	}
	if tr, ok := next.Transition("review", "deploy"); !ok || tr.RequireHuman {
		t.Error("review -> deploy trägt requireHuman, obwohl es zum Ziel gehört")
	}
	if len(ch.Warnings) != 0 {
		t.Errorf("unerwartete Hinweise: %v", ch.Warnings)
	}
}

// TestUneinheitlicheKantenBleibenLiegen: fallen mehrere Kanten mit
// verschiedenen Eigenschaften auf ein Ziel, gibt es keine ehrliche
// Zusammenfassung. Dann bleibt jede, wo sie war — und es wird gesagt.
//
// Die Verschiedenheit erzeugt der Test selbst (requireHuman auf einer der
// einkommenden Kanten), statt auf Eigenschaften der Vorlage zu vertrauen:
// Die Vorlage ist ein neutraler Skelett-Baukasten und trägt keine
// Kanten-Eigenschaften, auf die ein Test bauen dürfte.
func TestUneinheitlicheKantenBleibenLiegen(t *testing.T) {
	c, err := Load(write(t, string(template(t))))
	if err != nil {
		t.Fatal(err)
	}
	// Nach `doing` führen drei Kanten; eine davon trägt requireHuman, die
	// anderen nicht — Verschiedenes, das sich nicht ehrlich zusammenfassen
	// lässt.
	for i := range c.Transitions {
		if c.Transitions[i].From == "review" && c.Transitions[i].To == "doing" {
			c.Transitions[i].RequireHuman = true
		}
	}
	next, ch, err := c.WithState("vorbereitung", "", "doing")
	if err != nil {
		t.Fatal(err)
	}
	if len(ch.Warnings) == 0 {
		t.Fatal("keine Meldung, obwohl die Kanten Verschiedenes trugen")
	}
	if tr, ok := next.Transition("review", "vorbereitung"); !ok || !tr.RequireHuman {
		t.Error("requireHuman ist von review -> vorbereitung verschwunden")
	}
	if tr, ok := next.Transition("ready", "vorbereitung"); !ok || tr.RequireHuman {
		t.Error("ready -> vorbereitung hat requireHuman bekommen, das nirgends stand")
	}
	if tr, ok := next.Transition("vorbereitung", "doing"); !ok || tr.RequireHuman {
		t.Error("vorbereitung -> doing hat eine Eigenschaft bekommen, die nirgends stand")
	}
}

// TestBrueckeUeberKreuz: mehrere Ein- und Ausgänge ergeben jede Kombination,
// damit kein Weg verlorengeht.
func TestBrueckeUeberKreuz(t *testing.T) {
	c, err := Load(write(t, string(template(t))))
	if err != nil {
		t.Fatal(err)
	}
	// `doing` hat drei Eingänge (ready, design, review) und einen Ausgang.
	next, ch, err := c.WithoutState("doing")
	if err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"ready", "design"} {
		if _, ok := next.Transition(from, "review"); !ok {
			t.Errorf("keine Brücke %s -> review", from)
		}
	}
	// review -> doing -> review wäre eine Schleife und fällt weg.
	if _, ok := next.Transition("review", "review"); ok {
		t.Error("eine Kante auf sich selbst ist entstanden")
	}
	var said bool
	for _, w := range ch.Warnings {
		if strings.Contains(w, "sich selbst") {
			said = true
		}
	}
	if !said {
		t.Errorf("die weggefallene Schleife wurde nicht gemeldet: %v", ch.Warnings)
	}
}

// TestAbgelehnteAenderungenLassenDieConfigInRuhe prüft, was §4.2 durchsetzt,
// und zugleich, dass ein abgelehnter Entwurf nichts anfasst.
func TestAbgelehnteAenderungenLassenDieConfigInRuhe(t *testing.T) {
	c, err := Load(write(t, string(template(t))))
	if err != nil {
		t.Fatal(err)
	}
	before, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		run  func() error
		want string
	}{
		{"start entfernen", func() error { _, _, e := c.WithoutState("backlog"); return e }, "Startzustand"},
		{"ende entfernen", func() error { _, _, e := c.WithoutState("done"); return e }, "Endzustand"},
		{"unbekannte spalte entfernen", func() error { _, _, e := c.WithoutState("gibtsnicht"); return e }, "keine Spalte"},
		{"doppelter name", func() error { _, _, e := c.WithState("doing", "", ""); return e }, "bereits eine Spalte"},
		{"leerer name", func() error { _, _, e := c.WithState("  ", "", ""); return e }, "kein Spaltenname"},
		{"beides angegeben", func() error { _, _, e := c.WithState("x", "ready", "doing"); return e }, "schließen einander aus"},
		{"hinter dem endzustand", func() error { _, _, e := c.WithState("x", "done", ""); return e }, "keine ausgehende Kante"},
		{"vor dem startzustand", func() error { _, _, e := c.WithState("x", "", "backlog"); return e }, "liegt nichts"},
		{"unbekannter anker", func() error { _, _, e := c.WithState("x", "gibtsnicht", ""); return e }, "keine Spalte"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if err == nil {
				t.Fatal("kein Fehler")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Fehler %q enthält nicht %q", err, tc.want)
			}
		})
	}

	after, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Error("eine abgelehnte Änderung hat die geladene Config verändert")
	}
}

// TestGatesUeberlebenDasUmhaengen: eine Kante mit Gates behält sie, wenn sie
// beim Einfügen ein neues Startende bekommt.
func TestGatesUeberlebenDasUmhaengen(t *testing.T) {
	body := `{"version":1,"board":{"states":["a","b","c"]},"transitions":[
	  {"from":"a","to":"b"},
	  {"from":"b","to":"c","gates":[{"name":"tests","type":"cmd","run":"go test ./..."}]}]}`
	c, err := Load(write(t, body))
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := c.WithState("zwischen", "b", "")
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := next.Transition("zwischen", "c")
	if !ok {
		t.Fatal("keine Kante zwischen -> c")
	}
	if len(tr.Gates) != 1 || tr.Gates[0].Name != "tests" {
		t.Fatalf("gates = %+v", tr.Gates)
	}
	if tr, ok := next.Transition("b", "zwischen"); !ok || len(tr.Gates) != 0 {
		t.Error("b -> zwischen hat Gates bekommen, die zum Ziel c gehören")
	}
	// Und die mehrzeilige Form muss wieder ladbar sein.
	out, err := next.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Load(write(t, string(out))); err != nil {
		t.Fatalf("die geschriebene Config lädt nicht: %v\n%s", err, out)
	}
}

// TestSaveIstAtomar: die Nachbardatei darf nicht liegenbleiben.
func TestSaveIstAtomar(t *testing.T) {
	root := write(t, minimal)
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Save(root, "board", "transitions"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path(root) + ".tmp"); !os.IsNotExist(err) {
		t.Error("die Nachbardatei liegt noch da")
	}
}

// TestSaveLaesstFremdeAbschnitteInRuhe ist die Zusage, ohne die `board add`
// nicht in ein echtes Projekt gehört: das Kommando ändert `board` und
// `transitions` und sonst kein Byte.
//
// Ohne diese Zusage bekäme jeder, der Rollen in der Reihenfolge aufgeschrieben
// hat, in der sein Team arbeitet, sie nach dem ersten `board add` alphabetisch
// sortiert zurück — samt neu umbrochener Zeilen.
func TestSaveLaesstFremdeAbschnitteInRuhe(t *testing.T) {
	const body = `{
  "version": 1,
  "board": {
    "states": ["backlog", "doing", "done"]
  },
  "transitions": [
    { "from": "backlog", "to": "doing" },
    { "from": "doing", "to": "done" }
  ],
  "runners": {
    "pi": { "run": ".gewerk/runners/pi.sh", "timeout": "30m" }
  },
  "scopes": { "src": { "read": ["src/**"], "write": ["src/**"] } },
  "roles": {
    "dev":  { "grant": ["src"], "commands": ["task.move", "task.show"], "runner": "pi" },
    "arch": { "grant": ["src"], "commands": ["task.show"] }
  }
}
`
	root := write(t, body)
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := c.WithState("review", "doing", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := next.Save(root, "board", "transitions"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}

	// Alles ab `runners` steht Zeile für Zeile noch da — Reihenfolge der
	// Abschnitte, Reihenfolge der Schlüssel, Ausrichtung inbegriffen.
	tail := body[strings.Index(body, `  "runners"`):]
	if !strings.Contains(string(got), tail) {
		t.Errorf("der unberührte Teil wurde umgeschrieben.\n--- erwartet ---\n%s\n--- bekommen ---\n%s", tail, got)
	}
	if !strings.Contains(string(got), `"states": ["backlog", "doing", "review", "done"]`) {
		t.Errorf("die neue Spalte fehlt:\n%s", got)
	}
	// Und was geschrieben wurde, lädt wieder.
	if _, err := Load(root); err != nil {
		t.Fatalf("die geschriebene Config lädt nicht: %v\n%s", err, got)
	}
}

// TestSchreibenIstIdempotent: zweimal speichern ändert beim zweiten Mal nichts.
// Sonst wüchse eine Config bei jedem Aufruf weiter.
func TestSchreibenIstIdempotent(t *testing.T) {
	root := write(t, string(template(t)))
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Save(root, "board", "transitions"); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	again, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := again.Save(root, "board", "transitions"); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Errorf("der zweite Schreibvorgang hat etwas geändert:\n%s\n---\n%s", first, second)
	}
	if string(first) != string(template(t)) {
		t.Errorf("die Vorlage überlebt Save nicht unverändert:\n%s", first)
	}
}
