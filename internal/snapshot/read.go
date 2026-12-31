package snapshot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/projection"
)

// ReadObserver ist eine Testnaht: Er wird bei jedem Lesezugriff des
// Snapshot-Pfads aufgerufen (Pfad, Byte-Offset, Anzahl Bytes) und macht
// messbar, dass der gelesene Präfix nicht erneut komplett gelesen wird.
// Produktionscode setzt ihn nicht.
var ReadObserver func(path string, offset int64, n int)

func observe(path string, offset int64, n int) {
	if ReadObserver != nil {
		ReadObserver(path, offset, n)
	}
}

// ReadBoard projiziert den Board-Zustand über dem Log des Store.
//
// Liegt ein gültiger, kompatibler Snapshot vor, wird der projizierte
// Zustand aus ihm wiederhergestellt und nur die danach angehängten
// Rohereignisse nachgelesen. Fehlt der Snapshot, ist er beschädigt,
// veraltet oder inkompatibel, fällt der Pfad auf die volle Projektion über
// Events.All() zurück — das Ergebnis ist in beiden Fällen exakt
// projection.Project(Events.All()). Ein fragwürdiger Snapshot wird dabei
// niemals still als Wahrheit akzeptiert; die Reparatur ist, die abgeleitete
// Datei zu löschen oder mit `gewerk event compact --write` neu zu bauen.
func ReadBoard(store *event.Store) (*projection.Board, error) {
	if b, ok := readFromSnapshot(store); ok {
		return b, nil
	}
	evs, err := store.All()
	if err != nil {
		return nil, err
	}
	return projection.Project(evs), nil
}

// readFromSnapshot versucht den Lesepfad über den Snapshot. ok=false heißt:
// der Snapshot ist nicht verwendbar, und der Aufrufer projiziert voll.
func readFromSnapshot(store *event.Store) (*projection.Board, bool) {
	dir := store.Dir()
	p, err := load(Path(dir))
	if err != nil {
		return nil, false
	}
	if !p.consistent() {
		return nil, false
	}
	files, err := store.Files()
	if err != nil {
		return nil, false
	}
	cur := p.Cursor
	// Die Cursor-Dateien müssen genau das Präfix der aktuellen Dateiliste
	// sein. Fehlt eine, ist eine dazwischen gerutscht oder hat sich die
	// Reihenfolge geändert, stimmt die Faltungsreihenfolge nicht mehr.
	if len(cur.Files) > len(files) {
		return nil, false
	}
	for i, fc := range cur.Files {
		if fc.Name != files[i] {
			return nil, false
		}
	}
	board, err := projection.FromTasks(p.Tasks)
	if err != nil {
		return nil, false
	}

	var tail []event.Event
	for i, fc := range cur.Files {
		path := filepath.Join(dir, fc.Name)
		st, err := os.Stat(path)
		if err != nil {
			return nil, false
		}
		last := i == len(cur.Files)-1
		if last {
			// In der letzten Cursor-Datei dürfen Events angehängt worden
			// sein; sie werden ab dem Offset nachgelesen.
			if st.Size() < fc.Offset {
				return nil, false
			}
		} else if st.Size() != fc.Offset {
			// Ältere Monatsdateien sind versiegelt: Append schreibt nur in
			// die aktuelle. Wuchs eine doch, wäre die Faltungsreihenfolge
			// mehrdeutig — zurück zur vollen Projektion.
			return nil, false
		}
		if fc.Offset > 0 {
			// Integritätsprüfung an der Cursor-Grenze: die letzte Zeile vor
			// dem Offset muss das Event mit der protokollierten ID sein,
			// und die inhaltsadressierte ID muss zum Zeileninhalt passen.
			// Gelesen wird nur diese Zeile, nicht der Präfix.
			ok, err := boundaryOK(path, fc.Offset, fc.LastID)
			if err != nil || !ok {
				return nil, false
			}
		} else if fc.LastID != "" {
			return nil, false
		}
		if last && st.Size() > fc.Offset {
			evs, err := readRange(path, fc.Offset)
			if err != nil {
				return nil, false
			}
			tail = append(tail, evs...)
		}
	}
	// Monatsdateien nach dem Cursor sind neu und werden ganz gelesen.
	for _, name := range files[len(cur.Files):] {
		evs, err := readRange(filepath.Join(dir, name), 0)
		if err != nil {
			return nil, false
		}
		tail = append(tail, evs...)
	}
	board.Apply(tail)
	return board, true
}

// readRange liest die Events ab Byte-Offset bis zum Dateiende. Die Daten
// müssen mit einem Zeilenumbruch enden: eine unvollständige letzte Zeile
// bedeutet ein paralleler Append mitten im Schreiben (oder einen Schaden im
// Log) — in beiden Fällen fällt der Leser auf die volle Projektion zurück,
// die sich heute genauso verhält.
func readRange(path string, offset int64) ([]event.Event, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	observe(path, offset, len(data))
	if len(data) == 0 {
		return nil, nil
	}
	if data[len(data)-1] != '\n' {
		return nil, fmt.Errorf("%s: unvollständige letzte zeile ab offset %d", filepath.Base(path), offset)
	}
	return event.Parse(data)
}

// boundaryOK prüft die Cursor-Grenze einer Monatsdatei, ohne den Präfix zu
// lesen: Die letzte nichtleere Zeile vor offset muss das Event mit der
// protokollierten ID sein, und diese ID muss zu Inhalt und Zeilenoffset
// passen — die Event-ID ist inhaltsadressiert (event.VerifyID), eine
// Veränderung an der Grenzzeile fällt damit auf. Leere Zeilen werden
// übersprungen, wie event.Parse sie überspringt.
func boundaryOK(path string, offset int64, wantID string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	if offset <= 0 {
		return false, fmt.Errorf("offset %d ohne zeilenende", offset)
	}
	var b [1]byte
	if _, err := f.ReadAt(b[:], offset-1); err != nil {
		return false, err
	}
	observe(path, offset-1, 1)
	if b[0] != '\n' {
		return false, fmt.Errorf("offset %d ist keine zeilengrenze", offset)
	}

	// Eine Zeile darf laut event.scan 8 MiB groß sein; das Suchfenster
	// wächst deshalb bis 16 MiB, im Normalfall genügt das erste kleine.
	const maxScan = 16 * 1024 * 1024
	end := offset - 1 // Index des '\n', das die Zeile abschließt
	for {
		// Zeilenanfang suchen: rückwärts mit wachsendem Fenster lesen, bis
		// ein weiterer Zeilenumbruch gefunden ist.
		window := int64(512)
		var start int64
		for {
			if window > end {
				window = end
			}
			start = end - window
			buf := make([]byte, window)
			if _, err := f.ReadAt(buf, start); err != nil {
				return false, err
			}
			observe(path, start, len(buf))
			if i := bytes.LastIndexByte(buf, '\n'); i >= 0 {
				start += int64(i) + 1
				break
			}
			if start == 0 {
				break
			}
			window *= 8
			if window > maxScan {
				return false, fmt.Errorf("zeilenanfang vor offset %d nicht gefunden", offset)
			}
		}
		line := make([]byte, end-start)
		if _, err := f.ReadAt(line, start); err != nil {
			return false, err
		}
		observe(path, start, len(line))
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			// Leere Zeile: eine weiter rückwärts prüfen.
			if start == 0 {
				return wantID == "", nil
			}
			end = start - 1
			continue
		}
		var ev event.Event
		if err := json.Unmarshal(trimmed, &ev); err != nil {
			return false, fmt.Errorf("grenzzeile unlesbar: %w", err)
		}
		if ev.ID != wantID {
			return false, nil
		}
		if !event.VerifyID(ev, start) {
			return false, nil
		}
		return true, nil
	}
}
