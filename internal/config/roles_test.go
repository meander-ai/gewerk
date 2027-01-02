package config

import (
	"strings"
	"testing"
)

const board = `"board":{"states":["backlog","doing","review","done"]},
 "transitions":[{"from":"backlog","to":"doing"},{"from":"doing","to":"review"},
                {"from":"review","to":"doing"},{"from":"review","to":"done"}]`

func load(t *testing.T, extra string) *Config {
	t.Helper()
	c, err := Load(write(t, "{\"version\":1,"+board+","+extra+"}"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return c
}

const scopes = `"scopes":{
   "glossary":{"read":["docs/glossary/**"]},
   "adr":{"read":["docs/adr/**"]},
   "brain":{"read":["brain/**"]},
   "webCode":{"write":["src/web/**"]}},
 "bundles":{"frontend":["glossary","adr","webCode"],"analysis":["glossary","brain"]}`

// TestAccessVereinigtInnerhalbDerRolle: die Scopes einer Rolle werden
// *vereinigt*. §4.6 zeigt `grant: gewerk.frontend` als eine Liste — die Rolle
// bekommt alle darin. Verengt wird erst zwischen den Achsen.
func TestAccessVereinigtInnerhalbDerRolle(t *testing.T) {
	c := load(t, scopes+`,"roles":{"fe":{"grant":["frontend"]}}`)
	a, err := c.Access(Subject{Role: "fe", State: "doing"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"docs/glossary/T.md", "docs/adr/0001.md", "src/web/app.ts"} {
		if !a.CanRead(p) {
			t.Errorf("%q ist nicht lesbar, obwohl im Bundle", p)
		}
	}
	if a.CanRead("brain/x.md") {
		t.Error("brain ist lesbar, gehört aber zu einem anderen Bundle")
	}
	// Schreibrecht schließt Leserecht ein, aber nicht umgekehrt.
	if !a.CanWrite("src/web/app.ts") {
		t.Error("kein Schreibrecht auf src/web")
	}
	if a.CanWrite("docs/adr/0001.md") {
		t.Error("Schreibrecht auf einen reinen Lese-Scope")
	}
}

// TestZustandVerengt ist die dritte Achse aus §4.6 und die Wirkung, die §5.3
// als Folgezeile zeigt.
func TestZustandVerengt(t *testing.T) {
	c := load(t, scopes+`,"states":{"review":{"readonly":true}},
	              "roles":{"fe":{"grant":["frontend"]}}`)
	doing, _ := c.Access(Subject{Role: "fe", State: "doing"})
	review, _ := c.Access(Subject{Role: "fe", State: "review"})

	if !doing.CanWrite("src/web/app.ts") {
		t.Fatal("in doing fehlt das Schreibrecht")
	}
	if review.CanWrite("src/web/app.ts") {
		t.Fatal("readonly im Zustand review hat das Schreibrecht nicht genommen")
	}
	// Lesen bleibt unberührt: readonly nimmt Schreibrechte, keine Sicht.
	if !review.CanRead("src/web/app.ts") {
		t.Fatal("readonly hat auch das Leserecht genommen")
	}
	// Und das Muster bleibt für die Erklärung erhalten (§5.3).
	if len(c.RoleWritePatterns("fe")) != 1 {
		t.Fatal("das Schreibmuster ist nach der Verengung nicht mehr erklärbar")
	}
}

// TestZustandsGrantVerengtZusaetzlich prüft die Schnittmenge über die Achsen.
func TestZustandsGrantVerengtZusaetzlich(t *testing.T) {
	c := load(t, scopes+`,"states":{"review":{"grant":["adr"]}},
	              "roles":{"fe":{"grant":["frontend"]}}`)
	a, _ := c.Access(Subject{Role: "fe", State: "review"})
	if !a.CanRead("docs/adr/0001.md") {
		t.Fatal("der Zustands-Scope hat auch sich selbst ausgeschlossen")
	}
	if a.CanRead("docs/glossary/T.md") {
		t.Fatal("der Zustand hat nicht verengt — glossary liegt außerhalb seines Grants")
	}
}

// TestRolleOhneGrantSiehtNichts: §4.6 nennt als Standard für scope "eng".
func TestRolleOhneGrantSiehtNichts(t *testing.T) {
	c := load(t, scopes+`,"roles":{"leer":{}}`)
	a, _ := c.Access(Subject{Role: "leer", State: "doing"})
	if a.CanRead("docs/adr/0001.md") {
		t.Fatal("eine Rolle ohne grant sieht etwas")
	}
}

// TestDenyIstNichtVerhandelbar: §4.6 — deny "überstimmt alles", und eine
// Rolle kann nur ergänzen, nie zurücknehmen.
func TestDenyIstNichtVerhandelbar(t *testing.T) {
	c := load(t, scopes+`,"deny":["**/.env*"],
	              "roles":{"fe":{"grant":["frontend"],"deny":["src/web/geheim/**"]}}`)
	a, _ := c.Access(Subject{Role: "fe", State: "doing"})
	if a.CanRead(".env.local") {
		t.Fatal("projektweites deny wurde nicht angewandt")
	}
	if a.CanWrite("src/web/geheim/x.ts") {
		t.Fatal("rollen-deny wurde nicht angewandt")
	}
	if !a.CanWrite("src/web/app.ts") {
		t.Fatal("deny hat zu viel gesperrt")
	}
}

// TestScopeOwnersFindetRueckwaerts liefert den Grund, den §5.3 für eine
// verworfene Datei verlangt: nicht "fehlt", sondern welcher Scope sie
// hereingelassen hätte.
func TestScopeOwnersFindetRueckwaerts(t *testing.T) {
	c := load(t, scopes+`,"roles":{"fe":{"grant":["frontend"]}}`)
	owners := c.ScopeOwners("brain/patterns/forms.md")
	if strings.Join(owners, ",") != "brain" {
		t.Fatalf("ScopeOwners = %v, erwartet [brain]", owners)
	}
	if b := c.BundlesWith("brain"); strings.Join(b, ",") != "analysis" {
		t.Fatalf("BundlesWith(brain) = %v", b)
	}
	if owners := c.ScopeOwners("irgendwo/sonst.md"); len(owners) != 0 {
		t.Fatalf("ScopeOwners für einen ungedeckten Pfad = %v", owners)
	}
}

func TestRollenConfigWirdGeprueft(t *testing.T) {
	cases := map[string]struct{ cfg, want string }{
		"scope und bundle gleich benannt": {
			`"scopes":{"x":{"read":["a/**"]}},"bundles":{"x":["x"]}`, "zugleich Scope und Bundle"},
		"bundle zeigt ins Leere": {
			`"scopes":{"a":{"read":["a/**"]}},"bundles":{"b":["fehlt"]}`, "kein Scope"},
		"grant zeigt ins Leere": {
			`"roles":{"r":{"grant":["fehlt"]}}`, "weder ein Scope noch ein Bundle"},
		"leerer scope": {
			`"scopes":{"a":{}}`, "ist leer"},
		"zustand ist keine spalte": {
			`"states":{"gibtsnicht":{"readonly":true}}`, "keine Spalte"},
		"unbekannter layer": {
			`"roles":{"r":{"layers":[{"type":"telepathie"}]}}`, "unbekannter Layer-Typ"},
		"kb ohne paths": {
			`"roles":{"r":{"layers":[{"type":"kb"}]}}`, "braucht `paths`"},
		"roleBrief ohne path": {
			`"roles":{"r":{"layers":[{"type":"roleBrief"}]}}`, "braucht `path`"},
		"kaputtes muster": {
			`"scopes":{"a":{"read":["docs/[["]}}`, "ungültiges Muster"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load(write(t, "{\"version\":1,"+board+","+tc.cfg+"}"))
			if err == nil {
				t.Fatalf("angenommen, erwartet Ablehnung mit %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Fehler = %q, erwartet enthält %q", err, tc.want)
			}
		})
	}
}

// TestM1ConfigLaedtWeiter: die neuen Felder sind optional, der Vertrag bleibt
// additiv (§8 — eine nicht-migrierbare Version wäre das Ende des Projekts).
func TestM1ConfigLaedtWeiter(t *testing.T) {
	c := load(t, `"deny":[]`)
	if len(c.Roles) != 0 {
		t.Fatal("Rollen aus dem Nichts")
	}
	if _, err := c.Access(Subject{Role: "gibtsnicht", State: "doing"}); err == nil {
		t.Fatal("Access für eine undefinierte Rolle hat funktioniert")
	}
}

// --- M3 ---

const m3 = scopes + `,
 "runners":{"probe":{"run":"sh x.sh","timeout":"5m"}},
 "roles":{"dev":{"grant":["frontend"],"runner":"probe","commands":["task.move","next"]}}`

// TestKommandoflaeche ist §4.6: die Werkzeugoberfläche einer Rolle. Standard
// ist eng — wer nichts nennt, darf nichts.
func TestKommandoflaeche(t *testing.T) {
	c := load(t, m3)
	if !c.MayRun("dev", "task.move") {
		t.Error("erlaubtes Kommando verweigert")
	}
	if c.MayRun("dev", "task.create") {
		t.Error("nicht genanntes Kommando erlaubt")
	}
	if c.MayRun("gibtsnicht", "task.move") {
		t.Error("unbekannte Rolle darf etwas — sie muss zufallen, nicht aufgehen")
	}
	leer := load(t, scopes+`,"roles":{"stumm":{"grant":["frontend"]}}`)
	if leer.MayRun("stumm", "task.move") {
		t.Error("Rolle ohne `commands` darf etwas")
	}
}

func TestRunnerAufloesung(t *testing.T) {
	c := load(t, m3)
	name, r, err := c.RunnerFor("dev")
	if err != nil {
		t.Fatal(err)
	}
	if name != "probe" || r.Run != "sh x.sh" || r.Timeout != "5m" {
		t.Fatalf("Runner = %q %+v", name, r)
	}
	if _, _, err := c.RunnerFor("gibtsnicht"); err == nil {
		t.Error("Runner für unbekannte Rolle aufgelöst")
	}
	ohne := load(t, scopes+`,"roles":{"stumm":{"grant":["frontend"]}}`)
	if _, _, err := ohne.RunnerFor("stumm"); err == nil {
		t.Error("Rolle ohne `runner` aufgelöst")
	}
}

func TestRunnerKontextformatIstOptional(t *testing.T) {
	standard := load(t, m3)
	if got := standard.Runners["probe"].ContextFormat; got != "" {
		t.Fatalf("Standardformat = %q", got)
	}
	for _, format := range []string{"", "markdown", "messages"} {
		c := load(t, strings.Replace(m3, `"timeout":"5m"`,
			`"timeout":"5m","context_format":"`+format+`"`, 1))
		if got := c.Runners["probe"].ContextFormat; got != format {
			t.Fatalf("ContextFormat = %q, erwartet %q", got, format)
		}
	}
}

func TestM3ConfigWirdGeprueft(t *testing.T) {
	cases := map[string]struct{ cfg, want string }{
		"runner ohne run": {
			`"runners":{"r":{}}`, "`run` fehlt"},
		"runner mit unsinniger dauer": {
			`"runners":{"r":{"run":"x","timeout":"bald"}}`, "keine Dauer"},
		"runner mit unbekanntem kontextformat": {
			`"runners":{"r":{"run":"x","context_format":"yaml"}}`, "unbekanntes `context_format`"},
		"rolle zeigt auf fehlenden runner": {
			`"roles":{"r":{"runner":"weg"}}`, "Runner \"weg\" ist nicht definiert"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load(write(t, "{\"version\":1,"+board+","+tc.cfg+"}"))
			if err == nil {
				t.Fatalf("angenommen, erwartet Ablehnung mit %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Fehler = %q", err)
			}
		})
	}
}

// TestUnbekanntesKommandoInDerRolle: ein Tippfehler in `commands` soll beim
// Laden auffallen und nicht als stille Verweigerung zur Laufzeit.
func TestUnbekanntesKommandoInDerRolle(t *testing.T) {
	SetCommandCheck(func(name string) bool { return name == "task.move" })
	defer SetCommandCheck(func(string) bool { return true })

	_, err := Load(write(t, "{\"version\":1,"+board+`,"roles":{"r":{"commands":["task.mvoe"]}}}`))
	if err == nil || !strings.Contains(err.Error(), "kein Kommando") {
		t.Fatalf("Fehler = %v", err)
	}
}

// TestAssignAufUndefinierteRolleWirdAbgelehnt: Wie `fanout` muss auch
// `assign` eine definierte Rolle nennen. Eine Zuweisung ins Leere wurde
// sonst still gewählt — die Kante existierte, die Rolle nie (Pilot-Befund).
func TestAssignAufUndefinierteRolleWirdAbgelehnt(t *testing.T) {
	voll := `{
  "version": 1,
  "board": {"states": ["backlog", "doing", "review", "done"]},
  "transitions": [
    {"from": "backlog", "to": "doing", "assign": "ghost"},
    {"from": "doing", "to": "review"},
    {"from": "review", "to": "doing"},
    {"from": "review", "to": "done"}
  ],
  "roles": {"dev": {"commands": ["task.show"]}}
}`
	if _, err := Load(write(t, voll)); err == nil || !strings.Contains(err.Error(), "`assign` nennt die Rolle \"ghost\"") {
		t.Fatalf("Load ohne assign-Fehler: %v", err)
	}
	// Mit definierter Rolle lädt dieselbe Config.
	if _, err := Load(write(t, strings.Replace(voll, "\"ghost\"", "\"dev\"", 1))); err != nil {
		t.Fatalf("Load mit definierter assign-Rolle: %v", err)
	}
}

// TestShadowHintsMachenDieGateFalleSichtbar: Eine Vorwärtskante ohne Gates
// vor einer Vorwärtskante mit Gates aus demselben Ausgang wird gemeldet —
// `advance` nimmt die erste und wertet das Gate der zweiten nie aus. Die
// Reihenfolge selbst bleibt die Routing-Tabelle; der Hinweis ändert sie
// nicht, er macht sie sichtbar.
func TestShadowHintsMachenDieGateFalleSichtbar(t *testing.T) {
	vorlage := func(kanten string) string {
		return `{
  "version": 1,
  "board": {"states": ["backlog", "ready", "doing", "review", "done"]},
  "transitions": [` + kanten + `]
}`
	}
	gate := `{"type": "cmd", "run": "true"}`

	// Falle: erst die Kante ohne Gates, dann die gatterte aus demselben Ausgang.
	c, err := Load(write(t, vorlage(
		`{"from": "backlog", "to": "ready"},`+
			`{"from": "ready", "to": "doing"},`+
			`{"from": "ready", "to": "review", "gates": [`+gate+`]},`+
			`{"from": "doing", "to": "review"},`+
			`{"from": "review", "to": "done", "requireHuman": true}`)))
	if err != nil {
		t.Fatal(err)
	}
	hints := c.shadowHints()
	if len(hints) != 1 {
		t.Fatalf("hints = %v, erwartet genau einen", hints)
	}
	if !strings.Contains(hints[0], "ready -> doing") || !strings.Contains(hints[0], "ready -> review") {
		t.Errorf("Hinweis nennt die Kanten nicht: %q", hints[0])
	}

	// Gate zuerst: dieselben Kanten in anderer Reihenfolge, kein Hinweis.
	c2, err := Load(write(t, vorlage(
		`{"from": "backlog", "to": "ready"},`+
			`{"from": "ready", "to": "review", "gates": [`+gate+`]},`+
			`{"from": "ready", "to": "doing"},`+
			`{"from": "doing", "to": "review"},`+
			`{"from": "review", "to": "done", "requireHuman": true}`)))
	if err != nil {
		t.Fatal(err)
	}
	if hints := c2.shadowHints(); len(hints) != 0 {
		t.Errorf("hints trotz Gate zuerst: %v", hints)
	}

	// Rückwärtskanten nimmt advance nicht in die Routing-Tabelle auf —
	// eine Rückwärtskante ohne Gates vor einer gatterten löst keinen Hinweis aus.
	c3, err := Load(write(t, vorlage(
		`{"from": "backlog", "to": "ready"},`+
			`{"from": "ready", "to": "doing"},`+
			`{"from": "doing", "to": "review"},`+
			`{"from": "review", "to": "doing"},`+
			`{"from": "review", "to": "done", "requireHuman": true, "gates": [`+gate+`]}`)))
	if err != nil {
		t.Fatal(err)
	}
	if hints := c3.shadowHints(); len(hints) != 0 {
		t.Errorf("hints durch Rückwärtskante: %v", hints)
	}
}
