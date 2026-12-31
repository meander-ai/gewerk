package event

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// clock liefert eine feste, schrittweise fortschreitende Uhr.
func clock(start string, step time.Duration) func() time.Time {
	t, err := time.Parse(time.RFC3339, start)
	if err != nil {
		panic(err)
	}
	return func() time.Time {
		cur := t
		t = t.Add(step)
		return cur
	}
}

func TestAppendUndLesen(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, clock("2026-08-23T10:14:02Z", time.Second))

	a, err := s.Append(TypeTaskCreated, map[string]any{"state": "backlog"},
		[]Rel{{Object: TaskObj("104"), Qualifier: "subject"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(TypeTaskMoved, map[string]any{"from": "backlog", "to": "ready"},
		[]Rel{{Object: TaskObj("104"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}

	got, err := s.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("%d Events gelesen, erwartet 2", len(got))
	}
	if got[0].ID != a.ID {
		t.Fatalf("ID nach dem Lesen = %q, geschrieben wurde %q", got[0].ID, a.ID)
	}
	// §4.4: Zeitformat mit Millisekunden in UTC.
	if got[0].Time != "2026-08-23T10:14:02.000Z" {
		t.Fatalf("Zeit = %q", got[0].Time)
	}
}

// TestMonatlicheRotation prüft §3: `.gewerk/events/2026-08.jsonl`.
func TestMonatlicheRotation(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, clock("2026-08-31T23:59:59Z", 2*time.Second))
	if _, err := s.Append("a", nil, nil); err != nil { // August
		t.Fatal(err)
	}
	if _, err := s.Append("b", nil, nil); err != nil { // September
		t.Fatal(err)
	}
	for _, name := range []string{"2026-08.jsonl", "2026-09.jsonl"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s fehlt: %v", name, err)
		}
	}
	// All() muss über Monatsgrenzen hinweg in Chronologie liefern.
	got, err := s.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Type != "a" || got[1].Type != "b" {
		t.Fatalf("Reihenfolge über Monatsgrenze falsch: %+v", got)
	}
}

// TestIDsSindEindeutig: inhaltsgleiche Events zur selben Zeit dürfen nicht
// dieselbe ID bekommen. Der Schreibversatz geht deshalb in die ID ein.
func TestIDsSindEindeutig(t *testing.T) {
	dir := t.TempDir()
	fixed, _ := time.Parse(time.RFC3339, "2026-08-23T10:00:00Z")
	s := NewStore(dir, func() time.Time { return fixed })

	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		ev, err := s.Append(TypeTaskMoved, map[string]any{"from": "a", "to": "b"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if seen[ev.ID] {
			t.Fatalf("ID %s doppelt vergeben (Durchlauf %d)", ev.ID, i)
		}
		seen[ev.ID] = true
	}
}

// TestIDIstReproduzierbar: gleicher Logzustand und gleiche Eingabe ergeben
// dieselbe ID. Das hält Golden-File-Tests ab M2 ohne Sonderbehandlung möglich.
func TestIDIstReproduzierbar(t *testing.T) {
	mk := func() string {
		s := NewStore(t.TempDir(), clock("2026-08-23T10:00:00Z", time.Second))
		if _, err := s.Append(TypeTaskCreated, map[string]any{"state": "backlog"}, nil); err != nil {
			t.Fatal(err)
		}
		ev, err := s.Append(TypeTaskMoved, map[string]any{"from": "backlog", "to": "ready"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return ev.ID
	}
	if a, b := mk(), mk(); a != b {
		t.Fatalf("IDs weichen ab: %s vs %s", a, b)
	}
}

func TestLeeresLog(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "gibtsnicht"), nil)
	got, err := s.All()
	if err != nil {
		t.Fatalf("leeres Log muss fehlerfrei lesbar sein: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("%d Events aus leerem Log", len(got))
	}
}

// TestBeschaedigteZeile: eine kaputte Zeile darf nicht still übersprungen
// werden — das Log ist die Wahrheit, ein Loch darin muss auffallen.
func TestBeschaedigteZeile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "2026-08.jsonl"), []byte("{kaputt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(dir, nil).All(); err == nil {
		t.Fatal("beschädigte Zeile wurde ohne Fehler gelesen")
	}
}

func TestTail(t *testing.T) {
	s := NewStore(t.TempDir(), clock("2026-08-23T10:00:00Z", time.Second))
	for i := 0; i < 5; i++ {
		if _, err := s.Append(TypeTaskMoved, map[string]any{"n": i}, nil); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Tail(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("Tail(2) lieferte %d Events", len(got))
	}
	if got[1].Attrs["n"].(float64) != 4 {
		t.Fatalf("Tail liefert nicht das Ende: %+v", got)
	}
}

func TestStampWaechstMitJedemEreignis(t *testing.T) {
	s := NewStore(t.TempDir(), nil)
	a, _ := s.Stamp()
	if a != 0 {
		t.Fatal(a)
	}
	s.Append("x", nil, nil)
	b, _ := s.Stamp()
	if b <= a {
		t.Fatal(a, b)
	}
}

func TestStampKenntDenMonatswechsel(t *testing.T) {
	dir := t.TempDir()
	nov, _ := time.Parse(time.RFC3339, "2026-11-30T23:59:00Z")
	cur := nov
	s := NewStore(dir, func() time.Time { return cur })
	s.Append("x", nil, nil)
	a, _ := s.Stamp()
	cur = nov.Add(2 * time.Minute) // Dezember
	s.Append("x", nil, nil)
	b, _ := s.Stamp()
	if b <= a {
		t.Fatal(a, b)
	}
}

// TestParse: der Byte-Parser für Lesepfade verhält sich wie das Dateienlesen.
func TestParse(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, clock("2026-08-23T10:00:00Z", time.Second))
	if _, err := s.Append(TypeTaskCreated, map[string]any{"state": "backlog"},
		[]Rel{{Object: TaskObj("104"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "2026-08.jsonl"))
	if err != nil {
		t.Fatal(err)
	}

	evs, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 || evs[0].Type != TypeTaskCreated {
		t.Fatalf("Parse = %+v", evs)
	}
	// Leere Zeilen werden wie beim Dateienlesen übersprungen.
	if _, err := Parse(append(raw, '\n', '\n')); err != nil {
		t.Fatal(err)
	}
	// Eine beschädigte Zeile ist ein Fehler, kein stilles Überspringen.
	if _, err := Parse([]byte("{kaputt\n")); err == nil {
		t.Fatal("beschädigte Zeile wurde ohne Fehler geparst")
	}
}

// TestFiles: nur Monatsdateien im obersten Verzeichnis, sortiert; abgeleitete
// Unterverzeichnisse (compact/) und Sperrdateien bleiben draußen.
func TestFiles(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, clock("2026-08-23T10:00:00Z", time.Second))
	s.Append("b", nil, nil)
	if err := os.WriteFile(filepath.Join(dir, ".state.lock"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "compact"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compact", "board.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := s.Files()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != "2026-08.jsonl" {
		t.Fatalf("Files = %v", files)
	}
}

// TestVerifyID: die inhaltsadressierte ID prüft Inhalt und Versatz — die
// Grundlage der Cursor-Grenzprüfung im Snapshot-Lesepfad.
func TestVerifyID(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, clock("2026-08-23T10:00:00Z", time.Second))
	ev, err := s.Append(TypeTaskMoved, map[string]any{"from": "a", "to": "b"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyID(ev, 0) {
		t.Fatal("ID des ersten Events verifiziert nicht bei Offset 0")
	}
	if VerifyID(ev, 1) {
		t.Fatal("ID verifiziert bei falschem Offset")
	}
	// Veränderter Inhalt bei gleicher ID wird erkannt.
	ev.Attrs["to"] = "c"
	if VerifyID(ev, 0) {
		t.Fatal("ID verifiziert trotz veränderten Inhalts")
	}
}
