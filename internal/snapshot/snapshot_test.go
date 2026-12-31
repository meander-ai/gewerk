package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/projection"
)

// testClock ist eine einstellbare, goroutinenfeste Uhr für die Stores.
type testClock struct {
	mu   sync.Mutex
	cur  time.Time
	step time.Duration
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.cur
	c.cur = c.cur.Add(c.step)
	return t
}

func (c *testClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cur = t
}

func mustTime(t testing.TB, s string) time.Time {
	t.Helper()
	tm, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

// setup legt ein Projekt-Layout an: root mit .gewerk/events als Logverzeichnis.
func setup(t *testing.T, start string) (root, dir string, s *event.Store, clk *testClock) {
	t.Helper()
	root = t.TempDir()
	dir = filepath.Join(root, ".gewerk", "events")
	clk = &testClock{cur: mustTime(t, start), step: time.Second}
	s = event.NewStore(dir, clk.now)
	return root, dir, s, clk
}

func mustAppend(t *testing.T, s *event.Store, typ string, attrs map[string]any, rel []event.Rel) event.Event {
	t.Helper()
	ev, err := s.Append(typ, attrs, rel)
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

func taskRel(id string) []event.Rel {
	return []event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"}}
}

// seedEvents schreibt einen bekannten Verlauf: zwei Aufgaben, drei Züge und
// ein Ereignis ohne Task-Bezug, das die Projektion überspringen muss.
func seedEvents(t *testing.T, s *event.Store) {
	t.Helper()
	mustAppend(t, s, event.TypeTaskCreated, map[string]any{"title": "OAuth Refresh", "state": "backlog"}, taskRel("104"))
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "backlog", "to": "doing"}, taskRel("104"))
	mustAppend(t, s, event.TypeTaskCreated, map[string]any{"title": "Zweite Aufgabe", "state": "backlog"}, taskRel("105"))
	mustAppend(t, s, event.TypeRunStarted, map[string]any{"run": "run-1", "role": "dev"},
		[]event.Rel{{Object: event.RunObj("run-1"), Qualifier: "run"}})
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "doing", "to": "review"}, taskRel("104"))
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "backlog", "to": "doing"}, taskRel("105"))
}

func boardJSON(t *testing.T, b *projection.Board) string {
	t.Helper()
	raw, err := json.Marshal(b.Tasks())
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// fullBoard projiziert voll über das Rohlog — die Referenz, der jeder
// Snapshot-Lesepfad entsprechen muss.
func fullBoard(t *testing.T, s *event.Store) *projection.Board {
	t.Helper()
	evs, err := s.All()
	if err != nil {
		t.Fatal(err)
	}
	return projection.Project(evs)
}

// requireSameBoard prüft, dass der Lesepfad exakt die volle Projektion
// liefert.
func requireSameBoard(t *testing.T, s *event.Store) *projection.Board {
	t.Helper()
	got, err := ReadBoard(s)
	if err != nil {
		t.Fatal(err)
	}
	want := fullBoard(t, s)
	if boardJSON(t, got) != boardJSON(t, want) {
		t.Fatalf("Lesepfad weicht von der vollen Projektion ab:\n got: %s\nwant: %s",
			boardJSON(t, got), boardJSON(t, want))
	}
	return got
}

// hashJsonl hasht alle Monatsdateien im Verzeichnis.
func hashJsonl(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return out
		}
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		out[e.Name()] = hex.EncodeToString(sum[:])
	}
	return out
}

func requireSameHashes(t *testing.T, dir string, before map[string]string) {
	t.Helper()
	after := hashJsonl(t, dir)
	if len(after) != len(before) {
		t.Fatalf("Dateien geändert: vorher %v, nachher %v", before, after)
	}
	for name, h := range before {
		if after[name] != h {
			t.Fatalf("Rohdatei %s wurde verändert: %s → %s", name, h, after[name])
		}
	}
}

// TestBoardMitUndOhneSnapshotGleich ist die Kernanforderung: der Lesepfad
// mit Snapshot muss exakt projection.Project(Events.All()) entsprechen.
func TestBoardMitUndOhneSnapshotGleich(t *testing.T) {
	root, _, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)

	// Ohne Snapshot: volle Projektion.
	requireSameBoard(t, s)

	rep, err := Compact(root, s, true)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Written {
		t.Fatal("erster Compact-Lauf hat nicht geschrieben")
	}
	// Mit Snapshot: dasselbe Ergebnis, byte-gleich serialisiert.
	requireSameBoard(t, s)
}

// TestDryRunSchreibtNichts: ohne --write darf kein Schreibzugriff passieren.
func TestDryRunSchreibtNichts(t *testing.T) {
	root, dir, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)
	before := hashJsonl(t, dir)

	rep, err := Compact(root, s, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Written || rep.Current {
		t.Fatalf("Dry-run meldet Schreiben: %+v", rep)
	}
	if rep.Events != 6 || rep.Tasks != 2 {
		t.Fatalf("Bericht unvollständig: %+v", rep)
	}
	if _, err := os.Stat(Path(dir)); !os.IsNotExist(err) {
		t.Fatalf("Dry-run hat die Snapshot-Datei angelegt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, DirName)); !os.IsNotExist(err) {
		t.Fatalf("Dry-run hat das Snapshot-Verzeichnis angelegt: %v", err)
	}
	requireSameHashes(t, dir, before)
}

// TestWriteVeraendertKeinRohByte: --write darf nachweislich kein einziges
// Byte einer Monatsdatei anfassen — auch nicht beim späteren Lesen.
func TestWriteVeraendertKeinRohByte(t *testing.T) {
	root, dir, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)
	before := hashJsonl(t, dir)

	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}
	requireSameHashes(t, dir, before)
	if _, err := os.Stat(Path(dir)); err != nil {
		t.Fatalf("Snapshot fehlt nach --write: %v", err)
	}
	// Lesen verändert ebenfalls nichts.
	requireSameBoard(t, s)
	requireSameHashes(t, dir, before)
}

// TestStampUndAllUnveraendert: der Snapshot ist für das Log unsichtbar —
// weder Stamp noch All noch Files nehmen ihn wahr.
func TestStampUndAllUnveraendert(t *testing.T) {
	root, _, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)

	stampBefore, err := s.Stamp()
	if err != nil {
		t.Fatal(err)
	}
	allBefore, err := s.All()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}
	stampAfter, err := s.Stamp()
	if err != nil {
		t.Fatal(err)
	}
	if stampAfter != stampBefore {
		t.Fatalf("Stamp geändert durch Snapshot: %d → %d (hätte keinen SSE-Weckruf auslösen dürfen)", stampBefore, stampAfter)
	}
	allAfter, err := s.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(allAfter) != len(allBefore) {
		t.Fatalf("All() liest den Snapshot mit: %d → %d Events", len(allBefore), len(allAfter))
	}
	for i := range allBefore {
		if allAfter[i].ID != allBefore[i].ID {
			t.Fatalf("All() verändert: Event %d %q → %q", i, allBefore[i].ID, allAfter[i].ID)
		}
	}
	files, err := s.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f == FileName || strings.Contains(f, DirName) {
			t.Fatalf("Files() erfasst die abgeleitete Ablage: %v", files)
		}
	}
}

// TestAppendNachSnapshot: Events, die in derselben Monatsdatei nach dem
// Snapshot ankommen, werden genau einmal berücksichtigt.
func TestAppendNachSnapshot(t *testing.T) {
	root, _, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}

	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "review", "to": "done"}, taskRel("104"))
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "doing", "to": "review"}, taskRel("105"))

	b := requireSameBoard(t, s)
	t104, ok := b.Task("104")
	if !ok {
		t.Fatal("task 104 fehlt")
	}
	if t104.State != "done" || t104.Moves != 3 {
		t.Fatalf("task 104: state=%q moves=%d, erwartet done/3 (kein Verlust, keine Doppelung)", t104.State, t104.Moves)
	}
	t105, ok := b.Task("105")
	if !ok || t105.State != "review" || t105.Moves != 2 {
		t.Fatalf("task 105: %+v, erwartet review/2", t105)
	}
}

// TestNeueMonatsdateiNachSnapshot: eine nach dem Snapshot entstandene
// Monatsdatei wird vollständig und genau einmal nachgelesen.
func TestNeueMonatsdateiNachSnapshot(t *testing.T) {
	root, dir, s, clk := setup(t, "2026-08-31T23:59:50Z")
	seedEvents(t, s)
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}

	// Monatsrotation: ab September landet alles in einer neuen Datei.
	clk.set(mustTime(t, "2026-09-01T00:00:10Z"))
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "review", "to": "done"}, taskRel("104"))

	if _, err := os.Stat(filepath.Join(dir, "2026-09.jsonl")); err != nil {
		t.Fatalf("neue Monatsdatei fehlt: %v", err)
	}
	// Der Snapshot-Cursor deckt nur den August ab.
	p, err := load(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Cursor.Files) != 1 || p.Cursor.Files[0].Name != "2026-08.jsonl" {
		t.Fatalf("Cursor deckt unerwartete Dateien ab: %+v", p.Cursor.Files)
	}

	b := requireSameBoard(t, s)
	t104, _ := b.Task("104")
	if t104.State != "done" || t104.Moves != 3 {
		t.Fatalf("task 104: state=%q moves=%d, erwartet done/3", t104.State, t104.Moves)
	}
}

// TestIdempotenz: bei unverändertem Cursor schreibt --write nichts.
func TestIdempotenz(t *testing.T) {
	root, dir, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)

	rep, err := Compact(root, s, true)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Written {
		t.Fatal("erster Lauf hätte schreiben müssen")
	}
	rawBefore, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	infoBefore, err := os.Stat(Path(dir))
	if err != nil {
		t.Fatal(err)
	}

	rep, err = Compact(root, s, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Written {
		t.Fatal("zweiter Lauf bei unverändertem Cursor hat geschrieben")
	}
	if !rep.Current || !rep.Present {
		t.Fatalf("zweiter Lauf meldet nicht current/present: %+v", rep)
	}
	rawAfter, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	if string(rawAfter) != string(rawBefore) {
		t.Fatal("Snapshot-Datei wurde bei unverändertem Cursor umgeschrieben")
	}
	infoAfter, _ := os.Stat(Path(dir))
	if !infoAfter.ModTime().Equal(infoBefore.ModTime()) {
		t.Fatal("Snapshot-Datei wurde angefasst (Modificationszeit geändert)")
	}

	// Erst eine Änderung am Log macht den nächsten Lauf schreibend.
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "review", "to": "done"}, taskRel("104"))
	rep, err = Compact(root, s, true)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Written || rep.Current {
		t.Fatalf("dritter Lauf nach Append hätte schreiben müssen: %+v", rep)
	}
	requireSameBoard(t, s)
}

// TestKaputterSnapshotFallback: jeder unbrauchbare Snapshot führt zur
// vollen Projektion — nie zu einem still akzeptierten Fremdzustand.
func TestKaputterSnapshotFallback(t *testing.T) {
	root, dir, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}
	good, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	restore := func() {
		if err := os.WriteFile(Path(dir), good, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("unlesbar", func(t *testing.T) {
		defer restore()
		if err := os.WriteFile(Path(dir), []byte("{kaputt\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		requireSameBoard(t, s)
	})
	t.Run("abgeschnitten", func(t *testing.T) {
		defer restore()
		if err := os.WriteFile(Path(dir), good[:len(good)/2], 0o644); err != nil {
			t.Fatal(err)
		}
		requireSameBoard(t, s)
	})
	t.Run("prüfsumme", func(t *testing.T) {
		defer restore()
		// Gültiges JSON mit manipulierter Nutzlast, alter Prüfsumme.
		var df diskFile
		if err := json.Unmarshal(good, &df); err != nil {
			t.Fatal(err)
		}
		var p Payload
		if err := json.Unmarshal(df.Payload, &p); err != nil {
			t.Fatal(err)
		}
		p.Tasks[0].Title = "Manipuliert"
		raw, err := marshalCanonical(&p)
		if err != nil {
			t.Fatal(err)
		}
		df.Payload = raw // SHA256 bleibt absichtlich alt
		out, err := json.Marshal(df)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(Path(dir), out, 0o644); err != nil {
			t.Fatal(err)
		}
		requireSameBoard(t, s)
	})
	t.Run("fremdes schema", func(t *testing.T) {
		defer restore()
		p, err := load(Path(dir))
		if err != nil {
			t.Fatal(err)
		}
		p.Schema = SchemaVersion + 1
		if err := save(filepath.Join(dir, DirName), p); err != nil {
			t.Fatal(err)
		}
		requireSameBoard(t, s)
	})
	t.Run("fremde projektion", func(t *testing.T) {
		defer restore()
		p, err := load(Path(dir))
		if err != nil {
			t.Fatal(err)
		}
		p.Projection = projection.Version + 1
		if err := save(filepath.Join(dir, DirName), p); err != nil {
			t.Fatal(err)
		}
		requireSameBoard(t, s)
	})
	t.Run("doppelte aufgabe", func(t *testing.T) {
		defer restore()
		p, err := load(Path(dir))
		if err != nil {
			t.Fatal(err)
		}
		p.Tasks = append(p.Tasks, p.Tasks[0])
		if err := save(filepath.Join(dir, DirName), p); err != nil {
			t.Fatal(err)
		}
		requireSameBoard(t, s)
	})
	t.Run("cursor passt nicht zu dateien", func(t *testing.T) {
		defer restore()
		// Die älteste Monatsdatei ist aus der Geschichte verschwunden —
		// der Cursor ist kein Präfix mehr und darf nicht benutzt werden.
		p, err := load(Path(dir))
		if err != nil {
			t.Fatal(err)
		}
		p.Cursor.Files = p.Cursor.Files[1:]
		if err := save(filepath.Join(dir, DirName), p); err != nil {
			t.Fatal(err)
		}
		requireSameBoard(t, s)
	})
}

// TestGeloeschteMonatsdateiFallback: wird Geschichte nach dem Snapshot
// verändert (hier: eine Monatsdatei entfernt), fällt der Lesepfad zurück.
func TestGeloeschteMonatsdateiFallback(t *testing.T) {
	root, dir, s, clk := setup(t, "2026-08-31T23:59:50Z")
	seedEvents(t, s)
	clk.set(mustTime(t, "2026-09-01T00:00:10Z"))
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "review", "to": "done"}, taskRel("104"))
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}
	requireSameBoard(t, s)

	if err := os.Remove(filepath.Join(dir, "2026-08.jsonl")); err != nil {
		t.Fatal(err)
	}
	// Der Snapshot ist jetzt veraltet; das Ergebnis muss der vollen
	// Projektion über die verbleibende Datei entsprechen.
	requireSameBoard(t, s)
}

// TestLeeresLog: auch ein leeres Log bekommt einen konsistenten Snapshot,
// und ein leerer Cursor degradiert sauber, wenn später Events kommen.
func TestLeeresLog(t *testing.T) {
	root, dir, s, _ := setup(t, "2026-08-15T10:00:00Z")

	rep, err := Compact(root, s, true)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Written || rep.Events != 0 || rep.Tasks != 0 {
		t.Fatalf("Compact über leerem Log: %+v", rep)
	}
	b := requireSameBoard(t, s)
	if len(b.Tasks()) != 0 {
		t.Fatalf("leeres Log projiziert %d Aufgaben", len(b.Tasks()))
	}

	// Events nach dem leeren Snapshot: der leere Cursor muss alle
	// Dateien vollständig nachlesen.
	seedEvents(t, s)
	requireSameBoard(t, s)

	// Und der nächste Compact-Lauf holt den Cursor nach.
	rep, err = Compact(root, s, true)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Written {
		t.Fatal("Compact nach erstem Append hätte schreiben müssen")
	}
	requireSameBoard(t, s)
	if _, err := os.Stat(Path(dir)); err != nil {
		t.Fatal(err)
	}
}

// TestParallelerAppendGleicheDatei: ein Event, das während des Compact in
// derselben Monatsdatei ankommt, geht nicht verloren und wird nicht doppelt
// projiziert. Der Append blockiert an der Lesesperre, bis der Lauf fertig
// ist — genau das soll der Test zeigen.
func TestParallelerAppendGleicheDatei(t *testing.T) {
	root, dir, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)

	appendDone := make(chan error, 1)
	BeforeWrite = func() {
		// Läuft während Compact noch die Lesesperren hält: der Append
		// wartet auf LOCK_EX, bis der Lauf die Sperren löst.
		go func() {
			_, err := s.Append(event.TypeTaskMoved,
				map[string]any{"from": "review", "to": "done"}, taskRel("104"))
			appendDone <- err
		}()
	}
	defer func() { BeforeWrite = nil }()

	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}
	if err := <-appendDone; err != nil {
		t.Fatalf("paralleler Append: %v", err)
	}

	// Der Cursor des geschriebenen Snapshots liegt vor dem Append.
	p, err := load(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, "2026-08.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Cursor.Files[0].Offset >= st.Size() {
		t.Fatalf("Cursor (%d) deckt den parallelen Append (%d Bytes) mit ab — Doppelprojektion droht",
			p.Cursor.Files[0].Offset, st.Size())
	}

	b := requireSameBoard(t, s)
	t104, _ := b.Task("104")
	if t104.State != "done" || t104.Moves != 3 {
		t.Fatalf("task 104: state=%q moves=%d, erwartet done/3", t104.State, t104.Moves)
	}
}

// TestParallelerAppendNeueMonatsdatei: eine Monatsrotation während des
// Compact wird vom Cursor nicht erfasst und vom Lesepfad genau einmal
// nachgelesen.
func TestParallelerAppendNeueMonatsdatei(t *testing.T) {
	root, dir, s, clk := setup(t, "2026-08-31T23:59:50Z")
	seedEvents(t, s)

	var appendErr error
	BeforeWrite = func() {
		// Neue Monatsdatei: sie ist von den Lesesperren nicht erfasst,
		// der Append läuft also mitten im Compact durch.
		clk.set(mustTime(t, "2026-09-01T00:00:10Z"))
		_, appendErr = s.Append(event.TypeTaskMoved,
			map[string]any{"from": "review", "to": "done"}, taskRel("104"))
	}
	defer func() { BeforeWrite = nil }()

	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}
	if appendErr != nil {
		t.Fatalf("paralleler Append: %v", appendErr)
	}

	p, err := load(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Cursor.Files) != 1 || p.Cursor.Files[0].Name != "2026-08.jsonl" {
		t.Fatalf("Cursor hätte nur den August abdecken dürfen: %+v", p.Cursor.Files)
	}

	b := requireSameBoard(t, s)
	t104, _ := b.Task("104")
	if t104.State != "done" || t104.Moves != 3 {
		t.Fatalf("task 104: state=%q moves=%d, erwartet done/3", t104.State, t104.Moves)
	}
}

// TestReadBoardWährendAppendGleicheDatei orchestriert einen Append, der
// während ReadBoard in derselben Monatsdatei ankommt (Testnaht zwischen
// Stat und Tail). Ein erster Append liegt bereits hinter dem Cursor, damit
// der Leser einen Tail zu lesen hat. Mit intakter Lesesperre ist der
// überlappende Read deterministisch der Stand nach dem ersten Append: Der
// zweite Append wartet auf LOCK_EX, bis der Leser freigibt, und kann weder
// Stat noch Tail verändern. Ohne Sperre wäre er im Tail sichtbar oder
// risse einen partiellen Write — der Test fiele dann auf.
func TestReadBoardWährendAppendGleicheDatei(t *testing.T) {
	root, _, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "review", "to": "done"}, taskRel("104"))
	oldJSON := boardJSON(t, fullBoard(t, s))

	appendDone := make(chan error, 1)
	var once sync.Once
	BeforeTailRead = func(path string) {
		once.Do(func() {
			go func() {
				_, err := s.Append(event.TypeTaskMoved,
					map[string]any{"from": "done", "to": "review"}, taskRel("104"))
				appendDone <- err
			}()
			// Dem Append Zeit geben: Ohne Lesesperre wäre er jetzt schon
			// im Tail sichtbar; mit Sperre wartet er auf die Freigabe.
			time.Sleep(20 * time.Millisecond)
		})
	}
	defer func() { BeforeTailRead = nil }()

	b, err := ReadBoard(s)
	if err != nil {
		t.Fatalf("ReadBoard während Append: %v", err)
	}
	if got := boardJSON(t, b); got != oldJSON {
		t.Fatalf("ReadBoard während Append wich vom Stand nach dem ersten Append ab "+
			"(zweiter Append durfte Stat/Tail nicht erreichen):\n got: %s\nwant: %s", got, oldJSON)
	}
	if err := <-appendDone; err != nil {
		t.Fatalf("paralleler Append: %v", err)
	}

	// Nach Append-Abschluss enthält der nächste Read beide Events genau einmal.
	b2 := requireSameBoard(t, s)
	t104, ok := b2.Task("104")
	if !ok {
		t.Fatal("task 104 fehlt")
	}
	if t104.State != "review" || t104.Moves != 4 {
		t.Fatalf("task 104: state=%q moves=%d, erwartet review/4 (kein Verlust, keine Doppelung)",
			t104.State, t104.Moves)
	}
}

// TestReadBoardAppendInVersiegelterDatei deckt den Stat-/Tail-Race an einer
// älteren Cursor-Datei ab: Nach einer neueren Monatsdatei stellt die Uhr
// zurück, und ein Append landet in der versiegelten Datei. Der überlappende
// Read liefert alten oder neuen kompletten Stand; der nächste Read muss den
// Fallback nehmen und das Event genau einmal enthalten.
func TestReadBoardAppendInVersiegelterDatei(t *testing.T) {
	root, dir, s, clk := setup(t, "2026-08-31T23:59:50Z")
	seedEvents(t, s) // August → 2026-08.jsonl (A)
	clk.set(mustTime(t, "2026-09-01T00:00:10Z"))
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "review", "to": "done"}, taskRel("104")) // September → B
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}
	// Neue Monatsdatei nach dem Snapshot.
	clk.set(mustTime(t, "2026-10-01T00:00:10Z"))
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "doing", "to": "review"}, taskRel("105")) // Oktober → C
	requireSameBoard(t, s)
	oldJSON := boardJSON(t, fullBoard(t, s))

	// Uhr zurück: der Append landet in der versiegelten August-Datei A,
	// während der Leser zwischen Stat und Tail steht.
	appendDone := make(chan error, 1)
	var once sync.Once
	BeforeTailRead = func(path string) {
		once.Do(func() {
			clk.set(mustTime(t, "2026-08-15T12:00:00Z"))
			go func() {
				_, err := s.Append(event.TypeTaskMoved,
					map[string]any{"from": "done", "to": "review"}, taskRel("104"))
				appendDone <- err
			}()
		})
	}
	defer func() { BeforeTailRead = nil }()

	b, err := ReadBoard(s)
	if err != nil {
		t.Fatalf("ReadBoard während Append in versiegelter Datei: %v", err)
	}
	// Mit intakter Sperre ist das deterministisch der Stand vor dem späten
	// Append: Die Größenprüfung an A lief vor der Testnaht, und der Append
	// wartet auf die Freigabe von A.
	if got := boardJSON(t, b); got != oldJSON {
		t.Fatalf("überlappender Read wich vom Stand vor dem späten Append ab:\n got: %s\nwant: %s", got, oldJSON)
	}
	if err := <-appendDone; err != nil {
		t.Fatalf("paralleler Append: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "2026-08.jsonl")); err != nil {
		t.Fatal(err)
	}

	// Die versiegelte Datei ist gewachsen: Der nächste Read muss den
	// Fallback nehmen und das Event genau einmal enthalten.
	b2 := requireSameBoard(t, s)
	t104, ok := b2.Task("104")
	if !ok {
		t.Fatal("task 104 fehlt")
	}
	if t104.Moves != 4 {
		t.Fatalf("task 104: moves=%d, erwartet 4 (2 Seed + September + später Append, genau einmal)", t104.Moves)
	}
}

// TestReadBoardKeinGemischterStandUeberDateien deckt die Review-Reihenfolge
// ab: Cursor [A, B], dazu eine neue Datei C. Während der Leser A bereits
// gelesen hat, kommen späte Appends in A (Uhr zurück), B und C an. Der
// überlappende Read darf nur einen global alten oder global neuen Stand
// liefern — niemals B/C neu ohne den bereits abgeschlossenen späten
// A-Append. Der nächste Read nach allen Appends muss der vollen Projektion
// exakt entsprechen, jedes Event genau einmal.
func TestReadBoardKeinGemischterStandUeberDateien(t *testing.T) {
	root, dir, s, clk := setup(t, "2026-08-31T23:59:50Z")
	seedEvents(t, s) // August → A
	clk.set(mustTime(t, "2026-09-01T00:00:10Z"))
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "review", "to": "done"}, taskRel("104")) // September → B
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}
	clk.set(mustTime(t, "2026-10-01T00:00:10Z"))
	mustAppend(t, s, event.TypeTaskMoved, map[string]any{"from": "doing", "to": "review"}, taskRel("105")) // Oktober → C
	requireSameBoard(t, s)
	oldJSON := boardJSON(t, fullBoard(t, s))

	// Eigene Stores mit eigener Uhr je Zieldatei: Der Append-Ort hängt an
	// der Uhr, nicht am Store.
	sAug := event.NewStore(dir, func() time.Time { return mustTime(t, "2026-08-15T12:00:00Z") })
	sSep := event.NewStore(dir, func() time.Time { return mustTime(t, "2026-09-15T12:00:00Z") })
	sOkt := event.NewStore(dir, func() time.Time { return mustTime(t, "2026-10-15T12:00:00Z") })

	done := make(chan error, 3)
	landed := make(chan struct{}, 2)
	var once sync.Once
	BeforeTailRead = func(path string) {
		once.Do(func() {
			go func() { // später Append in die versiegelte Datei A
				_, err := sAug.Append(event.TypeTaskMoved,
					map[string]any{"from": "done", "to": "review"}, taskRel("104"))
				done <- err
			}()
			go func() { // Append in B
				_, err := sSep.Append(event.TypeTaskMoved,
					map[string]any{"from": "doing", "to": "review"}, taskRel("105"))
				done <- err
				landed <- struct{}{}
			}()
			go func() { // Append in die neue Datei C
				_, err := sOkt.Append(event.TypeTaskMoved,
					map[string]any{"from": "review", "to": "done"}, taskRel("105"))
				done <- err
				landed <- struct{}{}
			}()
			// Auf das Ankommen von G2/G3 warten (mit Timeout): Ohne
			// gemeinsame Sperre sind sie sofort da — dann muss der Test am
			// gemischten Stand scheitern. Mit Sperre warten sie auf die
			// Freigabe, und der Timeout lässt den Leser weiterlaufen.
			for i := 0; i < 2; i++ {
				select {
				case <-landed:
				case <-time.After(100 * time.Millisecond):
					return
				}
			}
		})
	}
	defer func() { BeforeTailRead = nil }()

	b, err := ReadBoard(s)
	if err != nil {
		t.Fatalf("ReadBoard während später Appends: %v", err)
	}
	gotJSON := boardJSON(t, b)
	for i := 0; i < 3; i++ {
		if err := <-done; err != nil {
			t.Fatalf("später Append: %v", err)
		}
	}
	newJSON := boardJSON(t, fullBoard(t, s))
	if gotJSON != oldJSON && gotJSON != newJSON {
		t.Fatalf("gemischter Stand über Monatsdateien (B/C neu, A alt):\n got: %s\n alt: %s\n neu: %s",
			gotJSON, oldJSON, newJSON)
	}

	// Nach allen Appends muss der nächste Read der vollen Projektion exakt
	// entsprechen, jedes Event genau einmal.
	b2 := requireSameBoard(t, s)
	t104, ok := b2.Task("104")
	if !ok {
		t.Fatal("task 104 fehlt")
	}
	t105, ok := b2.Task("105")
	if !ok {
		t.Fatal("task 105 fehlt")
	}
	if t104.Moves != 4 || t105.Moves != 4 {
		t.Fatalf("moves: 104=%d 105=%d, erwartet je 4 (jedes Event genau einmal)", t104.Moves, t105.Moves)
	}
}

// TestReadBoardWiederholtBeiInstabilerDateiliste: Entsteht zwischen dem
// Sperren aller Dateien und der erneuten Listenprüfung eine neue
// Monatsdatei, muss der Leser alle Sperren freigeben und erneut versuchen —
// statt die neue Datei unbemerkt zu überspringen oder eine ungesperrte
// mitzulesen. Der zweite Versuch liest sie unter Sperre voll.
func TestReadBoardWiederholtBeiInstabilerDateiliste(t *testing.T) {
	root, dir, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}

	// Store mit Dezember-Uhr für die neue Monatsdatei.
	sDez := event.NewStore(dir, func() time.Time { return mustTime(t, "2026-12-15T12:00:00Z") })
	var attempts int
	var once sync.Once
	AfterLockAll = func() {
		attempts++
		once.Do(func() {
			// Neue Monatsdatei zwischen Sperren und Listenprüfung.
			if _, err := sDez.Append(event.TypeTaskMoved,
				map[string]any{"from": "review", "to": "done"}, taskRel("104")); err != nil {
				t.Errorf("Dezember-Append: %v", err)
			}
		})
	}
	defer func() { AfterLockAll = nil }()

	b := requireSameBoard(t, s)
	if attempts < 2 {
		t.Fatalf("instabile Dateiliste wurde nicht wiederholt: %d Versuche", attempts)
	}
	t104, ok := b.Task("104")
	if !ok {
		t.Fatal("task 104 fehlt")
	}
	// Seed 2 Züge + Dezember-Append = 3, genau einmal.
	if t104.State != "done" || t104.Moves != 3 {
		t.Fatalf("task 104: state=%q moves=%d, erwartet done/3", t104.State, t104.Moves)
	}
	if _, err := os.Stat(filepath.Join(dir, "2026-12.jsonl")); err != nil {
		t.Fatalf("neue Monatsdatei fehlt: %v", err)
	}
}

// TestInstrumentiertPraefixWirdNichtErneutGelesen belegt mit gezählten
// Lesezugriffen, dass der Snapshot-Lesepfad den alten Präfix nicht noch
// einmal komplett liest — nur die Cursor-Grenze und den Tail.
func TestInstrumentiertPraefixWirdNichtErneutGelesen(t *testing.T) {
	root, dir, s, _ := setup(t, "2026-08-15T10:00:00Z")
	for i := 0; i < 300; i++ {
		mustAppend(t, s, event.TypeTaskMoved,
			map[string]any{"from": "doing", "to": "review", "n": i, "note": "ein etwas längerer grund für den zug"},
			taskRel("104"))
	}
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}
	totalLog, err := s.Stamp()
	if err != nil {
		t.Fatal(err)
	}
	if totalLog < 10*1024 {
		t.Fatalf("Testlog zu klein für die Messung: %d Bytes", totalLog)
	}

	var mu sync.Mutex
	reads := map[string]int64{}
	ReadObserver = func(path string, offset int64, n int) {
		mu.Lock()
		defer mu.Unlock()
		reads[path] += int64(n)
	}
	defer func() { ReadObserver = nil }()

	requireSameBoard(t, s)

	mu.Lock()
	defer mu.Unlock()
	var monthBytes int64
	for path, n := range reads {
		if strings.HasSuffix(path, ".jsonl") {
			monthBytes += n
		}
	}
	if monthBytes == 0 {
		t.Fatal("keine Lesezugriffe auf Monatsdateien gemessen — die Grenzwache hätte lesen müssen")
	}
	if monthBytes >= totalLog/10 {
		t.Fatalf("Präfix wurde erneut gelesen: %d von %d Log-Bytes (Grenzwache + Tail dürften nur einen Bruchteil sein)",
			monthBytes, totalLog)
	}
	if reads[Path(dir)] == 0 {
		t.Fatal("die Snapshot-Datei selbst wurde nicht gelesen")
	}
	t.Logf("bei %d Log-Bytes las der Snapshot-Pfad %d Bytes aus Monatsdateien", totalLog, monthBytes)
}

// TestCompactBrichtBeiKaputtemLogAb: Alle Rohdaten werden vor dem ersten
// Schreibzugriff validiert. Ein kaputtes Log darf den Lauf nicht paniken
// lassen und nichts schreiben — der Fehler kommt zurück.
func TestCompactBrichtBeiKaputtemLogAb(t *testing.T) {
	root, dir, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)
	before := hashJsonl(t, dir)

	// Eine beschädigte Zeile anhängen (wie ein abgestürzter Schreiber sie
	// hinterlassen könnte).
	f, err := os.OpenFile(filepath.Join(dir, "2026-08.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{kaputt\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Compact(root, s, true); err == nil {
		t.Fatal("Compact über kaputtem Log lief ohne Fehler durch")
	}
	if _, err := os.Stat(Path(dir)); !os.IsNotExist(err) {
		t.Fatalf("trotz kaputtem Log wurde ein Snapshot geschrieben: %v", err)
	}
	// Die kaputte Zeile ist jetzt Teil des Logs; die übrigen Bytes müssen
	// unverändert sein.
	after := hashJsonl(t, dir)
	if after["2026-08.jsonl"] == before["2026-08.jsonl"] {
		t.Fatal("Testaufbau fehlerhaft: Log unverändert")
	}
}

// TestGrenzwacheErkenntVeraendertenPraefix: wird der Inhalt der Grenzzeile
// verändert (Dateigröße bleibt gleich), schlägt die kryptografische
// ID-Prüfung an und der Pfad fällt zurück — statt still den alten
// Snapshot-Zustand zu liefern.
func TestGrenzwacheErkenntVeraendertenPraefix(t *testing.T) {
	root, dir, s, _ := setup(t, "2026-08-15T10:00:00Z")
	seedEvents(t, s)
	if _, err := Compact(root, s, true); err != nil {
		t.Fatal(err)
	}

	// Ein Byte im "to"-Wert der LETZTEN Zeile kippen: "doing" → "eoing".
	// Die Dateigröße bleibt gleich, das ID-Feld der Zeile bleibt gleich —
	// nur die inhaltsadressierte Prüfung kann das entdecken.
	path := filepath.Join(dir, "2026-08.jsonl")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lastStart := bytes.LastIndexByte(raw[:len(raw)-1], '\n') + 1
	lastLine := raw[lastStart:]
	i := bytes.Index(lastLine, []byte(`"to":"doing"`))
	if i < 0 {
		t.Fatalf("letzte Zeile ohne erwarteten to-Wert: %s", lastLine)
	}
	raw[lastStart+i+len(`"to":"`)] = 'e' // 'd' → 'e'
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	// Der Lesepfad muss zurückfallen und damit denselben (veränderten)
	// Stand liefern wie die volle Projektion — nicht den Snapshot-Zustand.
	b := requireSameBoard(t, s)
	t105, ok := b.Task("105")
	if !ok {
		t.Fatal("task 105 fehlt")
	}
	if t105.State != "eoing" {
		t.Fatalf("task 105 steht auf %q — der manipulierte Snapshot wurde still akzeptiert statt verworfen", t105.State)
	}
}

func BenchmarkReadBoard(b *testing.B) {
	root := b.TempDir()
	dir := filepath.Join(root, ".gewerk", "events")
	clk := &testClock{cur: mustTime(b, "2026-08-15T10:00:00Z"), step: time.Second}
	s := event.NewStore(dir, clk.now)
	for i := 0; i < 2000; i++ {
		if _, err := s.Append(event.TypeTaskMoved,
			map[string]any{"from": "doing", "to": "review", "n": i}, taskRel("104")); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := Compact(root, s, true); err != nil {
		b.Fatal(err)
	}

	b.Run("mit-snapshot", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := ReadBoard(s); err != nil {
				b.Fatal(err)
			}
		}
	})
	if err := os.Remove(Path(dir)); err != nil {
		b.Fatal(err)
	}
	b.Run("ohne-snapshot-volle-projektion", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := ReadBoard(s); err != nil {
				b.Fatal(err)
			}
		}
	})
}
