package render

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// -update schreibt die Golden-Files neu. Bewusst ein Schalter und kein
// Automatismus: ein Golden-File, das sich selbst repariert, prüft nichts.
var update = flag.Bool("update", false, "Golden-Files neu schreiben")

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s fehlt — `go test ./internal/render/ -update` legt es an: %v", path, err)
	}
	if got != string(want) {
		t.Fatalf("Ausgabe weicht von %s ab.\n--- erwartet ---\n%s\n--- bekommen ---\n%s", path, want, got)
	}
}

// full ist die Eingabe, an der alle Layer-Typen aus §4.7 vorkommen.
func full() Input {
	return Input{
		Role: "frontend-dev",
		Task: Task{
			ID:    "104",
			Title: "OAuth Refresh",
			Sections: []Section{
				{Name: "Beschreibung", Body: "\nRefresh-Token laufen nach 30 Tagen ab.\n"},
				{Name: "Akzeptanzkriterien", Body: "\n- [ ] Ablauf wird erneuert\n- [ ] Fehlerfall geloggt\n"},
				{Name: "Architektur-Notiz", Body: "\n"},
			},
		},
		Workflow: Workflow{
			States:      []string{"backlog", "ready", "doing", "review", "done"},
			Current:     "doing",
			AllowedNext: []string{"review"},
			Gates:       []string{"review: tests"},
		},
		Layers: []Layer{
			{Type: "kb", Docs: []Doc{
				{Path: "docs/conventions/naming.md", Content: "# Benennung\n\nDeutsche Bezeichner in der Domäne.\n"},
				{Path: "docs/glossary/Refresh-Token.md", Content: "# Refresh-Token\n\nLanglebiges Token.\n"},
			}},
			{Type: "workflow"},
			{Type: "roleBrief", Docs: []Doc{
				{Path: "roles/frontend-dev.md", Content: "Du baust die Weboberfläche.\n"},
			}},
			{Type: "taskSections", Sections: []string{"Beschreibung", "Akzeptanzkriterien", "Architektur-Notiz"}},
			{Type: "taskRefs", Docs: []Doc{
				{Path: "docs/adr/0012-auth.md", Content: "# Auth\n\nEntscheidung.\n"},
			}},
			{Type: "lastRejection", Rejection: &Rejection{From: "review", To: "doing", Note: "Fehlerfall fehlt"}},
		},
	}
}

// TestGoldenVoll ist das Erfolgskriterium aus §8/M2: gleiche Eingabe,
// byte-identische Ausgabe.
func TestGoldenVoll(t *testing.T) { golden(t, "voll", Markdown(full())) }

// minimal ist die Eingabe mit nur einem Layer — für Golden-Files, die den
// kleinen Fall prüfen wollen.
func minimal() Input {
	return Input{
		Role:     "reviewer",
		Task:     Task{ID: "7", Title: "Kleinigkeit"},
		Workflow: Workflow{States: []string{"a", "b"}, Current: "a", AllowedNext: []string{"b"}},
		Layers:   []Layer{{Type: "workflow"}},
	}
}

// TestGoldenMinimal: eine Rolle mit nur einem Layer.
func TestGoldenMinimal(t *testing.T) {
	golden(t, "minimal", Markdown(minimal()))
}

// TestGoldenOhneRueckweisung: `lastRejection` ohne Rückweisung erzeugt keinen
// Block. §4.7: "nur wenn aus review zurückgekommen".
func TestGoldenOhneRueckweisung(t *testing.T) {
	in := full()
	for i := range in.Layers {
		if in.Layers[i].Type == "lastRejection" {
			in.Layers[i].Rejection = nil
		}
	}
	golden(t, "ohne-rueckweisung", Markdown(in))
}

// TestWiederholbar: dieselbe Eingabe, hundertmal gerendert, ergibt denselben
// Text. Fängt jede versehentliche Abhängigkeit von Map-Reihenfolge, Uhr oder
// Zufall — Invariante 4.
func TestWiederholbar(t *testing.T) {
	want := Markdown(full())
	for i := 0; i < 100; i++ {
		if got := Markdown(full()); got != want {
			t.Fatalf("Durchlauf %d weicht ab", i)
		}
	}
}

// TestKeineDoppelung: ein Dokument, das schon in einem früheren Layer steht,
// wird nicht wiederholt. Früher gewinnt, weil die frühen Layer die stabilen
// sind und ein Dokument dort das cachefähige Präfix größer hält.
func TestKeineDoppelung(t *testing.T) {
	doc := Doc{Path: "docs/adr/0012-auth.md", Content: "# Auth\n"}
	in := Input{
		Role: "dev",
		Layers: []Layer{
			{Type: "kb", Docs: []Doc{doc}},
			{Type: "taskRefs", Docs: []Doc{doc}},
		},
	}
	blocks := Blocks(in)
	if len(blocks) != 1 {
		t.Fatalf("%d Blöcke, erwartet 1", len(blocks))
	}
	if blocks[0].Kind != "kb" {
		t.Fatalf("Kind = %q — der spätere Layer hat gewonnen", blocks[0].Kind)
	}
}

// TestStabilesPraefix prüft §4.7: die stabilen Layer stehen vorn und bilden
// ein zusammenhängendes Präfix. Bricht die Reihenfolge, bricht der
// Prompt-Cache — laut Handover der größte einzelne Kostenhebel im System.
func TestStabilesPraefix(t *testing.T) {
	blocks := Blocks(full())
	n := StablePrefix(blocks)
	if n == 0 {
		t.Fatal("kein stabiles Präfix")
	}
	for i, b := range blocks {
		if i < n && !b.Stable {
			t.Fatalf("Block %d (%s) im Präfix ist nicht stabil", i, b.Kind)
		}
		if i >= n && b.Stable {
			t.Fatalf("Block %d (%s) ist stabil, steht aber nach dem Präfix", i, b.Kind)
		}
	}
	// Eine andere Aufgabe darf das Präfix nicht verändern.
	other := full()
	other.Task.ID = "999"
	other.Task.Title = "Etwas ganz anderes"
	other.Layers[3].Sections = []string{"Beschreibung"}
	a, b := Blocks(full()), Blocks(other)
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			t.Fatalf("Block %d des Präfixes hängt an der Aufgabe", i)
		}
	}
}

// TestLeererAbschnittWirdAusgewiesen: ein angeforderter, noch nicht
// geschriebener Abschnitt verschwindet nicht, sondern wird als offen
// gekennzeichnet — der Agent soll ihn füllen (§4.8).
func TestLeererAbschnittWirdAusgewiesen(t *testing.T) {
	in := Input{
		Role:   "dev",
		Task:   Task{Sections: []Section{{Name: "Beschreibung", Body: "da"}}},
		Layers: []Layer{{Type: "taskSections", Sections: []string{"Beschreibung", "Architektur-Notiz"}}},
	}
	blocks := Blocks(in)
	if len(blocks) != 2 {
		t.Fatalf("%d Blöcke, erwartet 2", len(blocks))
	}
	if blocks[1].Body != "(noch nicht geschrieben)" {
		t.Fatalf("leerer Abschnitt = %q", blocks[1].Body)
	}
}

func TestSchaetzungIstMarkiert(t *testing.T) {
	if EstimateTokens("") != 0 {
		t.Fatal("leerer Text hat Token")
	}
	if got := EstimateTokens("abcd"); got != 1 {
		t.Fatalf("EstimateTokens(4 Zeichen) = %d", got)
	}
	// Aufrundung: 5 Zeichen sind mehr als ein Token.
	if got := EstimateTokens("abcde"); got != 2 {
		t.Fatalf("EstimateTokens(5 Zeichen) = %d", got)
	}
}
