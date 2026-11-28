// Package worktree isoliert schreibende Läufe in einem eigenen Git-Worktree.
//
// HANDOVER.md §4.9: "Sobald zwei Läufe schreiben, brauchen sie Isolation.
// `isolation: worktree({...})` pro Rolle, Default ist `readonly()`."
//
// Und im selben Absatz die Warnung, die den Zuschnitt bestimmt:
//
//	Worktrees kosten Plattenplatz, Setup-Zeit (Dependency-Install pro
//	Worktree) und Debugging-Aufwand — nicht in den Kern legen, sondern als
//	Eigenschaft der Ausführungsschicht.
//
// Deshalb weiß hier niemand etwas über Aufgaben, Rollen oder Gates. Das Paket
// legt ein Verzeichnis an und räumt es nicht auf — das Zurückführen ist laut
// §4.9 ausdrücklich nicht Agentensache.
package worktree

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/proc"
)

// Timeout begrenzt die Git-Aufrufe. Ein Worktree anzulegen dauert Sekunden;
// hängt es länger, stimmt etwas nicht.
const Timeout = 2 * time.Minute

// Spec beschreibt einen anzulegenden Worktree.
type Spec struct {
	// Root ist das echte Projektverzeichnis.
	Root string
	// Path ist der Ort des Worktrees, relativ zu Root oder absolut.
	Path string
	// Branch ist der anzulegende Zweig.
	Branch string
	// Base ist der Ausgangspunkt. Leer heißt HEAD.
	Base string
}

// Result beschreibt einen angelegten Worktree.
type Result struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
	// Created sagt, ob er in diesem Lauf entstanden ist oder schon da war.
	Created bool `json:"created"`
}

// Ensure legt den Worktree an, falls er fehlt.
//
// Ein vorhandener wird wiederverwendet, nicht ersetzt: er trägt die Arbeit
// früherer Läufe derselben Aufgabe, und die wegzuwerfen wäre das Gegenteil
// von Isolation.
func Ensure(s Spec) (*Result, error) {
	if err := requireGit(s.Root); err != nil {
		return nil, err
	}
	path := s.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.Root, path)
	}
	res := &Result{Path: path, Branch: s.Branch}

	if st, err := os.Stat(filepath.Join(path, ".git")); err == nil && !st.IsDir() || err == nil {
		// Vorhanden — Git legt in einem Worktree eine Datei `.git` an,
		// kein Verzeichnis. Beides gilt als vorhanden.
		return res, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("worktree-verzeichnis anlegen: %w", err)
	}

	base := s.Base
	if strings.TrimSpace(base) == "" {
		base = "HEAD"
	}
	args := fmt.Sprintf("git worktree add -b %s %s %s",
		shellQuote(s.Branch), shellQuote(path), shellQuote(base))
	out, err := proc.Run(proc.Call{Name: "git worktree add", Command: args, Dir: s.Root, Timeout: Timeout})
	if err != nil {
		return nil, err
	}
	if !out.OK() {
		// Der Zweig kann schon bestehen, etwa aus einem früheren Lauf.
		retry := fmt.Sprintf("git worktree add %s %s", shellQuote(path), shellQuote(s.Branch))
		out2, err2 := proc.Run(proc.Call{Name: "git worktree add", Command: retry, Dir: s.Root, Timeout: Timeout})
		if err2 != nil {
			return nil, err2
		}
		if !out2.OK() {
			return nil, fmt.Errorf("worktree %s anlegen: %s", path, out.Tail(10))
		}
	}
	res.Created = true
	return res, nil
}

// requireGit stellt fest, ob überhaupt ein Repository vorliegt.
func requireGit(root string) error {
	out, err := proc.Run(proc.Call{
		Name: "git rev-parse", Command: "git rev-parse --git-dir",
		Dir: root, Timeout: Timeout,
	})
	if err != nil {
		return fmt.Errorf("git nicht aufrufbar: %w", err)
	}
	if !out.OK() {
		return fmt.Errorf("%s ist kein Git-Repository — Worktree-Isolation braucht eines", root)
	}
	return nil
}

// Expand setzt ${id} in Pfad und Zweigname ein, wie §4.6 es schreibt.
func Expand(pattern, id string) string {
	return strings.ReplaceAll(pattern, "${id}", id)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
