package ui

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
)

// mainInhalt schneidet den Inhalt von main#inhalt heraus (vom <main>-Tag bis
// </main>). Die Sprint-Templates rendern ihre Knöpfe und Skripte dort hinein;
// der Wächter soll genau diesen Bereich prüfen, nicht das Chrome außerhalb.
func mainInhalt(t *testing.T, html string) string {
	t.Helper()
	i := strings.Index(html, "<main")
	if i < 0 {
		t.Fatal("kein <main>")
	}
	j := strings.Index(html[i:], "</main>")
	if j < 0 {
		t.Fatal("kein </main>")
	}
	return html[i : i+j]
}

// legacyStartTeil schneidet ab dem legacy-start-Umschlag heraus. Auf der
// Startseite stehen darin die bewusst nicht migrierten Legacy-Inline-Handler.
func legacyStartTeil(t *testing.T, html string) string {
	t.Helper()
	i := strings.Index(html, `<div class="legacy-start">`)
	if i < 0 {
		t.Fatal("kein legacy-start")
	}
	return html[i:]
}

// sprintBootstrap sind die Struktur-Marker des Modul-Bootstraps aus
// sprints.html: genau ein gemeinsames ES-Modul unter /static/, gebunden über
// Event-Delegation am document plus Kompatibilitäts-Installation für die
// Legacy-Inline-Handler.
var sprintBootstrap = []string{
	`<script type="module">`,
	`import { bindSprintActions, installSprintAktionCompat } from "/static/sprint-actions.mjs"`,
	`bindSprintActions(document)`,
	`installSprintAktionCompat()`,
}

// TestSprintAktionsScopeWaechter ist der eindeutige Scope-Wächter des
// Cleanup-PRs: In den als Pilot beziehungsweise Design-System-Mobile
// klassifizierten Pfaden darf kein inline onclick mehr stehen — die Aktionen
// tragen data-sprint-action und hängen am gemeinsamen Modul
// (static/sprint-actions.mjs). Die out-of-scope Legacy-Stellen behalten ihre
// inline onclick="aktion(...)"-Form unverändert; ihr globales aktion kommt
// über installSprintAktionCompat aus demselben Modul (keine zweite Logik).
// Die onsubmit-Formularhandler (anlegen/hinzufügen/werte) sind nicht Teil
// dieses Wäschers und bleiben unangetastet.
func TestSprintAktionsScopeWaechter(t *testing.T) {
	// Kein t.Parallel: server(t) setzt über t.Setenv die Projektwurzel.

	// Planung, Lauf und Budget sind die drei Pilot-Zweige der Detailseite;
	// sie rendern exklusiv (kein Legacy-Zweig daneben).
	t.Run("Pilot-Planung ohne inline onclick", func(t *testing.T) {
		s, _ := server(t)
		for _, call := range []struct {
			route string
			body  map[string]any
		}{
			{Route("sprint.create"), map[string]any{"name": "s1"}},
			{Route("task.create"), map[string]any{"task": "1", "title": "Erste"}},
			{Route("sprint.add"), map[string]any{"name": "s1", "task": "1"}},
		} {
			if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
				t.Fatalf("%s: %+v", call.route, env.Error)
			}
		}
		html := seite(t, s, "/sprint/s1")
		inhalt := mainInhalt(t, html)
		if strings.Contains(inhalt, "onclick=") {
			t.Errorf("Pilot-Planung enthält inline onclick: %s", inhalt)
		}
		for _, want := range []string{
			`data-sprint-action="start"`, `data-sprint-action="close"`, `data-sprint-action="remove"`,
		} {
			if !strings.Contains(inhalt, want) {
				t.Errorf("Pilot-Planung: fehlt %q", want)
			}
		}
		for _, want := range sprintBootstrap {
			if !strings.Contains(inhalt, want) {
				t.Errorf("Pilot-Planung: Bootstrap-Marker fehlt %q", want)
			}
		}
		if strings.Contains(inhalt, "async function aktion") {
			t.Error("Pilot-Planung: alte Inline-Aktionslogik ist noch vorhanden")
		}
	})

	t.Run("Pilot-Lauf ohne inline onclick", func(t *testing.T) {
		s, root := server(t)
		for _, call := range []struct {
			route string
			body  map[string]any
		}{
			{Route("sprint.create"), map[string]any{"name": "s1"}},
			{Route("task.create"), map[string]any{"task": "1", "title": "Erste"}},
			{Route("sprint.add"), map[string]any{"name": "s1", "task": "1"}},
		} {
			if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
				t.Fatalf("%s: %+v", call.route, env.Error)
			}
		}
		sprintLock(t, root, "s1")
		html := seite(t, s, "/sprint/s1")
		inhalt := mainInhalt(t, html)
		if !strings.Contains(inhalt, "SPRINT / LÄUFT") {
			t.Fatalf("Lauf-Zweig rendert nicht: %s", inhalt)
		}
		if strings.Contains(inhalt, "onclick=") {
			t.Errorf("Pilot-Lauf enthält inline onclick: %s", inhalt)
		}
		for _, want := range []string{`data-sprint-action="stop"`, `data-sprint-action="close"`} {
			if !strings.Contains(inhalt, want) {
				t.Errorf("Pilot-Lauf: fehlt %q", want)
			}
		}
	})

	t.Run("Pilot-Budget ohne inline onclick", func(t *testing.T) {
		s, _ := mobileBudgetServer(t)
		html := seite(t, s, "/sprint/s1")
		inhalt := mainInhalt(t, html)
		if !strings.Contains(inhalt, "SPRINT / UNTERBROCHEN") {
			t.Fatalf("Budget-Zweig rendert nicht: %s", inhalt)
		}
		if strings.Contains(inhalt, "onclick=") {
			t.Errorf("Pilot-Budget enthält inline onclick: %s", inhalt)
		}
		if !strings.Contains(inhalt, `data-sprint-action="close"`) {
			t.Errorf("Pilot-Budget: data-sprint-action=close fehlt")
		}
	})

	t.Run("Mobile-Startkarte ohne inline onclick, Legacy daneben unverändert", func(t *testing.T) {
		s, root := server(t)
		for _, call := range []struct {
			route string
			body  map[string]any
		}{
			{Route("sprint.create"), map[string]any{"name": "s1"}},
			{Route("task.create"), map[string]any{"task": "1", "title": "Erste"}},
			{Route("sprint.add"), map[string]any{"name": "s1", "task": "1"}},
		} {
			if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
				t.Fatalf("%s: %+v", call.route, env.Error)
			}
		}
		// Die Startseite zeigt nur gestartete oder laufende Sprints; das
		// Started-Ereignis ohne Lock macht den Sprint dort sichtbar, aber
		// nicht laufend (Running folgt dem Lock, vgl. TestMobileStartOpenUndLaufend).
		p, err := engine.Open(root, time.Now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Events.Append(event.TypeSprintStarted, nil,
			[]event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}); err != nil {
			t.Fatal(err)
		}
		// Die Startseite rendert bewusst beides: die Design-System-Mobile-
		// Karte (in Scope) und den Legacy-Zweig (out of scope) in
		// div.legacy-start. Genau diese Vermischung darf der Wächter nicht
		// verwischen.
		html := seite(t, s, "/")
		mobil := mobileTeil(t, html, "start")
		if strings.Contains(mobil, "onclick=") {
			t.Errorf("Mobile-Startkarte enthält inline onclick: %s", mobil)
		}
		if !strings.Contains(mobil, `data-sprint-action="start"`) {
			t.Errorf("Mobile-Startkarte: data-sprint-action=start fehlt: %s", mobil)
		}
		legacy := legacyStartTeil(t, html)
		for _, want := range []string{
			`onclick="aktion('start')"`, `onclick="aktion('close')"`, `onclick="aktion('remove'`,
		} {
			if !strings.Contains(legacy, want) {
				t.Errorf("Legacy-Zweig der Startseite verliert seine Inline-Handler %q", want)
			}
		}
		if strings.Contains(legacy, "data-sprint-action=") {
			t.Errorf("Legacy-Zweig wurde still mit migriert: %s", legacy)
		}
		// Der Bootstrap steht auf beiden Zweigen gemeinsam: Er installiert
		// das globale aktion für die Legacy-Handler aus demselben Modul.
		for _, want := range sprintBootstrap {
			if !strings.Contains(html, want) {
				t.Errorf("Startseite: Bootstrap-Marker fehlt %q", want)
			}
		}
	})

	t.Run("Legacy-Detail bleibt unmigriert, Bootstrap installiert Kompatibilität", func(t *testing.T) {
		s, _ := server(t)
		for _, call := range []struct {
			route string
			body  map[string]any
		}{
			{Route("sprint.create"), map[string]any{"name": "s1"}},
			{Route("task.create"), map[string]any{"task": "1", "title": "Erste"}},
			{Route("sprint.add"), map[string]any{"name": "s1", "task": "1"}},
			{Route("sprint.close"), map[string]any{"name": "s1"}},
		} {
			if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
				t.Fatalf("%s: %+v", call.route, env.Error)
			}
		}
		// Ein geschlossener Sprint ist auf der Direktseite nicht Pilot:
		// der Legacy-Zweig rendert und darf keine data-sprint-action
		// tragen; das globale aktion kommt weiterhin über den Bootstrap.
		html := seite(t, s, "/sprint/s1")
		if strings.Contains(html, `<body class="pilot"`) {
			t.Fatalf("geschlossener Sprint unerwartet im Pilot-Scope")
		}
		inhalt := mainInhalt(t, html)
		if strings.Contains(inhalt, "data-sprint-action=") {
			t.Errorf("Legacy-Detail wurde still mit migriert: %s", inhalt)
		}
		for _, want := range sprintBootstrap {
			if !strings.Contains(inhalt, want) {
				t.Errorf("Legacy-Detail: Bootstrap-Marker fehlt %q", want)
			}
		}
		if strings.Contains(inhalt, "async function aktion") {
			t.Error("Legacy-Detail: alte Inline-Aktionslogik ist noch vorhanden")
		}
	})
}
