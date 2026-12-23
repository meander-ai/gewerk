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
