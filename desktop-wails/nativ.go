package main

// Die nativen Dialoge der App (ADR 0036): „Code verknüpfen“ in der
// Projekt-Übersicht öffnet den Verzeichnis-Dialog des Systems und trägt
// die Auswahl als Workspace des Projekts ein.
//
// Bewusst als HTTP-Endpunkt unter /nativ/ statt als Wails-JS-Binding: Die
// Oberfläche läuft über den localhost-Server (siehe main.go), und dort
// gibt es keine wails://-Bindings. Der Endpunkt lebt im selben Prozess
// wie das Fenster und benutzt dessen context — der Dialog öffnet sich
// nativ über dem Fenster, egal dass der Auslöser ein fetch war. So
// bleibt die Oberfläche normales Web (ein fetch, ein reload) und das
// Hauptmodul bleibt frei von Wails-Abhängigkeiten: Diese Datei gehört
// allein zum Modul desktop-wails.
//
// Der Request bleibt während des modalen Dialogs offen. Das ist
// beabsichtigt: Die Antwort trägt die Auswahl zurück an die Seite, die
// darauf neu lädt. Ein Abbruch des Dialogs ist kein Fehler, sondern eine
// eigene Antwort — der Benutzer hat nichts entschieden.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/meander-ai/gewerk/internal/workspace"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// nativeAPI hält den Fenster-Kontext, der erst in OnStartup existiert.
// Bis dahin antwortet der Endpunkt mit 503 statt in einen nil-Kontext zu
// laufen; in der Praxis ist der Kontext lange vor dem ersten Klick da.
type nativeAPI struct {
	home string

	mu  sync.Mutex
	ctx context.Context
}

func (n *nativeAPI) setContext(ctx context.Context) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.ctx = ctx
}

func (n *nativeAPI) getContext() context.Context {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.ctx
}

// dialogAntwort ist die Antwort des Workspace-Dialogs an die Übersicht.
type dialogAntwort struct {
	OK         bool   `json:"ok"`
	Abgebrochen bool  `json:"abgebrochen,omitempty"`
	Projekt    string `json:"projekt,omitempty"`
	Workspace  string `json:"workspace,omitempty"`
	Fehler     string `json:"fehler,omitempty"`
}

// workspaceDialog öffnet den nativen Verzeichnis-Dialog und verknüpft die
// Auswahl mit dem genannten Projekt. Ein leerer Pfad heißt Abbruch.
func (n *nativeAPI) workspaceDialog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		fmt.Fprint(w, `{"fehler":"nur POST"}`)
		return
	}
	name := r.URL.Query().Get("projekt")
	if name == "" {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"fehler":"projekt fehlt"}`)
		return
	}
	ctx := n.getContext()
	if ctx == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, `{"fehler":"fenster noch nicht bereit"}`)
		return
	}

	pfad, err := runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{
		Title: "Code-Repo für Projekt „" + name + "“ wählen",
	})
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(dialogAntwort{Fehler: err.Error()})
		return
	}
	if pfad == "" {
		json.NewEncoder(w).Encode(dialogAntwort{Abgebrochen: true, Projekt: name})
		return
	}
	entry, err := workspace.SetWorkspace(n.home, name, pfad)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(dialogAntwort{Fehler: err.Error(), Projekt: name})
		return
	}
	json.NewEncoder(w).Encode(dialogAntwort{OK: true, Projekt: name, Workspace: entry.Workspace})
}
