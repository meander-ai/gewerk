package adr

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestADR(t *testing.T, root, name, content string) {
	t.Helper()
	dir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadVerlinktMetadatenUndRumpf(t *testing.T) {
	root := t.TempDir()
	writeTestADR(t, root, "0001-runtime.md", `# ADR 0001 — Laufzeit

- Status: akzeptiert
- Datum: 2026-08-24

## Kontext

Die Laufzeit ist Go.
`)
	writeTestADR(t, root, "0002-config.md", `# ADR 0002 — Config

- Status: akzeptiert
- Datum: 2026-08-25
- Folgt aus: [ADR 0001](0001-runtime.md)

## Entscheidung

Die Config folgt ADR 0001 und verweist auf ADR 9999.
`)
	writeTestADR(t, root, "0003-revision.md", `# ADR 0003 — Revision

- Status: vorgeschlagen
- Datum: 2026-08-23
- Revidiert eine Auslegung aus [ADR 0001](0001-runtime.md)

## Kontext

Eine spätere Lesart.
`)

	docs, err := Load(filepath.Join(root, "docs"))
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 3 {
		t.Fatalf("Dokumente = %d", len(docs))
	}
	if docs[0].ID != "0001" || docs[0].Title != "Laufzeit" || docs[0].Status != "akzeptiert" || docs[0].Date != "2026-08-24" {
		t.Fatalf("erster Dokumentenkopf = %+v", docs[0])
	}
	if len(docs[0].Incoming) != 2 {
		t.Fatalf("eingehende Verweise auf 0001 = %+v", docs[0].Incoming)
	}
	var follows, missing bool
	for _, link := range docs[1].References {
		if link.ID == "0001" && link.Relation == "folgt aus" && link.Exists {
			follows = true
		}
		if link.ID == "9999" && !link.Exists {
			missing = true
		}
	}
	if !follows || !missing {
		t.Fatalf("Verweise = %+v", docs[1].References)
	}
	if got := Timeline(docs); got[0].ID != "0003" || got[1].ID != "0001" || got[2].ID != "0002" {
		t.Fatalf("Zeitfolge = %+v", got)
	}
	for _, ref := range []string{"0002", "0002-config.md", "docs/adr/0002-config.md", "ADR 0002"} {
		doc, err := Find(docs, ref)
		if err != nil || doc.ID != "0002" {
			t.Errorf("Find(%q) = %+v, %v", ref, doc, err)
		}
	}
}

func TestExtractLinksUnterscheidetADRsVonDateinamen(t *testing.T) {
	links := extractLinks("[Notizen](0001-notizen.txt) [ADR 0001](0001-runtime.md)", "erwähnt")
	if len(links) != 1 || links[0].ID != "0001" {
		t.Fatalf("Verweise = %+v", links)
	}
}

func TestLoadOhneADRVerzeichnisIstLeer(t *testing.T) {
	root := t.TempDir()
	writeTestADR(t, root, "README.md", "# Keine ADR\n")
	docs, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 0 {
		t.Fatalf("Dokumente = %d", len(docs))
	}
}

func TestReadHistoryVerwendetTatsaechlicheCommits(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init")
	runGit(t, root, "config", "user.email", "adr@example.test")
	runGit(t, root, "config", "user.name", "ADR Test")
	writeTestADR(t, root, "0001-runtime.md", "# ADR 0001 — Laufzeit\n\n- Status: akzeptiert\n- Datum: 2026-08-24\n\n## Kontext\n\nErste Fassung.\n")
	runGit(t, root, "add", "docs/adr/0001-runtime.md")
	runGit(t, root, "commit", "-m", "ADR anlegen")
	writeTestADR(t, root, "0001-runtime.md", "# ADR 0001 — Laufzeit\n\n- Status: akzeptiert\n- Datum: 2026-08-24\n\n## Kontext\n\nErste Fassung mit einer zusätzlichen Zeile.\n")
	runGit(t, root, "add", "docs/adr/0001-runtime.md")
	runGit(t, root, "commit", "-m", "ADR präzisieren")

	history := ReadHistory(root, "docs/adr/0001-runtime.md")
	if !history.Available || len(history.Entries) != 2 {
		t.Fatalf("Historie = %+v", history)
	}
	if history.Entries[0].Subject != "ADR präzisieren" || history.Entries[1].Subject != "ADR anlegen" {
		t.Fatalf("Reihenfolge = %+v", history.Entries)
	}
	if history.Entries[0].Added == 0 && history.Entries[0].Deleted == 0 {
		t.Fatalf("Änderungsumfang fehlt: %+v", history.Entries[0])
	}
}

func TestReadHistoryLeeresRepositoryHatKeineCommits(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init")
	writeTestADR(t, root, "0001-runtime.md", "# ADR 0001 — Laufzeit\n")
	history := ReadHistory(root, "docs/adr/0001-runtime.md")
	if !history.Available || len(history.Entries) != 0 {
		t.Fatalf("Historie = %+v", history)
	}
}

func TestReadHistoryOhneRepositoryMeldetNurHinweis(t *testing.T) {
	history := ReadHistory(t.TempDir(), "docs/adr/0001-runtime.md")
	if history.Available || history.Note == "" {
		t.Fatalf("Historie = %+v", history)
	}
}

func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	all := append([]string{"-C", root}, args...)
	cmd := exec.Command("git", all...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}
