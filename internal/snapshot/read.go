package snapshot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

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

// BeforeTailRead ist eine Testnaht: Sie läuft je Monatsdatei nach den
// Größen- und Grenzprüfungen und vor dem Lesen des Dateiendes, während die
// Lesesperre auf derselben Datei noch hält. Produktionscode setzt sie nicht.
// Testcode, der hier einen Append auslöst, muss ihn in eine Goroutine legen:
// Der Append wartet auf die exklusive Sperre, bis der Leser die Datei
// freigibt — genau dieses Warten ist der geprüfte Fall.
var BeforeTailRead func(path string)

// ReadBoard projiziert den Board-Zustand über dem Log des Store.
//
// Liegt ein gültiger, kompatibler Snapshot vor, wird der projizierte
// Zustand aus ihm wiederhergestellt und nur die danach angehängten
// Rohereignisse nachgelesen. Fehlt der Snapshot, ist er beschädigt,
// veraltet oder inkompatibel, fällt der Pfad auf die volle Projektion über
// Events.All() zurück — bei intaktem append-only Log ist das Ergebnis in
// beiden Fällen exakt projection.Project(Events.All()).
//
// Der Lesepfad sperrt pro Monatsdatei mit flock LOCK_SH (Öffnen, Stat,
// Cursor-Grenze und Tail am selben Deskriptor), in lexikografischer
// Reihenfolge wie Compact und ohne Zustandssperre. Append schreibt unter
// LOCK_EX auf derselben Datei und kommt so nicht mitten in eine Prüfung;
// ein überlappender Lauf liefert den kompletten alten oder den kompletten
// neuen Stand, niemals ein halbes Event. Ein fragwürdiger Snapshot wird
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
		evs, ok := readCursorFile(dir, fc, i == len(cur.Files)-1)
		if !ok {
			return nil, false
		}
		tail = append(tail, evs...)
	}
	// Monatsdateien nach dem Cursor sind neu und werden ganz gelesen.
	for _, name := range files[len(cur.Files):] {
		evs, ok := readNewFile(dir, name)
		if !ok {
			return nil, false
		}
		tail = append(tail, evs...)
	}
	board.Apply(tail)
	return board, true
}

// readCursorFile liest eine Cursor-Datei als eine konsistente Einheit:
// Öffnen, Lesesperre, Größenprüfung, Grenzprüfung und Tail laufen am selben
// gesperrten Deskriptor. Solange die Sperre hält, kann kein Append
// dazwischen schreiben — Größe und gelesene Bytes gehören zusammen.
//
// ok=false heißt: Die Datei passt nicht zum Cursor, der Aufrufer fällt auf
// die volle Projektion zurück.
func readCursorFile(dir string, fc FileCursor, last bool) ([]event.Event, bool) {
	path := filepath.Join(dir, fc.Name)
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close() // Das Schließen gibt auch die flock-Sperre frei.
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, false
	}

	st, err := f.Stat()
	if err != nil {
		return nil, false
	}
	if last {
		// In der letzten Cursor-Datei dürfen Events angehängt worden sein;
		// sie werden ab dem Offset nachgelesen.
		if st.Size() < fc.Offset {
			return nil, false
		}
	} else if st.Size() != fc.Offset {
		// Ältere Monatsdateien sind versiegelt: Append schreibt nur in die
		// aktuelle. Wuchs eine doch (etwa bei zurückgestellter Uhr), wäre die
		// Faltungsreihenfolge mehrdeutig — zurück zur vollen Projektion.
		return nil, false
	}
	if fc.Offset > 0 {
		// Integritätsprüfung an der Cursor-Grenze am gesperrten Deskriptor.
		ok, err := boundaryOK(f, fc.Offset, fc.LastID)
		if err != nil || !ok {
			return nil, false
		}
	} else if fc.LastID != "" {
		return nil, false
	}

	if BeforeTailRead != nil {
		BeforeTailRead(path)
	}

	if last && st.Size() > fc.Offset {
		evs, err := readRange(f, fc.Offset)
		if err != nil {
			return nil, false
		}
		return evs, true
	}
	return nil, true
}

// readNewFile liest eine Monatsdatei nach dem Cursor vollständig — ebenfalls
// unter eigener Lesesperre, damit ein paralleler Append nicht mitten in den
// Lesezugriff schreiben kann.
func readNewFile(dir, name string) ([]event.Event, bool) {
	path := filepath.Join(dir, name)
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, false
	}
	if BeforeTailRead != nil {
		BeforeTailRead(path)
	}
	evs, err := readRange(f, 0)
	if err != nil {
		return nil, false
	}
	return evs, true
}

// readRange liest die Events ab Byte-Offset bis zum Dateiende am bereits
// gesperrten Deskriptor f. Die Daten müssen mit einem Zeilenumbruch enden;
// unter der Lesesperre ist das garantiert, solange der Schreiber sich an
// dieselbe Sperre hält — ein Verstoß bedeutet einen Schaden im Log, und der
// Leser fällt auf die volle Projektion zurück, die sich heute genauso
// verhält.
func readRange(f *os.File, offset int64) ([]event.Event, error) {
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	observe(f.Name(), offset, len(data))
	if len(data) == 0 {
		return nil, nil
	}
	if data[len(data)-1] != '\n' {
		return nil, fmt.Errorf("%s: unvollständige letzte zeile ab offset %d", filepath.Base(f.Name()), offset)
	}
	return event.Parse(data)
}

// boundaryOK prüft die Cursor-Grenze einer Monatsdatei am bereits gesperrten
// Deskriptor f, ohne den Präfix zu lesen: Die letzte nichtleere Zeile vor
// offset muss das Event mit der protokollierten ID sein, und diese ID muss
// zu Inhalt und Zeilenoffset passen — die Event-ID ist inhaltsadressiert
// (event.VerifyID), eine Veränderung an der Grenzzeile fällt damit auf.
// Leere Zeilen werden übersprungen, wie event.Parse sie überspringt.
func boundaryOK(f *os.File, offset int64, wantID string) (bool, error) {
	if offset <= 0 {
		return false, fmt.Errorf("offset %d ohne zeilenende", offset)
	}
	var b [1]byte
	if _, err := f.ReadAt(b[:], offset-1); err != nil {
		return false, err
	}
	observe(f.Name(), offset-1, 1)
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
			observe(f.Name(), start, len(buf))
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
		observe(f.Name(), start, len(line))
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
