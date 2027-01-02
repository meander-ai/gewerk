// Package projectlock stellt die beiden Sperren bereit, die Projektzustand
// und Sprint-Schleifen koordinieren. Die Dateien bleiben liegen; flock gibt
// sie mit dem Prozess frei.
package projectlock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/meander-ai/gewerk/internal/brand"
)

// ErrBusy bedeutet, dass eine nicht blockierende Sperre bereits vergeben ist.
var ErrBusy = errors.New("sperre bereits vergeben")

var gitignoreMu sync.Mutex

// LockState sperrt den Projektzustand kurz und blockierend. Sie serialisiert
// Moves, Membership-Änderungen, Defer und Close, ohne einen laufenden Agenten
// zu blockieren, der selbst einen Move benötigt.
func LockState(root string) (func(), error) {
	return lock(root, filepath.Join(root, brand.Dir, "events", ".state.lock"), false)
}

// TryLoop sperrt die projektweite Sprint-Schleife nicht blockierend.
func TryLoop(root string) (func(), error) {
	return lock(root, filepath.Join(root, brand.Dir, "sprints", ".loop.lock"), true)
}

func lock(root, path string, nonblocking bool) (func(), error) {
	// Wie scaffold.Init (ADR 0036): Die Ignore-Einträge beschreiben das
	// Versionieren. Ein zentrales Projekt ohne Repo bekommt keine
	// .gitignore — sie läge wirkungslos herum und suggerierte eine
	// Repo-Bindung, die nicht besteht. Die Sperre selbst funktioniert
	// ohne Git unverändert über flock.
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		if err := ensureGitignore(root); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("sperrverzeichnis anlegen: %w", err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("sperre öffnen: %w", err)
	}
	operation := syscall.LOCK_EX
	if nonblocking {
		operation |= syscall.LOCK_NB
	}
	if err := syscall.Flock(int(f.Fd()), operation); err != nil {
		f.Close()
		if nonblocking && errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, fmt.Errorf("sperre %s: %w", path, err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
		})
	}, nil
}

// ensureGitignore hält auch bei bestehenden Projekten die flüchtigen
// Sperrdateien aus Git. Sprint-JSON und Event-Log bleiben versioniert.
func ensureGitignore(root string) error {
	gitignoreMu.Lock()
	defer gitignoreMu.Unlock()
	path := filepath.Join(root, ".gitignore")
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	entries := []string{
		brand.Dir + "/events/.state.lock",
		brand.Dir + "/sprints/.loop.lock",
		brand.Dir + "/sprints/*.lock",
		brand.Dir + "/sprints/*.stop",
		brand.Dir + "/sprints/*.log",
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		seen[strings.TrimSpace(line)] = true
	}
	body := string(raw)
	for _, entry := range entries {
		if seen[entry] {
			continue
		}
		if body != "" && !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
		body += entry + "\n"
	}
	if body == string(raw) {
		return nil
	}
	return os.WriteFile(path, []byte(body), 0o644)
}
