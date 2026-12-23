package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
)

// write legt eine Config an und gibt die Projektwurzel zurück.
func write(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, brand.Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

const minimal = `{
  "version": 1,
  "board": {"states": ["a", "b"]},
  "transitions": [{"from": "a", "to": "b"}]
}`

func TestLoadMinimal(t *testing.T) {
	c, err := Load(write(t, minimal))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	// §4.2: ohne Angabe sind Start und Ende der erste und letzte Zustand.
	if c.Board.Start != "a" || c.Board.End != "b" {
		t.Fatalf("start/end = %q/%q, erwartet a/b", c.Board.Start, c.Board.End)
	}
}

// TestRundreiseAlteConfigOhneSprint: Eine Config von vor den Sprint-Werten
// lädt ohne sie, und das Schreiben eines anderen Eintrags ergänzt kein
// sprint-Feld — additiv statt migrationspflichtig (ADR 0026, R-A).
func TestRundreiseAlteConfigOhneSprint(t *testing.T) {
	root := write(t, minimal)
	c, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Sprint.Retries != nil || c.Sprint.Budget != nil || c.Sprint.Parallel != nil {
		t.Fatalf("alte Config hat Sprint-Werte: %+v", c.Sprint)
	}
	if err := c.Save(root, "board"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"sprint"`) {
		t.Fatalf("Save hat ein sprint-Feld ergänzt:\n%s", raw)
	}
	c2, err := Load(root)
	if err != nil {
		t.Fatalf("erneutes Load: %v", err)
	}
	if c2.Board.Start != c.Board.Start || c2.Board.End != c.Board.End ||
		strings.Join(c2.Board.States, ",") != strings.Join(c.Board.States, ",") {
		t.Fatalf("Rundreise verändert das Board: %+v vs %+v", c2.Board, c.Board)
	}
	// Der volle Serialisierungspfad ebenfalls: omitzero lässt sprint weg,
	// und die Ausgabe lädt wieder.
	out, err := c.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if strings.Contains(string(out), `"sprint"`) {
		t.Fatalf("Marshal hat ein sprint-Feld ergänzt:\n%s", out)
	}
	if _, err := Load(write(t, string(out))); err != nil {
		t.Fatalf("Marshal-Ausgabe lädt nicht: %v", err)
	}
}

// TestRejects prüft, was §4.2 ausschließt. Jeder Fall ist eine Aussage des
// Handovers, nicht bloß eine Plausibilitätsprüfung.
func TestRejects(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{
			// §4.2: "keine Schleifen im Übergang"
			"schleife",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"},{"from":"a","to":"a"}]}`,
			"auf sich selbst",
		},
		{
			// §4.2: "Genau ein Start- und ein Endzustand"
			"endzustand mit ausgang",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"},{"from":"b","to":"a"}]}`,
			"Endzustand",
		},
		{
			"unerreichbare spalte",
			`{"version":1,"board":{"states":["a","b","c"]},"transitions":[{"from":"a","to":"c"}]}`,
			"nicht erreichbar",
		},
		{
			"sackgasse",
			`{"version":1,"board":{"states":["a","b","c"]},"transitions":[{"from":"a","to":"b"},{"from":"a","to":"c"}]}`,
			"Sackgasse",
		},
		{
			"doppelte kante",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"},{"from":"a","to":"b"}]}`,
			"doppelt definiert",
		},
		{
			"unbekannter zustand",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"z"}]}`,
			"kein Zustand",
		},
		{
			// Ein Gate-Typ aus einem späteren Meilenstein darf nicht
			// durchrutschen — es liefe nie und niemandem fiele es auf.
			"unbekannter gate-typ",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"orakel","run":"x"}]}]}`,
			"unbekannter Gate-Typ",
		},
		{
			"judge ohne role",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"judge","accept":"JA","reject":"NEIN"}]}]}`,
			"braucht `role`",
		},
		{
			"judge ohne urteilsworte",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"judge","role":"r"}]}]}`,
			"`accept` und `reject`",
		},
		{
			"judge mit verschachtelten worten",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"judge","role":"r","accept":"BESTANDEN","reject":"NICHT BESTANDEN"}]}]}`,
			"einander nicht enthalten",
		},
		{
			"judge über die eigene arbeit",
			`{"version":1,"board":{"states":["a","b","c"]},"transitions":[{"from":"a","to":"b","assign":"r"},{"from":"b","to":"c"},{"from":"a","to":"c","gates":[{"type":"judge","role":"r","accept":"JA","reject":"NEIN"}]}],"roles":{"r":{"commands":["next"]}}}`,
			"kann darüber nicht urteilen",
		},
		{
			"richter der übergibt",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"judge","role":"r","accept":"JA","reject":"NEIN"}]}],"roles":{"r":{"commands":["task.advance"]}}}`,
			"ein Richter übergibt nicht",
		},
		{
			"schema ohne abschnitte",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"schema"}]}]}`,
			"`schema` braucht `sections`",
		},
		{
			"schema mit fremdem feld",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"schema","sections":["X"],"run":"true"}]}]}`,
			"kennt nur `sections`",
		},
		{
			"zwei richter mit derselben kennung",
			`{"version":1,"board":{"states":["a","b","c"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"judge","role":"r","accept":"JA","reject":"NEIN"}]},{"from":"b","to":"c","gates":[{"type":"judge","role":"r","accept":"JA","reject":"NEIN"}]}],"roles":{"r":{"commands":["next"]}}}`,
			"teilen sie Budget und Log",
		},
		{
			"richter mit eigener isolation",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"judge","role":"r","accept":"JA","reject":"NEIN"}]}],"roles":{"r":{"commands":["next"],"isolation":{"type":"worktree"}}}}`,
			"trägt `isolation`",
		},
		{
			"judge mit unbekannter rolle",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"judge","role":"r","accept":"JA","reject":"NEIN"}]}],"roles":{"x":{"commands":["next"]}}}`,
			"die es nicht gibt",
		},
		{
			"artefakt-gate ohne dateinamen",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"artifact"}]}]}`,
			"`artifact` fehlt",
		},
		{
			// Der Name adressiert eine Datei im Artefaktverzeichnis der
			// Aufgabe. Ein Pfad führte da heraus.
			"artefakt-gate mit pfad",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"artifact","artifact":"../../etc/passwd"}]}]}`,
			"Dateiname, kein Pfad",
		},
		{
			"artefakt-gate mit run",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"artifact","artifact":"d.md","run":"x"}]}]}`,
			"`run` gehört zum Typ",
		},
		{
			"cmd-gate mit artefaktfeldern",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"cmd","run":"x","artifact":"d.md"}]}]}`,
			"gehören zum Typ",
		},
		{
			"gate ohne run",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"type":"cmd"}]}]}`,
			"`run` fehlt",
		},
		{
			"doppelter gate-name",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b","gates":[{"run":"npm test"},{"run":"npm  test"}]}]}`,
			"doppelt",
		},
		{
			"unbekanntes feld",
			`{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"}],"rollen":{}}`,
			"unknown field",
		},
		{
			"config aus der zukunft",
			`{"version":99,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"}]}`,
			"neuer als dieses Programm",
		},
		{
			"start gleich ende",
			`{"version":1,"board":{"states":["a","b"],"start":"a","end":"a"},"transitions":[{"from":"a","to":"b"}]}`,
			"beide",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(write(t, tc.body))
			if err == nil {
				t.Fatalf("Config wurde angenommen, erwartet Ablehnung mit %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Fehler = %q, erwartet enthält %q", err, tc.want)
			}
		})
	}
}

// TestAllowedNextFolgtSpaltenreihenfolge: die Reihenfolge kommt aus
// board.states, nicht aus der Reihenfolge der Übergänge. Sonst wäre die
// Ausgabe von der Schreibweise der Config abhängig.
func TestAllowedNextFolgtSpaltenreihenfolge(t *testing.T) {
	c, err := Load(write(t, `{
      "version":1,
      "board":{"states":["backlog","ready","doing","review","done"]},
      "transitions":[
        {"from":"backlog","to":"ready"},
        {"from":"ready","to":"review"},
        {"from":"ready","to":"doing"},
        {"from":"doing","to":"review"},
        {"from":"review","to":"done"}
      ]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(c.AllowedNext("ready"), ",")
	if got != "doing,review" {
		t.Fatalf("AllowedNext = %q, erwartet \"doing,review\"", got)
	}
}

func TestGateNameAusRunAbgeleitet(t *testing.T) {
	if got := (Gate{Run: "npm test"}).ID(); got != "npm-test" {
		t.Fatalf("ID = %q, erwartet npm-test", got)
	}
	if got := (Gate{Name: "tests", Run: "npm test"}).ID(); got != "tests" {
		t.Fatalf("ID = %q, erwartet tests", got)
	}
}
