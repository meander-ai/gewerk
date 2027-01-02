package ui

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/registry"
)

//go:embed einstellungen.html
var einstellungenHTML string

//go:embed detail.html
var detailHTML string

var einstellungenTmpl = page("einstellungen", detailHTML+einstellungenHTML)

// einstellungenData ist die Seite: links die Liste, rechts der Inhalt.
//
// Die Trennung ist der Zweck. Auf dem Board stand bisher, wie man Spalten
// anlegt; das ist eine Einstellung und kein Inhalt, und wer eine Aufgabe
// bewegen will, hat mit ihr nichts zu tun.
type einstellungenData struct {
	chrome
	Gruppen  []navGruppe
	Detail   template.HTML
	Vorlagen map[string]string
}

type navGruppe struct {
	Titel  string
	Punkte []navPunkt
	// Anlegen nennt die Art, die das Formular unter der Gruppe anlegt; leer
	// heißt: hier wird nichts angelegt.
	Anlegen string
}

type navPunkt struct {
	Name   string
	URL    string
	Zusatz string
	Aktiv  bool
	// Farbig bekommen die Punkte, die eine Sache benennen — Spalten, Gewerke,
	// Agenten. Die festen Punkte („Scopes", „Runner") nicht: eine Farbe an
	// einer Überschrift bedeutet nichts.
	Farbig bool
}

// einstellungen bedient jede Unterseite.
//
// Ein Handler statt acht, weil alle dieselbe Form haben: Liste bauen, Detail
// rendern, in dieselbe Hülle setzen. Acht Handler wären achtmal dieselbe
// Hülle, und die erste Änderung daran hätte sieben Stellen vergessen.
func (s *Server) einstellungen(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/einstellungen")
	rest = strings.Trim(rest, "/")
	bereich, name, _ := strings.Cut(rest, "/")
	if bereich == "" {
		http.Redirect(w, r, "/einstellungen/projekt", http.StatusSeeOther)
		return
	}

	d := einstellungenData{chrome: s.chrome(r, "einstellungen", false)}
	// Die Einstellungsseiten tragen seit der Design-System-Migration den
	// Pilot-Scope (Penpot "04 Seiten" → "Einstellungen · Desktop" und
	// "Workflow-Detail · Desktop"). Muster B wie bei Aufgabe und Probleme:
	// Die Bestands-Klassen und Stil-Blöcke bleiben wegen der dichten Pins
	// unverändert (class="on", Inline-Farbe, id="spec"/"brief", die
	// g-*/k-*-Felder und onclick-Haken des Gate-Editors); die Gestaltung
	// kommt über die body.pilot-Overrides in app.css, scoped über die
	// seitenspezifische body-Klasse "einstellungen" aus chrome.html.
	d.Pilot = true
	data, ctx, err := s.run("team", registry.Args{})
	if err != nil {
		d.Err = err.Error()
		renderPage(w, einstellungenTmpl, d)
		return
	}
	team, _ := data.(*registry.TeamView)
	cfg := ctx.Project.Config
	d.Gruppen = navGruppen(cfg, bereich, name)
	d.Vorlagen = vorlagen()

	detail, err := s.detail(ctx, team, bereich, name)
	if err != nil {
		d.Err = err.Error()
	} else {
		d.Detail = detail
	}
	renderPage(w, einstellungenTmpl, d)
}

// detail rendert den rechten Teil.
func (s *Server) detail(ctx *registry.Ctx, team *registry.TeamView, bereich, name string) (template.HTML, error) {
	cfg := ctx.Project.Config
	switch bereich {
	case "projekt":
		brief, _ := ctx.Project.ReadBrief(config.LevelBoard, "")
		spec, _ := json.MarshalIndent(map[string]any{
			"brief": cfg.Board.Brief, "grant": cfg.Board.Grant}, "", "  ")
		return exec("d-projekt", map[string]any{
			"Brief": briefOrEmpty(brief, config.LevelBoard, ""),
			"Spec":  string(spec)})

	case "agent":
		if name == "" {
			return exec("d-eintraege", map[string]any{
				"Titel": "Agenten", "Section": "roles",
				"Warum": "Ein Agent bekommt seine Arbeit über sein Gewerk und rendert seinen Prompt aus seinen Layern. Links einen wählen."})
		}
		role, ok := cfg.Roles[name]
		if !ok {
			return "", errNoCommand("agent " + name)
		}
		spec, _ := json.MarshalIndent(role, "", "  ")
		brief, _ := ctx.Project.ReadBrief(config.LevelRole, name)
		var actsIn []string
		for _, st := range cfg.Board.States {
			if cfg.RoleActsIn(st, name) {
				actsIn = append(actsIn, st)
			}
		}
		return exec("d-agent", map[string]any{
			"Name": name, "Spec": string(spec),
			"Werkzeuge": werkzeugeJeSpalte(cfg, name),
			"OhneTools": len(role.Tools) == 0,
			"Brief":     briefOrEmpty(brief, config.LevelRole, name),
			"Gewerke":   cfg.GewerkeOf(name),
			"ActsIn":    actsIn,
			"Bausteine": layerTypen})

	case "gewerk":
		if name == "" {
			return exec("d-eintraege", map[string]any{
				"Titel": "Gewerke", "Section": config.SectionGewerke,
				"Warum": "Ein Gewerk gruppiert Agenten und ist für Spalten zuständig. Links eines wählen."})
		}
		g, ok := cfg.Gewerke[name]
		if !ok {
			return "", errNoCommand("gewerk " + name)
		}
		spec, _ := json.MarshalIndent(g, "", "  ")
		brief, _ := ctx.Project.ReadBrief(config.LevelGewerk, name)
		return exec("d-gewerk", map[string]any{
			"Name": name, "Spec": string(spec),
			"Brief": briefOrEmpty(brief, config.LevelGewerk, name)})

	case "spalte":
		if name == "" || !cfg.HasState(name) {
			return "", errNoCommand("spalte " + name)
		}
		return s.spalteDetail(ctx, name)

	case config.SectionScopes, config.SectionBundles, config.SectionStates,
		config.SectionRunners, config.SectionRouters, config.SectionToolsets:
		for _, a := range configAbschnitteVon(cfg) {
			if a.Section != bereich {
				continue
			}
			// Die Abschnitte der Gruppe „Rechte" und „Ausführung" haben in
			// der Seitenleiste kein Formular — angelegt wird hier.
			return exec("d-eintraege", map[string]any{
				"Titel": a.Titel, "Warum": a.Warum,
				"Section": a.Section, "Eintraege": a.Eintraege, "Anlegbar": true})
		}
	}
	return "", errNoCommand("bereich " + bereich)
}

// briefOrEmpty macht aus einem fehlenden Brief einen leeren — die Vorlage
// unterscheidet "kein brief eingetragen" von "Datei noch nicht geschrieben",
// und beides ist kein Fehler.
func briefOrEmpty(b *engine.Brief, level, name string) *engine.Brief {
	if b != nil {
		return b
	}
	return &engine.Brief{Level: level, Name: name}
}

func exec(name string, data any) (template.HTML, error) {
	var b bytes.Buffer
	if err := einstellungenTmpl.ExecuteTemplate(&b, name, data); err != nil {
		return "", err
	}
	// Der Inhalt kommt aus denselben Vorlagen wie die Hülle und ist dort
	// bereits maskiert; hier wird nur zusammengesetzt.
	return template.HTML(b.String()), nil
}

// navGruppen baut die Liste links.
func navGruppen(c *config.Config, bereich, name string) []navGruppe {
	punkte := func(art string, namen []string, zusatz func(string) string) []navPunkt {
		out := make([]navPunkt, 0, len(namen))
		for _, n := range namen {
			p := navPunkt{Name: n, URL: "/einstellungen/" + art + "/" + n,
				Aktiv: bereich == art && name == n, Farbig: true}
			if zusatz != nil {
				p.Zusatz = zusatz(n)
			}
			out = append(out, p)
		}
		return out
	}
	einzeln := func(titel, art string) navPunkt {
		return navPunkt{Name: titel, URL: "/einstellungen/" + art, Aktiv: bereich == art}
	}

	return []navGruppe{
		{Titel: "Projekt", Punkte: []navPunkt{
			einzeln("Board & Prompt", "projekt"),
		}},
		// Spalten in Boardreihenfolge, nicht alphabetisch: so liest man sie
		// auch auf dem Board, und die Reihenfolge ist bedeutungstragend.
		{Titel: "Spalten", Anlegen: "spalte",
			Punkte: punkte("spalte", c.Board.States, func(n string) string {
				var t []string
				if st, ok := c.States[n]; ok && st.Readonly {
					t = append(t, "geschützt")
				}
				if _, ok := c.Routers[n]; ok {
					t = append(t, "Router")
				}
				return strings.Join(t, " · ")
			})},
		{Titel: "Gewerke", Anlegen: config.SectionGewerke,
			Punkte: punkte("gewerk", sortedKeysOf(c.Gewerke), func(n string) string {
				return plural(len(c.Gewerke[n].Roles), "Agent", "Agenten")
			})},
		{Titel: "Agenten", Anlegen: "agent",
			Punkte: punkte("agent", c.RoleNames(), func(n string) string {
				if g := c.GewerkeOf(n); len(g) > 0 {
					return strings.Join(g, ", ")
				}
				return "ohne Gewerk"
			})},
		{Titel: "Rechte", Punkte: []navPunkt{
			einzeln("Scopes", config.SectionScopes),
			einzeln("Bundles", config.SectionBundles),
			einzeln("Werkzeuge", config.SectionToolsets),
		}},
		{Titel: "Ausführung", Punkte: []navPunkt{
			einzeln("Runner", config.SectionRunners),
		}},
	}
}

func plural(n int, ein, viele string) string {
	if n == 1 {
		return "1 " + ein
	}
	return strconv.Itoa(n) + " " + viele
}

// layerTypen ist die Gedächtnisstütze auf der Agentenseite.
var layerTypen = []string{"kb", "workflow", "roleBrief", "taskSections", "taskRefs", "lastRejection", "taskArtifacts"}

// vorlagen sind die Startpunkte für neue Einträge. Sie stehen hier und nicht
// in der Seite: welches JSON gültig ist, weiß der Server.
func vorlagen() map[string]string {
	return map[string]string{
		"agent":                `{"commands":["next","task.advance","task.show"],"layers":[{"type":"workflow"},{"type":"taskSections","sections":["Beschreibung","Akzeptanzkriterien"]}]}`,
		config.SectionGewerke:  `{"roles":[],"states":[]}`,
		config.SectionScopes:   `{"read":["docs/**"]}`,
		config.SectionBundles:  `[]`,
		config.SectionStates:   `{"readonly":true}`,
		config.SectionRunners:  `{"run":"sh .gewerk/runners/pi.sh","timeout":"30m"}`,
		config.SectionToolsets: `{"tools":["read","grep","find","ls"]}`,
		config.SectionRouters:  `{"run":"sh routers/urteil.sh"}`,
	}
}

// kanteView ist eine Kante samt allem, was der Editor braucht.
type kanteView struct {
	registry.EdgeView
	Assign       string
	RequireHuman bool
	Gates        []gateView
	// SpecOhneGates ist die Kante ohne ihre Gates. `transition set` ersetzt
	// die ganze Kante; wer nur die Zuweisung ändert, würde sonst die Gates
	// mit wegwerfen.
	SpecOhneGates string
}

// gateView ist ein Gate mit seinen Feldern einzeln.
type gateView struct {
	config.Gate
	Name        string
	Type        string
	SectionsCSV string
	// BudgetText ist das Budget eines judge-Gates als Feldwert; leer, wenn
	// keines gesetzt ist — eine 0 im Feld läse sich wie „nichts erlaubt".
	BudgetText string
}

// gateTypen sind die Typen aus §4.3.
var gateTypen = []string{config.GateTypeCmd, config.GateTypeArtifact, config.GateTypeQuorum, config.GateTypeJudge, config.GateTypeSchema}

func gateTyp(g config.Gate) string {
	if g.Type == "" {
		return config.GateTypeCmd
	}
	return g.Type
}

// spalteDetail baut die Seite einer Spalte.
//
// Kanten, Router und Rechte standen bisher an drei Stellen — der Workflow als
// eigene Seite, `states` und `routers` je als Liste von Spaltennamen. Alle
// drei beschreiben dieselbe Sache: was in dieser Spalte gilt und wohin es von
// hier weitergeht. Drei Listen von Spaltennamen sind dreimal dieselbe Liste.
func (s *Server) spalteDetail(ctx *registry.Ctx, name string) (template.HTML, error) {
	data, _, err := s.run("workflow", registry.Args{})
	if err != nil {
		return "", err
	}
	wf, ok := data.(*registry.WorkflowView)
	if !ok {
		return "", errNoCommand("workflow")
	}
	cfg := ctx.Project.Config

	// Die Kanten mit ihren Gates in voller Form: der Editor braucht die
	// typabhängigen Felder einzeln, nicht als JSON-Klumpen.
	var edges []kanteView
	for _, e := range wf.Edges {
		if e.From != name {
			continue
		}
		k := kanteView{EdgeView: e}
		if tr, ok := cfg.Transition(e.From, e.To); ok {
			k.Assign, k.RequireHuman = tr.Assign, tr.RequireHuman
			for _, g := range tr.Gates {
				gv := gateView{Gate: g, Name: g.ID(),
					Type: gateTyp(g), SectionsCSV: strings.Join(g.Sections, ", ")}
				if g.Budget > 0 {
					gv.BudgetText = strconv.FormatFloat(g.Budget, 'f', -1, 64)
				}
				k.Gates = append(k.Gates, gv)
			}
			// Ohne Gates: der Rest der Kante, den ein Klick auf eine
			// Auswahlliste mitschicken muss, ohne die Gates zu verlieren.
			ohne := *tr
			ohne.From, ohne.To, ohne.Gates = "", "", nil
			if raw, err := json.Marshal(ohne); err == nil {
				k.SpecOhneGates = string(raw)
			}
		}
		edges = append(edges, k)
	}
	var router *registry.NamedRoute
	for i := range wf.Routers {
		if wf.Routers[i].State == name {
			router = &wf.Routers[i]
		}
	}
	st, hatRegel := cfg.States[name]
	regel, _ := json.MarshalIndent(st, "", "  ")
	brief, _ := ctx.Project.ReadBrief(config.LevelState, name)

	// Ziele für neue Kanten: alles außer der Spalte selbst und dem, wohin
	// schon eine führt. Eine Kante zweimal anzubieten hieße, einen Fehler
	// anzubieten.
	belegt := map[string]bool{name: true}
	for _, e := range edges {
		belegt[e.To] = true
	}
	var ziele []string
	for _, s := range wf.States {
		if !belegt[s] {
			ziele = append(ziele, s)
		}
	}

	return exec("d-spalte", map[string]any{
		"Name": name, "States": wf.States, "Start": wf.Start, "End": wf.End,
		"Kanten": edges, "Ziele": ziele, "Router": router,
		"Rollen": cfg.RoleNames(), "GateTypen": gateTypen,
		"Regel": string(regel), "HatRegel": hatRegel,
		"Brief": briefOrEmpty(brief, config.LevelState, name),
	})
}

// werkzeugZeile ist das aufgelöste Werkzeugrecht eines Agenten in einer Spalte.
type werkzeugZeile struct {
	Spalte string
	Tools  []string
	// Shell sind die Kommandomuster, die in *jeder* Ebene stehen müssen —
	// je Ebene eine Zeile, wie BashAllowed sie prüft.
	Shell []string
	// Weg nennt, was eine verengende Ebene weggenommen hat, und welche.
	Weg []string
	// Fehler steht da, wenn die Kaskade nicht auflösbar ist.
	Fehler string
}

// werkzeugeJeSpalte löst die Werkzeug-Kaskade für jede Spalte auf.
//
// Dieselbe Funktion, die `permit` fragt (config.Tools) — die Seite zeigt
// also, was der Käfig entscheiden wird, nicht eine zweite Lesart davon.
// Ohne Aufgabe: deren Ebene kann nur weiter verengen.
func werkzeugeJeSpalte(cfg *config.Config, role string) []werkzeugZeile {
	var out []werkzeugZeile
	for _, st := range cfg.Board.States {
		z := werkzeugZeile{Spalte: st}
		t, err := cfg.Tools(config.Subject{Role: role, State: st})
		if err != nil {
			z.Fehler = err.Error()
			out = append(out, z)
			continue
		}
		z.Tools = t.Names
		for _, term := range t.Bash {
			if len(term) > 0 {
				z.Shell = append(z.Shell, strings.Join(term, " · "))
			}
		}
		for _, n := range sortedKeysOf(t.Eng) {
			z.Weg = append(z.Weg, n+" ("+t.Eng[n]+")")
		}
		out = append(out, z)
	}
	return out
}
