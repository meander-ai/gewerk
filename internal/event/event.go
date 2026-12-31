// Package event implementiert das append-only Event-Log.
//
// HANDOVER.md §2, Invariante 2: "Das Event-Log ist die Wahrheit. Append-only
// JSONL. Der Board-Zustand ist eine Projektion darüber. Der `state` im
// Frontmatter ist ein Cache."
//
// Das Format folgt §4.4 (object-centric): ein Event trägt Attribute und eine
// Liste qualifizierter Relationen zu Objekten. Es gibt bewusst keine Case-ID —
// die Beziehung Run<->Task ist echt n:m.
package event

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Zeitformat des Logs: RFC3339 in UTC mit Millisekunden, wie in §4.4.
const timeLayout = "2006-01-02T15:04:05.000Z07:00"

// Rel ist eine qualifizierte Relation zu einem Objekt.
//
// §4.4: "Qualifier sind bedeutungstragend: charged_to vs. subject löst später
// Divergenz auf, ohne die Rohdaten anzufassen."
type Rel struct {
	Object    string `json:"object"`
	Qualifier string `json:"qualifier"`
}

// Event ist ein Eintrag im Log. Die Reihenfolge der JSON-Felder ist fest,
// damit Zeilen über Läufe hinweg git-diffbar bleiben.
type Event struct {
	ID    string         `json:"id"`
	Type  string         `json:"type"`
	Time  string         `json:"time"`
	Attrs map[string]any `json:"attrs,omitempty"`
	Rel   []Rel          `json:"rel,omitempty"`
}

// Bekannte Event-Typen in M1. Weitere kommen mit späteren Meilensteinen dazu;
// unbekannte Typen sind für die Projektion kein Fehler, sondern werden
// ignoriert — ein älterer Client darf ein neueres Log lesen.
const (
	TypeTaskCreated   = "task_created"
	TypeTaskMoved     = "task_moved"
	TypeGateEvaluated = "gate_evaluated"

	// Ab M3.
	TypeRunStarted  = "run_started"
	TypeRunFinished = "run_finished"
	TypeLLMRequest  = "llm_request"
	// TypeCompaction hat laut §4.5 ausdrücklich *nur* eine Relation zum Run
	// und nie zum Task: sonst verzerrt Kontext-Management die Task-Kosten.
	TypeCompaction = "compaction"
	// TypeDriftDetected hält fest, dass das Frontmatter vom Log abwich.
	// §6 nennt die Häufigkeit davon selbst eine nützliche Prozesskennzahl
	// ("wie oft wird am Prozess vorbeigearbeitet") — als Rückgabewert allein
	// wäre sie nicht auswertbar.
	TypeDriftDetected = "drift_detected"

	// TypeToolDenied hält fest, dass ein Werkzeugaufruf abgelehnt wurde
	// (ADR 0018). Nur Ablehnungen: jede Erlaubnis zu protokollieren machte
	// das Log unbrauchbar, und die interessante Kennzahl ist ohnehin, wer
	// wiederholt versucht, was er nicht darf.
	TypeToolDenied = "tool_denied"

	// Sprints. Die Datei hält den Plan, das Log hält, was geschah.
	// attrs: retries, parallel; Relation sprint-<name> als subject.
	// Das Budget bleibt in der Sprint-Datei; keine Geldbeträge ins Log.
	TypeSprintStarted = "sprint_started"
	// attrs: reason (fertig|nichts_lauffaehig|angehalten|kostenlimit|budget_nicht_pruefbar|fehler).
	TypeSprintFinished = "sprint_finished"
	// attrs: task, role, run, outcome (fortschritt|wartet|gescheitert|kein_fortschritt),
	// from, to; Relationen sprint, task als subject, run.
	TypeSprintAttempt = "sprint_attempt"
	// attrs: sprint, attempts; Relationen task als subject, sprint.
	TypeTaskDeferred = "task_deferred"
	// attrs: sprint, reason (retry|zug|geschlossen); Relationen task als subject, sprint.
	TypeTaskUndeferred = "task_undeferred"
	TypeSprintClosed   = "sprint_closed"
)

// Werte des Attributs `source`. Es sagt, woher ein Ereignis stammt — nicht als
// Buchhaltung, sondern weil die Auswertung Züge unterscheiden muss, die im
// Prozess geschehen sind, von solchen, die am Prozess geschehen sind.
const (
	// SourceCLI ist der Normalfall: jemand hat ein Kommando aufgerufen.
	SourceCLI = "cli"
	// SourceManualEdit steht an Abweichungen, die beim Vergleich mit dem
	// Frontmatter auffielen.
	SourceManualEdit = "manual_edit"
	// SourceBoardEdit steht an Zügen, die aus einer Spaltenänderung stammen.
	// Ein solcher Zug läuft über keine Kante — es gibt keine, die Spalte
	// verschwindet ja gerade. Er ist deshalb auch kein Rückschritt im
	// Prozess, selbst wenn er rückwärts zeigt.
	SourceBoardEdit = "board_edit"
)

// Objekt-IDs. §4.4 nennt die Objekttypen task, role, run, gate, artifact,
// context. Die Board-Spalte ist ausdrücklich *kein* Objekt, sondern ein
// zeitveränderliches Attribut von task.
func TaskObj(id string) string { return "task-" + id }
func RoleObj(id string) string { return "role-" + id }
func GateObj(id string) string { return "gate-" + id }
func RunObj(id string) string  { return "run-" + id }

// SprintObj benennt einen Sprint im Log.
func SprintObj(name string) string { return "sprint-" + name }

// Store ist ein Log unterhalb von dir (typisch `.gewerk/events`).
type Store struct {
	dir string
	now func() time.Time
}

// NewStore öffnet das Log in dir. now ist injizierbar, damit Tests eine feste
// Uhr setzen können.
func NewStore(dir string, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{dir: dir, now: now}
}

// Dir ist das Verzeichnis des Logs.
func (s *Store) Dir() string { return s.dir }

// fileFor liefert den monatlich rotierten Dateinamen (§3: `2026-08.jsonl`).
func (s *Store) fileFor(t time.Time) string {
	return filepath.Join(s.dir, t.UTC().Format("2006-01")+".jsonl")
}

// Append schreibt ein Event ans Ende des Logs und gibt es mit gesetzter ID
// zurück. Der Aufrufer liefert Typ, Attribute und Relationen; Zeit und ID
// vergibt der Store.
func (s *Store) Append(typ string, attrs map[string]any, rel []Rel) (Event, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return Event{}, fmt.Errorf("logverzeichnis anlegen: %w", err)
	}
	t := s.now().UTC()
	path := s.fileFor(t)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return Event{}, fmt.Errorf("log öffnen: %w", err)
	}
	defer f.Close()

	// §4.9 sieht parallele Läufe vor. Die Sperre umfasst auch das Ermitteln
	// des Schreibversatzes, der in die ID eingeht — sonst könnten zwei
	// gleichzeitige Läufe denselben Versatz sehen.
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return Event{}, fmt.Errorf("log sperren: %w", err)
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)

	offset, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return Event{}, fmt.Errorf("log-ende ermitteln: %w", err)
	}

	ev := Event{Type: typ, Time: t.Format(timeLayout), Attrs: attrs, Rel: rel}
	ev.ID = mintID(ev, offset)

	line, err := marshal(ev)
	if err != nil {
		return Event{}, fmt.Errorf("event serialisieren: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		return Event{}, fmt.Errorf("log schreiben: %w", err)
	}
	return ev, nil
}

// mintID bildet die Event-ID aus Inhalt und Schreibversatz.
//
// Inhaltsadressierung statt Zufall, damit dieselbe Eingabe dieselbe ID ergibt
// und Tests ohne Sonderbehandlung auskommen. Der Versatz kommt hinzu, weil
// Inhalt und Zeitstempel allein nicht eindeutig sind: zwei inhaltsgleiche
// Events innerhalb derselben Millisekunde ergäben sonst dieselbe ID. Innerhalb
// einer Logdatei ist der Versatz eindeutig, die ID damit auch.
//
// json.Marshal sortiert Map-Schlüssel, die Serialisierung ist also stabil.
func mintID(ev Event, offset int64) string {
	ev.ID = ""
	raw, err := marshal(ev)
	if err != nil {
		// Kann nur bei nicht serialisierbaren Attributen passieren; die
		// stammen ausschließlich aus unserem eigenen Code.
		panic(fmt.Sprintf("event nicht serialisierbar: %v", err))
	}
	sum := sha256.Sum256(fmt.Appendf(raw, "@%d", offset))
	return "e-" + hex.EncodeToString(sum[:])[:8]
}

// VerifyID prüft, ob die ID eines Events zu seinem Inhalt und seinem
// Schreibversatz passt. Die ID ist inhaltsadressiert (mintID); der
// Snapshot-Lesepfad (internal/snapshot) nutzt das, um die Cursor-Grenze
// kryptografisch zu prüfen, ohne den gelesenen Präfix erneut zu lesen.
func VerifyID(ev Event, offset int64) bool {
	return mintID(ev, offset) == ev.ID
}

// marshal serialisiert ein Event ohne HTML-Escaping.
//
// json.Marshal ersetzt <, > und & durch \u003c und Verwandte. Das Log soll in
// `git diff` lesbar sein, und ein Übergang "doing -> review" darf dort nicht
// als "doing -\u003e review" stehen. Map-Schlüssel bleiben sortiert, die
// Ausgabe also stabil.
func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	// Encode hängt ein Zeilenende an; das setzt der Aufrufer selbst.
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// Files liefert die Namen der Monatsdateien, lexikografisch sortiert — bei
// `YYYY-MM` entspricht das der Chronologie. Unterverzeichnisse und Dateien
// ohne die Endung `.jsonl` gehören nicht dazu: abgeleitete Ablagen wie
// `compact/` (ADR 0031) werden so weder von All noch von Stamp erfasst.
func (s *Store) Files() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("logverzeichnis lesen: %w", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	return files, nil
}

// All liest das gesamte Log in Dateireihenfolge. Monatsdateien werden
// lexikografisch sortiert, was bei `YYYY-MM` der Chronologie entspricht.
func (s *Store) All() ([]Event, error) {
	files, err := s.Files()
	if err != nil {
		return nil, err
	}
	var out []Event
	for _, name := range files {
		evs, err := readFile(filepath.Join(s.dir, name))
		if err != nil {
			return nil, err
		}
		out = append(out, evs...)
	}
	return out, nil
}

// Tail liefert die letzten n Events, für das Gate-Protokoll (§4.3).
func (s *Store) Tail(n int) ([]Event, error) {
	all, err := s.All()
	if err != nil {
		return nil, err
	}
	if len(all) > n {
		all = all[len(all)-n:]
	}
	return all, nil
}

func readFile(path string) ([]Event, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("log lesen: %w", err)
	}
	defer f.Close()
	out, err := scan(f)
	if err != nil {
		// Dasselbe Format wie bisher: "datei:zeile: beschädigte Logzeile".
		return nil, fmt.Errorf("%s:%s", filepath.Base(path), err)
	}
	return out, nil
}

// Parse liest Events aus JSONL-Zeilen in data. Leere Zeilen werden wie beim
// Lesen einer Datei übersprungen; eine beschädigte Zeile ist ein Fehler und
// wird nicht still übergangen. Daten, die nicht mit einem Zeilenumbruch
// enden, werden wie von readFile behandelt: die letzte unvollständige Zeile
// wird geparst und schlägt dabei fehl, solange sie kein gültiges Event ist.
//
// Parse steht Lesern zur Verfügung, die einen Byte-Bereich einer Monatsdatei
// auswerten (etwa den Snapshot-Lesepfad in internal/snapshot), statt die
// Datei ganz zu öffnen.
func Parse(data []byte) ([]Event, error) {
	return scan(bytes.NewReader(data))
}

func scan(r io.Reader) ([]Event, error) {
	var out []Event
	sc := bufio.NewScanner(r)
	// Ein Event kann durch Attribute deutlich über die Standardgrenze
	// wachsen (Gate-Ausgaben, später Prompt-Metadaten).
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for line := 1; sc.Scan(); line++ {
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		var ev Event
		if err := json.Unmarshal([]byte(raw), &ev); err != nil {
			return nil, fmt.Errorf("%d: beschädigte Logzeile: %w", line, err)
		}
		out = append(out, ev)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("log lesen: %w", err)
	}
	return out, nil
}

// Stamp ist die Summe der Größen aller Monatsdateien. Das Log wächst nur, die
// Zahl steigt also mit jedem Ereignis und mit jeder neuen Monatsdatei; wer sie
// zweimal liest und einen Unterschied sieht, weiß, dass etwas geschrieben
// wurde. Ein fehlendes Verzeichnis ist ein leeres Log. Abgeleitete Ablagen in
// Unterverzeichnissen (etwa `compact/`, ADR 0031) ändern die Zahl nicht —
// ein Snapshot ist kein fachliches Ereignis und löst keinen SSE-Weckruf aus.
func (s *Store) Stamp() (int64, error) {
	files, err := s.Files()
	if err != nil {
		return 0, err
	}
	var sum int64
	for _, name := range files {
		info, err := os.Stat(filepath.Join(s.dir, name))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return 0, fmt.Errorf("logdatei lesen: %w", err)
		}
		sum += info.Size()
	}
	return sum, nil
}
