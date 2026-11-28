package gate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/easyt1ger/gewerk/internal/config"
)

// runArtifact prüft die Ergebnisdatei eines Laufs.
//
// HANDOVER.md §4.8 nennt das die tragende Bedingung des orchestratorfreien
// Ansatzes:
//
//	Ohne Orchestrator muss das Ergebnis jedes Laufs ins Dokument geschrieben
//	werden, sonst startet der nächste Agent blind. Das ist keine Konvention,
//	sondern hart erzwungen: Jeder Lauf endet mit einem vorgeschriebenen
//	Artefakt-Write, und ein Gate prüft dessen Existenz und Struktur vor dem
//	Übergang.
//
// Anders als `cmd` ist dies kein Prozess, sondern eine eingebaute
// Strukturprüfung — es gibt nichts, worüber das Framework hier unwissend
// bleiben müsste.
func runArtifact(g config.Gate, req Request) (Result, error) {
	res := Result{Gate: g.ID()}
	dir := artifactDir(req)
	if dir == "" {
		return Result{}, fmt.Errorf("gate %q: kein Artefaktverzeichnis in der Eingabe", g.ID())
	}
	rel := filepath.Join(dir, g.Artifact)
	path := filepath.Join(req.Workspace, rel)

	raw, err := os.ReadFile(path)
	if err != nil {
		res.Reason = fmt.Sprintf("%s fehlt — der Lauf hat sein Ergebnis nicht geschrieben", rel)
		return res, nil
	}
	if strings.TrimSpace(string(raw)) == "" {
		res.Reason = fmt.Sprintf("%s ist leer", rel)
		return res, nil
	}

	if missing := missingSections(string(raw), g.Sections); len(missing) > 0 {
		res.Reason = fmt.Sprintf("%s: Abschnitt fehlt oder ist leer: %s", rel, strings.Join(missing, ", "))
		res.Evidence = []any{"vorhanden: " + strings.Join(headings(string(raw)), ", ")}
		return res, nil
	}

	res.Pass = true
	res.Reason = fmt.Sprintf("%s vorhanden", rel)
	return res, nil
}

// missingSections nennt die verlangten Abschnitte, die fehlen oder leer sind.
//
// Ein vorhandener, aber leerer Abschnitt zählt als fehlend: eine Überschrift
// ohne Text erfüllt die Bedingung aus §4.8 nicht, dass das Ergebnis im
// Dokument steht.
func missingSections(body string, want []string) []string {
	have := map[string]bool{}
	var cur string
	var filled bool
	flush := func() {
		if cur != "" && filled {
			have[cur] = true
		}
	}
	for _, line := range strings.Split(body, "\n") {
		if name, ok := cutHeading(line); ok {
			flush()
			cur, filled = name, false
			continue
		}
		if cur != "" && hasText(line) {
			filled = true
		}
	}
	flush()

	var missing []string
	for _, w := range want {
		if !have[w] {
			missing = append(missing, w)
		}
	}
	return missing
}

func headings(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if name, ok := cutHeading(line); ok {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return []string{"(keine Überschriften)"}
	}
	return out
}

// cutHeading erkennt `## Name` und `### Name`. Die Ebene ist gleichgültig —
// verlangt ist ein benannter Abschnitt, nicht eine Gliederungstiefe.
func cutHeading(line string) (string, bool) {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "#") {
		return "", false
	}
	name := strings.TrimSpace(strings.TrimLeft(t, "#"))
	if name == "" || name == t {
		return "", false
	}
	return name, true
}

func artifactDir(req Request) string {
	m, ok := req.Task.(map[string]any)
	if !ok {
		return ""
	}
	s, _ := m["artifacts"].(string)
	return s
}

// hasText sagt, ob eine Zeile mehr trägt als Gliederung.
//
// Die Vorlage einer Aufgabe legt Akzeptanzkriterien als `- [ ]` an. Ohne
// diese Prüfung zählte der leere Platzhalter als Inhalt, und ein Gate, das
// Akzeptanzkriterien verlangt, ließe eine Aufgabe ohne jedes Kriterium durch.
func hasText(line string) bool {
	t := strings.TrimSpace(line)
	for {
		before := t
		for _, p := range []string{"- ", "* ", "+ ", "[ ]", "[x]", "[X]"} {
			t = strings.TrimSpace(strings.TrimPrefix(t, p))
		}
		// Aufzählung „1." / „1)"
		if i := strings.IndexAny(t, ".)"); i > 0 && strings.Trim(t[:i], "0123456789") == "" {
			t = strings.TrimSpace(t[i+1:])
		}
		if t == before {
			break
		}
	}
	return t != "" && t != "-" && t != "*" && t != "+"
}
