// Package registry definiert die Kommandos einmal als Daten.
//
// HANDOVER.md §5.1: "Kommandos werden einmal als Daten definiert; daraus
// generiert werden: CLI-Parser, MCP-Tool-Schema, HTTP-Routen der UI,
// Referenzdoku. Parität zwischen UI und CLI ist damit eine Eigenschaft, kein
// Versprechen."
//
// Deshalb steht das hier ab dem ersten Kommando und nicht erst, wenn es die
// zweite Oberfläche gibt: ein von Hand geschriebener Argumentparser wäre
// später eine Neuschreibung, und §2, Invariante 3 ("Nur die CLI schreibt
// Zustand. UI und MCP sind Clients derselben Command-Registry") wäre nicht
// mehr erzwingbar.
package registry

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/task"
)

// ArgType benennt die Art eines Arguments. Die Typen sind bedeutungstragend:
// aus ihnen entstehen später Vervollständigung, MCP-Schema und Validierung.
type ArgType string

const (
	TypeStr      ArgType = "str"
	TypeTaskRef  ArgType = "taskRef"
	TypeStateRef ArgType = "stateRef"
	// TypeFlag ist ein Schalter ohne Wert.
	TypeFlag ArgType = "flag"
)

// Arg beschreibt ein Argument.
//
// Aus Required leitet sich die Aufrufform ab: erforderliche Argumente sind
// positionell in Deklarationsreihenfolge, optionale sind Flags. Das ist eine
// Regel über den Daten, keine Sonderbehandlung pro Kommando.
type Arg struct {
	Name     string
	Type     ArgType
	Required bool
	// Positional erlaubt ein optionales Argument zusätzlich zur Flag-Form
	// positionell zu füllen (in Deklarationsreihenfolge, siehe Slots).
	// Pflichtargumente sind immer positionell. So bleibt etwa
	// `gewerk run 104 dev-senior` gelten, während `gewerk run 104` den
	// Default wirken lässt (etwa den assignee der Aufgabe).
	Positional bool
	Desc       string
}

// Args sind die aufgelösten Argumente eines Aufrufs.
type Args map[string]string

// Str liest ein Argument.
func (a Args) Str(name string) string { return a[name] }

// Flag liest einen Schalter.
func (a Args) Flag(name string) bool { return a[name] == "true" }

// Ctx ist die Umgebung eines Kommandoaufrufs.
type Ctx struct {
	Root    string
	Project *engine.Project
	Actor   engine.Actor
	Now     func() time.Time
}

// Command ist ein Kommando.
type Command struct {
	Name    string
	Summary string
	Args    []Arg

	// AgentVisible steuert, ob das Kommando Agenten angeboten wird.
	// §5.2: "6–8 Verben für Agenten, nicht vierzig. `agentVisible` ist ernst
	// gemeint; Trefferquote fällt mit der Größe der Werkzeugoberfläche."
	AgentVisible bool

	// NeedsProject sagt, ob vor dem Aufruf ein Projekt geladen werden muss.
	NeedsProject bool

	// NeedsStdin markiert Kommandos, die einen Datenstrom lesen. Über HTTP
	// gibt es den nicht; die UI weist sie ab, statt sie ins Leere laufen zu
	// lassen.
	NeedsStdin bool

	// CLIOnly markiert Kommandos, die bewusst nicht über HTTP ausgeführt
	// werden dürfen. Ihre Route bleibt zur Registry-Parität bestehen, dispatch
	// weist sie aber ab, bevor der Effekt läuft.
	CLIOnly bool

	Effect func(*Ctx, Args) (any, error)

	// Human rendert das Ergebnis für Menschen. §5.2: stdout = Daten,
	// stderr = für Menschen; mit --json entfällt dieser Pfad.
	Human func(any) string
}

// Positional liefert die positionellen Argumente in Reihenfolge.
func (c Command) Positional() []Arg {
	var out []Arg
	for _, a := range c.Args {
		if a.Required {
			out = append(out, a)
		}
	}
	return out
}

// Slots liefert die Argumente, die positionell gefüllt werden können:
// Pflichtargumente und optionale mit Positional, in Deklarationsreihenfolge.
// Im Unterschied zu Positional() sind das auch optionale — bind füllt sie,
// verlangt sie aber nicht (nur Required wird auf fehlende Angaben geprüft).
func (c Command) Slots() []Arg {
	var out []Arg
	for _, a := range c.Args {
		if a.Required || a.Positional {
			out = append(out, a)
		}
	}
	return out
}

// Flags liefert die optionalen Argumente, nach Namen sortiert — Go
// randomisiert Map-Iteration, und die Hilfeausgabe soll stabil sein.
func (c Command) Flags() []Arg {
	var out []Arg
	for _, a := range c.Args {
		// Positionsfähige optionale Argumente erscheinen in der Usage als
		// [<name>], nicht noch einmal als Flag.
		if !a.Required && !a.Positional {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Usage beschreibt die Aufrufform, etwa "gewerk task move <task> <to>".
func (c Command) Usage() string {
	var b strings.Builder
	b.WriteString(brand.Name + " " + strings.ReplaceAll(c.Name, ".", " "))
	for _, a := range c.Slots() {
		if a.Required {
			b.WriteString(" <" + a.Name + ">")
		} else {
			b.WriteString(" [<" + a.Name + ">]")
		}
	}
	for _, a := range c.Flags() {
		if a.Type == TypeFlag {
			b.WriteString(" [--" + a.Name + "]")
			continue
		}
		b.WriteString(" [--" + a.Name + " " + string(a.Type) + "]")
	}
	return b.String()
}

// commands ist die Registry. Reihenfolge egal — Lookup und Hilfe sortieren.
// Weitere Kommandos registrieren sich in init()-Funktionen ihrer Datei
// (judge.go, sprint.go, sprintloop.go, sprintstart.go) an diese Liste an.
var commands = []Command{
	{
		Name:         "init",
		Summary:      "legt " + brand.Dir + "/ im aktuellen Verzeichnis an",
		NeedsProject: false,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return scaffold.Init(c.Root)
		},
		Human: func(v any) string {
			r := v.(*scaffold.Result)
			var b strings.Builder
			fmt.Fprintf(&b, "%s eingerichtet in %s\n", brand.Name, r.Root)
			for _, f := range r.Created {
				fmt.Fprintf(&b, "  angelegt   %s\n", f)
			}
			for _, f := range r.Skipped {
				fmt.Fprintf(&b, "  behalten   %s\n", f)
			}
			return b.String()
		},
	},
	{
		Name:    "task.create",
		Summary: "legt eine Aufgabe an",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe, etwa 104"},
			{Name: "title", Type: TypeStr, Required: true, Desc: "Titel in einer Zeile"},
		},
		NeedsProject: true,
		// §4.8: die Beschreibung schreibt ein Mensch beim Anlegen.
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.Create(a.Str("task"), a.Str("title"), c.Actor)
		},
		Human: func(v any) string {
			t := v.(*task.Task)
			return fmt.Sprintf("angelegt  %s  %q  in %s\n          %s\n", t.ID, t.Title, t.State, t.Path)
		},
	},
	{
		Name:    "task.move",
		Summary: "bewegt eine Aufgabe in eine genannte Spalte (für Menschen)",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe"},
			{Name: "to", Type: TypeStateRef, Required: true, Desc: "Zielspalte"},
			{Name: "note", Type: TypeStr, Desc: "Begründung, landet im Event-Log"},
		},
		NeedsProject: true,
		// Für Agenten ist `task advance` an diese Stelle getreten. Ein Ziel zu
		// nennen heißt zu entscheiden, wohin die Arbeit geht; §5.2 gibt dem
		// Agenten aber eine Arbeitsanweisung und keine Auswahl. Wer die
		// Entscheidung trotzdem an eine Rolle geben will, trägt `task.move`
		// in ihre `commands` ein — `agentVisible` regelt das Angebot, nicht
		// das Recht.
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.Move(a.Str("task"), a.Str("to"), a.Str("note"), c.Actor)
		},
		Human: moveHuman,
	},
	{
		Name:    "task.advance",
		Summary: "meldet eine Aufgabe als fertig; über das Ziel entscheiden Router und Gates",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe"},
			{Name: "note", Type: TypeStr, Desc: "Begründung, landet im Event-Log"},
		},
		NeedsProject: true,
		// §5.2: "Der Agent bekommt eine Arbeitsanweisung, keine Auswahl."
		// Genau das ist der Unterschied zu `task move` — hier nennt er kein
		// Ziel, er sagt nur, dass er fertig ist.
		AgentVisible: true,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.Advance(a.Str("task"), a.Str("note"), c.Actor)
		},
		Human: moveHuman,
	},
	{
		Name:    "task.edit",
		Summary: "ändert Titel, assignee oder einen Abschnitt der Prosa",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe"},
			{Name: "section", Type: TypeStr, Desc: "Abschnitt, etwa Beschreibung"},
			{Name: "text", Type: TypeStr, Desc: "neuer Inhalt des Abschnitts"},
			{Name: "title", Type: TypeStr, Desc: "neuer Titel"},
			{Name: "assignee", Type: TypeStr, Desc: "Default-Rolle der Aufgabe; leer entfernt den assignee"},
		},
		NeedsProject: true,
		// §4.8: die Beschreibung schreibt ein Mensch. Ein Agent, der sich
		// seine eigene Aufgabenstellung umschreiben darf, prüft am Ende sich
		// selbst.
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			_, setTitle := a["title"]
			_, setSection := a["section"]
			_, setAssignee := a["assignee"]
			return c.Project.EditTask(a.Str("task"), a.Str("title"),
				a.Str("section"), a.Str("text"), a.Str("assignee"), setTitle, setSection, setAssignee)
		},
		Human: taskEditHuman,
	},
	{
		Name:    "task.import",
		Summary: "legt fremde Frontmatter-Felder unter `meta:`, damit die Dateien laden",
		Args: []Arg{
			{Name: "write", Type: TypeFlag, Desc: "die Felder wirklich verschieben"},
		},
		// Ohne Projekt wie `migrate`: eine Datei mit Feldern auf oberster
		// Ebene lädt nicht, und dieses Kommando ist genau das, was man dann
		// aufruft.
		NeedsProject: false,
		// Welche Felder dem Nutzer gehören, entscheidet der Nutzer.
		AgentVisible: false,
		Effect:       doImport,
		Human:        importHuman,
	},
	{
		Name:    "task.rename",
		Summary: "benennt Dateien so, dass die Zustandsmaschine sie über ihre Kennung findet",
		Args: []Arg{
			{Name: "write", Type: TypeFlag, Desc: "die Dateien wirklich umbenennen"},
		},
		NeedsProject: false,
		// Wie die Dateien eines Projekts heißen, entscheidet der Mensch.
		AgentVisible: false,
		Effect:       doRename,
		Human:        renameHuman,
	},
	{
		Name:    "task.adopt",
		Summary: "nimmt vorhandene Task-Dateien ins Log auf, ohne sie anzufassen",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Desc: "eine einzelne Aufgabe; ohne Angabe alle, die im Log fehlen"},
			{Name: "write", Type: TypeFlag, Desc: "die Ereignisse wirklich schreiben"},
		},
		NeedsProject: true,
		// Ein Agent, der eine Datei ins Log heben dürfte, könnte sich eine
		// Aufgabe in jeder Spalte erfinden — mit `state: done` in der Datei
		// auch hinter jedem Gate. §4.8: Läufe und Karten gehören dem
		// Menschen.
		AgentVisible: false,
		Effect:       doAdopt,
		Human:        adoptHuman,
	},
	{
		Name:    "task.show",
		Summary: "zeigt eine Aufgabe mit ihrem projizierten Zustand",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe"},
		},
		NeedsProject: true,
		AgentVisible: true,
		Effect: func(c *Ctx, a Args) (any, error) {
			return showTask(c, a.Str("task"))
		},
		Human: func(v any) string {
			s := v.(*TaskView)
			var b strings.Builder
			fmt.Fprintf(&b, "%s  %s\n", s.ID, s.Title)
			fmt.Fprintf(&b, "  zustand      %s   (aus dem Event-Log)\n", s.State)
			if s.CachedState != s.State {
				fmt.Fprintf(&b, "  frontmatter  %s   ABWEICHUNG — das Log gilt\n", s.CachedState)
			}
			fmt.Fprintf(&b, "  übergänge    %d\n", s.Moves)
			if s.Assignee != "" {
				fmt.Fprintf(&b, "  assignee     %s   (Default — explizite Rolle geht vor)\n", s.Assignee)
			}
			fmt.Fprintf(&b, "  weiter nach  %s\n", strings.Join(s.AllowedNext, ", "))
			if s.Stranded {
				fmt.Fprintf(&b, "  gestrandet   %q steht nicht mehr in board.states\n", s.State)
				fmt.Fprintf(&b, "               `%s board add %s` holt die Spalte zurück,\n", brand.Name, s.State)
				fmt.Fprintf(&b, "               `%s board remove %s --to <spalte>` räumt sie ab\n", brand.Name, s.State)
			}
			if f := s.Fanout; f != nil {
				fmt.Fprintf(&b, "  perspektiven %d von %d", f.Have, f.Total)
				if len(f.Open) > 0 {
					fmt.Fprintf(&b, "  (offen: %s)", strings.Join(f.Open, ", "))
				}
				b.WriteByte('\n')
			}
			if s.Path != "" {
				fmt.Fprintf(&b, "  datei        %s\n", s.Path)
			}
			return b.String()
		},
	},
	{
		Name:    "task.history",
		Summary: "zeigt die Zeitleiste einer Aufgabe: Anlage, Züge, Läufe, Gates, Ablehnungen",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return taskHistory(c, a.Str("task"))
		},
		Human: historyHuman,
	},
	{
		Name:         "problems",
		Summary:      "listet, was ein Mensch ansehen sollte: gescheiterte Läufe, abgelehnte Gates und Käfig-Zugriffe, Modellabweichungen, Drift",
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return problems(c)
		},
		Human: problemsHuman,
	},
	{
		Name:    "run.list",
		Summary: "listet die Läufe, jüngster zuerst, mit Status und benutzten Modellen",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Desc: "nur Läufe dieser Aufgabe"},
			{Name: "role", Type: TypeStr, Desc: "nur Läufe dieser Rolle"},
			{Name: "failed", Type: TypeFlag, Desc: "nur gescheiterte Läufe"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return runList(c, a)
		},
		Human: runListHuman,
	},
	{
		Name:    "run.show",
		Summary: "zeigt einen Lauf: Modell, Kosten, Kontext, Verlauf und Ablehnungen",
		Args: []Arg{
			{Name: "run", Type: TypeStr, Required: true, Desc: "Kennung des Laufs"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return runShow(c, a.Str("run"))
		},
		Human: runShowHuman,
	},
	{
		Name:    "context",
		Summary: "rendert den Kontext einer Aufgabe für eine Rolle",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe"},
			{Name: "role", Type: TypeStr, Positional: true, Desc: "Rolle, für die gerendert wird; ohne Angabe gilt der assignee der Aufgabe"},
			{Name: "explain", Type: TypeFlag, Desc: "statt des Kontexts zeigen, welche Regel was entschieden hat"},
			{Name: "format", Type: TypeStr, Desc: "Serialisierung des Kontexts: markdown (Standard) oder messages (ADR 0032)"},
		},
		NeedsProject: true,
		// §5.2 lässt Agenten eine Arbeitsanweisung bekommen, keine Auswahl.
		// `context` rendert genau diese Anweisung — aber der Einstieg dafür
		// ist `next` (M3), das den Kontext gleich mitliefert. Bis dahin ist
		// dies ein Werkzeug für Menschen und für den Runner.
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return showContext(c, a)
		},
		Human: contextHuman,
	},
	{
		Name:    "next",
		Summary: "gibt genau eine Aufgabe samt Kontext für eine Rolle",
		Args: []Arg{
			{Name: "role", Type: TypeStr, Positional: true, Desc: "Rolle, für die gesucht wird; ohne Angabe die nächste Aufgabe mit assignee (nur für Menschen)"},
		},
		NeedsProject: true,
		// §5.2: das Einstiegskommando für Agenten.
		AgentVisible: true,
		Effect: func(c *Ctx, a Args) (any, error) {
			return showNext(c, a)
		},
		Human: nextHuman,
	},
	{
		Name:    "run",
		Summary: "führt einen Lauf für eine Aufgabe und Rolle aus",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe"},
			{Name: "role", Type: TypeStr, Positional: true, Desc: "Rolle, unter der gelaufen wird; ohne Angabe gilt der assignee der Aufgabe"},
		},
		NeedsProject: true,
		// Läufe löst ein Mensch aus (§4.8: kein Orchestrator). Ein Agent, der
		// Läufe starten dürfte, wäre einer.
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return doRun(c, a)
		},
		Human: runHuman,
	},
	{
		Name:    "usage",
		Summary: "wandelt den Ereignisstrom eines Agenten in einen Nutzungsbericht",
		Args: []Arg{
			{Name: "from", Type: TypeStr, Required: true, Desc: "Format des Stroms, etwa `pi`"},
			{Name: "task", Type: TypeTaskRef, Desc: "Aufgabe, der die Aufrufe zugerechnet werden"},
			{Name: "transcript", Type: TypeStr, Desc: "schreibt den Verlauf dorthin"},
		},
		NeedsProject: false,
		NeedsStdin:   true,
		AgentVisible: false,
		Effect:       doUsage,
		// Die Textform ist hier der nackte Bericht: Adapter-Skripte leiten
		// ihn unverändert weiter und sollen keinen Envelope auspacken müssen.
		Human: usageHuman,
	},
	{
		Name:    "pricing.learn",
		Summary: "rechnet Preissätze aus den gemeldeten Beträgen zurück",
		Args: []Arg{
			{Name: "write", Type: TypeFlag, Desc: "die widerspruchsfreien Sätze in die Tabelle übernehmen"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect:       doPricingLearn,
		Human:        learnHuman,
	},
	{
		Name:    "pricing.update",
		Summary: "ergänzt fehlende Preisstaffeln und aktualisiert das Preisschema; --write schreibt",
		Args: []Arg{
			{Name: "write", Type: TypeFlag, Desc: "fehlende Staffeln und das Schema schreiben; alte Dateien bleiben als .alt liegen"},
		},
		NeedsProject: true,
		// Die Preistabelle gehört dem Projekt. Ein Lauf darf sie nicht still
		// verändern, auch nicht über ein vermeintlich hilfsbereites Update.
		AgentVisible: false,
		Effect:       doPricingUpdate,
		Human:        pricingUpdateHuman,
	},
	{
		Name:    "migrate",
		Summary: "führt Task-Dateien und Config auf die aktuelle Schemaversion",
		Args: []Arg{
			{Name: "write", Type: TypeFlag, Desc: "die Dateien wirklich nachführen"},
		},
		// Ohne Projekt: `config.Load` lehnt unbekannte Felder ab und würde
		// eine Config älterer Form abweisen, bevor ein Schritt sie anfassen
		// könnte — das Kommando wäre genau dann unbenutzbar, wenn es
		// gebraucht wird. Es sucht die Wurzel selbst.
		NeedsProject: false,
		AgentVisible: false,
		Effect:       doMigrate,
		Human:        migrateHuman,
	},
	{
		Name:    "reconcile",
		Summary: "prüft Frontmatter gegen das Log; mit --write saugt es Hand-Änderungen auf",
		Args: []Arg{
			{Name: "write", Type: TypeFlag, Desc: "die Abweichung ins Log schreiben und die Dateien nachziehen"},
			{Name: "move", Type: TypeFlag, Desc: "einen Handedit zuerst als Zug durch die Gates versuchen; geht er nicht durch, folgt die Datei dem Log. Schreibt."},
		},
		NeedsProject: true,
		// §6 handelt von Hand-Änderungen an Dateien. Ein Agent, der sie
		// aufsaugen dürfte, bekäme damit einen Weg, seinen eigenen Zug am
		// Prozess vorbei zu beglaubigen.
		AgentVisible: false,
		Effect:       doReconcile,
		Human:        reconcileHuman,
	},
	{
		Name:    "runners.update",
		Summary: "vergleicht die Runner-Dateien mit der ausgelieferten Fassung; --write übernimmt sie",
		Args: []Arg{
			{Name: "write", Type: TypeFlag, Desc: "die ausgelieferte Fassung schreiben; eine abweichende bleibt als <name>.alt liegen"},
		},
		NeedsProject: true,
		// Der Adapter bestimmt, unter welchem Käfig ein Agent läuft. Ein
		// Agent, der ihn tauschen dürfte, tauschte seinen Käfig.
		AgentVisible: false,
		Effect:       doRunnersUpdate,
		Human:        runnersHuman,
	},
	{
		Name:         "workflow",
		Summary:      "zeigt den Graphen: Kanten, Gates, Router, Routing-Tabelle",
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return showWorkflow(c)
		},
		Human: workflowHuman,
	},
	{
		Name:    "transition.set",
		Summary: "legt eine Kante an oder ersetzt sie — mit Gates, assign, fanout",
		Args: []Arg{
			{Name: "from", Type: TypeStateRef, Required: true, Desc: "Ausgangsspalte"},
			{Name: "to", Type: TypeStateRef, Required: true, Desc: "Zielspalte"},
			{Name: "spec", Type: TypeStr, Desc: "die Kante als JSON, ohne from und to"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.SetTransition(a.Str("from"), a.Str("to"), a.Str("spec"))
		},
		Human: edgeChangeHuman,
	},
	{
		Name:    "transition.remove",
		Summary: "entfernt eine Kante, ohne sie zu überbrücken",
		Args: []Arg{
			{Name: "from", Type: TypeStateRef, Required: true, Desc: "Ausgangsspalte"},
			{Name: "to", Type: TypeStateRef, Required: true, Desc: "Zielspalte"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.RemoveTransition(a.Str("from"), a.Str("to"))
		},
		Human: edgeChangeHuman,
	},
	{
		Name:    "gate.set",
		Summary: "setzt ein Gate an einer Kante",
		Args: []Arg{
			{Name: "from", Type: TypeStateRef, Required: true, Desc: "Ausgangsspalte"},
			{Name: "to", Type: TypeStateRef, Required: true, Desc: "Zielspalte"},
			{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Gates; darüber wird es adressiert"},
			{Name: "spec", Type: TypeStr, Desc: `{"type": "cmd", "run": "go test ./..."}`},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.SetGate(a.Str("from"), a.Str("to"), a.Str("name"), a.Str("spec"))
		},
		Human: edgeChangeHuman,
	},
	{
		Name:    "gate.remove",
		Summary: "nimmt ein Gate von einer Kante",
		Args: []Arg{
			{Name: "from", Type: TypeStateRef, Required: true, Desc: "Ausgangsspalte"},
			{Name: "to", Type: TypeStateRef, Required: true, Desc: "Zielspalte"},
			{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Gates"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.RemoveGate(a.Str("from"), a.Str("to"), a.Str("name"))
		},
		Human: edgeChangeHuman,
	},
	{
		Name:    "config.set",
		Summary: "setzt einen Eintrag in scopes, bundles, runners oder routers",
		Args: []Arg{
			{Name: "section", Type: TypeStr, Required: true, Desc: "scopes, bundles, runners oder routers"},
			{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Eintrags"},
			{Name: "spec", Type: TypeStr, Desc: "der Eintrag als JSON, wie er in der Config steht"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.SetEntry(a.Str("section"), a.Str("name"), a.Str("spec"))
		},
		Human: entryChangeHuman,
	},
	{
		Name:    "config.remove",
		Summary: "entfernt einen Eintrag aus scopes, bundles, runners oder routers",
		Args: []Arg{
			{Name: "section", Type: TypeStr, Required: true, Desc: "scopes, bundles, runners oder routers"},
			{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Eintrags"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.RemoveEntry(a.Str("section"), a.Str("name"))
		},
		Human: entryChangeHuman,
	},
	{
		Name:    "role.set",
		Summary: "legt eine Rolle an oder ersetzt sie",
		Args: []Arg{
			{Name: "role", Type: TypeStr, Required: true, Desc: "Name der Rolle"},
			{Name: "spec", Type: TypeStr, Desc: "die Rolle als JSON, wie sie in der Config steht"},
		},
		NeedsProject: true,
		// Wer die Rollen ändern darf, steht nicht mehr unter ihnen.
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			spec, err := roleSpecOf(a)
			if err != nil {
				return nil, &engine.Error{Code: engine.CodeConfigInvalid, Message: err.Error(),
					Hint: "dasselbe JSON wie unter `roles` in der Config"}
			}
			return c.Project.SetRole(a.Str("role"), spec)
		},
		Human: roleChangeHuman,
	},
	{
		Name:    "role.remove",
		Summary: "entfernt eine Rolle",
		Args: []Arg{
			{Name: "role", Type: TypeStr, Required: true, Desc: "Name der Rolle"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.RemoveRole(a.Str("role"))
		},
		Human: roleChangeHuman,
	},
	{
		Name:    "permit",
		Summary: "sagt, ob eine Rolle ein Werkzeug hier benutzen darf",
		Args: []Arg{
			{Name: "tool", Type: TypeStr, Desc: "Name des Werkzeugs, etwa edit oder bash"},
			{Name: "arg", Type: TypeStr, Desc: "die Kommandozeile, bei einer gewährten Shell"},
			{Name: "path", Type: TypeStr, Desc: "der Pfad, den das Werkzeug anfassen will"},
			{Name: "role", Type: TypeStr, Desc: "Rolle; sonst aus GEWERK_ROLE"},
			{Name: "state", Type: TypeStateRef, Desc: "Spalte; sonst aus GEWERK_STATE"},
			{Name: "task", Type: TypeTaskRef, Desc: "Aufgabe; sonst aus GEWERK_TASK"},
		},
		// Nicht optional: `permit` in der CLI (cli.go) läuft nur für
		// Kommandos mit NeedsProject. Ohne wäre ausgerechnet die
		// Erlaubnisfrage die eine ungeschützte.
		NeedsProject: true,
		// Ein Agent fragt nicht selbst, ob er darf — der Käfig fragt für ihn.
		// Wäre es sichtbar, wäre es eine Einladung zum Abtasten.
		AgentVisible: false,
		Effect:       askPermit,
		Human:        permitHuman,
	},
	{
		Name:    "brief",
		Summary: "zeigt den Prompt-Beitrag einer Ebene; mit --text schreibt ihn",
		Args: []Arg{
			{Name: "level", Type: TypeStr, Required: true, Desc: "board, gewerk, spalte oder rolle"},
			{Name: "name", Type: TypeStr, Desc: "Name der Ebene; bei `board` leer"},
			{Name: "text", Type: TypeStr, Desc: "neuer Inhalt; ohne Angabe wird nur gezeigt"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			if _, set := a["text"]; set {
				return c.Project.WriteBrief(a.Str("level"), a.Str("name"), a.Str("text"))
			}
			return c.Project.ReadBrief(a.Str("level"), a.Str("name"))
		},
		Human: briefHuman,
	},
	{
		Name:    "board.set",
		Summary: "setzt den Prompt-Beitrag und den Grant des Boards",
		Args: []Arg{
			{Name: "spec", Type: TypeStr, Desc: `{"brief": "...", "grant": [...]}`},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.SetBoardMeta(a.Str("spec"))
		},
		Human: entryChangeHuman,
	},
	{
		Name:         "team",
		Summary:      "zeigt die Rollen: Runner, Rechte, Prompt-Bausteine, wo sie zum Zug kommen",
		NeedsProject: true,
		// Eine Rolle bekommt ihre eigene Fläche über `next`; die Fläche der
		// anderen geht sie nichts an.
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return showTeam(c)
		},
		Human: teamHuman,
	},
	{
		Name:         "stats",
		Summary:      "wertet das Event-Log aus: Verweildauer, Gates, Verbrauch, Nacharbeit",
		NeedsProject: true,
		AgentVisible: false,
		Effect:       doStats,
		Human:        statsHuman,
	},
	{
		Name:    "ocel.export",
		Summary: "schreibt das Log als OCEL 2.0 für fremde Werkzeuge",
		Args: []Arg{
			{Name: "format", Type: TypeStr, Desc: "json (Standard) oder sqlite"},
			{Name: "out", Type: TypeStr, Desc: "Zieldatei (Standard: " + DefaultExport + ".<format>)"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect:       doOcelExport,
		Human:        ocelHuman,
	},
	{
		Name:    "ui",
		Summary: "startet das lokale Board — ein Client derselben Registry",
		Args: []Arg{
			{Name: "addr", Type: TypeStr, Desc: "Adresse (Standard: 127.0.0.1:7777)"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return startUI(c, a)
		},
		Human: uiHuman,
	},
	{
		Name:         "board.show",
		Summary:      "zeigt das Board, projiziert aus dem Event-Log",
		NeedsProject: true,
		// §5.2: "Einstiegskommando ist `gewerk next --role=dev --json` — gibt
		// *einen* Task plus gerenderten Kontext. Nicht `list`. Der Agent
		// bekommt eine Arbeitsanweisung, keine Auswahl." Ein Board ist genau
		// die Auswahl, die dort abgelehnt wird; es ist eine Menschenansicht
		// (§3 legt views/board.md entsprechend an). `next` kommt mit M3.
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return showBoard(c)
		},
		Human: func(v any) string {
			bv := v.(*BoardView)
			var b strings.Builder
			for _, col := range bv.Columns {
				fmt.Fprintf(&b, "%s (%d)\n", col.State, len(col.Tasks))
				for _, t := range col.Tasks {
					fmt.Fprintf(&b, "  %-6s %s", t.ID, t.Title)
					if f := bv.Fanout[t.ID]; f != nil {
						fmt.Fprintf(&b, "   [%d von %d]", f.Have, f.Total)
					}
					b.WriteByte('\n')
				}
			}
			b.WriteString(strandedHuman(bv.Stranded))
			return b.String()
		},
	},
	{
		Name:    "board.add",
		Summary: "fügt eine Spalte ein und verdrahtet ihre Kanten",
		Args: []Arg{
			{Name: "state", Type: TypeStr, Required: true, Desc: "Name der neuen Spalte"},
			{Name: "after", Type: TypeStateRef, Desc: "Spalte, hinter der eingefügt wird"},
			{Name: "before", Type: TypeStateRef, Desc: "Spalte, vor der eingefügt wird (Standard: der Endzustand)"},
		},
		NeedsProject: true,
		// Das Board ist der Vertrag, unter dem Agenten arbeiten. Wer ihn
		// ändern darf, arbeitet nicht mehr darunter — §5.2 gibt Agenten eine
		// Arbeitsanweisung, nicht die Werkbank.
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.AddState(a.Str("state"), a.Str("after"), a.Str("before"))
		},
		Human: boardChangeHuman,
	},
	{
		Name:    "board.remove",
		Summary: "entfernt eine Spalte, überbrückt ihre Kanten und räumt ihre Aufgaben ab",
		Args: []Arg{
			{Name: "state", Type: TypeStateRef, Required: true, Desc: "Spalte, die verschwinden soll"},
			{Name: "to", Type: TypeStateRef, Desc: "Spalte, in die ihre Aufgaben ziehen"},
		},
		NeedsProject: true,
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return c.Project.RemoveState(a.Str("state"), a.Str("to"), c.Actor)
		},
		Human: boardChangeHuman,
	},
}

// TaskView ist die Antwort von task.show.
type TaskView struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// State ist der verbindliche Zustand aus der Projektion.
	State string `json:"state"`
	// CachedState ist der Wert im Frontmatter. Beide getrennt auszuweisen ist
	// der Sinn von Invariante 2 — eine Abweichung muss sichtbar sein.
	CachedState string `json:"cached_state"`
	// Assignee ist die Default-Rolle aus dem Frontmatter: der Agent, der die
	// Aufgabe standardmäßig bearbeitet (ADR 0038).
	Assignee    string   `json:"assignee,omitempty"`
	Moves       int      `json:"moves"`
	AllowedNext []string `json:"allowed_next"`
	Path        string   `json:"path,omitempty"`
	// Stranded sagt, dass die Spalte dieser Aufgabe nicht mehr in
	// board.states steht. Ohne diese Angabe sähe man nur ein leeres
	// allowed_next und suchte den Fehler an der falschen Stelle.
	Stranded bool `json:"stranded,omitempty"`
	// Fanout zeigt den Teilzustand einer Spalte mit mehreren Perspektiven.
	Fanout *FanoutView `json:"fanout,omitempty"`
}

func showTask(c *Ctx, id string) (*TaskView, error) {
	board, err := c.Project.Board()
	if err != nil {
		return nil, err
	}
	pt, ok := board.Task(id)
	if !ok {
		return nil, &engine.Error{
			Code:    engine.CodeNoSuchTask,
			Message: fmt.Sprintf("task %s ist im Event-Log unbekannt", id),
			Hint:    fmt.Sprintf("`%s task create %s` legt sie an", brand.Name, id),
		}
	}
	v := &TaskView{
		ID: pt.ID, Title: pt.Title, State: pt.State, CachedState: pt.State,
		Moves: pt.Moves, AllowedNext: c.Project.Config.AllowedNext(pt.State),
		Stranded: !c.Project.Config.HasState(pt.State),
		Fanout:   fanoutView(c, pt.ID, pt.State),
	}
	if t, err := task.Find(c.Project.TasksDir(), id); err == nil {
		v.CachedState = t.State
		v.Path = t.Path
		v.Assignee = t.Assignee
		if t.Title != "" {
			v.Title = t.Title
		}
	}
	return v, nil
}

// BoardView ist die Antwort von board.show.
type BoardView struct {
	Columns []Column `json:"columns"`
	// Fanout je Aufgabe, sofern ihre Spalte Perspektiven hat.
	Fanout map[string]*FanoutView `json:"fanout,omitempty"`
	// Stranded nennt Aufgaben in Spalten, die board.states nicht mehr kennt.
	// Sie gehören nicht in Columns — das Board zeigt den Vertrag, und diese
	// Aufgaben stehen außerhalb davon. Sichtbar müssen sie trotzdem sein:
	// unsichtbar wären sie genau der Fehler, den sie melden.
	Stranded []engine.StrandedColumn `json:"stranded,omitempty"`
}

// Column ist eine Spalte. Bewusst eine Liste, keine Map: die Reihenfolge kommt
// aus board.states und muss stabil bleiben.
type Column struct {
	State string             `json:"state"`
	Tasks []*projection.Task `json:"tasks"`
}

func showBoard(c *Ctx) (*BoardView, error) {
	board, err := c.Project.Board()
	if err != nil {
		return nil, err
	}
	states := c.Project.Config.Board.States
	grouped := board.ByState(states)
	v := &BoardView{}
	// Titel und assignee kommen aus den Task-Dateien, nicht aus dem Log.
	//
	// Im Log steht der Titel, den die Aufgabe beim Anlegen trug; die Datei
	// trägt den, der heute gilt. `task show` liest ihn schon immer von dort —
	// täte das Board es nicht, sähe ein Umbenennen aus wie ein Fehlschlag.
	// Der assignee ist ebenso Datei-Wissen: Das Log kennt nur die assigned_to-
	// Beziehung einer Kante mit assign (ADR 0039), eine von Hand gesetzte
	// Default-Rolle steht nur in der Datei. Invariante 2 steht dem nicht
	// entgegen: sie handelt vom `state`, und der bleibt eine Projektion über
	// dem Log.
	files := currentFileFields(c.Project.TasksDir())
	for _, t := range board.Tasks() {
		if f, ok := files[t.ID]; ok {
			if f.title != "" {
				t.Title = f.title
			}
			t.Assignee = f.assignee
		}
	}
	v.Stranded = engine.Stranded(board, c.Project.Config)
	for _, s := range states {
		v.Columns = append(v.Columns, Column{State: s, Tasks: grouped[s]})
		if len(c.Project.Config.FanoutIn(s)) == 0 {
			continue
		}
		for _, t := range grouped[s] {
			if f := fanoutView(c, t.ID, s); f != nil {
				if v.Fanout == nil {
					v.Fanout = map[string]*FanoutView{}
				}
				v.Fanout[t.ID] = f
			}
		}
	}
	return v, nil
}

// All liefert alle Kommandos, nach Namen sortiert.
func All() []Command {
	out := append([]Command(nil), commands...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// AgentVisible liefert die Kommandos, die Agenten angeboten werden.
func AgentVisible() []Command {
	var out []Command
	for _, c := range All() {
		if c.AgentVisible {
			out = append(out, c)
		}
	}
	return out
}

// Lookup findet ein Kommando anhand seines Namens ("task.move").
func Lookup(name string) (Command, bool) {
	for _, c := range commands {
		if c.Name == name {
			return c, true
		}
	}
	return Command{}, false
}
