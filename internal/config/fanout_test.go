package config

import (
	"strings"
	"testing"
)

const fanoutCfg = `"scopes":{"alles":{"read":["**"]},"art":{"write":[".gewerk/tasks/**"]}},
 "bundles":{"weit":["alles","art"]},
 "roles":{
   "dev":{"grant":["weit"]},
   "sec":{"grant":["weit"]},
   "a11y":{"grant":["weit"]}},
 "transitions_extra":true`

func fanoutBoard(t *testing.T, extra string) *Config {
	t.Helper()
	body := `{"version":1,
 "board":{"states":["backlog","doing","review","done"]},
 "transitions":[
   {"from":"backlog","to":"doing"},
   {"from":"doing","to":"review"},
   {"from":"review","to":"doing"},
   {"from":"review","to":"done",
    "fanout":["sec","a11y"],
    "gates":[{"name":"quorum","type":"quorum","artifact":"review.${role}.md",
              "require":"all","blockOn":"any_reject","reject":"ABGELEHNT"}]}],
 "scopes":{"alles":{"read":["**"]},"art":{"write":[".gewerk/tasks/**"]}},
 "bundles":{"weit":["alles","art"]},
 "roles":{"dev":{"grant":["weit"]},"sec":{"grant":["weit"]},"a11y":{"grant":["weit"]}}` + extra + `}`
	c, err := Load(write(t, body))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return c
}

// TestPerspektiveSiehtDieNachbarnNicht ist der konkrete Qualitätsvorteil aus
// §4.9. Entscheidend am Test: die Rolle hat `read: ["**"]` — einen so weiten
// Scope, wie man ihn nur haben kann. Die Sperre muss trotzdem greifen, sonst
// wäre sie durch Weitstellen des Scopes aushebelbar.
func TestPerspektiveSiehtDieNachbarnNicht(t *testing.T) {
	c := fanoutBoard(t, "")
	sec, err := c.Access(Subject{Role: "sec", State: "review"})
	if err != nil {
		t.Fatal(err)
	}

	// Den eigenen Befund darf sie sehen.
	if !sec.CanRead(".gewerk/tasks/104/review.sec.md") {
		t.Fatal("die eigene Perspektive ist gesperrt")
	}
	// Den der anderen nicht.
	if sec.CanRead(".gewerk/tasks/104/review.a11y.md") {
		t.Fatal("Ankereffekt möglich: der Befund der anderen Perspektive ist lesbar")
	}
	// Auch nicht bei einer anderen Aufgabe — derselbe Ankereffekt.
	if sec.CanRead(".gewerk/tasks/999/review.a11y.md") {
		t.Fatal("Befund einer anderen Aufgabe lesbar")
	}
	// Und schreiben erst recht nicht.
	if sec.CanWrite(".gewerk/tasks/104/review.a11y.md") {
		t.Fatal("fremder Befund beschreibbar")
	}
	// Alles andere bleibt unberührt.
	if !sec.CanRead("docs/adr/0001.md") {
		t.Fatal("die Sperre hat zu viel erwischt")
	}
}

// TestSperreGiltNurInDerFanoutSpalte: außerhalb gibt es keine Nachbarn.
func TestSperreGiltNurInDerFanoutSpalte(t *testing.T) {
	c := fanoutBoard(t, "")
	doing, err := c.Access(Subject{Role: "sec", State: "doing"})
	if err != nil {
		t.Fatal(err)
	}
	if !doing.CanRead(".gewerk/tasks/104/review.a11y.md") {
		t.Fatal("die Sperre wirkt außerhalb des Fanouts")
	}
}

// TestFremdeRolleIstNichtBetroffen: wer nicht im Fanout steht, hat keine
// Nachbarn und bekommt keine Sperre.
func TestFremdeRolleIstNichtBetroffen(t *testing.T) {
	c := fanoutBoard(t, "")
	dev, err := c.Access(Subject{Role: "dev", State: "review"})
	if err != nil {
		t.Fatal(err)
	}
	if !dev.CanRead(".gewerk/tasks/104/review.a11y.md") {
		t.Fatal("eine Rolle außerhalb des Fanouts wurde gesperrt")
	}
}

func TestFanoutRollenHandelnInDerSpalte(t *testing.T) {
	c := fanoutBoard(t, "")
	for _, r := range []string{"sec", "a11y"} {
		if !c.RoleActsIn("review", r) {
			t.Errorf("%q handelt nicht in review", r)
		}
	}
	if c.RoleActsIn("doing", "sec") {
		t.Error("sec handelt in doing")
	}
	// §4.9: eine Spalte mit Teilzuständen, nicht drei Spalten.
	if len(c.Board.States) != 4 {
		t.Fatalf("Spalten = %v", c.Board.States)
	}
}

func TestSiblingArtifacts(t *testing.T) {
	c := fanoutBoard(t, "")
	if got := strings.Join(c.SiblingArtifacts("review", "sec"), ","); got != "review.a11y.md" {
		t.Fatalf("Nachbarn von sec = %q", got)
	}
	if got := c.SiblingArtifacts("review", "dev"); len(got) != 0 {
		t.Fatalf("dev hat Nachbarn: %v", got)
	}
}

func TestQuorumConfigWirdGeprueft(t *testing.T) {
	base := `{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"`
	cases := map[string]struct{ cfg, want string }{
		"quorum ohne fanout": {
			base + `,"gates":[{"type":"quorum","artifact":"r.md"}]}]}`, "ohne `fanout`"},
		"artefakt ohne platzhalter": {
			base + `,"fanout":["x","y"],"gates":[{"type":"quorum","artifact":"r.md"}]}],"roles":{"x":{},"y":{}}}`,
			"${role}"},
		"blockOn ohne reject": {
			base + `,"fanout":["x"],"gates":[{"type":"quorum","artifact":"r.md","blockOn":"any_reject"}]}],"roles":{"x":{}}}`,
			"braucht `reject`"},
		"require zu hoch": {
			base + `,"fanout":["x"],"gates":[{"type":"quorum","artifact":"r.md","require":"5"}]}],"roles":{"x":{}}}`,
			"nur 1 Rollen"},
		"require unsinnig": {
			base + `,"fanout":["x"],"gates":[{"type":"quorum","artifact":"r.md","require":"viele"}]}],"roles":{"x":{}}}`,
			"weder"},
		"fanout nennt unbekannte rolle": {
			base + `,"fanout":["gibtsnicht"],"gates":[{"type":"quorum","artifact":"r.md"}]}],"roles":{"x":{}}}`,
			"die es nicht gibt"},
		"fanout doppelt": {
			base + `,"fanout":["x","x"],"gates":[{"type":"quorum","artifact":"r.${role}.md"}]}],"roles":{"x":{}}}`,
			"doppelt"},
		"blockOn unbekannt": {
			base + `,"fanout":["x"],"gates":[{"type":"quorum","artifact":"r.md","blockOn":"mehrheit","reject":"nein"}]}],"roles":{"x":{}}}`,
			"kennt nur"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load(write(t, tc.cfg))
			if err == nil {
				t.Fatalf("angenommen, erwartet Ablehnung mit %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Fehler = %q", err)
			}
		})
	}
}

func TestNeededUndArtifactFor(t *testing.T) {
	c := fanoutBoard(t, "")
	tr, ok := c.Transition("review", "done")
	if !ok {
		t.Fatal("kein Übergang")
	}
	g, ok := tr.QuorumGate()
	if !ok {
		t.Fatal("kein Quorum-Gate")
	}
	if got := g.Needed(len(tr.Fanout)); got != 2 {
		t.Fatalf("Needed = %d", got)
	}
	if got := g.ArtifactFor("sec"); got != "review.sec.md" {
		t.Fatalf("ArtifactFor = %q", got)
	}
}
