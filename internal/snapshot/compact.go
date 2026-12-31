package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/projectlock"
)

// BeforeWrite ist eine Testnaht: Sie läuft nach dem vollständigen Lesen und
// Validieren aller Rohdaten und vor dem ersten Schreibzugriff auf den
// Snapshot. Produktionscode setzt sie nicht.
var BeforeWrite func()

// FileReport beschreibt eine gelesene Monatsdatei im Bericht.
type FileReport struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	Events int    `json:"events"`
	LastID string `json:"last_id"`
}

// Report ist das Ergebnis eines Compact-Laufs.
type Report struct {
	Files  []FileReport `json:"files"`
	Events int          `json:"events"`
	Tasks  int          `json:"tasks"`
	Bytes  int64        `json:"bytes"`
	// Path ist die Snapshot-Datei, relativ zur Projektwurzel.
	Path string `json:"path"`
	// Present sagt, ob schon ein Snapshot lag; Current, ob er denselben
	// Stand abdeckte und der Lauf deshalb nichts schrieb (Idempotenz).
	Present bool `json:"present"`
	Current bool `json:"current"`
	// Written sagt, ob mit --write tatsächlich geschrieben wurde.
	Written bool `json:"written"`
}

// Compact liest das gesamte Rohlog, validiert es vollständig und baut den
// Board-Snapshot neu. Ohne write ist es ein reiner Bericht ohne jeden
// Schreibzugriff; mit write wird genau die abgeleitete Snapshot-Datei
// atomar geschrieben — niemals eine Monatsdatei.
//
// Parallele Appends sind durch Sperren abgedeckt, nicht durch eine
// Read-Check-Write-Sequenz: write nimmt die Zustandssperre (projectlock,
// wie ein Move-Commit) und hält auf jeder Monatsdatei eine Lesesperre
// (flock LOCK_SH), während Append dort mit LOCK_EX schreibt. Ein Event,
// das während des Laufs ankommt, landet hinter dem protokollierten Cursor
// oder in einer neuen Monatsdatei und wird vom Lesepfad genau einmal
// nachgelesen — verloren oder doppelt projiziert wird nichts.
func Compact(root string, store *event.Store, write bool) (*Report, error) {
	if write {
		unlock, err := projectlock.LockState(root)
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	release, rep, payload, err := readAll(store)
	if err != nil {
		return nil, err
	}
	defer release()

	if rel, err := filepath.Rel(root, Path(store.Dir())); err == nil {
		rep.Path = rel
	} else {
		rep.Path = Path(store.Dir())
	}

	// Idempotenz: deckt ein vorhandener, intakter Snapshot exakt denselben
	// Stand ab, wird nichts geschrieben. Verglichen wird die kanonische
	// Serialisierung der ganzen Nutzlast — Cursor und projizierter Zustand
	// zugleich.
	if existing, err := load(Path(store.Dir())); err == nil {
		rep.Present = true
		a, errA := marshalCanonical(existing)
		b, errB := marshalCanonical(payload)
		if errA == nil && errB == nil && string(a) == string(b) {
			rep.Current = true
			return rep, nil
		}
	}
	if !write {
		return rep, nil
	}
	if BeforeWrite != nil {
		BeforeWrite()
	}
	if err := save(filepath.Join(store.Dir(), DirName), payload); err != nil {
		return nil, err
	}
	rep.Written = true
	return rep, nil
}

// readAll liest alle Monatsdateien unter Lesesperre vollständig ein und
// validiert sie, bevor irgendetwas geschrieben wird. Die zurückgegebene
// Freigabefunktion löst die Sperren; sie muss aufgerufen werden.
func readAll(store *event.Store) (release func(), rep *Report, payload *Payload, err error) {
	files, err := store.Files()
	if err != nil {
		return nil, nil, nil, err
	}
	dir := store.Dir()
	var opened []*os.File
	// rel ist eine lokale Variable und kein benannter Rückgabewert: Auf
	// Fehlerpfaden wird release durch das return auf nil gesetzt, bevor das
	// defer läuft — über rel bleibt die Freigabe erreichbar.
	rel := func() {
		for _, f := range opened {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
		}
	}
	release = rel
	defer func() {
		if err != nil {
			rel()
		}
	}()

	payload = &Payload{Schema: SchemaVersion, Projection: projection.Version}
	rep = &Report{}
	var all []event.Event
	for _, name := range files {
		path := filepath.Join(dir, name)
		f, err := os.Open(path)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("logdatei %s öffnen: %w", name, err)
		}
		// Lesesperre gegen parallele Appends: Append hält auf derselben
		// Datei LOCK_EX, solange es den Schreibversatz ermittelt und
		// schreibt. Solange diese Sperre hält, ist die gelesene Bytefolge
		// ein konsistenter Stand.
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
			f.Close()
			return nil, nil, nil, fmt.Errorf("logdatei %s sperren: %w", name, err)
		}
		opened = append(opened, f)

		data, err := io.ReadAll(f)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("logdatei %s lesen: %w", name, err)
		}
		if len(data) > 0 && data[len(data)-1] != '\n' {
			return nil, nil, nil, fmt.Errorf("%s: endet nicht mit einem zeilenumbruch — das log ist mitten in einer zeile beschädigt", name)
		}
		evs, err := event.Parse(data)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		sum := sha256.Sum256(data)
		fc := FileCursor{
			Name:   name,
			Offset: int64(len(data)),
			SHA256: hex.EncodeToString(sum[:]),
			Events: len(evs),
		}
		if len(evs) > 0 {
			fc.LastID = evs[len(evs)-1].ID
			payload.Cursor.LastID = fc.LastID
		}
		payload.Cursor.Files = append(payload.Cursor.Files, fc)
		payload.Cursor.Events += len(evs)
		rep.Files = append(rep.Files, FileReport{
			Name: name, Bytes: int64(len(data)), Events: len(evs), LastID: fc.LastID,
		})
		rep.Bytes += int64(len(data))
		all = append(all, evs...)
	}

	board := projection.Project(all)
	payload.Tasks = board.Tasks()
	rep.Events = len(all)
	rep.Tasks = len(payload.Tasks)
	return release, rep, payload, nil
}
