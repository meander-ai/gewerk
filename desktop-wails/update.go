package main

// Der Update-Endpunkt der nativen App (ADR 0029, erweitert um die App):
// „Update suchen…“ in der Projekt-Übersicht ruft ihn per fetch. Er prüft das
// neueste Release, fragt über einen nativen Dialog, installiert die neue
// Binary und startet die App neu.
//
// Bewusst wie /nativ/workspace-dialog als HTTP-Endpunkt unter /nativ/ statt
// als Wails-JS-Binding (siehe nativ.go): die Oberfläche läuft über den
// localhost-Server, der Endpunkt lebt im selben Prozess wie das Fenster und
// benutzt dessen context. Die Orchestrierung (prüfen, laden, verifizieren,
// ersetzen) steht in internal/update und ist dort gegen einen faux Release
// getestet; diese Datei hält nur Dialoge und Neustart.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/meander-ai/gewerk/internal/update"
	"github.com/meander-ai/gewerk/internal/version"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// desktopBinary ist Asset- und Binary-Name der nativen App am Release.
const desktopBinary = "gewerk-desktop"

// updateAntwort ist die Antwort des Update-Endpunkts an die Übersicht.
type updateAntwort struct {
	OK          bool   `json:"ok"`
	Aktuell     bool   `json:"aktuell,omitempty"`
	Version     string `json:"version,omitempty"`
	Neu         string `json:"neu,omitempty"`
	Abgebrochen bool   `json:"abgebrochen,omitempty"`
	Neustart    bool   `json:"neustart,omitempty"`
	Fehler      string `json:"fehler,omitempty"`
}

// update prüft das neueste Release, fragt native nach und installiert.
func (n *nativeAPI) update(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		fmt.Fprint(w, `{"fehler":"nur POST"}`)
		return
	}
	ctx := n.getContext()
	if ctx == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, `{"fehler":"fenster noch nicht bereit"}`)
		return
	}
	antwort := func(a updateAntwort) { _ = json.NewEncoder(w).Encode(a) }

	pruefung, err := update.Check(update.BaseURL(), version.Number, desktopBinary)
	if err != nil {
		antwort(updateAntwort{Fehler: err.Error()})
		return
	}
	if pruefung.UpToDate {
		antwort(updateAntwort{OK: true, Aktuell: true, Version: pruefung.From})
		return
	}
	// Der modale Dialog hält den Request offen — wie beim Workspace-Dialog
	// beabsichtigt: die Antwort trägt die Entscheidung zurück an die Seite.
	wahl, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type:  runtime.QuestionDialog,
		Title: "Update verfügbar",
		Message: fmt.Sprintf("Version %s liegt bereit (installiert: %s).\nJetzt installieren? Die App startet danach neu.",
			pruefung.To, pruefung.From),
		Buttons:       []string{"Installieren", "Später"},
		DefaultButton: "Installieren",
		CancelButton:  "Später",
	})
	if err != nil {
		antwort(updateAntwort{Fehler: err.Error()})
		return
	}
	if wahl != "Installieren" {
		antwort(updateAntwort{Abgebrochen: true})
		return
	}
	exe, err := os.Executable()
	if err != nil {
		antwort(updateAntwort{Fehler: "eigener Pfad nicht ermittelbar: " + err.Error()})
		return
	}
	installiert, err := update.Install(update.BaseURL(), version.Number, desktopBinary, exe)
	if err != nil {
		antwort(updateAntwort{Fehler: err.Error()})
		return
	}
	// Der Ersatz ist atomar gelandet; der laufende Prozess trägt noch den
	// alten Code. Nach der Antwort startet die neue Binary, dann beendet
	// sich der alte Prozess — die kurze Verzögerung lässt die Antwort raus.
	antwort(updateAntwort{OK: true, Neu: installiert.To, Neustart: true})
	go func() {
		time.Sleep(500 * time.Millisecond)
		if err := exec.Command(exe).Start(); err != nil {
			fmt.Fprintln(os.Stderr, "neustart:", err)
		}
		runtime.Quit(ctx)
	}()
}
