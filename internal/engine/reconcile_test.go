package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/task"
)

// handedit setzt den `state` im Frontmatter von Hand, wie ein Mensch im
// Editor. Geschrieben wird über `Front`, damit der Test nicht nebenbei das
// Frontmatter normalisiert — sonst prüfte er nicht, was er prüfen soll.
func handedit(t *testing.T, p *Project, id, state string) string {
	t.Helper()
	tk, err := task.Find(p.TasksDir(), id)
	if err != nil {
		t.Fatal(err)
	}
	front, body, err := task.LoadFront(tk.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := front.Set("state", state); err != nil {
		t.Fatal(err)
	}
	if err := task.WriteFront(tk.Path, front, body); err != nil {
		t.Fatal(err)
	}
	return tk.Path
}

func driftEvents(t *testing.T, p *Project) []event.Event {
	t.Helper()
	all, err := p.Events.All()
	if err != nil {
		t.Fatal(err)
	}
	var out []event.Event
	for _, ev := range all {
		if ev.Type == event.TypeDriftDetected {
			out = append(out, ev)
		}
	}
	return out
}

// TestReconcileFindetUnberuehrteKarte ist der Grund für das Kommando: eine
// Hand-Änderung an einer Aufgabe, die niemand mehr anfasst, fällt sonst nie
// auf. `prepare()` sieht sie nur, wenn die CLI dieselbe Aufgabe wieder
// berührt.
func TestReconcileFindetUnberuehrteKarte(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "OAuth Refresh", Human()); err != nil {
		t.Fatal(err)
	}
	handedit(t, p, "104", "done")

	rep, err := p.Reconcile(false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Checked != 1 || len(rep.Findings) != 1 {
		t.Fatalf("Bericht = %+v", rep)
	}
	f := rep.Findings[0]
	if f.Kind != DriftCache || f.Cached != "done" || f.Actual != "backlog" {
		t.Fatalf("Befund = %+v", f)
	}
	if f.Fixed || f.Event != "" {
		t.Fatalf("ohne --write wurde geschrieben: %+v", f)
	}
	if len(driftEvents(t, p)) != 0 {
		t.Fatal("die Prüfung hat ein Ereignis geschrieben")
	}
}

// TestReconcilePruefungSchreibtNichts: die Prüfung ist der Normalfall und läuft
// in CI. Sie darf die Arbeitskopie nicht anfassen — kein Byte in der Datei,
// keine Zeile im Log.
func TestReconcilePruefungSchreibtNichts(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "OAuth Refresh", Human()); err != nil {
		t.Fatal(err)
	}
	path := handedit(t, p, "104", "done")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	logBefore := snapshot(t, p.Dir("events"))

	if _, err := p.Reconcile(false); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("die Datei wurde geändert:\n%s", after)
	}
	if got := snapshot(t, p.Dir("events")); got != logBefore {
		t.Fatalf("das Log wurde geändert:\n%s", got)
	}
}

// TestReconcileSaugtAuf: mit --write steht die Abweichung im Log und die Datei
// folgt. §6 wörtlich: `actor: human, source: manual_edit`.
func TestReconcileSaugtAuf(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "OAuth Refresh", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("104", "ready", "", Human()); err != nil {
		t.Fatal(err)
	}
	handedit(t, p, "104", "done")

	rep, err := p.Reconcile(true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Fixed() != 1 || rep.Open() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	evs := driftEvents(t, p)
	if len(evs) != 1 {
		t.Fatalf("%d Abweichungs-Ereignisse", len(evs))
	}
	attrs := evs[0].Attrs
	if attrs["cached"] != "done" || attrs["actual"] != "ready" {
		t.Fatalf("Attribute = %+v", attrs)
	}
	if attrs["actor"] != "human" || attrs["source"] != event.SourceManualEdit {
		t.Fatalf("§6 verlangt actor human und source manual_edit, bekommen: %+v", attrs)
	}
	if len(evs[0].Rel) == 0 || evs[0].Rel[0].Object != event.TaskObj("104") ||
		evs[0].Rel[0].Qualifier != "subject" {
		t.Fatalf("ohne subject-Relation zählt es für keine Aufgabe: %+v", evs[0].Rel)
	}
	// Invariante 2 in der einen erlaubten Richtung: die Datei folgt dem Log.
	tk, err := task.Find(p.TasksDir(), "104")
	if err != nil {
		t.Fatal(err)
	}
	if tk.State != "ready" {
		t.Fatalf("Frontmatter = %q, erwartet ready", tk.State)
	}
	if mustState(t, p, "104") != "ready" {
		t.Fatal("die Projektion hat sich bewegt — das Frontmatter hat einen Zug begründet")
	}
}

// TestReconcileSchreibtImmerHuman: §6 nennt den Akteur wörtlich, und zwar
// unabhängig davon, wer nachgesehen hat. Deshalb nimmt `Reconcile` keinen
// Akteur an — eine Rolle, die das Kommando aufrufen darf, schreibt trotzdem
// `actor: human` und keine `acting_as`-Relation (ADR 0019).
func TestReconcileSchreibtImmerHuman(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "OAuth Refresh", Actor{Name: "dev", Role: "dev"}); err != nil {
		t.Fatal(err)
	}
	handedit(t, p, "104", "done")
	if _, err := p.Reconcile(true); err != nil {
		t.Fatal(err)
	}
	evs := driftEvents(t, p)
	if len(evs) != 1 {
		t.Fatalf("%d Ereignisse", len(evs))
	}
	if evs[0].Attrs["actor"] != "human" {
		t.Fatalf("actor = %v", evs[0].Attrs["actor"])
	}
	for _, r := range evs[0].Rel {
		if r.Qualifier == "acting_as" {
			t.Fatalf("die Abweichung wurde einer Rolle zugeschrieben: %+v", evs[0].Rel)
		}
	}
}

// TestReconcileIstIdempotent: das Kommando läuft in `pre-commit`, also oft.
// Zählte es dieselbe Hand-Änderung jedes Mal mit, wäre die Kennzahl aus §6
// "wie oft lief reconcile" und nicht "wie oft wurde am Prozess vorbeigearbeitet".
func TestReconcileIstIdempotent(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "OAuth Refresh", Human()); err != nil {
		t.Fatal(err)
	}
	handedit(t, p, "104", "done")

	for i := 0; i < 3; i++ {
		if _, err := p.Reconcile(true); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(driftEvents(t, p)); n != 1 {
		t.Fatalf("%d Ereignisse nach drei Durchläufen", n)
	}
	rep, err := p.Reconcile(false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Open() != 0 {
		t.Fatalf("nach dem Aufsaugen bleibt ein Befund: %+v", rep.Findings)
	}
}

// TestReconcileMeldetWasEsNichtAufloest: drei Fälle, in denen Datei und Log
// nicht zueinanderfinden. Keiner davon wird erfunden — eine fehlende Datei
// trägt Prosa, die nirgends sonst steht, und eine Datei ohne Eintrag im Log
// beschreibt eine Aufgabe, die es im Prozess nie gab (ADR 0019).
func TestReconcileMeldetWasEsNichtAufloest(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "OAuth Refresh", Human()); err != nil {
		t.Fatal(err)
	}
	// Datei weg, Aufgabe im Log.
	tk, err := task.Find(p.TasksDir(), "104")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(tk.Path); err != nil {
		t.Fatal(err)
	}
	// Datei von Hand angelegt, im Log unbekannt.
	writeFile(t, filepath.Join(p.TasksDir(), "7-von-hand.md"),
		"---\nid: \"7\"\ntitle: Von Hand\nstate: ready\nschema: 1\n---\n\n## Beschreibung\n\nText.\n")
	// Datei mit kaputtem Frontmatter.
	writeFile(t, filepath.Join(p.TasksDir(), "9-kaputt.md"), "kein frontmatter\n")

	rep, err := p.Reconcile(true)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]engine_finding{}
	for _, f := range rep.Findings {
		kinds[f.Kind] = engine_finding{f.Task, f.Fixed}
	}
	for _, kind := range []string{DriftMissingFile, DriftUntracked, DriftUnreadable} {
		got, ok := kinds[kind]
		if !ok {
			t.Fatalf("%s wurde nicht gemeldet: %+v", kind, rep.Findings)
		}
		if got.fixed {
			t.Fatalf("%s wurde als aufgelöst gemeldet", kind)
		}
	}
	if rep.Open() != 3 {
		t.Fatalf("offene Befunde = %d, erwartet 3: %+v", rep.Open(), rep.Findings)
	}
	// Nichts davon darf einen Zug oder eine Aufgabe erfinden.
	if len(driftEvents(t, p)) != 0 {
		t.Fatal("für einen nicht auflösbaren Befund wurde ein Ereignis geschrieben")
	}
	b, err := p.Board()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.Task("7"); ok {
		t.Fatal("eine von Hand angelegte Datei ist im Log aufgetaucht")
	}
}

type engine_finding struct {
	task  string
	fixed bool
}

// TestReconcileLaesstMetaInRuhe ist Invariante 1: der `meta:`-Block gehört dem
// Nutzer. `reconcile` setzt eine Zeile und sonst nichts.
func TestReconcileLaesstMetaInRuhe(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "OAuth Refresh", Human()); err != nil {
		t.Fatal(err)
	}
	tk, err := task.Find(p.TasksDir(), "104")
	if err != nil {
		t.Fatal(err)
	}
	src := "---\nid: \"104\"\ntitle: OAuth Refresh\nstate: done\nschema: 1\nmeta:\n" +
		"  zebra: letztes\n  # gehört dem Nutzer\n  alpha: erstes\n---\n\n## Beschreibung\n\nText.\n"
	writeFile(t, tk.Path, src)

	if _, err := p.Reconcile(true); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(tk.Path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(src, "state: done", "state: backlog", 1)
	if string(got) != want {
		t.Fatalf("über die eine Zeile hinaus geändert:\n--- erwartet ---\n%s\n--- bekommen ---\n%s", want, got)
	}
}

// TestReconcileOhneAufgaben: ein frisches Projekt ist in Ordnung.
func TestReconcileOhneAufgaben(t *testing.T) {
	p := setup(t, "")
	rep, err := p.Reconcile(false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Checked != 0 || len(rep.Findings) != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
}

// TestReconcileReihenfolge: Befunde kommen in derselben Ordnung wie überall
// sonst — numerisch, wo die Kennung mit einer Zahl beginnt.
func TestReconcileReihenfolge(t *testing.T) {
	p := setup(t, "")
	for _, id := range []string{"9", "104", "7"} {
		if _, err := p.Create(id, "Aufgabe "+id, Human()); err != nil {
			t.Fatal(err)
		}
		handedit(t, p, id, "done")
	}
	rep, err := p.Reconcile(false)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range rep.Findings {
		got = append(got, f.Task)
	}
	if strings.Join(got, ",") != "7,9,104" {
		t.Fatalf("Reihenfolge = %v", got)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// snapshot liest ein Verzeichnis als eine Zeichenkette, um es vergleichen zu
// können.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString(e.Name() + ":" + string(raw))
	}
	return b.String()
}

// TestReconcileWithPrueftGegenDasGegebeneBoard: wer das Log schon gefaltet
// hat, reicht das Board herein und spart die zweite Faltung. Das Ergebnis
// gleicht Reconcile(false), und es wird nichts geschrieben.
func TestReconcileWithPrueftGegenDasGegebeneBoard(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "OAuth Refresh", Human()); err != nil {
		t.Fatal(err)
	}
	vorher, err := p.Events.All()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create("105", "Später", Human()); err != nil {
		t.Fatal(err)
	}
	handedit(t, p, "104", "done")
	logBefore := snapshot(t, p.Dir("events"))

	board, err := p.Board()
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.ReconcileWith(board)
	if err != nil {
		t.Fatal(err)
	}
	want, err := p.Reconcile(false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReconcileWith = %+v, Reconcile(false) = %+v", got, want)
	}
	if snapshot(t, p.Dir("events")) != logBefore {
		t.Fatal("ReconcileWith hat ins Log geschrieben")
	}

	// Gefaltet wird nicht neu: ein Board von früher kennt 105 nicht.
	alt, err := p.ReconcileWith(projection.Project(vorher))
	if err != nil {
		t.Fatal(err)
	}
	var untracked []string
	for _, f := range alt.Findings {
		if f.Kind == DriftUntracked {
			untracked = append(untracked, f.Task)
		}
	}
	if !reflect.DeepEqual(untracked, []string{"105"}) {
		t.Fatalf("Befunde gegen das alte Board = %+v", alt.Findings)
	}
}
