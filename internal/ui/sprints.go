package ui

// Sprints in der App (Task 6, R-G): die Startseite / zeigt den laufenden
// Sprint, sonst den zuletzt gestarteten mit seinem Ergebnis und dem Knopf
// „Sprint planen“; /sprint/ listet alle Sprints und legt einen an;
// /sprint/<name> zeigt die Sprint-Ansicht. Alle Seiten lesen über die
// Registry-Kommandos und schreiben ausschließlich über deren Routen.

import (
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/registry"
)

//go:embed sprints.html
var sprintsHTML string

//go:embed mobilecards.html
var mobilecardsHTML string

//go:embed sprintcards.html
var sprintcardsHTML string

//go:embed sprintheader.html
var sprintheaderHTML string

var sprintsTmpl = page("sprints", sprintsHTML+mobilecardsHTML+sprintcardsHTML+sprintheaderHTML)

// renderSprints rendert ein benanntes Template der Sprint-Seiten.
func renderSprints(w http.ResponseWriter, name string, d any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := sprintsTmpl.ExecuteTemplate(w, name, d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// sprintListData ist die Antwort der Liste /sprint/.
type sprintListData struct {
	chrome
	Sprints []sprintListEintrag
}

type sprintListEintrag struct {
	Name      string
	Open      bool
	Closed    bool
	Running   bool
	Done      int
	Tasks     int
	Cost      float64
	CostKnown bool
	Currency  string
	// Error setzt bei einer nicht lesbaren Sprint-Datei; dann zählen die
	// übrigen Felder nicht.
	Error string
}

// Badge ordnet den Listen-Status der Zeile dem geteilten Status-Partial zu.
// Die Reihenfolge entspricht der bisherigen Listenanzeige: Fehler, geschlossen,
// laufend, offen, sonst fertig. Der Fehlertext wandert als title an den Badge,
// damit er wie bisher direkt an der Statusangabe verfügbar bleibt.
func (e sprintListEintrag) Badge() statusBadge {
	switch {
	case e.Error != "":
		return statusBadge{Tone: "danger", Label: "kaputt", Title: e.Error}
	case e.Closed:
		return statusBadge{Tone: "neutral", Label: "geschlossen"}
	case e.Running:
		return statusBadge{Tone: "info", Label: "läuft"}
	case e.Open:
		return statusBadge{Tone: "neutral", Label: "offen"}
	default:
		return statusBadge{Tone: "success", Label: "fertig"}
	}
}

// sprintDetailData ist die Sprint-Ansicht (/sprint/<name> und die Startseite).
type sprintDetailData struct {
	chrome
	View   *registry.SprintView
	Rows   []sprintTaskRow
	Free   []freeTask
	Planen bool // Startseite: Knopf „Sprint planen“ darüber

	// Kennzahlen der Lauf- und Budgetansicht; sie werden aus derselben
	// Sprint-View wie die Zeilen abgeleitet und nicht separat aus dem Log gelesen.
	Done            int
	Runs            int
	Progress        int
	Waiting         int
	Deferred        int
	StartedRelative string
	RunningSince    string
	Kostenlimit     bool

	// MobileBadge speist das Status-Partial der mobilen Startkarte und
	// beschreibt denselben SprintView wie MobileMeta, ohne eine zweite
	// Projektion einzuführen.
	MobileBadge statusBadge
	MobileMeta  string

	// RunningBadge und BudgetBadge speisen die Status-Partials der Lauf-
	// und Budgetansicht inklusive ihrer produktiven Zusatzklassen.
	RunningBadge statusBadge
	BudgetBadge  statusBadge

	// SprintNameFeld speist das Feld-Partial der Planungsansicht.
	SprintNameFeld feldDaten
}

// sprintTaskRow ist eine Zeile der Sprint-Ansicht und speist das gemeinsame
// Partial sprintTask (sprints.html). Fachlicher Kanon ist die eingebettete
// registry.SprintTaskView; Symbol, Tone, Badge, Mode und Currency sind die
// darstellerischen Zusätze, die Produktion und Fixture-Generator gemeinsam
// setzen.
type sprintTaskRow struct {
	registry.SprintTaskView
	Symbol string `json:"symbol"`
	Tone   string `json:"tone"`
	// Badge speist das Status-Partial der Planungszeile; Tone bleibt für
	// die Laufansicht mit ihrer eigenen running-status-Klasse.
	Badge statusBadge `json:"badge"`
	// Mode ist die explizite darstellerische Variante des Partials:
	// "planning" für die Planung, "running" für Lauf und Budget. Leer
	// bedeutet die Legacy-Ansicht, die ihre eigenen Zeilen rendert und das
	// Partial nicht aufruft.
	Mode string `json:"mode"`
	// Currency ist die Währung der Sprint-View. Die Zeile trägt sie selbst,
	// damit das Partial ohne Zugriff auf die umgebende Seite rendert.
	Currency string `json:"currency"`
}

// KostenText ist die sichtbare Kostenanzeige der Zeile als explizite
// Modusvariante: Die Planung zeigt vier Nachkommastellen und „Kosten
// unbekannt“, Lauf und Budget zwei Nachkommastellen und „—“. Die Differenz
// ist eine vom Designreview am 2027-01-02 bestätigte Modusvariante und
// wird nicht still vereinheitlicht; sie ist in docs/design-system/coverage.md
// (#17–21) als entschieden geführt. Beide Formen bleiben je Modus
// visuelle Wahrheit.
func (r sprintTaskRow) KostenText() string {
	if !r.CostKnown {
		if r.Mode == "planning" {
			return "Kosten unbekannt"
		}
		return "—"
	}
	format := "%.2f"
	if r.Mode == "planning" {
		format = "%.4f"
	}
	text := fmt.Sprintf(format, r.Cost)
	if r.Currency != "" {
		text += " " + r.Currency
	}
	return text
}

// statusTone ordnet den fachlichen Status einem semantischen Farbton zu.
// Der Status selbst bleibt zusätzlich als Text in der Zeile stehen.
func statusTone(status string) string {
	switch status {
	case "fertig":
		return "success"
	case "läuft":
		return "info"
	case "wartet", "wartet auf Mensch":
		return "warning"
	case "zurückgestellt":
		return "danger"
	default:
		return "neutral"
	}
}

// mobileSprintStatus verdichtet denselben SprintView für die mobile Startkarte.
// Die Reihenfolge entspricht der Bestandsansicht: Lauf, Ergebnis, geschlossen,
// offen; erst danach gilt „alle Aufgaben sind fertig“.
func mobileSprintStatus(view *registry.SprintView, runs int) (status, tone, meta string) {
	status, tone, meta = "offen", "neutral", "offen"
	switch {
	case view.Running:
		status, tone, meta = "läuft", "info", "läuft"
	case view.Finished != "":
		status, tone = view.Reason, "neutral"
		if status == "" {
			status = "beendet"
		}
		if view.Reason == "fertig" {
			tone = "success"
		}
		if view.Reason == "kostenlimit" {
			status, tone = "Kostenlimit", "danger"
		}
		meta = "beendet: " + view.Reason
	case view.Closed:
		status, meta = "geschlossen", "geschlossen"
	case !view.Open:
		status, tone, meta = "fertig", "success", "alle Aufgaben sind fertig"
	}
	lauf := "Läufe"
	if runs == 1 {
		lauf = "Lauf"
	}
	meta += fmt.Sprintf(" · %d %s", runs, lauf)
	return status, tone, meta
}

type freeTask struct {
	ID    string
	Title string
	State string
}

// statusSymbole ordnet jedem Status das Zeichen der Sprint-Ansicht zu.
var statusSymbole = map[string]string{
	"fertig": "✓", "läuft": "⟳", "wartet": "⏸", "wartet auf Mensch": "⏸",
	"zurückgestellt": "✗", "bereit": "·",
}

// startseite ist GET / (R-G): läuft ein Sprint, steht dort seine Ansicht;
// sonst der zuletzt im Log gestartete mit seinem Ergebnis und dem Knopf
// „Sprint planen“; ohne Sprint ein Hinweis mit Verweis auf /sprint/.
func (s *Server) startseite(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, _, err := s.run("sprint.list", registry.Args{})
	if err != nil {
		s.startHint(w, r, err, "", false)
		return
	}
	list, ok := data.(*registry.SprintListView)
	if !ok {
		s.startHint(w, r, errNoCommand("unerwartete Antwort von sprint.list"), "", false)
		return
	}
	for i := range list.Sprints {
		if list.Sprints[i].Running {
			s.sprintDetail(w, r, list.Sprints[i].Name, false)
			return
		}
	}
	// Zuletzt gestartet heißt: höchste Position im Log (StartedIdx), nicht
	// der Zeitstempel — der kann bei zwei Starts gleich sein.
	var last *registry.SprintRow
	for i := range list.Sprints {
		row := &list.Sprints[i]
		if row.Started == "" {
			continue // nie gestartet
		}
		if last == nil || row.StartedIdx > last.StartedIdx {
			last = row
		}
	}
	if last == nil {
		// Kaputte Sprint-Dateien nicht hinter dem Hinweis „nie gestartet"
		// verschweigen — der Fehler wäre sonst auf der Startseite verloren.
		for i := range list.Sprints {
			if list.Sprints[i].Error != "" {
				s.startHint(w, r, errors.New("Sprint "+list.Sprints[i].Name+
					" ist nicht lesbar: "+list.Sprints[i].Error), "", false)
				return
			}
		}
		hinweis := "Noch kein Sprint angelegt."
		if len(list.Sprints) > 0 {
			hinweis = "Es gibt Sprints, aber keiner wurde gestartet."
		}
		s.startHint(w, r, nil, hinweis, len(list.Sprints) == 0)
		return
	}
	s.sprintDetail(w, r, last.Name, true)
}

// sprintStartData ist die Antwort der Startseite / ohne Sprint-Detail
// (Leer-Zustand oder Hinweis): der Pilot-Header (sprintStartHeader) und die
// empty-card (sprintStartEmpty) lesen nur .Hinweis; der Nicht-Pilot-Zweig
// rendert den Hinweis mit dem Link „Sprint planen“.
type sprintStartData struct {
	chrome
	Hinweis string
}

// startHint rendert den Fall ohne Start: einen Fehler (über .Err) oder den
// Hinweistext, der zwischen „keine Sprints“ und „nie gestartet“ unterscheidet.
// pilot wird ausschließlich bei einer leeren Sprintliste gesetzt.
func (s *Server) startHint(w http.ResponseWriter, r *http.Request, err error, hinweis string, pilot bool) {
	d := sprintStartData{chrome: s.chrome(r, "sprint", true), Hinweis: hinweis}
	d.Pilot = err == nil && pilot
	if err != nil {
		d.Err = err.Error()
	}
	renderSprints(w, "start", d)
}

// sprints ist GET /sprint und /sprint/<name>.
func (s *Server) sprints(w http.ResponseWriter, r *http.Request) {
	name := strings.Trim(strings.TrimPrefix(r.URL.Path, "/sprint"), "/")
	if name == "" {
		s.sprintListe(w, r)
		return
	}
	s.sprintDetail(w, r, name, false)
}

// sprintListe ist GET /sprint/: alle Sprints und das Anlege-Formular.
// Die Liste trägt seit der Design-System-Überarbeitung den Pilot-Scope
// (Penpot "04 Seiten" → "Sprint-Liste · Desktop"); der mobile Scope bleibt
// bewusst aus (TestMobileScopeNurStartUndBoard), die schmale Ansicht kommt
// aus den responsiven Pilot-Regeln.
func (s *Server) sprintListe(w http.ResponseWriter, r *http.Request) {
	d := sprintListData{chrome: s.chrome(r, "sprint", true), Sprints: []sprintListEintrag{}}
	d.Pilot = true
	data, _, err := s.run("sprint.list", registry.Args{})
	if err != nil {
		d.Err = err.Error()
		renderSprints(w, "liste", d)
		return
	}
	list, ok := data.(*registry.SprintListView)
	if !ok {
		d.Err = "unerwartete Antwort von sprint.list"
		renderSprints(w, "liste", d)
		return
	}
	for _, row := range list.Sprints {
		eintrag := sprintListEintrag{Name: row.Name, Open: row.Open, Closed: row.Closed,
			Running: row.Running, Done: row.Done, Tasks: row.Tasks, Error: row.Error}
		if row.Error == "" {
			// Die Kosten kommen aus der Detailansicht des Sprints.
			if show, _, err := s.run("sprint.show", registry.Args{"name": row.Name}); err == nil {
				if v, ok := show.(*registry.SprintView); ok {
					eintrag.Cost, eintrag.CostKnown, eintrag.Currency = v.Cost, v.CostKnown, v.Currency
				}
			}
		}
		d.Sprints = append(d.Sprints, eintrag)
	}
	renderSprints(w, "liste", d)
}

// sprintDetail ist GET /sprint/<name>; mit planen=true (Startseite) steht der
// Knopf „Sprint planen“ darüber.
func (s *Server) sprintDetail(w http.ResponseWriter, r *http.Request, name string, planen bool) {
	d := sprintDetailData{chrome: s.chrome(r, "sprint", true), Planen: planen,
		Rows: []sprintTaskRow{}, Free: []freeTask{}}
	if r.URL.Path == "/" {
		s.enableMobile(&d.chrome, "start")
	}
	data, _, err := s.run("sprint.show", registry.Args{"name": name})
	if err != nil {
		d.Err = err.Error()
		renderSprints(w, "detail", d)
		return
	}
	view, ok := data.(*registry.SprintView)
	if !ok {
		d.Err = "unerwartete Antwort von sprint.show"
		renderSprints(w, "detail", d)
		return
	}
	d.View = view
	d.SprintNameFeld = feldDaten{ID: "sprint-name", Label: "Name", Value: view.Name,
		Help: "Kennung der Sprint-Datei; das Umbenennen bleibt der CLI vorbehalten.", Readonly: true}
	// Die Penpot-Screens gelten nur für direkt geöffnete Detailseiten. Ein
	// Budget-Abschluss bleibt auch dann sichtbar, wenn alle Aufgaben inzwischen
	// im Endzustand stehen. ?planen=1 öffnet trotz gespeichertem Abschlussgrund
	// gezielt das Formular; ein laufender Sprint hat immer Vorrang.
	budgetState := !view.Running && !view.Closed && view.Finished != "" && view.Reason == "kostenlimit"
	direct := r.URL.Path != "/"
	d.Pilot = direct && (view.Open || view.Running || budgetState)
	d.Kostenlimit = d.Pilot && budgetState && r.URL.Query().Get("planen") != "1"
	// Der Modus der Zeilen folgt dem Zweig, den die Detailansicht rendert:
	// Lauf und Budget teilen sich die running-Variante, die Planung die
	// planning-Variante; ohne Pilot-Scope bleibt die Legacy-Ansicht mit
	// ihren eigenen Zeilen (Mode leer, Partial ungenutzt).
	rowMode := ""
	if d.Pilot {
		rowMode = "planning"
		if view.Running || d.Kostenlimit {
			rowMode = "running"
		}
	}
	for _, t := range view.Tasks {
		tone := statusTone(t.Status)
		d.Rows = append(d.Rows, sprintTaskRow{SprintTaskView: t,
			Symbol: statusSymbole[t.Status], Tone: tone,
			Badge: statusBadge{Tone: tone, Label: t.Status},
			Mode:  rowMode, Currency: view.Currency})
		d.Runs += t.Runs
		switch t.Status {
		case "fertig":
			d.Done++
		case "wartet", "wartet auf Mensch":
			d.Waiting++
		case "zurückgestellt":
			d.Deferred++
		}
	}
	status, tone, meta := mobileSprintStatus(view, d.Runs)
	d.MobileBadge = statusBadge{Tone: tone, Label: status}
	d.MobileMeta = meta
	if len(d.Rows) > 0 {
		d.Progress = d.Done * 100 / len(d.Rows)
	}
	if view.Started != "" {
		now := s.Now
		if now == nil {
			now = time.Now
		}
		d.StartedRelative = relativZeit(view.Started, now())
		d.RunningSince = strings.TrimPrefix(d.StartedRelative, "vor ")
	}
	// Die Lauf- und Budgetansicht tragen ihre Zusatzklassen am selben
	// Status-Partial; der Lauf-Text entsteht hier in Go statt zuvor im
	// Template, damit das Partial eine reine Datenannahme bleibt.
	d.RunningBadge = statusBadge{Tone: "info", Class: "running-state", Label: "läuft"}
	if view.Started != "" {
		d.RunningBadge.Label = "läuft seit " + d.RunningSince
	}
	d.BudgetBadge = statusBadge{Tone: "danger", Class: "budget-status", Label: "Kostenlimit"}
	// Freie Aufgaben werden nur für die tatsächliche Planung gelesen, nicht
	// für die Budget-Anzeige. Ein geschlossener Sprint nimmt keine Hinzufügungen an.
	if view.Open && !view.Running && !d.Kostenlimit {
		free, err := s.freeTasks(name, view)
		if err != nil {
			d.Err = err.Error()
			renderSprints(w, "detail", d)
			return
		}
		d.Free = free
	}
	renderSprints(w, "detail", d)
}

// freeTasks list die Aufgaben, die in den Sprint hinzugefügt werden können:
// nicht im Endzustand, nicht in diesem und nicht in einem anderen offenen
// Sprint.
func (s *Server) freeTasks(name string, view *registry.SprintView) ([]freeTask, error) {
	data, ctx, err := s.run("board.show", registry.Args{})
	if err != nil {
		return nil, err
	}
	board, ok := data.(*registry.BoardView)
	if !ok {
		return nil, errNoCommand("unerwartete Antwort von board.show")
	}
	end := ctx.Project.Config.Board.End
	excluded := map[string]bool{}
	for _, t := range view.Tasks {
		excluded[t.Task] = true // schon in diesem Sprint
	}
	listData, _, err := s.run("sprint.list", registry.Args{})
	if err != nil {
		return nil, err
	}
	list, ok := listData.(*registry.SprintListView)
	if !ok {
		return nil, errNoCommand("unerwartete Antwort von sprint.list")
	}
	for _, row := range list.Sprints {
		if row.Name == name {
			continue
		}
		if row.Error != "" {
			// Wie `sprint add`: Eine nicht lesbare fremde Sprint-Datei lässt
			// sich nicht auf Mitgliedschaft prüfen, also ist Planen nicht
			// sicher möglich.
			return nil, errors.New("Sprint " + row.Name + " ist nicht lesbar: " + row.Error)
		}
		if !row.Open {
			continue
		}
		show, _, err := s.run("sprint.show", registry.Args{"name": row.Name})
		if err != nil {
			return nil, err
		}
		v, ok := show.(*registry.SprintView)
		if !ok {
			return nil, errNoCommand("unerwartete Antwort von sprint.show")
		}
		for _, t := range v.Tasks {
			excluded[t.Task] = true
		}
	}
	var free []freeTask
	consider := func(ts []*projection.Task) {
		for _, t := range ts {
			if t.State == end || excluded[t.ID] {
				continue
			}
			free = append(free, freeTask{ID: t.ID, Title: t.Title, State: t.State})
		}
	}
	for _, col := range board.Columns {
		consider(col.Tasks)
	}
	for _, stranded := range board.Stranded {
		consider(stranded.Tasks)
	}
	return free, nil
}
