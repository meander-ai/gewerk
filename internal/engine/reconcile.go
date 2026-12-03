package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/task"
)

// Arten von Befunden.
//
// Nur der erste ist eine Abweichung im Sinne von §6 — Frontmatter und Log
// sagen beide etwas über dieselbe Aufgabe, und zwar etwas Verschiedenes. Die
// übrigen drei sind Fälle, in denen das Paar unvollständig ist; sie werden
// gemeldet, nicht aufgesogen (siehe ADR 0019).
const (
	// DriftCache: das Frontmatter steht auf etwas anderem als die Projektion.
	DriftCache = "cache"
	// DriftMissingFile: das Log kennt die Aufgabe, eine Datei gibt es nicht.
	DriftMissingFile = "missing_file"
	// DriftUntracked: es gibt eine Datei, das Log kennt die Aufgabe nicht.
	DriftUntracked = "untracked"
	// DriftUnreadable: eine Datei im tasks-Verzeichnis lädt nicht.
	DriftUnreadable = "unreadable"
	// DriftAmbiguous: zwei Dateien tragen dieselbe Kennung im Frontmatter.
	DriftAmbiguous = "ambiguous"
)

// Finding ist ein Befund zu einer Aufgabe.
type Finding struct {
	Task string `json:"task"`
	Kind string `json:"kind"`
	// Cached ist der Wert im Frontmatter, Actual der aus der Projektion.
	Cached string `json:"cached,omitempty"`
	Actual string `json:"actual,omitempty"`
	Path   string `json:"path,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Event ist die Kennung des geschriebenen `drift_detected`, Fixed sagt,
	// dass das Frontmatter nachgezogen wurde. Ohne --write bleibt beides leer.
	Event string `json:"event,omitempty"`
	Fixed bool   `json:"fixed,omitempty"`
	// Moved sagt, dass `--move` den Handedit als Zug durch die Gates ins Log
	// übernommen hat — die einzige Stelle, an der das Log der Datei folgt.
	Moved bool `json:"moved,omitempty"`
}

// Fixable sagt, ob `reconcile --write` diesen Befund auflösen kann.
//
// Nur die Abweichung des Caches ist auflösbar, und zwar in genau einer
// Richtung: die Datei folgt dem Log. Alles andere braucht eine Entscheidung,
// die kein Kommando treffen kann — eine fehlende Datei trägt Prosa, die
// nirgends sonst steht, und eine Datei ohne Eintrag im Log beschreibt eine
// Aufgabe, die es im Prozess nie gab.
func (f Finding) Fixable() bool { return f.Kind == DriftCache }

// ReconcileReport ist die Antwort von `reconcile`.
type ReconcileReport struct {
	// Checked zählt die betrachteten Aufgaben: die aus dem Log und die aus
	// dem tasks-Verzeichnis, als Vereinigung.
	Checked  int       `json:"checked"`
	Findings []Finding `json:"findings"`
	// Written sagt, ob geschrieben werden durfte.
	Written bool `json:"written"`
}

// Open zählt die Befunde, die stehen bleiben.
func (r *ReconcileReport) Open() int {
	n := 0
	for _, f := range r.Findings {
		if !f.Fixed {
			n++
		}
	}
	return n
}

// Fixed zählt die aufgelösten Abweichungen.
func (r *ReconcileReport) Fixed() int { return len(r.Findings) - r.Open() }

// Reconcile vergleicht jede Aufgabe mit dem Log und hält Abweichungen fest.
//
// HANDOVER.md §6: "Handedits werden nicht bekämpft, sondern aufgesogen:
// `gewerk reconcile` erkennt eine Abweichung zwischen Frontmatter-Cache und
// Log-Projektion und schreibt einen Event mit `actor: human,
// source: manual_edit`."
//
// Der Unterschied zu `prepare()` ist die Reichweite, und er ist der Grund für
// dieses Kommando: dort fällt eine Abweichung nur auf, wenn die CLI dieselbe
// Aufgabe wieder anfasst. Eine Hand-Änderung an einer Karte, die niemand mehr
// berührt, tauchte nie auf — und §6 nennt die Häufigkeit solcher Änderungen
// ausdrücklich eine Prozesskennzahl. Eine Kennzahl, die nur zählt, was
// ohnehin vorbeikommt, ist keine.
//
// Aufgesogen wird in genau einer Richtung: das Log ist die Wahrheit
// (Invariante 2), die Datei folgt. Aus dem Frontmatter einen Zug zu machen
// wäre ein Weg, die Gates zu umgehen — siehe ADR 0019.
func (p *Project) Reconcile(write bool) (*ReconcileReport, error) {
	board, err := p.Board()
	if err != nil {
		return nil, err
	}
	return p.reconcile(board, write, false)
}

// ReconcileWith ist die Prüfung von Reconcile(false) gegen ein Board, das der
// Aufrufer schon aus dem Log gefaltet hat.
//
// `problems` liest das Log ohnehin und braucht das Board selbst; ein zweites
// Falten nur für die Drift kostete bei langen Logs mehr als alles andere.
// Mehr als das Board braucht der Vergleich nicht — die Ereignisse selbst
// liest er nie.
//
// Geschrieben wird hier nie: ein hereingereichtes Board kann älter sein als
// das Log, und eine Datei nach einem veralteten Stand nachzuziehen hieße,
// gegen die Wahrheit zu schreiben. Wer schreiben will, nimmt Reconcile(true).
func (p *Project) ReconcileWith(board *projection.Board) (*ReconcileReport, error) {
	return p.reconcile(board, false, false)
}

// ReconcileMove ist Reconcile mit `--move` (Nachtrag zu ADR 0019).
//
// Eine Abweichung des Caches wird zuerst als Zug versucht: der Handedit ist
// die Absicht eines Menschen, die Aufgabe dorthin zu bewegen. Gezogen wird
// über denselben Weg wie `task move` — dieselben Gates, `requireHuman`, ein
// `judge` startet seinen Richter —, nur mit source manual_edit. Der Einwand
// aus ADR 0019, das sei ein Weg um jedes Gate, trifft diesen Weg nicht: er
// geht durch sie hindurch.
//
// Geht der Zug nicht durch, gilt die Regel des ADR wie ohne `--move`: die
// Datei folgt dem Log. Schreibt immer — wer `--move` sagt, will ziehen.
func (p *Project) ReconcileMove() (*ReconcileReport, error) {
	board, err := p.Board()
	if err != nil {
		return nil, err
	}
	return p.reconcile(board, true, true)
}

func (p *Project) reconcile(board *projection.Board, write, move bool) (*ReconcileReport, error) {
	files, broken := p.taskFiles()

	rep := &ReconcileReport{Written: write}
	seen := map[string]bool{}

	for _, pt := range board.Tasks() {
		seen[pt.ID] = true
		rep.Checked++
		t, ok := files[pt.ID]
		if !ok {
			rep.Findings = append(rep.Findings, Finding{
				Task: pt.ID, Kind: DriftMissingFile, Actual: pt.State,
				Detail: "das Log kennt die Aufgabe, im tasks-Verzeichnis liegt keine Datei",
			})
			continue
		}
		if t.State == pt.State {
			continue
		}
		f := Finding{Task: pt.ID, Kind: DriftCache, Cached: t.State,
			Actual: pt.State, Path: relPath(p.Root, t.Path)}
		if move {
			// prepare() hält die Abweichung fest, ob der Zug gelingt oder
			// nicht — deshalb danach kein zweites drift_detected.
			_, err := p.move(pt.ID, t.State, "aus dem Frontmatter übernommen", Human(), event.SourceManualEdit)
			if err == nil {
				f.Fixed, f.Moved = true, true
				f.Detail = fmt.Sprintf("als Zug %s -> %s übernommen", pt.State, t.State)
				rep.Findings = append(rep.Findings, f)
				continue
			}
			f.Detail = "kein Zug: " + firstLine(err.Error())
			if err := p.followLog(&f, t, pt); err != nil {
				return nil, err
			}
			rep.Findings = append(rep.Findings, f)
			continue
		}
		if write {
			if err := p.absorb(&f, t, pt); err != nil {
				return nil, err
			}
		}
		rep.Findings = append(rep.Findings, f)
	}

	// Dateien ohne Eintrag im Log. Sie gehören in denselben Bericht: wer
	// fragt, ob Datei und Log übereinstimmen, fragt nach beiden Richtungen.
	var rest []string
	for id := range files {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	sort.Slice(rest, func(i, j int) bool { return projection.LessID(rest[i], rest[j]) })
	for _, id := range rest {
		rep.Checked++
		rep.Findings = append(rep.Findings, Finding{
			Task: id, Kind: DriftUntracked, Cached: files[id].State,
			Path: relPath(p.Root, files[id].Path),
			// Nicht `task create`: das legt eine *neue* Datei an. Für eine
			// vorhandene ist `task adopt` der Weg — es schreibt das
			// Ereignis und lässt die Datei, wie sie ist (ADR 0021).
			Detail: fmt.Sprintf("nur im Frontmatter vorhanden; `%s task adopt %s` nimmt sie ins Log auf", brand.Name, id),
		})
	}
	// Auch eine unlesbare Datei wurde angesehen. Ohne sie zu zählen stand im
	// Bericht "3 von 2 Aufgaben" — eine Meldung, die niemand ernst nimmt.
	rep.Checked += len(broken)
	rep.Findings = append(rep.Findings, broken...)
	return rep, nil
}

// absorb schreibt die Abweichung ins Log und zieht das Frontmatter nach.
//
// Reihenfolge wie in `commit()`: erst das Ereignis, dann der Cache. Bricht es
// dazwischen ab, steht die Abweichung im Log und die Datei hinkt weiter
// hinterher — der nächste Aufruf räumt das auf. Andersherum wäre die
// Hand-Änderung verschwunden, ohne dass sie je gezählt wurde.
func (p *Project) absorb(f *Finding, t *task.Task, pt *projection.Task) error {
	// §6 nennt den Akteur wörtlich: `actor: human`. Und zwar unabhängig
	// davon, wer nachgesehen hat — die Änderung ist irgendwann zwischen zwei
	// Läufen geschehen, und wer sie findet, ist nicht, wer sie gemacht hat.
	// Deshalb nimmt dieses Kommando gar keinen Akteur an (ADR 0019).
	ev, err := p.logDrift(pt.ID, t.State, pt.State, Human())
	if err != nil {
		return err
	}
	f.Event = ev
	return p.followLog(f, t, pt)
}

// followLog setzt das Frontmatter auf den Stand des Logs.
func (p *Project) followLog(f *Finding, t *task.Task, pt *projection.Task) error {
	// Geschrieben wird über `task.Front` und nicht über `Save()`: dieses
	// Kommando setzt eine Zeile, und der `meta:`-Block gehört dem Nutzer
	// (Invariante 1).
	front, body, err := task.LoadFront(t.Path)
	if err != nil {
		return err
	}
	if err := front.Set("state", pt.State); err != nil {
		return err
	}
	if err := task.WriteFront(t.Path, front, body); err != nil {
		return err
	}
	f.Fixed = true
	return nil
}

// logDrift hält eine Abweichung als Ereignis fest.
//
// Eine Stelle für zwei Aufrufer — `prepare()` und `reconcile`. Zwei Schreiber
// desselben Ereignistyps liefen auseinander, und `stats` zählt diese
// Ereignisse: die Kennzahl aus §6 hinge dann daran, auf welchem Weg die
// Abweichung aufgefallen ist.
func (p *Project) logDrift(id, cached, actual string, actor Actor) (string, error) {
	ev, err := p.Events.Append(event.TypeDriftDetected, map[string]any{
		"cached": cached, "actual": actual,
		"actor": actor.Name, "source": event.SourceManualEdit,
	}, relFor(id, actor))
	if err != nil {
		return "", err
	}
	return ev.ID, nil
}

// taskFiles liest alle Task-Dateien in einem Durchgang und meldet die, die
// nicht lesbar sind.
//
// Eine unlesbare Datei bricht den Bericht nicht ab. Sonst verdeckte ein
// einzelnes kaputtes Frontmatter jede Abweichung im restlichen Verzeichnis —
// und das Kommando soll im pre-commit laufen, wo genau dann gearbeitet wird,
// wenn Dateien halbfertig sind.
func (p *Project) taskFiles() (map[string]*task.Task, []Finding) {
	dir := p.TasksDir()
	out := map[string]*task.Task{}
	var findings []Finding

	entries, err := os.ReadDir(dir)
	if err != nil {
		return out, nil
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		t, err := task.Load(path)
		if err != nil {
			findings = append(findings, Finding{
				Task: strings.TrimSuffix(e.Name(), ".md"), Kind: DriftUnreadable,
				Path: relPath(p.Root, path), Detail: firstLine(err.Error()),
			})
			continue
		}
		if prev, dup := out[t.ID]; dup {
			findings = append(findings, Finding{
				Task: t.ID, Kind: DriftAmbiguous, Path: relPath(p.Root, path),
				Detail: fmt.Sprintf("dieselbe Kennung steht auch in %s", relPath(p.Root, prev.Path)),
			})
			continue
		}
		out[t.ID] = t
	}
	sort.Slice(findings, func(i, j int) bool { return findings[i].Path < findings[j].Path })
	return out, findings
}

// firstLine kürzt eine mehrzeilige Fehlermeldung auf ihre erste Zeile. Der
// Bericht ist eine Zeile je Befund; die vollständige Meldung bekommt man, wo
// sie hingehört — beim Laden der Datei.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}
