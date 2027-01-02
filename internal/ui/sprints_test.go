package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/registry"
)

func TestStatusToneDesignSystem(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		status string
		tone   string
	}{
		{status: "bereit", tone: "neutral"},
		{status: "läuft", tone: "info"},
		{status: "fertig", tone: "success"},
		{status: "wartet", tone: "warning"},
		{status: "wartet auf Mensch", tone: "warning"},
		{status: "zurückgestellt", tone: "danger"},
	} {
		t.Run(test.status, func(t *testing.T) {
			t.Parallel()
			if got := statusTone(test.status); got != test.tone {
				t.Fatalf("statusTone(%q) = %q, erwartet %q", test.status, got, test.tone)
			}
		})
	}
}

func TestKostenlimitStatusDesignSystem(t *testing.T) {
	t.Parallel()
	status, tone, _ := mobileSprintStatus(&registry.SprintView{
		Finished: "zeit",
		Reason:   "kostenlimit",
	}, 1)
	if status != "Kostenlimit" || tone != "danger" {
		t.Fatalf("Kostenlimit = %q/%q, erwartet Kostenlimit/danger", status, tone)
	}
}

// TestSprintTaskKostenTextModusvarianten pinnt die sichtbare Kostendifferenz
// als explizite Modusvariante: Planung %.4f und „Kosten unbekannt“, Lauf und
// Budget %.2f und „—“. Die Differenz ist eine vom Designreview am 2027-01-02
// bestätigte Modusvariante (Coverage #17–21) und wird nicht still
// vereinheitlicht.
func TestSprintTaskKostenTextModusvarianten(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		mode     string
		known    bool
		cost     float64
		currency string
		want     string
	}{
		{mode: "planning", known: true, cost: 1.25, currency: "USD", want: "1.2500 USD"},
		{mode: "planning", known: true, cost: 2.5, currency: "", want: "2.5000"},
		{mode: "planning", known: false, cost: 0, currency: "USD", want: "Kosten unbekannt"},
		{mode: "running", known: true, cost: 1.25, currency: "USD", want: "1.25 USD"},
		{mode: "running", known: true, cost: 2.5, currency: "", want: "2.50"},
		{mode: "running", known: false, cost: 0, currency: "", want: "—"},
	} {
		row := sprintTaskRow{SprintTaskView: registry.SprintTaskView{
			Cost: tc.cost, CostKnown: tc.known,
		}, Mode: tc.mode, Currency: tc.currency}
		if got := row.KostenText(); got != tc.want {
			t.Errorf("KostenText(%s, known=%v, %.2f, %q) = %q, erwartet %q",
				tc.mode, tc.known, tc.cost, tc.currency, got, tc.want)
		}
	}
}

// TestSprintTaskPartialModusvertrag prüft das gemeinsame Partial sprintTask
// direkt: beide Modi tragen dieselben fachlichen Daten aus
// registry.SprintTaskView, unterscheiden sich aber in den dokumentierten
// darstellerischen Varianten (Klassen, Statusform, Aktionen, Kostenformat).
func TestSprintTaskPartialModusvertrag(t *testing.T) {
	t.Parallel()
	tmpl := fixtureTemplates()
	rendern := func(row sprintTaskRow) string {
		t.Helper()
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, "sprintTask", row); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	zeile := func(mode, status string) sprintTaskRow {
		tone := statusTone(status)
		return sprintTaskRow{SprintTaskView: registry.SprintTaskView{
			Task: "7", Title: "Siebte", State: "backlog", Status: status,
			Runs: 2, Cost: 1.25, CostKnown: true,
		}, Symbol: statusSymbole[status], Tone: tone,
			Badge: statusBadge{Tone: tone, Label: status}, Mode: mode, Currency: "USD"}
	}

	// Gemeinsamer fachlicher Kern in beiden Modi.
	for _, mode := range []string{"planning", "running"} {
		html := rendern(zeile(mode, "bereit"))
		for _, want := range []string{
			`id="aufgabe-7"`, `data-task="7"`,
			`class="task-id" href="/aufgabe/7">#7</a>`,
			`href="/aufgabe/7">Siebte</a>`,
			`<span class="task-state">backlog</span>`,
			`<span class="task-runs">2 Läufe</span>`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: gemeinsamer Kern vermissst %q", mode, want)
			}
		}
	}

	// Planungsvariante: Status-Partial, Entfernen, %.4f.
	planung := rendern(zeile("planning", "bereit"))
	for _, want := range []string{
		`class="planning-task"`, `class="status-badge neutral"`, `class="task-remove"`,
		`data-sprint-action="remove"`, `<span class="task-cost">1.2500 USD</span>`,
	} {
		if !strings.Contains(planung, want) {
			t.Errorf("Planung: fehlt %q", want)
		}
	}
	for _, nein := range []string{`class="running-task"`, "running-status", `data-sprint-action="retry"`, "onclick="} {
		if strings.Contains(planung, nein) {
			t.Errorf("Planung: unzulässiges Laufelement %q", nein)
		}
	}

	// Laufvariante: eigene running-status-Klasse, kein Entfernen, %.2f.
	lauf := rendern(zeile("running", "bereit"))
	for _, want := range []string{
		`class="running-task"`, `class="running-status neutral"`,
		`<span class="task-cost">1.25 USD</span>`,
	} {
		if !strings.Contains(lauf, want) {
			t.Errorf("Lauf: fehlt %q", want)
		}
	}
	for _, nein := range []string{`class="planning-task"`, "status-badge", "task-remove", `data-sprint-action="remove"`, `data-sprint-action="retry"`, "onclick="} {
		if strings.Contains(lauf, nein) {
			t.Errorf("Lauf: unzulässiges Planungselement %q", nein)
		}
	}

	// „Erneut versuchen“ steht in beiden Modi nur bei „zurückgestellt“;
	// „Entfernen“ bleibt der Planung vorbehalten (die Registry lehnt das
	// Entfernen während eines Laufs ab).
	for _, mode := range []string{"planning", "running"} {
		html := rendern(zeile(mode, "zurückgestellt"))
		if !strings.Contains(html, `data-sprint-action="retry"`) || !strings.Contains(html, "Erneut versuchen") {
			t.Errorf("%s: Retry bei zurückgestellt fehlt", mode)
		}
	}
	if html := rendern(zeile("planning", "zurückgestellt")); !strings.Contains(html, "task-remove") {
		t.Error("Planung: Entfernen bei zurückgestellt fehlt")
	}
	if html := rendern(zeile("running", "zurückgestellt")); strings.Contains(html, "task-remove") {
		t.Error("Lauf: Entfernen darf nicht erscheinen")
	}

	// Ein ungültiger Modus rendert nichts — der Vertrag kennt nur die zwei
	// benannten Varianten.
	if html := rendern(zeile("kaputt", "bereit")); html != "" {
		t.Errorf("ungültiger Modus rendert %q statt leerer Ausgabe", html)
	}
}

// TestSprintListeBadgeDesignSystem pinnt die Statusabbildung der Sprint-Liste
// auf das geteilte Status-Partial: Reihenfolge und Töne entsprechen der
// bisherigen Listenanzeige (Fehler, geschlossen, laufend, offen, fertig),
// der Fehlertext wandert als title an den Badge.
func TestSprintListeBadgeDesignSystem(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		eintr sprintListEintrag
		tone  string
		label string
		title string
	}{
		{name: "kaputt", eintr: sprintListEintrag{Error: "kaputte Datei", Running: true},
			tone: "danger", label: "kaputt", title: "kaputte Datei"},
		{name: "geschlossen", eintr: sprintListEintrag{Closed: true, Running: true},
			tone: "neutral", label: "geschlossen"},
		{name: "laeuft", eintr: sprintListEintrag{Running: true, Open: true},
			tone: "info", label: "läuft"},
		{name: "offen", eintr: sprintListEintrag{Open: true},
			tone: "neutral", label: "offen"},
		{name: "fertig", eintr: sprintListEintrag{},
			tone: "success", label: "fertig"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			badge := test.eintr.Badge()
			if badge.Tone != test.tone || badge.Label != test.label || badge.Title != test.title {
				t.Fatalf("Badge() = %+v, erwartet Ton %q Label %q Title %q",
					badge, test.tone, test.label, test.title)
			}
		})
	}
}
