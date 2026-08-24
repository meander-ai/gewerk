package ocel

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Die unterstützten Ausgabeformate.
const (
	FormatJSON   = "json"
	FormatSQLite = "sqlite"
)

// AllFormats nennt die Formate, die der Standard kennt — unabhängig davon,
// ob dieses Binary sie schreiben kann. Ein angefragtes, aber nicht
// eingebautes Format soll den Bauhinweis bekommen und nicht "unbekannt".
func AllFormats() []string { return []string{FormatJSON, FormatSQLite} }

// Formats nennt die Formate, die dieses Binary schreiben kann.
//
// SQLite hängt an einem Baumarkierer: der Treiber verdoppelt die Größe des
// Binaries (6,1 auf 12,2 MB). ADR 0001 hat sich für Go entschieden, weil das
// Werkzeug in fremden Repos wenig Gewicht haben soll; diese Last jedem
// aufzuerlegen, der sie nicht braucht, widerspräche dem. Siehe ADR 0011.
func Formats() []string {
	if sqliteAvailable {
		return []string{FormatJSON, FormatSQLite}
	}
	return []string{FormatJSON}
}

// Result berichtet, was exportiert wurde.
type Result struct {
	Path      string `json:"path"`
	Format    string `json:"format"`
	Events    int    `json:"events"`
	Objects   int    `json:"objects"`
	Relations int    `json:"relations"`
	// ObjectRelations sind Objekt-zu-Objekt-Beziehungen (O2O).
	ObjectRelations int      `json:"object_relations"`
	EventTypes      []string `json:"event_types"`
	ObjectTypes     []string `json:"object_types"`
	Skipped         int      `json:"skipped"`
}

// Write schreibt das Modell in eines der Formate.
func Write(log *Log, path, format string) (*Result, error) {
	res := &Result{Path: path, Format: format, Skipped: log.Skipped,
		Events: len(log.Events), Objects: len(log.Objects)}
	for _, e := range log.Events {
		res.Relations += len(e.Relationships)
	}
	for _, o := range log.Objects {
		res.ObjectRelations += len(o.Relationships)
	}
	for _, t := range log.EventTypes {
		res.EventTypes = append(res.EventTypes, t.Name)
	}
	for _, t := range log.ObjectTypes {
		res.ObjectTypes = append(res.ObjectTypes, t.Name)
	}

	// Ein vorhandener Export wird ersetzt, nicht fortgeschrieben: er ist ein
	// Abbild, kein zweiter Schreibpfad.
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("alten export entfernen: %w", err)
	}
	switch format {
	case FormatJSON:
		return res, writeJSON(log, path)
	case FormatSQLite:
		return res, writeSQLite(log, path)
	}
	return nil, fmt.Errorf("unbekanntes format %q (bekannt: %s)", format, strings.Join(Formats(), ", "))
}

func writeJSON(log *Log, path string) error {
	raw, err := json.MarshalIndent(log, "", "  ")
	if err != nil {
		return fmt.Errorf("export serialisieren: %w", err)
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}
