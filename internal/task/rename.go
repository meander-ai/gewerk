package task

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RenameFile ist eine Datei, die die Zustandsmaschine nicht findet.
type RenameFile struct {
	Path string `json:"path"`
	ID   string `json:"id"`
	// To ist der Name, den sie tragen müsste.
	To string `json:"to,omitempty"`
	// Done sagt, dass umbenannt wurde.
	Done bool `json:"done,omitempty"`
	// Refused sagt, warum nicht.
	Refused string `json:"refused,omitempty"`
}

// RenameReport ist die Antwort von `task rename`.
type RenameReport struct {
	// Checked zählt alle betrachteten Dateien, auch die auffindbaren.
	Checked int          `json:"checked"`
	Files   []RenameFile `json:"files,omitempty"`
	// Skipped nennt Dateien, die keine Karte sind. Wie bei `Import`: sie
	// halten den Exitcode nicht oben, denn sie sind nicht die Sache dieses
	// Kommandos.
	Skipped []string `json:"skipped,omitempty"`
	Written bool     `json:"written"`
}

// Pending zählt die Dateien, die umzubenennen wären.
func (r *RenameReport) Pending() int {
	n := 0
	for _, f := range r.Files {
		if f.Refused == "" && !f.Done {
			n++
		}
	}
	return n
}

// Done zählt die umbenannten Dateien.
func (r *RenameReport) Done() int {
	n := 0
	for _, f := range r.Files {
		if f.Done {
			n++
		}
	}
	return n
}

// Refused zählt die, bei denen es nicht geht.
func (r *RenameReport) Refused() int {
	n := 0
	for _, f := range r.Files {
		if f.Refused != "" {
			n++
		}
	}
	return n
}

// Rename gibt Dateien den Namen, unter dem die Zustandsmaschine sie findet.
//
// Gesucht wird eine Aufgabe über den Dateinamen (`Find`), die Kennung steht im
// Frontmatter. Weichen beide voneinander ab, ist die Aufgabe für jeden Zug
// unerreichbar: `task move` zieht das Frontmatter nicht nach, und `reconcile`
// findet danach eine Abweichung, die niemand verursacht hat. `task adopt`
// lehnt solche Dateien deshalb ab (ADR 0021) — dieses Kommando beseitigt den
// Grund (ADR 0023).
//
// Umbenannt wird **nur, was unauffindbar ist**. Eine Datei, die ihre Kennung
// trägt, bleibt wie sie heißt, auch wenn ihr Slug nicht mehr zum Titel passt:
// sonst wanderten nach jedem `task edit --title` die Dateinamen, und jeder
// Verweis darauf wäre regelmäßig falsch.
//
// Umbenannt wird mit `os.Rename` und nicht mit `git mv`. Git erkennt eine
// Umbenennung am Inhalt; `git mv` fügte nur einen Eingriff in den Index hinzu,
// nach dem niemand gefragt hat.
func Rename(dir string, write bool) (*RenameReport, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return &RenameReport{Written: write}, nil
		}
		return nil, fmt.Errorf("tasks lesen: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	// Erst alle Kennungen lesen, dann umbenennen: eine Kennung, die zweimal
	// vorkommt, ergibt zweimal denselben Zielnamen, und das ist kein Umzug,
	// sondern ein Datenverlust.
	ids := map[string]int{}
	loaded := map[string]*Task{}
	rep := &RenameReport{Written: write}
	for _, name := range names {
		rep.Checked++
		t, err := Load(filepath.Join(dir, name))
		if err != nil {
			rep.Skipped = append(rep.Skipped, name)
			continue
		}
		ids[t.ID]++
		loaded[name] = t
	}

	for _, name := range names {
		t, ok := loaded[name]
		if !ok {
			continue
		}
		if f := renameOne(dir, name, t, ids[t.ID], write); f != nil {
			rep.Files = append(rep.Files, *f)
		}
	}
	return rep, nil
}

// renameOne sieht eine Datei an. Gibt nil zurück, wenn sie auffindbar ist.
func renameOne(dir, name string, t *Task, gleiche int, write bool) *RenameFile {
	if found := Paths(dir, t.ID); len(found) == 1 && found[0] == t.Path {
		return nil
	}
	out := &RenameFile{Path: name, ID: t.ID, To: FileName(t.ID, t.Title)}
	if gleiche > 1 {
		// Beide Dateien wollten denselben Namen. Welche gilt, kann nur der
		// Autor sagen (ADR 0019).
		out.Refused = fmt.Sprintf("die Kennung %s steht in %d Dateien", t.ID, gleiche)
		out.To = ""
		return out
	}
	if out.To == name {
		// Der Name stimmt, und trotzdem findet `Find` die Datei nicht: dann
		// liegt daneben eine zweite, die auf denselben Präfix passt.
		out.Refused = "der Name stimmt, aber eine zweite Datei passt auf denselben Präfix"
		out.To = ""
		return out
	}
	target := filepath.Join(dir, out.To)
	if _, err := os.Stat(target); err == nil {
		out.Refused = fmt.Sprintf("%s liegt schon da", out.To)
		out.To = ""
		return out
	}
	if !write {
		return out
	}
	if err := os.Rename(t.Path, target); err != nil {
		out.Refused = err.Error()
		out.To = ""
		return out
	}
	out.Done = true
	return out
}
