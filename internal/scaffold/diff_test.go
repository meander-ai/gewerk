package scaffold

import (
	"strings"
	"testing"
)

func TestDiffGleichIstLeer(t *testing.T) {
	if d := Diff("a\nb\n", "a\nb\n", "x", "y"); d != "" {
		t.Fatalf("gleiche Texte, Diff:\n%s", d)
	}
}

func TestDiffZeigtAenderung(t *testing.T) {
	alt := "eins\nzwei\ndrei\nvier\nfünf\nsechs\nsieben\nacht\nneun\nzehn\n"
	neu := "eins\nzwei\ndrei\nVIER\nfünf\nsechs\nsieben\nacht\nneun\nzehn\nelf\n"
	d := Diff(alt, neu, "alt", "neu")
	for _, braucht := range []string{"--- alt\n+++ neu\n", "-vier\n+VIER\n", "+elf\n", " drei\n"} {
		if !strings.Contains(d, braucht) {
			t.Errorf("%q fehlt in\n%s", braucht, d)
		}
	}
	// Zwei getrennte Stellen, dazwischen weniger als 2×3 Zeilen: ein Hunk.
	if n := strings.Count(d, "@@ -"); n != 1 {
		t.Errorf("%d Hunks, erwartet 1:\n%s", n, d)
	}
	if !strings.Contains(d, "@@ -1,10 +1,11 @@") {
		t.Errorf("Kopf des Hunks falsch:\n%s", d)
	}
}

func TestDiffAusLeer(t *testing.T) {
	d := Diff("", "a\nb\n", "alt", "neu")
	if !strings.Contains(d, "@@ -1,0 +1,2 @@\n+a\n+b\n") {
		t.Errorf("Diff aus dem Nichts:\n%s", d)
	}
}
