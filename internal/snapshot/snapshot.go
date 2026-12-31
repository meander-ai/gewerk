// Package snapshot hält einen abgeleiteten, jederzeit löschbaren Cache der
// Board-Projektion und kompaktiert damit den LESEPFAD des Event-Logs
// (ADR 0031).
//
// Das append-only JSONL bleibt die Wahrheit (HANDOVER.md §2, Invariante 2;
// ADR 0021 und 0027). Der Snapshot unter `.gewerk/events/compact/board.json`
// ist eine abgeleitete Datei: Er wird nie vom Log selbst eingelesen
// (event.Store.Files erfasst nur `*.jsonl` im obersten Verzeichnis), er
// verändert event.Store.Stamp nicht und löst darum keinen SSE-Weckruf aus.
// Sein Verlust ist kein Datenverlust — der Leser fällt auf die volle
// Projektion über das Rohlog zurück, die bei intaktem append-only Log
// dasselbe Ergebnis liefert.
//
// Kompaktiert wird nur der Board-Lesepfad. Stats, OCEL-Export, Pricing und
// die Run-/Task-Historie brauchen einzelne Rohereignisse und bleiben
// bewusst auf Events.All(); ein Board-Snapshot ersetzt sie nicht.
package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/meander-ai/gewerk/internal/projection"
)

const (
	// SchemaVersion ist die Version des Snapshot-Dateiformats. Ein Snapshot
	// mit anderer Version wird verworfen und neu gebaut, nie interpretiert.
	SchemaVersion = 1

	// DirName ist das Verzeichnis der abgeleiteten Ablagen unterhalb des
	// Event-Logs. Als Unterverzeichnis bleibt es für event.Store unsichtbar.
	DirName = "compact"

	// FileName ist die Snapshot-Datei der Board-Projektion. Bewusst nicht
	// `*.jsonl`: selbst direkt im Logverzeichnis läge, würde sie nicht als
	// Monatsdatei eingelesen.
	FileName = "board.json"
)

// FileCursor beschreibt, wie weit eine Monatsdatei beim Bau des Snapshots
// gelesen wurde. Offset ist zugleich die Dateigröße zum Lesezeitpunkt;
// SHA256 hasht genau die gelesenen Bytes.
type FileCursor struct {
	Name   string `json:"name"`
	Offset int64  `json:"offset"`
	SHA256 string `json:"sha256"`
	Events int    `json:"events"`
	// LastID ist die ID des letzten Events in dieser Datei; sie prüft der
	// Lesepfad an der Cursor-Grenze nach, ohne den Präfix erneut zu lesen.
	LastID string `json:"last_id"`
}

// Cursor ist die Position im Rohlog, bis zu der der Snapshot projiziert
// hat: die Monatsdateien in Lesereihenfolge mit ihren Byte-Offsets, die
// Eventzahl und die letzte Event-ID.
type Cursor struct {
	Files  []FileCursor `json:"files"`
	Events int          `json:"events"`
	LastID string       `json:"last_id"`
}

// Payload ist der serialisierte Inhalt des Snapshots. Er enthält keine
// Maps; die Aufgabenliste ist nach projection.LessID sortiert, die Ausgabe
// also deterministisch.
type Payload struct {
	Schema int `json:"schema"`
	// Projection ist die Semantikversion der Board-Projektion
	// (projection.Version), unter der der Zustand gefaltet wurde.
	Projection int                `json:"projection"`
	Cursor     Cursor             `json:"cursor"`
	Tasks      []*projection.Task `json:"tasks"`
}

// consistent prüft die innere Stimmigkeit der Nutzlast und ihre
// Kompatibilität mit diesem Programm. Ein Snapshot, der diese Prüfung nicht
// besteht, wird verworfen und neu gebaut, nie still interpretiert — etwa
// einer, dessen Cursor und projizierte Aufgaben nicht zusammenpassen.
func (p *Payload) consistent() bool {
	if p.Schema != SchemaVersion || p.Projection != projection.Version {
		return false
	}
	total := 0
	for _, fc := range p.Cursor.Files {
		if fc.Name == "" || fc.Offset < 0 || fc.Events < 0 {
			return false
		}
		if fc.Events > 0 && (fc.Offset == 0 || fc.LastID == "") {
			return false
		}
		if fc.Events == 0 && fc.LastID != "" {
			return false
		}
		total += fc.Events
	}
	if total != p.Cursor.Events {
		return false
	}
	if p.Cursor.Events > 0 && p.Cursor.LastID == "" {
		return false
	}
	if p.Cursor.Events == 0 && p.Cursor.LastID != "" {
		return false
	}
	// Aufgaben ohne jeden Cursor würden beim Lesen doppelt gefaltet.
	if len(p.Tasks) > 0 && p.Cursor.Events == 0 {
		return false
	}
	return true
}

// diskFile ist das Dateiformat: die Nutzlast plus ihre Prüfsumme. Die
// Prüfsumme liegt über der kanonischen Serialisierung der Nutzlast, nicht
// über den Dateibytes — Einrückung und Zeilenenden der Datei dürfen sich
// also ändern, ohne die Prüfung zu brechen.
type diskFile struct {
	Payload json.RawMessage `json:"payload"`
	SHA256  string          `json:"sha256"`
}

// Path liegt die Snapshot-Datei unter dem Logverzeichnis dir.
func Path(dir string) string { return filepath.Join(dir, DirName, FileName) }

// marshalCanonical serialisiert deterministisch und ohne HTML-Escaping,
// wie das Event-Log selbst (event.marshal). Gleiche Nutzlast, gleiche
// Bytes — darauf beruht die Prüfsumme.
func marshalCanonical(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// load liest und prüft einen Snapshot. Jeder Fehler — fehlt, unlesbar,
// Prüfsumme falsch — macht den Snapshot unbrauchbar; der Aufrufer fällt
// dann auf die volle Rohlog-Projektion zurück.
func load(path string) (*Payload, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	observe(path, 0, len(raw))
	var df diskFile
	if err := json.Unmarshal(raw, &df); err != nil {
		return nil, fmt.Errorf("snapshot unlesbar: %w", err)
	}
	if len(df.Payload) == 0 || df.SHA256 == "" {
		return nil, fmt.Errorf("snapshot ohne nutzlast oder prüfsumme")
	}
	var p Payload
	if err := json.Unmarshal(df.Payload, &p); err != nil {
		return nil, fmt.Errorf("snapshot-nutzlast unlesbar: %w", err)
	}
	canonical, err := marshalCanonical(&p)
	if err != nil {
		return nil, fmt.Errorf("snapshot-nutzlast unlesbar: %w", err)
	}
	sum := sha256.Sum256(canonical)
	if hex.EncodeToString(sum[:]) != df.SHA256 {
		return nil, fmt.Errorf("snapshot-prüfsumme stimmt nicht")
	}
	return &p, nil
}

// save schreibt den Snapshot atomar: temporäre Datei im selben Verzeichnis,
// dann Umbenennen. Ein Leser sieht nie eine halbe Datei.
func save(dir string, p *Payload) error {
	raw, err := marshalCanonical(p)
	if err != nil {
		return fmt.Errorf("snapshot serialisieren: %w", err)
	}
	sum := sha256.Sum256(raw)
	df := diskFile{Payload: raw, SHA256: hex.EncodeToString(sum[:])}
	out, err := json.MarshalIndent(df, "", "  ")
	if err != nil {
		return fmt.Errorf("snapshot serialisieren: %w", err)
	}
	out = append(out, '\n')

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("snapshotverzeichnis anlegen: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".board-*.tmp")
	if err != nil {
		return fmt.Errorf("snapshot-tempdatei anlegen: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return fmt.Errorf("snapshot schreiben: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("snapshot schreiben: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("snapshot schreiben: %w", err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, FileName)); err != nil {
		return fmt.Errorf("snapshot umbenennen: %w", err)
	}
	return nil
}
