package engine

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

const (
	// ContextFileName ist der Name, unter dem ein Markdown-Lauf seinen
	// gerenderten Kontext festhält.
	ContextFileName = "prompt.md"
	// MessagesFileName ist der Name der deterministischen JSON-Datei eines
	// Laufs mit context_format=messages (ADR 0033).
	MessagesFileName = "messages.json"
	// TranscriptFileName ist der Name des Verlaufs, den der Runner schreibt.
	TranscriptFileName = "transcript.jsonl"
	// RunnerStderrFileName ist der Name der Datei, in der ExecuteRun die
	// stderr-Ausgabe des Runner-Prozesses ablegt, damit Adapter-Meldungen
	// (etwa Ablehnungsgründe des advance-check) nachprüfbar bleiben.
	RunnerStderrFileName = "runner.stderr"
)

// runIDPattern beschreibt, was eine Lauf-Kennung sein darf. Sie wird zum
// Verzeichnisnamen; jede Kennung, die nicht Hex ist, könnte aus .gewerk/runs/
// herausführen.
var runIDPattern = regexp.MustCompile("^[0-9a-f]{1,64}$")

// RunDir nennt das Verzeichnis eines Laufs: <root>/.gewerk/runs/<run>.
func RunDir(root, run string) (string, error) {
	if !runIDPattern.MatchString(run) {
		return "", &Error{Code: CodeInternal, Message: "ungültige Lauf-Kennung: " + run}
	}
	return filepath.Join(root, ".gewerk", "runs", run), nil
}

// ensureRunsDir legt .gewerk/runs/ an. Legt es das Verzeichnis dabei neu an,
// schreibt es eine .gitignore mit "*": Verläufe gehören standardmäßig nicht
// in Git. Wer sie dort haben will, löscht die Datei — und weil sie nur beim
// Anlegen des Verzeichnisses entsteht, bleibt sie dann gelöscht.
func ensureRunsDir(root string) error {
	dir := filepath.Join(root, ".gewerk", "runs")
	if _, err := os.Stat(dir); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*\n"), 0o644)
}
