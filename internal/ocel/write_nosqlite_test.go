//go:build !sqlite

package ocel

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestOhneMarkiererNenntDenAusweg: §5.2 verlangt Fehler mit
// Handlungsanweisung. "Format unbekannt" wäre hier falsch — es ist bekannt,
// nur nicht eingebaut.
func TestOhneMarkiererNenntDenAusweg(t *testing.T) {
	_, err := Write(Project(sample()), filepath.Join(t.TempDir(), "x.sqlite"), FormatSQLite)
	if err == nil {
		t.Fatal("SQLite wurde ohne Baumarkierer geschrieben")
	}
	for _, want := range []string{"-tags sqlite", "--format json"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("die Meldung nennt %q nicht: %v", want, err)
		}
	}
}

// TestJSONGehtImmer: das Standardformat hängt an keinem Markierer.
func TestJSONGehtImmer(t *testing.T) {
	res, err := Write(Project(sample()), filepath.Join(t.TempDir(), "x.json"), FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	if res.Events != 4 || res.Objects != 3 {
		t.Fatalf("Ergebnis = %+v", res)
	}
}

func TestFormatlisten(t *testing.T) {
	if len(AllFormats()) != 2 {
		t.Fatalf("AllFormats = %v", AllFormats())
	}
	if len(Formats()) != 1 || Formats()[0] != FormatJSON {
		t.Fatalf("Formats = %v — ohne Markierer kann dieses Binary nur JSON", Formats())
	}
}
