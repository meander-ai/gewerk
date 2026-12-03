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
			mc, err := c.ModelFor(tc.role, tc.state)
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
	_, err := c.ModelFor("setzer", "review")
	if err == nil || !strings.Contains(err.Error(), "mehrdeutig") {
		t.Fatal(err)
	}
}

func TestModellNirgendsGesetzt(t *testing.T) {
	c := laden(t, kaskade)
	mc, err := c.ModelFor("lektor", "entwurf")
	if err != nil || mc.Model != "" || mc.Level != "" {
		t.Fatal(mc, err)
	}
}
