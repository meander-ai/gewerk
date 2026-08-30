package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/easyt1ger/gewerk/internal/config"
)

// mitScopes ist ein Board mit Scopes, aber ohne Rollen — der Ausgangspunkt,
// von dem aus ein Team entsteht.
const mitScopes = `{
  "board": {"states": ["backlog", "doing", "done"]},
  "transitions": [
    {"from": "backlog", "to": "doing"},
    {"from": "doing", "to": "done"}
  ],
  "scopes": {
    "code":   {"read": ["src/**"], "write": ["src/**"]},
    "briefs": {"read": ["roles/**"]}
  },
  "runners": {"pi": {"run": "sh pi.sh"}}
}
`

func rolle(t *testing.T, raw string) config.Role {
	t.Helper()
	r, err := config.ParseRole(raw)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestRolleAnlegenUndErsetzen: gespeichert wird ersetzend, nicht
// zusammenführend. Wer `commands` weglässt, meint eine Rolle ohne Kommandos.
func TestRolleAnlegenUndErsetzen(t *testing.T) {
	p := setup(t, mitScopes)

	res, err := p.SetRole("dev", rolle(t, `{"grant":["code"],"runner":"pi","commands":["next","task.advance"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.Roles, ",") != "dev" {
		t.Fatalf("team = %v", res.Roles)
	}

	// Ersetzen: die zweite Fassung hat keinen Runner mehr.
	if _, err := p.SetRole("dev", rolle(t, `{"grant":["code"],"commands":["next"]}`)); err != nil {
		t.Fatal(err)
	}
	p = reopen(t, p)
	if r := p.Config.Roles["dev"]; r.Runner != "" || len(r.Commands) != 1 {
		t.Fatalf("die Vorgängerfassung wirkt nach: %+v", r)
	}
}

// TestRolleWirdGegenDieGanzeConfigGeprueft: eine Rolle, die auf einen Scope
// zeigt, den es nicht gibt, würde später leere Layer rendern — ohne dass
// irgendwo etwas fehlschlägt.
func TestRolleWirdGegenDieGanzeConfigGeprueft(t *testing.T) {
	p := setup(t, mitScopes)
	for _, tc := range []struct{ name, spec, want string }{
		{"unbekannter scope", `{"grant":["gibtsnicht"],"commands":["next"]}`, "weder ein Scope noch ein Bundle"},
		{"unbekannter runner", `{"runner":"gibtsnicht","commands":["next"]}`, "ist nicht definiert"},
		{"unbekannter layer", `{"layers":[{"type":"telepathie"}]}`, "unbekannter Layer-Typ"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := p.SetRole("x", rolle(t, tc.spec))
			if err == nil {
				t.Fatal("angenommen")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Fehler %q enthält nicht %q", err, tc.want)
			}
		})
	}
	// Und nichts davon hat die geladene Config angefasst.
	if len(p.Config.Roles) != 0 {
		t.Fatalf("eine abgelehnte Rolle ist hängengeblieben: %v", p.Config.RoleNames())
	}
}

// TestRolleAnEinerKanteBleibt: eine `assign`-Angabe auf eine Rolle, die es
// nicht gibt, wäre eine stille Zuweisung ins Leere — `next` fände nie Arbeit,
// ohne dass etwas fehlschlüge.
func TestRolleAnEinerKanteBleibt(t *testing.T) {
	cfg := strings.Replace(mitScopes,
		`{"from": "backlog", "to": "doing"}`,
		`{"from": "backlog", "to": "doing", "assign": "dev"}`, 1)
	p := setup(t, cfg)
	if _, err := p.SetRole("dev", rolle(t, `{"commands":["next"]}`)); err != nil {
		t.Fatal(err)
	}
	_, err := p.RemoveRole("dev")
	if err == nil {
		t.Fatal("die Rolle wurde unter der Kante weggezogen")
	}
	if !strings.Contains(err.Error(), "backlog -> doing") {
		t.Errorf("die Meldung nennt die Kante nicht: %v", err)
	}
}

// TestRollenaenderungLaesstDenRestInRuhe ist dieselbe Zusage wie bei den
// Spalten: das Kommando ändert `roles` und sonst kein Byte.
func TestRollenaenderungLaesstDenRestInRuhe(t *testing.T) {
	p := setup(t, mitScopes)
	before, err := os.ReadFile(config.Path(p.Root))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.SetRole("dev", rolle(t, `{"grant":["code"],"commands":["next"]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RemoveRole("dev"); err != nil {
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

// TestBeschreibungSchreibenUndLesen — der Pfad kommt aus der Config, nicht
// vom Aufrufer.
func TestBeschreibungSchreibenUndLesen(t *testing.T) {
	p := setup(t, mitScopes)
	if _, err := p.SetRole("dev", rolle(t,
		`{"grant":["code","briefs"],"commands":["next"],"layers":[{"type":"roleBrief","path":"roles/dev.md"}]}`)); err != nil {
		t.Fatal(err)
	}

	// Vor dem Schreiben: die Datei fehlt, und das wird gesagt.
	b, err := p.ReadBrief("dev")
	if err != nil {
		t.Fatal(err)
	}
	if b.Exists {
		t.Fatal("die Datei existiert schon")
	}
	if !b.InScope {
		t.Fatal("roles/** ist gewährt, gilt aber als außerhalb")
	}

	// Kein abschließender Zeilenumbruch in der Eingabe — er muss dazukommen.
	if _, err := p.WriteBrief("dev", "Du baust die Sache."); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(p.Root, "roles", "dev.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "Du baust die Sache.\n" {
		t.Fatalf("inhalt = %q", raw)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "roles", "dev.md.tmp")); !os.IsNotExist(err) {
		t.Error("die Nachbardatei liegt noch da")
	}
}

// TestBeschreibungAusserhalbDesScopes ist der häufigste Fehler beim Einrichten
// einer Rolle: die Datei ist da und trotzdem unsichtbar. Sonst findet man das
// nur über `context --explain`.
func TestBeschreibungAusserhalbDesScopes(t *testing.T) {
	p := setup(t, mitScopes)
	if _, err := p.SetRole("dev", rolle(t,
		`{"grant":["code"],"commands":["next"],"layers":[{"type":"roleBrief","path":"roles/dev.md"}]}`)); err != nil {
		t.Fatal(err)
	}
	b, err := p.WriteBrief("dev", "Steht da und wird nie gelesen.")
	if err != nil {
		t.Fatal(err)
	}
	if !b.Exists {
		t.Fatal("nicht geschrieben")
	}
	if b.InScope {
		t.Fatal("roles/** ist nicht gewährt, gilt aber als sichtbar")
	}
}

// TestOhneRoleBriefLayerGibtEsNichtsZuSchreiben: der Pfad wird nachgeschlagen,
// nicht übergeben. Ohne Layer gibt es keinen.
func TestOhneRoleBriefLayerGibtEsNichtsZuSchreiben(t *testing.T) {
	p := setup(t, mitScopes)
	if _, err := p.SetRole("dev", rolle(t, `{"commands":["next"]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.WriteBrief("dev", "irgendwas"); err == nil {
		t.Fatal("geschrieben, obwohl kein Layer den Ort nennt")
	} else if got := code(t, err); got != CodeNoSuchRole {
		t.Fatalf("code = %s", got)
	}
}

// TestBeschreibungFuehrtNichtAusDemProjekt: der Pfad kommt zwar aus der
// Config, aber die Config schreibt auch ein Mensch.
func TestBeschreibungFuehrtNichtAusDemProjekt(t *testing.T) {
	p := setup(t, mitScopes)
	if _, err := p.SetRole("dev", rolle(t,
		`{"commands":["next"],"layers":[{"type":"roleBrief","path":"../../woanders.md"}]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.WriteBrief("dev", "raus hier"); err == nil {
		t.Fatal("ein Pfad aus dem Projekt heraus wurde angenommen")
	}
}
