package desktop

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"

	"github.com/meander-ai/gewerk/internal/brand"
)

// Das Fenster ist der App-Mode des installierten Chromium (`--app=URL`):
// ein eigenes Fenster ohne Browser-Chrome, mit eigenem Taskleisteneintrag,
// ohne eine neue Abhängigkeit ins Projekt zu ziehen. Die Alternative wäre
// eine Webview-Bibliothek (Wails o.ä.) — ein eigener, größerer Eingriff,
// der später dieselbe Server-Schicht nutzen könnte wie diese Hülle hier.
//
// Das eigene user-data-dir ist Pflicht, keine Kür: Ohne es würde Chromium
// die URL als Tab in einem bereits laufenden Browser öffnen statt als
// eigenes Fenster, und die App wäre keine App mehr.
var browserKandidaten = []string{
	"chromium", "chromium-browser", "google-chrome", "google-chrome-stable",
}

// startBrowser ist die Naht für Tests: Sie ersetzen den Starter, statt ein
// echtes Fenster zu öffnen.
var startBrowser = func(url string) (*exec.Cmd, error) {
	bin := ""
	for _, kand := range browserKandidaten {
		if path, err := exec.LookPath(kand); err == nil {
			bin = path
			break
		}
	}
	if bin == "" {
		return nil, fmt.Errorf("kein chromium/chrome gefunden — die App-Oberfläche braucht einen installierten Browser im App-Mode; `gewerk ui` bleibt die Alternative im Browser-Tab")
	}
	profil, err := os.MkdirTemp("", brand.Dir+"-desktop-*")
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(bin,
		"--app="+url,
		"--user-data-dir="+profil,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-session-crashed-bubble",
		"--hide-crash-restore-bubble",
	)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("fenster starten: %w", err)
	}
	return cmd, nil
}

// NeutralisiereUmgebung räumt die beiden globalen Overrides ab, bevor die
// App Projekte parallel bedient (ADR 0036).
//
// GEWERK_ROOT hat in engine.FindRoot den härtesten Vorrang — geerbt aus der
// startenden Shell würde er JEDEN Projekt-Handler der Hülle auf dasselbe
// Verzeichnis lenken, und die Projektwahl wäre wirkungslos. GEWERK_WORKSPACE
// täte dasselbe für den Code-Ort der Gates (codeWorkspace). Innerhalb eines
// einzelnen Repo-Projekts sind beide Variablen richtig und bleiben es unter
// `gewerk ui`; in der App, die viele Projekte zugleich bedient, wäre je eine
// globale Antwort auf eine Frage, die jetzt pro Projekt gestellt wird.
// Die App löst beides selbst auf: Projekt über die Registry, Code über
// deren Workspace-Verknüpfung.
func NeutralisiereUmgebung() {
	os.Unsetenv(brand.EnvRoot)
	os.Unsetenv("GEWERK_WORKSPACE")
}

// Run startet Server und Fenster und kehrt zurück, wenn das Fenster
// geschlossen wird. Der Server läuft auf der Loopback-Schnittstelle mit
// freiem Port; die Adresse 127.0.0.1 ist die Grenze, kein Default: Die App
// ist lokal, und kein Board soll je auf einer öffentlichen Schnittstelle
// liegen. Endet das Fenster, wird der Server über die defers geschlossen.
func (a *App) Run() (string, error) {
	NeutralisiereUmgebung()
	ln, err := a.Listen()
	if err != nil {
		return "", err
	}
	defer ln.Close()
	url := fmt.Sprintf("http://%s/", ln.Addr())
	// Die Adresse gehört auf stderr, bevor das Fenster aufgeht: stdout
	// trägt Daten (§5.2), und wer lieber im Tab arbeitet als im Fenster,
	// braucht die URL schon während die App läuft, nicht erst danach.
	fmt.Fprintf(os.Stderr, "App läuft auf %s (Projekte: %sprojekte)\n", url, url)
	fmt.Fprintln(os.Stderr, "Beenden durch Schließen des Fensters oder Strg-C.")

	srv := &http.Server{Handler: a.Handler()}
	defer srv.Close()
	go func() { _ = srv.Serve(ln) }()

	cmd, err := startBrowser(url)
	if err != nil {
		return url, err
	}
	// Auf das Fenster warten. Ein Mensch, der lieber im Tab arbeitet,
	// kann die ausgegebene URL auch selbst öffnen.
	err = cmd.Wait()
	return url, err
}
