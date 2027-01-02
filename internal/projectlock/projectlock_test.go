package projectlock

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTryLoopIstProjektweitUndExklusiv(t *testing.T) {
	root := t.TempDir()
	unlock, err := TryLoop(root)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if _, err := TryLoop(root); !errors.Is(err, ErrBusy) {
		t.Fatalf("zweite Schleifen-Sperre nicht abgelehnt: %v", err)
	}
}

func TestSperrenSchreibenIgnoreEintraege(t *testing.T) {
	root := t.TempDir()
	// Repo-Szenario (ADR 0036): Die Ignore-Einträge setzt die Sperre nur,
	// wenn unter root ein Git-Repo liegt. Die Attrappe genügt der Prüfung.
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	unlock, err := LockState(root)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	raw, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{".gewerk/events/.state.lock", ".gewerk/sprints/.loop.lock"} {
		if !strings.Contains(string(raw), entry+"\n") {
			t.Errorf("Ignore-Eintrag %q fehlt:\n%s", entry, raw)
		}
	}
}

// TestSperrenOhneRepoSchreibenKeineGitignore ist der Gegenfall (ADR 0036):
// Das Sperren selbst muss ohne Repo funktionieren, nur die .gitignore
// entfällt. Eine Sperre, die an einer fehlenden Repo-Bindung scheiterte,
// würde zentrale Projekte unbenutzbar machen.
func TestSperrenOhneRepoSchreibenKeineGitignore(t *testing.T) {
	root := t.TempDir()
	unlock, err := LockState(root)
	if err != nil {
		t.Fatalf("sperren ohne repo: %v", err)
	}
	unlock()
	if _, err := os.Stat(filepath.Join(root, ".gitignore")); !os.IsNotExist(err) {
		t.Errorf(".gitignore ohne repo angelegt: %v", err)
	}
	// Die Sperrdatei selbst ist da und hat ihren Zweck erfüllt.
	if _, err := os.Stat(filepath.Join(root, ".gewerk", "events", ".state.lock")); err != nil {
		t.Errorf("sperrdatei fehlt: %v", err)
	}
}
