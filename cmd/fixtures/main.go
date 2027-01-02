// Command fixtures erzeugt die Storybook-Fixtures aus den geteilten
// Go-Templates neu (internal/ui/components.html, chrome.html, kontext.html,
// sprints.html; Fixture-Daten in internal/ui/fixtures.go).
//
// Aufruf im Repo-Root: go run ./cmd/fixtures [zielverzeichnis]
// Standard ist storybook/src/generated. Die erzeugten Dateien werden
// committed, damit Storybook ohne Go baut; der Go-Test in internal/ui
// meldet, wenn sie veraltet sind.
package main

import (
	"fmt"
	"os"

	"github.com/meander-ai/gewerk/internal/ui"
)

func main() {
	dir := "storybook/src/generated"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := ui.WriteFixtures(dir); err != nil {
		fmt.Fprintln(os.Stderr, "fixtures: "+err.Error())
		os.Exit(1)
	}
	fmt.Println("fixtures: " + dir + " neu erzeugt")
}
