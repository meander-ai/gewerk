package gate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/easyt1ger/gewerk/internal/config"
)

// runSchema prüft die Struktur der Aufgabendatei (§4.3: „`schema(...)` —
// Struktur des Task-Files").
//
// Dieselbe Abschnittsprüfung wie beim Artefakt-Gate, nur auf der Aufgabe
// selbst: bevor jemand an ihr arbeitet, muss drinstehen, was §4.8 dem
// Menschen zuschreibt — Beschreibung, Akzeptanzkriterien. Eine Aufgabe ohne
// Kriterien nach `doing` zu schicken heißt, dass der Agent sie erfindet.
func runSchema(g config.Gate, req Request) (Result, error) {
	res := Result{Gate: g.ID()}
	m, _ := req.Task.(map[string]any)
	rel, _ := m["path"].(string)
	if rel == "" {
		res.Reason = "keine Task-Datei — ohne sie gibt es keine Struktur zu prüfen"
		return res, nil
	}
	raw, err := os.ReadFile(filepath.Join(req.Workspace, rel))
	if err != nil {
		res.Reason = fmt.Sprintf("%s nicht lesbar: %v", rel, err)
		return res, nil
	}
	if missing := missingSections(string(raw), g.Sections); len(missing) > 0 {
		res.Reason = fmt.Sprintf("%s: Abschnitt fehlt oder ist leer: %s", rel, strings.Join(missing, ", "))
		res.Evidence = []any{"vorhanden: " + strings.Join(headings(string(raw)), ", ")}
		return res, nil
	}
	res.Pass = true
	res.Reason = fmt.Sprintf("%s: %s vorhanden", rel, strings.Join(g.Sections, ", "))
	return res, nil
}
