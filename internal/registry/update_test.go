package registry

import (
	"strings"
	"testing"
)

func TestUpdateHumanAktuell(t *testing.T) {
	out := updateHuman(&UpdateResult{From: "0.25.0", To: "0.25.0", UpToDate: true})
	if !strings.Contains(out, "ist aktuell") {
		t.Fatalf("Ausgabe:\n%s", out)
	}
}

func TestUpdateHumanCheck(t *testing.T) {
	out := updateHuman(&UpdateResult{From: "0.25.0", To: "0.26.0", Check: true, UpdateAvailable: true})
	if !strings.Contains(out, "liegt bereit") || !strings.Contains(out, "gewerk update") {
		t.Fatalf("Ausgabe:\n%s", out)
	}
}

func TestUpdateHumanInstalliertUndMigriert(t *testing.T) {
	out := updateHuman(&UpdateResult{
		From: "0.25.0", To: "0.26.0", Asset: "gewerk_0.26.0_linux_amd64.tar.gz",
		Migration: &MigrationResult{
			Root:    "/projekt",
			Report:  []string{".gewerk/config.json  0 -> 1: version ergänzt"},
			Written: true,
		},
	})
	for _, want := range []string{"installiert", "Projekt /projekt", "0 -> 1", "nachgeführt", "git diff"} {
		if !strings.Contains(out, want) {
			t.Errorf("Ausgabe nennt %q nicht:\n%s", want, out)
		}
	}
}

func TestUpdateHumanÜbersprungen(t *testing.T) {
	// Schmutziger Baum: Bericht ja, Schreiben nein, Grund genannt.
	out := updateHuman(&UpdateResult{
		From: "0.25.0", To: "0.26.0", Asset: "a.tar.gz",
		Migration: &MigrationResult{
			Root:    "/projekt",
			Report:  []string{".gewerk/config.json  0 -> 1"},
			Skipped: "uncommittete Änderungen unter .gewerk/",
		},
	})
	for _, want := range []string{"nicht geschrieben", "uncommittete", "migrate --write"} {
		if !strings.Contains(out, want) {
			t.Errorf("Ausgabe nennt %q nicht:\n%s", want, out)
		}
	}
	// Außerhalb eines Projekts: Hinweis statt Fehler.
	out = updateHuman(&UpdateResult{
		From: "0.25.0", To: "0.26.0", Asset: "a.tar.gz",
		Migration: &MigrationResult{Skipped: "kein .gewerk-Projekt gefunden"},
	})
	if !strings.Contains(out, "in einem Projekt") {
		t.Fatalf("Ausgabe ohne Projekt:\n%s", out)
	}
}

func TestUpdateHumanWarntOhneGit(t *testing.T) {
	out := updateHuman(&UpdateResult{
		From: "0.25.0", To: "0.26.0", Asset: "a.tar.gz",
		Migration: &MigrationResult{Root: "/projekt", Written: true, Warning: "kein Git-Baum erkannt"},
	})
	if !strings.Contains(out, "Achtung") {
		t.Fatalf("Ausgabe:\n%s", out)
	}
}
