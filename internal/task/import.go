package task

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ImportFile ist eine Datei, die der Importeur angesehen hat.
type ImportFile struct {
	Path string `json:"path"`
	ID   string `json:"id,omitempty"`
	// Moved nennt die Felder, die unter `meta:` gezogen sind.
	Moved []string `json:"moved,omitempty"`
	// Done sagt, dass geschrieben wurde.
	Done bool `json:"done,omitempty"`
	// Refused sagt, warum die Datei nicht in den Vertrag kommt.
	Refused string `json:"refused,omitempty"`
}

// ImportReport ist die Antwort von `task import`.
type ImportReport struct {
	// Checked zählt alle betrachteten Dateien, auch die schon passenden.
	Checked int          `json:"checked"`
	Files   []ImportFile `json:"files,omitempty"`
	// Skipped nennt Dateien, die keine Karte sind — ohne Frontmatter oder
	// ohne `id`.
	//
	// Getrennt von den abgelehnten, und das ist keine Sortierfreude: eine
	// Datei, die keine Karte ist, ist nicht die Sache dieses Kommandos.
	// Zählte sie als Ablehnung, hielte eine einzige Notiz im
	// tasks-Verzeichnis jeden künftigen Lauf rot, obwohl die Arbeit getan
	// ist. Gemeldet wird sie trotzdem — `reconcile` nennt sie auch, und
	// stillschweigend übergehen ist der Fehler, der am teuersten ist.
	Skipped []string `json:"skipped,omitempty"`
	Written bool     `json:"written"`
}

// Pending zählt die Dateien, an denen etwas zu tun ist.
func (r *ImportReport) Pending() int {
	n := 0
	for _, f := range r.Files {
		if f.Refused == "" && !f.Done {
			n++
		}
	}
	return n
}

// Done zählt die geschriebenen Dateien.
func (r *ImportReport) Done() int {
	n := 0
	for _, f := range r.Files {
		if f.Done {
			n++
		}
	}
	return n
}

// Refused zählt die Dateien, die nicht in den Vertrag kommen.
func (r *ImportReport) Refused() int {
	n := 0
	for _, f := range r.Files {
		if f.Refused != "" {
			n++
		}
	}
	return n
}

// Import legt fremde Frontmatter-Felder unter `meta:`.
//
// §2, Invariante 1: "Der Framework besitzt das Schema. Systemfelder im
// Frontmatter ... kommen vom Framework, nicht vom Nutzer. Nutzerdaten leben in
// einem separaten `meta:`-Block." `Load` setzt das durch — eine Karte aus einem
// anderen Board, die ihre Felder auf oberster Ebene trägt, lädt deshalb
// überhaupt nicht, und `migrate`, `task adopt` und `reconcile` bleiben an
// derselben Stelle stehen.
//
// Dieses Kommando beseitigt genau diesen einen Grund. Es ist kein
// Formatübersetzer: es benennt nichts um, es erfindet nichts, es bewegt keine
// Datei. Es verschiebt Felder, die dem Nutzer gehören, an den Platz, an dem
// sie dem Nutzer gehören dürfen (ADR 0022).
//
// Gearbeitet wird auf `Front`, also am Wortlaut: Zeilenumbrüche, Listen,
// verschachtelte Zuordnungen und Kommentare bleiben erhalten, nur um die
// Einrückung des Zielblocks versetzt.
func Import(dir string, write bool) (*ImportReport, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return &ImportReport{Written: write}, nil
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

	rep := &ImportReport{Written: write}
	for _, name := range names {
		rep.Checked++
		path := filepath.Join(dir, name)
		f, keineKarte := importOne(path, write)
		if keineKarte {
			rep.Skipped = append(rep.Skipped, name)
			continue
		}
		if f != nil {
			rep.Files = append(rep.Files, *f)
		}
	}
	return rep, nil
}

// importOne sieht eine Datei an. Gibt nil zurück, wenn nichts zu tun ist, und
// true, wenn die Datei keine Karte ist.
func importOne(path string, write bool) (*ImportFile, bool) {
	rel := filepath.Base(path)
	front, body, err := LoadFront(path)
	if err != nil {
		// Ohne Frontmatter ist es keine Karte, und was hier fehlt, kann kein
		// Kommando erraten.
		return nil, true
	}
	foreign := front.Foreign()
	if len(foreign) == 0 {
		return nil, false
	}
	out := &ImportFile{Path: rel}
	if id, ok := front.Value("id"); ok {
		out.ID = strings.Trim(id, `"`)
	}
	for _, key := range foreign {
		if err := front.MoveToMeta(key); err != nil {
			out.Refused = err.Error()
			return out, false
		}
		out.Moved = append(out.Moved, key)
	}
	// Geprüft wird mit dem Leser, der die Datei danach laden muss. Bleibt ein
	// Grund stehen, aus dem sie nicht lädt, ist die Arbeit hier vergebens —
	// und dann soll die Datei unberührt bleiben, damit der Grund sichtbar
	// bleibt und nicht hinter einem halben Umzug verschwindet.
	if err := front.Validate(); err != nil {
		out.Refused = "auch danach lädt die Datei nicht: " + firstLine(err.Error())
		out.Moved = nil
		return out, false
	}
	if !write {
		return out, false
	}
	if err := WriteFront(path, front, body); err != nil {
		out.Refused = err.Error()
		out.Moved = nil
		return out, false
	}
	out.Done = true
	return out, false
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}
