package scaffold

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/task"
)

// repoRoot legt eine .git-Attrappe an: Init unterscheidet seit ADR 0036,
// ob unter root ein Git-Repo liegt, und genau das soll dieser Test abbilden.
// Ein leeres Verzeichnis genügt der Prüfung — Init führt kein git aus.
func repoRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestInitLegtLayoutAn(t *testing.T) {
	root := repoRoot(t)
	if _, err := Init(root); err != nil {
		t.Fatal(err)
	}
	// §3: das Verzeichnislayout im Zielprojekt.
	for _, p := range []string{
		"config.json", "config.schema.json", "schema.json",
		"pricing.json", "pricing.schema.json",
		"tasks", "events", "gates", "views",
	} {
		if _, err := os.Stat(filepath.Join(root, brand.Dir, p)); err != nil {
			t.Errorf("%s fehlt: %v", p, err)
		}
	}
	// Leere Verzeichnisse überleben Git nicht.
	for _, d := range []string{"tasks", "events", "gates", "views"} {
		if _, err := os.Stat(filepath.Join(root, brand.Dir, d, ".gitkeep")); err != nil {
			t.Errorf("%s/.gitkeep fehlt", d)
		}
	}
}

func TestInitIgnoriertFluechtigeSprintLaufdateien(t *testing.T) {
	root := repoRoot(t)
	if _, err := Init(root); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{
		".gewerk/events/.state.lock",
		".gewerk/sprints/.loop.lock",
		".gewerk/sprints/*.lock",
		".gewerk/sprints/*.stop",
		".gewerk/sprints/*.log",
	} {
		if !strings.Contains(string(raw), entry+"\n") {
			t.Errorf(".gitignore enthält %q nicht:\n%s", entry, raw)
		}
	}
}

// TestInitOhneRepoLegtKeineGitDateienAn ist der Gegenfall zu den beiden
// Tests oben (ADR 0036): Ein zentrales Projekt hat kein Repo, und dann darf
// init weder .gitkeep noch .gitignore erzeugen. Jene beschreiben das
// Versionieren; sie wirkungslos hinzulegen würde eine Repo-Bindung
// suggerieren, die nicht besteht.
func TestInitOhneRepoLegtKeineGitDateienAn(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(root); err != nil {
		t.Fatal(err)
	}
	// Das Layout selbst muss vollständig dastehen — nur die Git-Artefakte
	// entfallen, nicht die Projektdateien.
	for _, p := range []string{
		"config.json", "config.schema.json", "schema.json",
		"pricing.json", "pricing.schema.json",
		"tasks", "events", "gates", "views",
	} {
		if _, err := os.Stat(filepath.Join(root, brand.Dir, p)); err != nil {
			t.Errorf("%s fehlt: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".gitignore")); !os.IsNotExist(err) {
		t.Errorf(".gitignore ohne Repo angelegt: %v", err)
	}
	for _, d := range []string{"tasks", "events", "gates", "views"} {
		if _, err := os.Stat(filepath.Join(root, brand.Dir, d, ".gitkeep")); !os.IsNotExist(err) {
			t.Errorf("%s/.gitkeep ohne Repo angelegt: %v", d, err)
		}
	}
}

// TestInitIstWiederholbar: init darf eine bestehende Config nicht überschreiben.
func TestInitIstWiederholbar(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(root); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(root, brand.Dir, "config.json")
	eigen := `{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"}]}`
	if err := os.WriteFile(cfg, []byte(eigen), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Init(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != eigen {
		t.Fatalf("eigene Config wurde überschrieben:\n%s", got)
	}
	// Beide nutzer-eigenen Dateien bleiben unangetastet.
	if strings.Join(res.Skipped, ",") != ".gewerk/runners/pi.sh,.gewerk/runners/pi-permit.ts,.gewerk/config.json,.gewerk/pricing.json" {
		t.Fatalf("skipped = %v", res.Skipped)
	}
}

// TestStandardconfigIstGueltig: die ausgelieferte Config muss durch die eigene
// Prüfung kommen — sonst begrüßt init den Nutzer mit einem kaputten Projekt.
func TestStandardconfigIstGueltig(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(root); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(root); err != nil {
		t.Fatalf("Standardconfig wird von config.Load abgelehnt: %v", err)
	}
}

func compile(t *testing.T, name string, raw []byte) *jsonschema.Schema {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("%s ist kein gültiges JSON: %v", name, err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(name, doc); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	s, err := c.Compile(name)
	if err != nil {
		t.Fatalf("%s ist kein gültiges JSON Schema: %v", name, err)
	}
	return s
}

// TestStandardconfigErfuelltSchema ist die Zusage aus ADR 0002: die
// ausgelieferte Beispielconfig wird gegen das ausgelieferte Schema validiert.
// Ohne diesen Test wäre die Vervollständigung im Editor beliebig falsch, ohne
// dass es jemandem auffiele.
// TestPreistabelleErfuelltSchema: dieselbe Zusage wie für die Config — was
// init ausliefert, muss durch das mitgelieferte Schema kommen.
func TestPreistabelleErfuelltSchema(t *testing.T) {
	s := compile(t, "pricing.schema.json", pricingSchema)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(defaultPricing))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(doc); err != nil {
		t.Fatalf("Preistabelle verletzt das eigene Schema:\n%v", err)
	}
}

// TestPreistabelleLaedt prüft, was M3 von ihr braucht: die Version, die in
// jedes Nutzungsereignis gestempelt wird.
func TestPreistabelleLaedt(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(root); err != nil {
		t.Fatal(err)
	}
	tab, err := pricing.Load(root)
	if err != nil {
		t.Fatalf("Preistabelle wird von der eigenen Prüfung abgelehnt: %v", err)
	}
	if tab == nil || tab.Version == "" {
		t.Fatal("keine Version")
	}
	// Die ausgelieferten Sätze sind von der Preisseite abgeschrieben (`source`,
	// `checked`). Abgeschriebenes prüft man gegen die Regel, nach der es
	// gebildet ist: Cache-Writes kosten 1,25× bzw. 2× den Eingabesatz, ein
	// Cache-Read weniger als die Eingabe. Ein Tippfehler fällt so auf, statt
	// still jede Auswertung zu verfälschen.
	if len(tab.Models) == 0 {
		t.Fatal("keine Modelle")
	}
	for name, r := range tab.Models {
		if r.Input == nil || r.Output == nil || r.CacheRead == nil || r.CacheWrite == nil || r.CacheWrite1h == nil {
			t.Errorf("%s: ein Satz fehlt: %+v", name, r)
			continue
		}
		in := *r.Input
		if d := *r.CacheWrite - 1.25*in; d > 1e-9 || d < -1e-9 {
			t.Errorf("%s: cache_write %v ist nicht 1,25 × input %v", name, *r.CacheWrite, in)
		}
		if d := *r.CacheWrite1h - 2*in; d > 1e-9 || d < -1e-9 {
			t.Errorf("%s: cache_write_1h %v ist nicht 2 × input %v", name, *r.CacheWrite1h, in)
		}
		if *r.CacheRead >= in {
			t.Errorf("%s: cache_read %v ist nicht billiger als input %v", name, *r.CacheRead, in)
		}
	}
}

func TestHaikuStaffelpreisWirdAusgeliefert(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(root); err != nil {
		t.Fatal(err)
	}
	tab, err := pricing.Load(root)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		prompt                         int64
		input, output                  float64
		cacheRead, cacheWrite, cache1h float64
	}{
		{prompt: 100000, input: 0.10, output: 0.50, cacheRead: 0.01, cacheWrite: 0.125, cache1h: 0.20},
		{prompt: 100001, input: 0.50, output: 2.50, cacheRead: 0.05, cacheWrite: 0.625, cache1h: 1.00},
	} {
		r, ok := tab.RatesFor("claude-haiku-5-5", tc.prompt)
		if !ok {
			t.Fatal("Haiku 5.5 fehlt in der ausgelieferten Tabelle")
		}
		if r.Input == nil || r.Output == nil || r.CacheRead == nil || r.CacheWrite == nil || r.CacheWrite1h == nil {
			t.Fatalf("Prompt %d: unvollständige Sätze: %+v", tc.prompt, r)
		}
		if *r.Input != tc.input || *r.Output != tc.output || *r.CacheRead != tc.cacheRead ||
			*r.CacheWrite != tc.cacheWrite || *r.CacheWrite1h != tc.cache1h {
			t.Errorf("Prompt %d: Sätze = %v/%v/%v/%v/%v, erwartet %v/%v/%v/%v/%v",
				tc.prompt, *r.Input, *r.Output, *r.CacheRead, *r.CacheWrite, *r.CacheWrite1h,
				tc.input, tc.output, tc.cacheRead, tc.cacheWrite, tc.cache1h)
		}
	}
}

// TestFehlendePreistabelleIstKeinFehler: ein Lauf soll nicht daran scheitern,
// dass niemand Preise gepflegt hat.
func TestFehlendePreistabelleIstKeinFehler(t *testing.T) {
	tab, err := pricing.Load(t.TempDir())
	if err != nil {
		t.Fatalf("fehlende Tabelle als Fehler gemeldet: %v", err)
	}
	if tab != nil {
		t.Fatal("Tabelle aus dem Nichts")
	}
	if pricing.VersionOf(nil) != "" {
		t.Fatal("Version aus dem Nichts")
	}
}

func TestStandardconfigErfuelltSchema(t *testing.T) {
	s := compile(t, "config.schema.json", configSchema)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(defaultConfig))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(doc); err != nil {
		t.Fatalf("Standardconfig verletzt das eigene Schema:\n%v", err)
	}
}

// TestSchemaLehntAbWasDieMaschineAblehnt: Schema und Go-Prüfung dürfen nicht
// auseinanderlaufen. Was im Editor rot ist, muss auch die CLI ablehnen.
func TestSchemaLehntAbWasDieMaschineAblehnt(t *testing.T) {
	s := compile(t, "config.schema.json", configSchema)
	cases := map[string]string{
		"unbekanntes feld":     `{"version":1,"board":{"states":["a","b"]},"transitions":[],"rollen":{}}`,
		"gate ohne run":        `{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"cmd"}]}]}`,
		"unbekannter gate-typ": `{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"orakel","run":"x"}]}]}`,
		"eine spalte":          `{"version":1,"board":{"states":["a"]},"transitions":[]}`,
		"doppelte spalte":      `{"version":1,"board":{"states":["a","a"]},"transitions":[]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			doc, err := jsonschema.UnmarshalJSON(strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Validate(doc); err == nil {
				t.Fatal("das Schema hat angenommen, was die CLI ablehnt")
			}
		})
	}
}

// TestSchemaKenntAlleFelder fängt die Richtung, die eine Validierung nicht
// fängt: ein Feld, das es in Go gibt, im Schema aber fehlt. Dann fehlte im
// Editor die Vervollständigung, ohne dass irgendetwas fehlschlüge.
func TestSchemaKenntAlleFelder(t *testing.T) {
	cases := []struct {
		name   string
		raw    []byte
		path   []string
		goType reflect.Type
	}{
		{"config", configSchema, nil, reflect.TypeOf(config.Config{})},
		{"board", configSchema, []string{"board"}, reflect.TypeOf(config.Board{})},
		{"transition", configSchema, []string{"transitions", "items"}, reflect.TypeOf(config.Transition{})},
		{"gate", configSchema, []string{"transitions", "items", "gates", "items"}, reflect.TypeOf(config.Gate{})},
		{"scope", configSchema, []string{"scopes", "additionalProperties"}, reflect.TypeOf(config.Scope{})},
		{"stateScope", configSchema, []string{"states", "additionalProperties"}, reflect.TypeOf(config.StateScope{})},
		{"role", configSchema, []string{"roles", "additionalProperties"}, reflect.TypeOf(config.Role{})},
		{"runner", configSchema, []string{"runners", "additionalProperties"}, reflect.TypeOf(config.Runner{})},
		{"isolation", configSchema, []string{"roles", "additionalProperties", "isolation"}, reflect.TypeOf(config.Isolation{})},
		{"gate", configSchema, []string{"transitions", "items", "gates", "items"}, reflect.TypeOf(config.Gate{})},
		{"layer", configSchema, []string{"roles", "additionalProperties", "layers", "items"}, reflect.TypeOf(config.LayerSpec{})},
		{"pricing", pricingSchema, nil, reflect.TypeOf(pricing.Table{})},
		{"pricingRates", pricingSchema, []string{"models", "additionalProperties"}, reflect.TypeOf(pricing.Rates{})},
		{"pricingTier", pricingSchema, []string{"tiers", "items"}, reflect.TypeOf(pricing.Tier{})},
		{"pricingTierRates", pricingSchema, []string{"tiers", "items", "rates"}, reflect.TypeOf(pricing.Rates{})},
		{"task", taskSchema, nil, reflect.TypeOf(task.Task{})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var doc map[string]any
			if err := json.Unmarshal(tc.raw, &doc); err != nil {
				t.Fatal(err)
			}
			node := doc
			for _, step := range tc.path {
				props, _ := node["properties"].(map[string]any)
				if props == nil {
					props = node
				}
				next, ok := props[step].(map[string]any)
				if !ok {
					if next, ok = node[step].(map[string]any); !ok {
						t.Fatalf("Pfad %v: %q fehlt im Schema", tc.path, step)
					}
				}
				node = next
			}
			props, _ := node["properties"].(map[string]any)
			for i := 0; i < tc.goType.NumField(); i++ {
				f := tc.goType.Field(i)
				tag := f.Tag.Get("json")
				if tag == "" {
					tag = f.Tag.Get("yaml")
				}
				name, _, _ := strings.Cut(tag, ",")
				if name == "" || name == "-" {
					continue
				}
				if _, ok := props[name]; !ok {
					t.Errorf("Feld %s.%s (%q) fehlt im Schema — im Editor gäbe es dafür keine Vervollständigung",
						tc.goType.Name(), f.Name, name)
				}
			}
		})
	}
}
