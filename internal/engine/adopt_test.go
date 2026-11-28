package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/task"
)

// vonHand ist eine Karte, wie ein Projekt sie mitbringt: Prosa, eigener
// `meta:`-Block, kein `schema`, und eine Spalte, in der sie wirklich steht.
const vonHand = `---
id: "210"
title: OAuth Refresh
state: review
meta:
  ticket: INT-77
  # kommt aus dem alten Board
  autor: christian
---

## Beschreibung

Der Token läuft ab. Dieser Text steht nirgends sonst.
`

func karte(t *testing.T, p *Project, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(p.TasksDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(p.TasksDir(), name)
	writeFile(t, path, body)
	return path
}

func created(t *testing.T, p *Project) []event.Event {
	t.Helper()
	all, err := p.Events.All()
	if err != nil {
		t.Fatal(err)
	}
	var out []event.Event
	for _, ev := range all {
		if ev.Type == event.TypeTaskCreated {
			out = append(out, ev)
		}
	}
	return out
}

// TestAdoptTrockenSchreibtNichts: das Log ist append-only, ein Ereignis darin
// bleibt darin. Wer 104 Karten aufnimmt, muss vorher sehen können, was kommt.
func TestAdoptTrockenSchreibtNichts(t *testing.T) {
	p := setup(t, "")
	karte(t, p, "210-oauth.md", vonHand)

	rep, err := p.Adopt("", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Candidates) != 1 {
		t.Fatalf("Bericht = %+v", rep)
	}
	c := rep.Candidates[0]
	if c.Task != "210" || c.State != "review" || c.Title != "OAuth Refresh" {
		t.Fatalf("Kandidat = %+v", c)
	}
	if c.Event != "" || rep.Adopted() != 0 {
		t.Fatalf("ohne --write wurde geschrieben: %+v", c)
	}
	if len(created(t, p)) != 0 {
		t.Fatal("ein Ereignis wurde geschrieben")
	}
}

// TestAdoptNimmtAufUndLaesstDieDateiInRuhe ist der Kern: die Prosa und der
// `meta:`-Block sind das einzige im System, was nicht aus dem Log
// wiederherstellbar ist. Das Kommando fasst die Datei überhaupt nicht an.
func TestAdoptNimmtAufUndLaesstDieDateiInRuhe(t *testing.T) {
	p := setup(t, "")
	path := karte(t, p, "210-oauth.md", vonHand)

	rep, err := p.Adopt("", true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Adopted() != 1 || rep.Refused() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != vonHand {
		t.Fatalf("die Datei wurde angefasst:\n%s", got)
	}
	if rep.Candidates[0].Cached {
		t.Fatal("eine Datei mit `state` braucht keine Änderung")
	}

	// Die Aufgabe steht im Log, in der Spalte, die die Datei nennt.
	if st := mustState(t, p, "210"); st != "review" {
		t.Fatalf("Zustand = %q, erwartet review", st)
	}
	evs := created(t, p)
	if len(evs) != 1 {
		t.Fatalf("%d Ereignisse", len(evs))
	}
	attrs := evs[0].Attrs
	if attrs["title"] != "OAuth Refresh" || attrs["state"] != "review" {
		t.Fatalf("Attribute = %+v", attrs)
	}
	// §6: was neben dem Prozess entstanden ist, sagt `source`.
	if attrs["actor"] != "human" || attrs["source"] != event.SourceManualEdit {
		t.Fatalf("Herkunft = %+v", attrs)
	}
	if len(evs[0].Rel) != 1 || evs[0].Rel[0].Object != event.TaskObj("210") ||
		evs[0].Rel[0].Qualifier != "subject" {
		t.Fatalf("Relationen = %+v", evs[0].Rel)
	}
}

// TestAdoptIstIdempotent: zweimal aufnehmen legt die Karte nicht zweimal an.
func TestAdoptIstIdempotent(t *testing.T) {
	p := setup(t, "")
	karte(t, p, "210-oauth.md", vonHand)
	for i := 0; i < 3; i++ {
		if _, err := p.Adopt("", true); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(created(t, p)); n != 1 {
		t.Fatalf("%d Ereignisse nach drei Durchläufen", n)
	}
	rep, err := p.Adopt("", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Candidates) != 0 {
		t.Fatalf("der zweite Lauf findet noch etwas: %+v", rep.Candidates)
	}
}

// TestAdoptUndDannReconcile ist der Weg, den ein Projekt mit mitgebrachtem
// Board geht: aufnehmen, und danach ist nichts mehr abweichend.
func TestAdoptUndDannReconcile(t *testing.T) {
	p := setup(t, "")
	karte(t, p, "210-oauth.md", vonHand)

	if _, err := p.Adopt("", true); err != nil {
		t.Fatal(err)
	}
	rep, err := p.Reconcile(false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Open() != 0 {
		t.Fatalf("nach dem Aufnehmen bleibt ein Befund: %+v", rep.Findings)
	}
}

// TestAdoptLehntUnbekannteSpalteAb: die Aufgabe stünde vom ersten Ereignis an
// gestrandet da. Dieses Kommando soll ein Board herüberholen, nicht einen
// Schaden anlegen.
func TestAdoptLehntUnbekannteSpalteAb(t *testing.T) {
	p := setup(t, "")
	karte(t, p, "211-falsch.md", "---\nid: \"211\"\nstate: gibtsnicht\n---\nText\n")

	rep, err := p.Adopt("", true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Refused() != 1 || rep.Adopted() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	if !strings.Contains(rep.Candidates[0].Refused, "gibtsnicht") {
		t.Fatalf("Begründung = %q", rep.Candidates[0].Refused)
	}
	if len(created(t, p)) != 0 {
		t.Fatal("die Karte wurde trotzdem aufgenommen")
	}
}

// TestAdoptOhneStateNimmtDenAnfang: eine Datei ohne `state` sagt nichts über
// ihre Spalte. Dann gilt der Anfang — die harmloseste Annahme.
func TestAdoptOhneStateNimmtDenAnfang(t *testing.T) {
	p := setup(t, "")
	karte(t, p, "212-ohne.md", "---\nid: \"212\"\ntitle: Ohne Spalte\n---\nText\n")

	rep, err := p.Adopt("", true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Adopted() != 1 {
		t.Fatalf("Bericht = %+v", rep)
	}
	if got := mustState(t, p, "212"); got != p.Config.Board.Start {
		t.Fatalf("Zustand = %q, erwartet %q", got, p.Config.Board.Start)
	}
	// Und die Zeile steht jetzt in der Datei. Ohne sie stünde die Karte vom
	// ersten Augenblick an als Abweichung da, und ein Import von hundert
	// Karten zählte hundertmal als "am Prozess vorbei" (§6).
	if !rep.Candidates[0].Cached {
		t.Fatal("der Bericht sagt nicht, dass die Zeile ergänzt wurde")
	}
	tk, err := task.Find(p.TasksDir(), "212")
	if err != nil {
		t.Fatal(err)
	}
	if tk.State != p.Config.Board.Start {
		t.Fatalf("frontmatter = %q", tk.State)
	}
	rec, err := p.Reconcile(false)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Open() != 0 {
		t.Fatalf("nach dem Aufnehmen weicht die Karte ab: %+v", rec.Findings)
	}
}

// TestAdoptEinzelnUndReihenfolge: mit Kennung genau eine, ohne alle — in
// derselben Ordnung wie überall sonst.
func TestAdoptEinzelnUndReihenfolge(t *testing.T) {
	p := setup(t, "")
	for _, id := range []string{"9", "104", "7"} {
		karte(t, p, id+"-karte.md", "---\nid: \""+id+"\"\nstate: ready\n---\nText\n")
	}
	rep, err := p.Adopt("104", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Candidates) != 1 || rep.Candidates[0].Task != "104" {
		t.Fatalf("mit Kennung wurde mehr aufgenommen: %+v", rep.Candidates)
	}
	rep, err = p.Adopt("", false)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range rep.Candidates {
		ids = append(ids, c.Task)
	}
	if strings.Join(ids, ",") != "7,9" {
		t.Fatalf("Reihenfolge = %v", ids)
	}
}

// TestAdoptKennungOhneDatei und das Gegenstück: beides ist ein Irrtum des
// Aufrufers und bekommt eine Handlungsanweisung (§5.2).
func TestAdoptKennungOhneDatei(t *testing.T) {
	p := setup(t, "")
	_, err := p.Adopt("999", true)
	if err == nil {
		t.Fatal("eine Kennung ohne Datei wurde angenommen")
	}
	if code(t, err) != CodeNoSuchTask {
		t.Fatalf("Code = %s", code(t, err))
	}
}

func TestAdoptKennungSchonImLog(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "Schon da", Human()); err != nil {
		t.Fatal(err)
	}
	_, err := p.Adopt("104", true)
	if err == nil {
		t.Fatal("eine Aufgabe aus dem Log wurde erneut aufgenommen")
	}
	if code(t, err) != CodeTaskExists {
		t.Fatalf("Code = %s", code(t, err))
	}
}

// TestAdoptMeldetUnlesbareDateien: beim Aufnehmen eines fremden Boards ist ein
// unbekanntes Feld im Frontmatter der Normalfall (Invariante 1 lässt eigene
// Felder nur unter `meta:` zu). Würden solche Dateien übergangen, meldete das
// Kommando "keine Datei, die im Log fehlt" und endete mit 0, während hundert
// Karten unlesbar im Verzeichnis liegen.
func TestAdoptMeldetUnlesbareDateien(t *testing.T) {
	p := setup(t, "")
	karte(t, p, "213-fremdfeld.md", "---\nid: \"213\"\nprioritaet: hoch\nstate: ready\n---\nText\n")
	karte(t, p, "214-kaputt.md", "kein frontmatter\n")

	rep, err := p.Adopt("", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Candidates) != 2 || rep.Refused() != 2 || rep.Adopted() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	for _, c := range rep.Candidates {
		if !strings.Contains(c.Refused, "lädt nicht") {
			t.Fatalf("Begründung = %q", c.Refused)
		}
	}
	if len(created(t, p)) != 0 {
		t.Fatal("eine unlesbare Datei wurde aufgenommen")
	}

	// Mit Kennung zeigt die Meldung auf die Datei, nicht auf das Log.
	_, err = p.Adopt("213", true)
	if err == nil {
		t.Fatal("eine unlesbare Datei wurde angenommen")
	}
	if !strings.Contains(err.Error(), "lädt nicht") {
		t.Fatalf("Meldung = %v", err)
	}
}

// TestAdoptLehntDoppelteKennungAb: welche von zwei Dateien gilt, kann nur der
// Autor sagen (ADR 0019). `taskFiles` behält die erste — eine zu wählen wäre
// genau die Entscheidung, die kein Kommando treffen darf.
func TestAdoptLehntDoppelteKennungAb(t *testing.T) {
	p := setup(t, "")
	karte(t, p, "215-eine.md", "---\nid: \"215\"\nstate: ready\n---\nEine\n")
	karte(t, p, "215-andere.md", "---\nid: \"215\"\nstate: doing\n---\nAndere\n")

	rep, err := p.Adopt("", true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Adopted() != 0 || rep.Refused() == 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	if len(created(t, p)) != 0 {
		t.Fatal("eine von zwei Dateien wurde stillschweigend gewählt")
	}
	if _, err := p.Adopt("215", true); err == nil {
		t.Fatal("mit Kennung wurde eine der beiden gewählt")
	}
}

// TestAdoptLehntFremdenDateinamenAb: die Zustandsmaschine sucht die Datei zu
// einer Aufgabe über den Dateinamen, dieses Kommando liest die Kennung aus dem
// Frontmatter. Weichen beide ab, wäre die Aufgabe im Log und ihre Datei für
// jeden Zug unerreichbar — `task advance` liefe durch, ohne das Frontmatter
// nachzuziehen.
func TestAdoptLehntFremdenDateinamenAb(t *testing.T) {
	p := setup(t, "")
	karte(t, p, "oauth.md", "---\nid: \"210\"\ntitle: Eigener Name\nstate: review\n---\nText\n")

	rep, err := p.Adopt("", true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Adopted() != 0 || rep.Refused() != 1 {
		t.Fatalf("Bericht = %+v", rep)
	}
	// Die Begründung nennt den Zielnamen und das Kommando, das ihn herstellt
	// (ADR 0023).
	for _, want := range []string{"210-eigener-name.md", "task rename"} {
		if !strings.Contains(rep.Candidates[0].Refused, want) {
			t.Fatalf("die Begründung nennt %q nicht: %q", want, rep.Candidates[0].Refused)
		}
	}
	if len(created(t, p)) != 0 {
		t.Fatal("die Karte wurde aufgenommen und ihre Datei ist unerreichbar")
	}

	// Richtig benannt geht sie durch, und ein Zug zieht die Datei nach.
	if err := os.Rename(filepath.Join(p.TasksDir(), "oauth.md"),
		filepath.Join(p.TasksDir(), "210-oauth.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Adopt("", true); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("210", "done", "", Human()); err != nil {
		t.Fatal(err)
	}
	tk, err := task.Find(p.TasksDir(), "210")
	if err != nil {
		t.Fatal(err)
	}
	if tk.State != "done" {
		t.Fatalf("das Frontmatter wurde nicht nachgezogen: %q", tk.State)
	}
}

// TestCreateUeberschreibtNichts ist die Lücke, die dieses Kommando schließt.
// `Create` prüfte nur das Log; eine von Hand geschriebene Datei verlor dabei
// ihre Prosa und ihren `meta:`-Block.
func TestCreateUeberschreibtNichts(t *testing.T) {
	p := setup(t, "")
	path := karte(t, p, "210-oauth.md", vonHand)

	_, err := p.Create("210", "Neuer Titel", Human())
	if err == nil {
		t.Fatal("eine vorhandene Datei wurde überschrieben")
	}
	if code(t, err) != CodeTaskExists {
		t.Fatalf("Code = %s", code(t, err))
	}
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("Fehler ohne Code: %v", err)
	}
	if !strings.Contains(e.Hint, "adopt") {
		t.Fatalf("die Meldung nennt den Ausweg nicht: %q", e.Hint)
	}
	got, err2 := os.ReadFile(path)
	if err2 != nil {
		t.Fatal(err2)
	}
	if string(got) != vonHand {
		t.Fatalf("die Datei wurde angefasst:\n%s", got)
	}
	// Und nichts davon steht im Log.
	if len(created(t, p)) != 0 {
		t.Fatal("ein Ereignis wurde geschrieben")
	}
}

// TestPathsFindetAuchWasNichtLaedt: die Frage "gibt es dazu eine Datei?" darf
// nicht daran hängen, ob sie lädt — sonst überschriebe `create` genau die
// kaputte Datei, an der jemand gerade arbeitet.
func TestPathsFindetAuchWasNichtLaedt(t *testing.T) {
	p := setup(t, "")
	karte(t, p, "214-kaputt.md", "kein frontmatter\n")
	if got := task.Paths(p.TasksDir(), "214"); len(got) != 1 {
		t.Fatalf("Paths = %v", got)
	}
	if _, err := p.Create("214", "Neuer Titel", Human()); err == nil {
		t.Fatal("eine unlesbare Datei wurde überschrieben")
	}
}
