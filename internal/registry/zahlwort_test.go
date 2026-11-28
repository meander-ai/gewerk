package registry

import (
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/migrate"
	"github.com/meander-ai/gewerk/internal/task"
)

// TestMeldungenSindFertigeSaetze: eine Meldung mit einem "%!(EXTRA ...)" darin
// ist in der Ausgabe nicht mehr zu reparieren, und kein Test, der nur Codes
// prüft, sieht sie. Deshalb hier: alle Meldungen beider Kommandos, für eines
// und für mehrere.
func TestMeldungenSindFertigeSaetze(t *testing.T) {
	cache := engine.Finding{Task: "104", Kind: engine.DriftCache, Cached: "done", Actual: "ready"}
	untracked := engine.Finding{Task: "210", Kind: engine.DriftUntracked, Path: "t/210.md"}

	reports := []*engine.ReconcileReport{
		{Checked: 1, Findings: []engine.Finding{cache}},
		{Checked: 2, Findings: []engine.Finding{cache, untracked}},
		{Checked: 2, Written: true, Findings: []engine.Finding{fixed(cache), untracked}},
		{Checked: 3, Written: true, Findings: []engine.Finding{fixed(cache), fixed(cache), untracked}},
	}
	for _, rep := range reports {
		e := driftError(rep)
		pruefe(t, e.Message, e.Hint)
		for _, r := range e.Reasons {
			pruefe(t, r)
		}
	}
	// Der gute Fall geht über Human.
	for _, rep := range []*engine.ReconcileReport{{Checked: 1}, {Checked: 7}} {
		pruefe(t, reconcileHuman(rep))
	}
	pruefe(t, reconcileHuman(&engine.ReconcileReport{Checked: 2, Written: true,
		Findings: []engine.Finding{fixed(cache)}}))

	doc := migrate.DocPlan{Path: "t/210.md", From: 0, To: 1, Changes: []string{"`schema: 1` ergänzt"}}
	plans := []*migrate.Plan{
		{Checked: 1, Tasks: []migrate.DocPlan{doc}},
		{Checked: 3, Tasks: []migrate.DocPlan{doc, doc}},
		{Checked: 2, Blocked: []migrate.Blocked{{Path: "t/9.md", Kind: migrate.BlockedTooNew, Reason: "zu neu"}}},
		{Checked: 3, Blocked: []migrate.Blocked{
			{Path: "t/9.md", Kind: migrate.BlockedTooNew, Reason: "zu neu"},
			{Path: "t/8.md", Kind: migrate.BlockedUnreadable, Reason: "kaputt"}}},
		{Checked: 3, Written: true, Tasks: []migrate.DocPlan{done(doc)},
			Blocked: []migrate.Blocked{{Path: "t/9.md", Kind: migrate.BlockedTooNew, Reason: "zu neu"}}},
	}
	for _, plan := range plans {
		e := migrationError(plan)
		pruefe(t, e.Message, e.Hint)
		for _, r := range e.Reasons {
			pruefe(t, r)
		}
	}
	for _, plan := range []*migrate.Plan{{Checked: 1}, {Checked: 4},
		{Checked: 2, Written: true, Tasks: []migrate.DocPlan{done(doc)}}} {
		pruefe(t, migrateHuman(plan))
	}

	gut := engine.AdoptCandidate{Task: "210", Title: "Mitgebracht", State: "review", Path: "t/210.md"}
	schlecht := engine.AdoptCandidate{Task: "211", State: "gibtsnicht", Path: "t/211.md",
		Refused: "die Spalte gibt es nicht"}
	for _, rep := range []*engine.AdoptReport{
		{}, {Candidates: []engine.AdoptCandidate{gut}},
		{Candidates: []engine.AdoptCandidate{gut, gut, schlecht}},
		{Written: true, Candidates: []engine.AdoptCandidate{angenommen(gut)}},
		{Written: true, Candidates: []engine.AdoptCandidate{angenommen(gut), angenommen(gut)}},
	} {
		pruefe(t, adoptHuman(rep))
	}
	for _, rep := range []*engine.AdoptReport{
		{Written: true, Candidates: []engine.AdoptCandidate{schlecht}},
		{Written: true, Candidates: []engine.AdoptCandidate{schlecht, schlecht}},
		{Written: true, Candidates: []engine.AdoptCandidate{angenommen(gut), schlecht}},
	} {
		e := refusedError(rep)
		pruefe(t, e.Message, e.Hint)
		for _, r := range e.Reasons {
			pruefe(t, r)
		}
	}
}

func angenommen(c engine.AdoptCandidate) engine.AdoptCandidate { c.Event = "e-1"; return c }

// TestRenameMeldungenSindFertigeSaetze: dasselbe für `task rename`.
func TestRenameMeldungenSindFertigeSaetze(t *testing.T) {
	gut := task.RenameFile{Path: "auth.md", ID: "210", To: "210-oauth-refresh.md"}
	fertig := gut
	fertig.Done = true
	schlecht := task.RenameFile{Path: "a.md", ID: "213", Refused: "die Kennung 213 steht in 2 Dateien"}

	for _, rep := range []*task.RenameReport{
		{Checked: 1}, {Checked: 5},
		{Checked: 2, Skipped: []string{"notizen.md"}},
		{Checked: 2, Files: []task.RenameFile{gut}},
		{Checked: 3, Files: []task.RenameFile{gut, gut, schlecht}},
		{Checked: 2, Written: true, Files: []task.RenameFile{fertig}},
		{Checked: 3, Written: true, Files: []task.RenameFile{fertig, fertig}},
	} {
		pruefe(t, renameHuman(rep))
	}
	for _, rep := range []*task.RenameReport{
		{Checked: 2, Written: true, Files: []task.RenameFile{schlecht}},
		{Checked: 3, Written: true, Files: []task.RenameFile{schlecht, schlecht}},
		{Checked: 3, Written: true, Files: []task.RenameFile{fertig, schlecht}},
	} {
		e := renameError(rep)
		pruefe(t, e.Message, e.Hint)
		for _, r := range e.Reasons {
			pruefe(t, r)
		}
	}
}

// TestImportMeldungenSindFertigeSaetze: dasselbe für `task import`.
func TestImportMeldungenSindFertigeSaetze(t *testing.T) {
	gut := task.ImportFile{Path: "104-auth.md", ID: "104", Moved: []string{"prioritaet", "labels"}}
	schlecht := task.ImportFile{Path: "211-doppelt.md", Refused: "`meta:` führt `ticket` bereits"}
	fertig := gut
	fertig.Done = true

	for _, rep := range []*task.ImportReport{
		{Checked: 1}, {Checked: 7},
		{Checked: 2, Skipped: []string{"notizen.md"}},
		{Checked: 3, Skipped: []string{"a.md", "b.md"}},
		{Checked: 2, Files: []task.ImportFile{gut}},
		{Checked: 3, Files: []task.ImportFile{gut, schlecht}},
		{Checked: 2, Written: true, Files: []task.ImportFile{fertig}},
		{Checked: 3, Written: true, Files: []task.ImportFile{fertig, fertig}},
	} {
		pruefe(t, importHuman(rep))
	}
	for _, rep := range []*task.ImportReport{
		{Checked: 2, Written: true, Files: []task.ImportFile{schlecht}},
		{Checked: 3, Written: true, Files: []task.ImportFile{schlecht, schlecht}},
		{Checked: 3, Written: true, Files: []task.ImportFile{fertig, schlecht}},
	} {
		e := importError(rep)
		pruefe(t, e.Message, e.Hint)
		for _, r := range e.Reasons {
			pruefe(t, r)
		}
	}
}

func fixed(f engine.Finding) engine.Finding  { f.Fixed, f.Event = true, "e-1"; return f }
func done(d migrate.DocPlan) migrate.DocPlan { d.Done = true; return d }

func pruefe(t *testing.T, texte ...string) {
	t.Helper()
	for _, s := range texte {
		if strings.Contains(s, "%!") || strings.Contains(s, "%d") || strings.Contains(s, "EXTRA") {
			t.Fatalf("unfertige Meldung: %q", s)
		}
	}
}

// TestZahlwort: eins, mehrere, und eine Mehrzahlform ohne Zahl.
func TestZahlwort(t *testing.T) {
	if got := zahlwort(1, "eine Aufgabe", "%d Aufgaben"); got != "eine Aufgabe" {
		t.Fatalf("%q", got)
	}
	if got := zahlwort(3, "eine Aufgabe", "%d Aufgaben"); got != "3 Aufgaben" {
		t.Fatalf("%q", got)
	}
	if got := zahlwort(3, "stimmt", "stimmen"); got != "stimmen" {
		t.Fatalf("%q", got)
	}
}
