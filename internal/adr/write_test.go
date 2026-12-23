package adr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCreateEditAndReplace(t *testing.T) {
	root := t.TempDir()
	writeTestADR(t, root, "0001-runtime.md", `# ADR 0001 — Laufzeit

- Status: akzeptiert
- Datum: 2026-08-24

## Kontext

Die Laufzeit ist Go.
`)
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	created, err := Create(root, CreateInput{
		Title: "Neue Entscheidung", Body: "## Kontext\n\nNeu.", Follows: []string{"0001"},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != "0002" || created.Filename != "0002-neue-entscheidung.md" || created.Date != "2026-12-24" || created.Status != "vorgeschlagen" {
		t.Fatalf("angelegt = %+v", created)
	}
	if !strings.Contains(created.Source, "- Folgt aus: [ADR 0001](0001-runtime.md)") {
		t.Fatalf("Folgt-aus-Verweis fehlt:\n%s", created.Source)
	}

	title := "Geänderter Titel"
	edited, err := Edit(root, "0002", EditInput{Title: &title, Append: "Eine Ergänzung."}, now)
	if err != nil {
		t.Fatal(err)
	}
	if edited.Title != title || edited.Filename != created.Filename || !strings.Contains(edited.Body, "Neu.") || !strings.Contains(edited.Body, "## Nachtrag 2026-12-24") || !strings.Contains(edited.Body, "Eine Ergänzung.") {
		t.Fatalf("bearbeitet = %+v\n%s", edited, edited.Source)
	}

	replacement, previous, err := Replace(root, "0002", CreateInput{Title: "Ersatz", Body: "## Entscheidung\n\nNeu."}, now)
	if err != nil {
		t.Fatal(err)
	}
	if replacement.ID != "0003" || previous.ID != "0002" || previous.Status != "ersetzt" {
		t.Fatalf("Ersatz = %+v / bisherige = %+v", replacement, previous)
	}
	if !strings.Contains(replacement.Source, "- Ersetzt: [ADR 0002](0002-neue-entscheidung.md)") {
		t.Fatalf("Ersetzt-Verweis fehlt:\n%s", replacement.Source)
	}
	if !strings.Contains(previous.Source, "- Ersetzt durch: [ADR 0003](0003-ersatz.md)") {
		t.Fatalf("Ersetzt-durch-Verweis fehlt:\n%s", previous.Source)
	}
	if _, _, err := Replace(root, "0002", CreateInput{Title: "Nochmal"}, now); !errors.Is(err, ErrAlreadyReplaced) {
		t.Fatalf("zweite Ersetzung = %v", err)
	}
}

func TestCreateRejectsDuplicateAndInvalidValues(t *testing.T) {
	root := t.TempDir()
	writeTestADR(t, root, "0001-runtime.md", "# ADR 0001 — Laufzeit\n")
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	if _, err := Create(root, CreateInput{ID: "0001", Title: "Duplikat"}, now); !errors.Is(err, ErrExists) {
		t.Fatalf("Duplikat = %v", err)
	}
	if _, err := Create(root, CreateInput{Title: "Falsches Datum", Date: "24.12.2026"}, now); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Datum = %v", err)
	}
	if _, err := Create(root, CreateInput{Title: "Zeilenumbruch\nTitle"}, now); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Titel = %v", err)
	}
}

func TestReplaceRepariertFehlendenRuckverweis(t *testing.T) {
	root := t.TempDir()
	writeTestADR(t, root, "0001-alt.md", `# ADR 0001 — Alt

- Status: ersetzt
- Datum: 2026-01-01

## Kontext

Alt.
`)
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	replacement, previous, err := Replace(root, "0001", CreateInput{Title: "Reparatur"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if replacement.ID != "0002" || !strings.Contains(previous.Source, "Ersetzt durch: [ADR 0002]") {
		t.Fatalf("Rückverweis nicht repariert: %+v\n%s", previous, previous.Source)
	}
}

func TestEditAppendErhaeltSchlichtenAbsatz(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	doc, err := Create(root, CreateInput{Title: "Schlichter Text", Body: "Ein schlichter Absatz."}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc.Body, "Ein schlichter Absatz.") {
		t.Fatalf("Rumpf geht verloren: %q", doc.Body)
	}
	edited, err := Edit(root, doc.ID, EditInput{Append: "Nachtrag."}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(edited.Body, "Ein schlichter Absatz.") || !strings.Contains(edited.Body, "## Nachtrag 2026-12-24") {
		t.Fatalf("Nachtrag beschädigt Rumpf:\n%s", edited.Source)
	}
}

func TestEditBodyUndMetadatenErhaltenVerweise(t *testing.T) {
	root := t.TempDir()
	writeTestADR(t, root, "0001-runtime.md", "# ADR 0001 — Laufzeit\n")
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	doc, err := Create(root, CreateInput{Title: "Ausgang", Status: "vorgeschlagen", Body: "Alt.", Follows: []string{"0001"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	status, date, body := "akzeptiert", "2026-12-25", "## Entscheidung\n\nNeu."
	edited, err := Edit(root, doc.ID, EditInput{Status: &status, Date: &date, Body: &body}, now)
	if err != nil {
		t.Fatal(err)
	}
	if edited.Status != status || edited.Date != date || !strings.Contains(edited.Body, "Neu.") || strings.Contains(edited.Body, "Alt.") {
		t.Fatalf("Felder nicht ersetzt: %+v\n%s", edited, edited.Source)
	}
	if !strings.Contains(edited.Source, "- Folgt aus: [ADR 0001](0001-runtime.md)") {
		t.Fatalf("Verweis ging bei der Bearbeitung verloren:\n%s", edited.Source)
	}
}

func TestCreateConcurrentVergibtEindeutigeKennungen(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	const count = 8
	ids := make(chan string, count)
	errs := make(chan error, count)
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			doc, err := Create(root, CreateInput{Title: fmt.Sprintf("ADR %d", i)}, now)
			if err != nil {
				errs <- err
				return
			}
			ids <- doc.ID
		}(i)
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Errorf("Kennung %s wurde doppelt vergeben", id)
		}
		seen[id] = true
	}
	if len(seen) != count {
		t.Fatalf("vergebene Kennungen = %d, erwartet %d", len(seen), count)
	}
}

func TestCreateCreatesMissingDirectoryWithoutLockFileInRepository(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	if _, err := Create(root, CreateInput{Title: "Erste ADR"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "adr", ".adr.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Sperrdatei liegt im Repository: %v", err)
	}
}
