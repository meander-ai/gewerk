package adr

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Commit ist ein tatsächlich im Git-Log belegter Eingriff in eine ADR-Datei.
type Commit struct {
	Hash    string `json:"hash"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
}

// History ist der Änderungsverlauf einer ADR-Datei. Available ist false, wenn
// Git oder ein Repository nicht verfügbar ist; dann ist Note für die UI da.
type History struct {
	Available bool     `json:"available"`
	Entries   []Commit `json:"entries"`
	Note      string   `json:"note,omitempty"`
}

const commitMarker = "__GEWERK_ADR_COMMIT__"

// ReadHistory liest den Verlauf einer bereits geladenen ADR-Datei. Der Aufruf
// benutzt keinen Shell-String und keinen vom ADR-Inhalt beeinflussten Befehl.
// Eine fehlende Git-Installation ist kein Fehler der ADR-Ansicht.
func ReadHistory(root, path string) History {
	history := History{Entries: []Commit{}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	repo, err := gitOutput(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		history.Note = "Keine Git-Historie verfügbar: das Projekt ist kein Git-Repository oder Git fehlt."
		return history
	}
	repo = strings.TrimSpace(repo)
	absolute := filepath.Join(root, filepath.FromSlash(path))
	rel, err := filepath.Rel(repo, absolute)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		history.Note = "Die ADR-Datei liegt außerhalb des Git-Repositories."
		return history
	}
	rel = filepath.ToSlash(rel)
	out, err := gitOutput(ctx, root, "log", "--follow", "--format="+commitMarker+"%x09%H%x09%aI%x09%s", "--numstat", "--", rel)
	if err != nil {
		// Ein neu initialisiertes Repository hat noch keinen HEAD. Das ist
		// kein Lesefehler der ADR-Ansicht, sondern schlicht kein Commit.
		if _, headErr := gitOutput(ctx, root, "rev-parse", "--verify", "HEAD"); headErr != nil {
			history.Available = true
			return history
		}
		history.Note = "Die Git-Historie konnte nicht gelesen werden."
		return history
	}
	history.Available = true
	history.Entries = parseLog(out)
	return history
}

func gitOutput(ctx context.Context, root string, args ...string) (string, error) {
	all := append([]string{"-C", root}, args...)
	cmd := exec.CommandContext(ctx, "git", all...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// parseLog liest das Maschinenformat von git log --numstat. Numstat liefert
// pro Datei added, deleted und Pfad; die Zahlen des Commits werden summiert.
func parseLog(output string) []Commit {
	entries := []Commit{}
	var current *Commit
	flush := func() {
		if current != nil {
			entries = append(entries, *current)
			current = nil
		}
	}
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, commitMarker+"\t") {
			flush()
			parts := strings.SplitN(strings.TrimPrefix(line, commitMarker+"\t"), "\t", 3)
			if len(parts) != 3 {
				continue
			}
			current = &Commit{Hash: parts[0], Date: parts[1], Subject: parts[2]}
			continue
		}
		if current == nil || strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		added, errA := strconv.Atoi(parts[0])
		deleted, errD := strconv.Atoi(parts[1])
		if errA != nil || errD != nil {
			continue // binäre Datei: numstat meldet -, das ist kein Zahlenwert
		}
		current.Added += added
		current.Deleted += deleted
	}
	flush()
	return entries
}
