package registry

// Das Kommando `desktop` startet die Standalone-App (ADR 0036).
//
// Wie `ui` ist der eigentliche Starter ein Haken statt eines Imports: Die
// Registry darf ihre Oberflächen nicht kennen, sonst hinge sie an ihnen
// (§2, Invariante 3). Eingehängt wird beim Programmstart in der cli, die
// ohnehin beides kennt. NeedsProject ist false — die App ist gerade der
// Einstieg, bevor ein Projekt geladen ist; sie liest die zentrale Ablage
// selbst über workspace.Home.

import (
	"fmt"
	"time"

	"github.com/meander-ai/gewerk/internal/workspace"
)

// DesktopView ist die Antwort von `desktop`. Sie kommt erst, wenn das
// Fenster geschlossen wird.
type DesktopView struct {
	URL string `json:"url"`
}

// DesktopServer startet die App und kehrt zurück, wenn sie endet.
type DesktopServer func(home string, now func() time.Time) (string, error)

var serveDesktop DesktopServer

// SetDesktopServer hinterlegt die Umsetzung.
func SetDesktopServer(f DesktopServer) {
	if f != nil {
		serveDesktop = f
	}
}

func init() {
	commands = append(commands, Command{
		Name:         "desktop",
		Summary:      "öffnet die Standalone-App: Projekt-Übersicht und Boards in einem eigenen Fenster",
		NeedsProject: false,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			if serveDesktop == nil {
				return nil, fmt.Errorf("dieses Programm hat keine Desktop-Oberfläche eingebaut")
			}
			home, err := workspace.Home()
			if err != nil {
				return nil, err
			}
			url, err := serveDesktop(home, c.Now)
			view := &DesktopView{URL: url}
			if err != nil {
				return view, err
			}
			return view, nil
		},
		Human: func(v any) string {
			return fmt.Sprintf("App beendet. Zuletzt unter %s\n", v.(*DesktopView).URL)
		},
	})
}
