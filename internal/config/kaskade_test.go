package config

import (
	"strings"
	"testing"
)

// kaskade ist eine Config mit allen fünf Ebenen besetzt.
const kaskade = `{
  "board": {
    "states": ["backlog", "entwurf", "review", "done"],
    "grant": ["projekt"]
  },
  "transitions": [
    {"from": "backlog", "to": "entwurf"},
    {"from": "entwurf", "to": "review"},
    {"from": "review", "to": "done"}
  ],
  "scopes": {
    "projekt": {"read": ["src/**", "docs/**", "geheim/**"], "write": ["src/**", "geheim/**"]},
    "text":    {"read": ["src/**", "docs/**"], "write": ["src/**"]},
    "adr":     {"read": ["docs/adr/**"]},
    "auth":    {"read": ["src/auth/**"], "write": ["src/auth/**"]}
  },
  "states": {
    "review": {"readonly": true}
  },
  "gewerke": {
    "redaktion": {"roles": ["lektor"], "states": ["entwurf", "review"], "grant": ["text"]}
  },
  "roles": {
    "lektor": {"grant": ["projekt"], "commands": ["next"]},
    "frei":   {"grant": ["projekt"], "commands": ["next"]}
  }
}`

func laden(t *testing.T, body string) *Config {
	t.Helper()
	c, err := Load(write(t, body))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestNurDieRolleGewaehrt ist die Regel der Kaskade in einem Satz. Alles
// andere verengt, und wer nichts sagt, verengt nicht.
func TestNurDieRolleGewaehrt(t *testing.T) {
	c := laden(t, kaskade)

	// Eine Rolle ohne Gewerk: nur Board ∩ Rolle.
	a, err := c.Access(Subject{Role: "frei", State: "entwurf"})
	if err != nil {
		t.Fatal(err)
	}
	if !a.CanRead("geheim/x.md") {
		t.Error("board und rolle gewähren geheim/**, es fehlt trotzdem")
	}

	// Dieselbe Spalte, aber die Rolle steht in einem Gewerk, das auf `text`
	// verengt — und `text` deckt geheim/** nicht ab.
	a, err = c.Access(Subject{Role: "lektor", State: "entwurf"})
	if err != nil {
		t.Fatal(err)
	}
	if a.CanRead("geheim/x.md") {
		t.Error("das Gewerk hat nicht verengt")
	}
	if !a.CanRead("docs/adr/12.md") {
		t.Error("was Rolle und Gewerk beide decken, fehlt")
	}
	if !a.CanWrite("src/x.go") {
		t.Error("src/** ist bei Rolle und Gewerk schreibbar und trotzdem gesperrt")
	}
}

// TestJedeEbeneVerengt prüft die Ebenen einzeln — und zwar so, dass jede für
// sich das Ergebnis kleiner macht.
func TestJedeEbeneVerengt(t *testing.T) {
	c := laden(t, kaskade)

	// Spalte: readonly nimmt jedes Schreibrecht.
	a, err := c.Access(Subject{Role: "lektor", State: "review"})
	if err != nil {
		t.Fatal(err)
	}
	if a.CanWrite("src/x.go") {
		t.Error("readonly der Spalte wirkt nicht")
	}
	if !a.CanRead("src/x.go") {
		t.Error("readonly hat auch das Leserecht genommen")
	}

	// Aufgabe: verengt auf einen Teilbaum.
	a, err = c.Access(Subject{Role: "lektor", State: "entwurf", TaskGrant: []string{"auth"}})
	if err != nil {
		t.Fatal(err)
	}
	if !a.CanRead("src/auth/token.go") {
		t.Error("die Aufgabe hat ihren eigenen Teilbaum weggeschnitten")
	}
	if a.CanRead("src/web/index.ts") {
		t.Error("die Aufgabe hat nicht verengt")
	}
}

// TestKeineEbeneHoltEtwasZurueck ist Invariante 5. Eine Aufgabe, die einen
// Scope nennt, den keine Ebene über ihr gewährt, bekommt nichts dazu — die
// Schnittmenge wird durch einen weiteren Term nur kleiner.
func TestKeineEbeneHoltEtwasZurueck(t *testing.T) {
	c := laden(t, kaskade)
	a, err := c.Access(Subject{Role: "lektor", State: "entwurf", TaskGrant: []string{"projekt"}})
	if err != nil {
		t.Fatal(err)
	}
	if a.CanRead("geheim/x.md") {
		t.Fatal("die Aufgabe hat zurückgeholt, was das Gewerk weggeschnitten hatte")
	}
}

// TestSchweigenVerengtNicht: der Nullwert jeder Ebene außer der Rolle ist das
// Universum. Sonst müsste jede Spalte alles aufzählen, was sie *nicht* meint.
func TestSchweigenVerengtNicht(t *testing.T) {
	c := laden(t, kaskade)
	mit, err := c.Access(Subject{Role: "frei", State: "entwurf"})
	if err != nil {
		t.Fatal(err)
	}
	// backlog hat keinen states-Eintrag, entwurf auch nicht — beides schweigt.
	ohne, err := c.Access(Subject{Role: "frei", State: "backlog"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"src/x.go", "docs/a.md", "geheim/y"} {
		if mit.CanRead(p) != ohne.CanRead(p) {
			t.Errorf("%s wird in zwei schweigenden Spalten verschieden beurteilt", p)
		}
	}
}

// TestGewerkNurWoEsZustaendigIst: ein Gewerk, in dem die Rolle zwar steht,
// das aber für eine andere Spalte gilt, hat hier nichts zu sagen.
func TestGewerkNurWoEsZustaendigIst(t *testing.T) {
	c := laden(t, kaskade)
	// `redaktion` ist für entwurf und review zuständig, nicht für backlog.
	if got := c.GewerkeFor("lektor", "backlog"); len(got) != 0 {
		t.Fatalf("GewerkeFor(backlog) = %v", got)
	}
	if got := c.GewerkeFor("lektor", "entwurf"); len(got) != 1 {
		t.Fatalf("GewerkeFor(entwurf) = %v", got)
	}
	// Und weil es dort nichts zu sagen hat, verengt es dort auch nicht.
	a, err := c.Access(Subject{Role: "lektor", State: "backlog"})
	if err != nil {
		t.Fatal(err)
	}
	if !a.CanRead("geheim/x.md") {
		t.Error("ein unzuständiges Gewerk hat trotzdem verengt")
	}
}

// TestGewerkFindetArbeit: die Spalte gehört dem Gewerk, die Rolle steht darin.
// `assign` an der Kante bleibt daneben gültig.
func TestGewerkFindetArbeit(t *testing.T) {
	c := laden(t, kaskade)
	if !c.RoleActsIn("entwurf", "lektor") {
		t.Error("die Rolle findet in der Spalte ihres Gewerks keine Arbeit")
	}
	if c.RoleActsIn("backlog", "lektor") {
		t.Error("die Rolle findet Arbeit in einer Spalte, für die ihr Gewerk nicht zuständig ist")
	}

	mitAssign := strings.Replace(kaskade,
		`{"from": "backlog", "to": "entwurf"}`,
		`{"from": "backlog", "to": "entwurf", "assign": "frei"}`, 1)
	c = laden(t, mitAssign)
	if !c.RoleActsIn("backlog", "frei") {
		t.Error("`assign` an der Kante wirkt nicht mehr")
	}
}

// TestGewerkeWerdenGeprueft — ein Gewerk, das auf nichts zeigt, ist ein
// Tippfehler und keine Gruppe.
func TestGewerkeWerdenGeprueft(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"unbekannte rolle",
			`{"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"}],
			  "gewerke":{"g":{"roles":["gibtsnicht"],"states":["a"]}}}`,
			"die Rolle \"gibtsnicht\" gibt es nicht"},
		{"unbekannte spalte",
			`{"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"}],
			  "gewerke":{"g":{"states":["c"]}}}`,
			"keine Spalte aus board.states"},
		{"leer",
			`{"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"}],
			  "gewerke":{"g":{}}}`,
			"weder Rollen noch Spalten"},
		{"brief führt hinaus",
			`{"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"}],
			  "gewerke":{"g":{"states":["a"],"brief":"../woanders.md"}}}`,
			"darf nicht hinausführen"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(write(t, tc.body))
			if err == nil {
				t.Fatal("angenommen")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Fehler %q enthält nicht %q", err, tc.want)
			}
		})
	}
}

// modellConfig setzt `model` auf allen vier Ebenen. backlog gehört zu keinem
// Gewerk; review gehört `redaktion`, aber nicht der Rolle-Spalte-Kombination
// mit eigenem Wert.
const modellConfig = `{
  "board": {"states": ["backlog", "entwurf", "review", "done"], "model": "m-board"},
  "transitions": [
    {"from": "backlog", "to": "entwurf"},
    {"from": "entwurf", "to": "review"},
    {"from": "review", "to": "done"}
  ],
  "states": {"entwurf": {"model": "m-spalte"}},
  "gewerke": {
    "redaktion": {"roles": ["lektor", "setzer"], "states": ["entwurf", "review"], "model": "m-gewerk"}
  },
  "roles": {
    "lektor": {"model": "m-rolle", "commands": ["next"]},
    "setzer": {"commands": ["next"]}
  }
}`

func TestModellSpeziellereEbeneGewinnt(t *testing.T) {
	c := laden(t, modellConfig)
	cases := []struct{ name, role, state, want, level, from string }{
		{"rolle", "lektor", "entwurf", "m-rolle", LevelRole, "lektor"},
		{"spalte ohne rollenwert", "setzer", "entwurf", "m-spalte", LevelState, "entwurf"},
		{"gewerk", "setzer", "review", "m-gewerk", LevelGewerk, "redaktion"},
		{"board", "setzer", "backlog", "m-board", LevelBoard, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mc, err := c.ModelFor(tc.role, tc.state, "")
			if err != nil {
				t.Fatal(err)
			}
			if mc.Model != tc.want || mc.Level != tc.level || mc.From != tc.from {
				t.Fatalf("got %+v", mc)
			}
		})
	}
}

func TestModellZweiGewerkeWidersprechen(t *testing.T) {
	c := laden(t, `{
  "board": {"states": ["backlog", "review", "done"]},
  "transitions": [{"from": "backlog", "to": "review"}, {"from": "review", "to": "done"}],
  "gewerke": {
    "a": {"roles": ["setzer"], "states": ["review"], "model": "m-a"},
    "b": {"roles": ["setzer"], "states": ["review"], "model": "m-b"}
  },
  "roles": {"setzer": {"commands": ["next"]}}
}`)
	_, err := c.ModelFor("setzer", "review", "")
	if err == nil || !strings.Contains(err.Error(), "mehrdeutig") {
		t.Fatal(err)
	}
}

// TestModellSpeziellereEbeneUmgehtWiderspruch: Steht auf einer spezielleren
// Ebene ein Wert (Aufgabe, Rolle oder Spalte), ist ein Widerspruch zwischen
// Gewerken ohne Wirkung — ADR 0026 §4. Die Reihenfolge ist Aufgabe vor Rolle
// vor Spalte vor Gewerk.
func TestModellSpeziellereEbeneUmgehtWiderspruch(t *testing.T) {
	c := laden(t, `{
  "board": {"states": ["backlog", "review", "done"]},
  "transitions": [{"from": "backlog", "to": "review"}, {"from": "review", "to": "done"}],
  "gewerke": {
    "a": {"roles": ["setzer", "other"], "states": ["review"], "model": "m-a"},
    "b": {"roles": ["setzer", "other"], "states": ["review"], "model": "m-b"}
  },
  "roles": {"setzer": {"commands": ["next"], "model": "m-rolle"}, "other": {"commands": ["next"]}},
  "states": {"review": {"model": "m-spalte"}}
}`)
	for _, tc := range []struct{ name, role, state, task, want, level string }{
		{"aufgabe", "setzer", "review", "m-aufgabe", "m-aufgabe", LevelTask},
		{"rolle", "setzer", "review", "", "m-rolle", LevelRole},
		{"spalte", "other", "review", "", "m-spalte", LevelState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mc, err := c.ModelFor(tc.role, tc.state, tc.task)
			if err != nil {
				t.Fatalf("speziellere Ebene löst den Widerspruch nicht: %v", err)
			}
			if mc.Model != tc.want || mc.Level != tc.level {
				t.Fatalf("got %+v, erwartet %s/%s", mc, tc.want, tc.level)
			}
		})
	}
}

func TestModellNirgendsGesetzt(t *testing.T) {
	c := laden(t, kaskade)
	mc, err := c.ModelFor("lektor", "entwurf", "")
	if err != nil || mc.Model != "" || mc.Level != "" {
		t.Fatal(mc, err)
	}
}

func TestModellAufgabeGewinnt(t *testing.T) {
	c := laden(t, modellConfig)
	mc, err := c.ModelFor("lektor", "entwurf", "m-aufgabe")
	if err != nil {
		t.Fatal(err)
	}
	if mc.Model != "m-aufgabe" || mc.Level != LevelTask {
		t.Fatalf("got %+v", mc)
	}
}

func TestModellAufgabeLeerAendertNichts(t *testing.T) {
	c := laden(t, modellConfig)
	for _, tc := range []struct{ role, state string }{
		{"lektor", "entwurf"}, {"setzer", "entwurf"}, {"setzer", "review"}, {"setzer", "backlog"},
	} {
		a, err := c.ModelFor(tc.role, tc.state, "")
		if err != nil {
			t.Fatal(err)
		}
		if a.Level == LevelTask || a.Model == "" {
			t.Fatalf("%v: %+v", tc, a)
		}
	}
}

const sprintConfig = `{
  "board": {"states": ["backlog", "entwurf", "done"]},
  "transitions": [{"from": "backlog", "to": "entwurf"}, {"from": "entwurf", "to": "done"}],
  "roles": {"setzer": {"commands": ["next"]}},
  %s
}`

func TestRetriesKaskade(t *testing.T) {
	c := laden(t, strings.Replace(sprintConfig, "%s",
		`"states": {"entwurf": {"retries": 5}}, "sprint": {"retries": 4, "budget": 12.5, "parallel": 2}`, 1))
	one, seven := 1, 7
	cases := []struct {
		name   string
		sprint *int
		state  string
		task   *int
		want   int
		level  string
	}{
		{"aufgabe", &one, "entwurf", &seven, 7, LevelTask},
		{"spalte", &one, "entwurf", nil, 5, LevelState},
		{"sprint", &one, "backlog", nil, 1, LevelSprint},
		{"projekt", nil, "backlog", nil, 4, LevelProject},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n, level := c.RetriesFor(tc.sprint, tc.state, tc.task)
			if n != tc.want || level != tc.level {
				t.Fatalf("got %d %q", n, level)
			}
		})
	}
	d := laden(t, strings.Replace(sprintConfig, "%s", `"version": 1`, 1))
	if n, level := d.RetriesFor(nil, "entwurf", nil); n != DefaultRetries || level != LevelDefault {
		t.Fatalf("got %d %q", n, level)
	}
}

func TestRetriesNullIstUngueltig(t *testing.T) {
	for _, extra := range []string{`"sprint": {"retries": 0}`, `"states": {"entwurf": {"retries": 0}}`} {
		_, err := Load(write(t, strings.Replace(sprintConfig, "%s", extra, 1)))
		if err == nil || !strings.Contains(err.Error(), "retries muss mindestens 1 sein") {
			t.Fatalf("%s: %v", extra, err)
		}
	}
}

func TestParallelMindestensEins(t *testing.T) {
	for _, v := range []string{"0", "-2"} {
		_, err := Load(write(t, strings.Replace(sprintConfig, "%s", `"sprint": {"parallel": `+v+`}`, 1)))
		if err == nil || !strings.Contains(err.Error(), "parallel muss mindestens 1 sein") {
			t.Fatalf("%s: %v", v, err)
		}
	}
	d := laden(t, strings.Replace(sprintConfig, "%s", `"version": 1`, 1))
	if d.ParallelFor(nil) != DefaultParallel {
		t.Fatal(d.ParallelFor(nil))
	}
	three := 3
	if d.ParallelFor(&three) != 3 {
		t.Fatal("sprint")
	}
}

func TestBudgetKaskade(t *testing.T) {
	c := laden(t, strings.Replace(sprintConfig, "%s", `"sprint": {"budget": 12.5}`, 1))
	if b, ok := c.BudgetFor(nil); !ok || b != 12.5 {
		t.Fatal(b, ok)
	}
	s := 3.0
	if b, ok := c.BudgetFor(&s); !ok || b != 3 {
		t.Fatal(b, ok)
	}
	d := laden(t, strings.Replace(sprintConfig, "%s", `"version": 1`, 1))
	if _, ok := d.BudgetFor(nil); ok {
		t.Fatal("kein Limit erwartet")
	}
	for _, v := range []string{"0", "-1"} {
		_, err := Load(write(t, strings.Replace(sprintConfig, "%s", `"sprint": {"budget": `+v+`}`, 1)))
		if err == nil || !strings.Contains(err.Error(), "budget muss größer als 0 sein") {
			t.Fatalf("%s: %v", v, err)
		}
	}
}
