package ui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/registry"
)

//go:embed chrome.html
var chromeHTML string

// page baut eine Seite über dem gemeinsamen Gerüst.
//
// Kopf, Navigation und Stil stehen einmal in chrome.html. Drei Seiten mit drei
// Kopien davon liefen binnen einer Änderung auseinander, und die Abweichung
// fiele erst dem Nutzer auf. Dieselbe Überlegung gilt für components.html:
// Button, Feld und Status stehen einmal als Partials, die Produktion und der
// Fixture-Generator gemeinsam rendern.
func page(name, body string) *template.Template {
	return template.Must(template.New(name).Funcs(funcs).Parse(chromeHTML + componentsHTML + body))
}

// funcs sind die Helfer, die jede Vorlage kennt.
var funcs = template.FuncMap{"farbe": farbe, "roh": roh, "zeit": zeit,
	"problemLink": problemLink, "problemSymbol": problemSymbol,
	"offen": offen, "ohneEnde": ohneEnde, "mobileGeld": mobileGeld,
	"upper": strings.ToUpper, "yaml": kontextYAMLScalar,
	"kontextURL": kontextURL, "dsKnopf": dsKnopf,
	"kbSuggestionCard": kbSuggestionCard, "kbAlreadyCard": kbAlreadyCard,
	"kbLeerDaten":   kbLeerDaten,
	"boardTaskData": boardTaskData, "mobileBoardColumnData": mobileBoardColumnData}

// mobileGeld formatiert die Beträge der mobilen Startkarte wie im Penpot-
// Entwurf. Die übrigen Ansichten behalten ihre bisherige, technische
// Schreibweise mit Dezimalpunkt und Währungscode.
func mobileGeld(value float64, currency string) string {
	number := strings.ReplaceAll(fmt.Sprintf("%.2f", value), ".", ",")
	if currency == "EUR" {
		return number + " €"
	}
	if currency != "" {
		return number + " " + currency
	}
	return number
}

// offen sagt, ob ein Eintrag der Zeitleiste ein Lauf ohne Ende ist.
func offen(summary string) bool { return strings.HasSuffix(summary, registry.LaufOhneEnde) }

// ohneEnde nimmt der Zusammenfassung den langen Vermerk; die UI sagt
// stattdessen "offen" und erklärt es im title.
func ohneEnde(summary string) string { return strings.TrimSuffix(summary, registry.LaufOhneEnde) }

// roh macht eine eingebettete JSON-Eingabe lesbar; html/template maskiert.
func roh(m json.RawMessage) string { return string(m) }

// zeit kürzt einen RFC-3339-Zeitstempel auf Datum und Uhrzeit.
func zeit(s string) string {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Format("2006-01-02 15:04:05")
	}
	return s
}

// relativZeit formatiert einen Startzeitpunkt für die Laufansicht. now wird
// übergeben, damit die deutschen Kurzformen ohne schlafende Tests prüfbar
// bleiben. Ungültige oder leere Zeitangaben bleiben wie bei zeit lesbar.
func relativZeit(s string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return zeit(s)
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return "gerade eben"
	}
	if d < time.Hour {
		return fmt.Sprintf("vor %d Min.", int(d/time.Minute))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("vor %d Std.", int(d/time.Hour))
	}
	age := int(d / (24 * time.Hour))
	if age == 1 {
		return "vor 1 Tag"
	}
	return fmt.Sprintf("vor %d Tagen", age)
}

// farbe gibt jedem Namen eine eigene, stabile Farbe.
//
// Abgeleitet statt konfiguriert: derselbe Name ergibt immer denselben Ton,
// über alle Seiten und ohne dass irgendwo eine Farbe gepflegt werden muss. Ein
// `color`-Feld in der Config wäre ein Feld mehr, das nichts entscheidet — und
// es wäre das erste, das jemand vergisst.
//
// Nur der Farbton wird bestimmt; Sättigung und Helligkeit bleiben fest, damit
// die Farbe in beiden Themen lesbar ist und nie Text trägt, sondern immer nur
// Kante oder Punkt.
func farbe(name string) template.CSS {
	var h uint32 = 2166136261
	for i := 0; i < len(name); i++ {
		h ^= uint32(name[i])
		h *= 16777619
	}
	return template.CSS(fmt.Sprintf("hsl(%d 55%% 55%%)", h%360))
}

// chrome ist, was jede Seite für Kopf und Navigation braucht.
type chrome struct {
	Brand string
	Root  string
	Nav   string
	Err   string
	// Uebersicht ist die URL einer Projektübersicht, auf die die
	// Navigationsleiste zusätzlich verlinkt. Leer heißt: kein Link — so
	// bleibt `gewerk ui` im Repo unverändert, und nur die Desktop-Hülle
	// (ADR 0036) setzt die URL, weil nur sie mehrere Projekte verwaltet.
	Uebersicht string
	// Pfad ist der angefragte Pfad samt Query; die Live-Aktualisierung holt
	// genau diese Seite neu.
	Pfad string
	// Live sagt, ob die Seite sich selbst aktualisiert.
	Live bool
	// Stamp ist der Stand des Logs beim Rendern; der Strom meldet, was seither
	// geschrieben wurde (ADR 0027).
	Stamp int64
	// Pilot schaltet die freigegebenen Penpot-Ansichten frei. Mobile ist
	// bewusst ein eigener Scope: Die bisherigen Pilot-Seiten und ihre
	// Scope-Regeln bleiben davon unberührt.
	Pilot bool
	// Kontext ergänzt den eigenen Shell-Scope der Message-/KB-Ansicht.
	Kontext bool
	// Mobile trägt den eigenen Scope "start", "board" oder "context" als data-mobile.
	Mobile string
	// ProblemCount speist die mobile Startkarte und die mobile Navigation.
	// Ein Fehler beim ergänzenden Zählen bleibt der Probleme-Spalte überlassen.
	ProblemCount      int
	ProblemCountKnown bool
}

// mobileChromeDaten speist die Chrome-Partials mobileKopf und
// mobileNavigation für den Fixture-Generator. Die Produktion übergibt die
// Seitendaten selbst; die Partials lesen nur diese Felder.
type mobileChromeDaten struct {
	Brand             string `json:"brand,omitempty"`
	Nav               string `json:"nav"`
	Kontext           bool   `json:"kontext,omitempty"`
	ProblemCount      int    `json:"problemCount,omitempty"`
	ProblemCountKnown bool   `json:"problemCountKnown,omitempty"`
}

// chrome baut Kopf und Navigation; live schaltet die Selbstaktualisierung
// der Seite ein, sie holt dann r's Pfad samt Query neu.
func (s *Server) chrome(r *http.Request, nav string, live bool) chrome {
	c := chrome{Brand: brand.Name, Root: s.Root, Nav: nav, Live: live, Uebersicht: s.UebersichtURL}
	if live {
		c.Pfad = r.URL.RequestURI()
	}
	if store, err := s.eventStore(); err == nil {
		c.Stamp, _ = store.Stamp()
	}
	return c
}

// enableMobile schaltet den eigenen Mobil-Scope für Startseite oder Board ein
// und liest die ergänzende Problemezahl über dieselbe Registry wie die Spalte.
// Schlägt nur diese Zusatzabfrage fehl, bleibt die Seite selbst lesbar; das
// Probleme-Fragment zeigt den Fehler und leert seine Zähler wie bisher.
func (s *Server) enableMobile(c *chrome, kind string) {
	c.Mobile = kind
	data, _, err := s.run("problems", registry.Args{})
	if err != nil {
		return
	}
	if view, ok := data.(*registry.ProblemsView); ok {
		c.ProblemCount = len(view.Problems)
		c.ProblemCountKnown = true
	}
}

// run führt ein Kommando der Registry aus und gibt seine Antwort zurück.
//
// Auch die lesenden Seiten gehen durch die Registry und nicht an ihr vorbei.
// §5.1 nennt die Routen der UI ein Erzeugnis derselben Quelle; eine Seite, die
// sich ihre Daten selbst zusammensucht, wäre die zweite Wahrheit, die
// Invariante 3 ausschließt.
func (s *Server) run(name string, args registry.Args) (any, *registry.Ctx, error) {
	cmd, ok := registry.Lookup(name)
	if !ok {
		return nil, nil, errNoCommand(name)
	}
	ctx, err := s.context(cmd)
	if err != nil {
		return nil, nil, err
	}
	data, err := cmd.Effect(ctx, args)
	if err != nil {
		return nil, ctx, err
	}
	return data, ctx, nil
}

type errNoCommand string

func (e errNoCommand) Error() string { return string(e) + " fehlt in der Registry" }

func renderPage(w http.ResponseWriter, t *template.Template, d any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.Execute(w, d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// configAbschnitt ist ein Config-Abschnitt mit gleichförmigen Einträgen.
//
// Scopes, Bundles, Runner und Zustände haben dieselbe Form — Name auf
// Beschreibung — und bekommen deshalb dieselbe Darstellung. Vier Sonderfälle
// wären vier Stellen, an denen dasselbe steht.
type configAbschnitt struct {
	Section string
	Titel   string
	Warum   string
	// Vorlage ist das JSON, mit dem ein neuer Eintrag anfängt. Ein leeres
	// Objekt wäre bei den meisten Abschnitten schon ungültig.
	Vorlage   string
	Eintraege []configEintrag
}

type configEintrag struct {
	Name string
	// Kurz ist die Zusammenfassung für die Kopfzeile.
	Kurz string
	Spec string
}

// configAbschnitteVon baut die Abschnitte aus der Config.
func configAbschnitteVon(cfg *config.Config) []configAbschnitt {
	spec := func(v any) string {
		raw, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return "{}"
		}
		return string(raw)
	}
	out := []configAbschnitt{
		{Section: config.SectionScopes, Titel: "Scopes",
			Warum:   "Was ein Agent sehen und schreiben darf. Ein Scope ist eine Menge von Pfadmustern; Agenten und alle anderen Ebenen der Kaskade greifen über `grant` darauf zu.",
			Vorlage: `{"read": ["docs/**"]}`},
		{Section: config.SectionBundles, Titel: "Bundles",
			Warum:   "Mehrere Scopes unter einem Namen. Innerhalb von `grant` werden sie vereinigt — verengt wird erst zwischen den Ebenen (§4.6). HANDOVER.md §4.6 nennt genau das ein „Gewerk\"; hier heißt es Bundle (ADR 0017).",
			Vorlage: `[]`},
		{Section: config.SectionToolsets, Titel: "Werkzeuge",
			Warum:   "Womit ein Agent arbeiten darf: benannte Mengen von Werkzeugen, für eine Shell dazu die erlaubten Kommandozeilen. Nur der Agent gewährt über `tools`; Projekt, Gewerk, Spalte und Aufgabe verengen. Ein Agent ohne `tools` hat keine Werkzeuge — der Käfig sperrt dann jeden Aufruf (ADR 0018).",
			Vorlage: `{"tools": ["read", "grep", "find", "ls"]}`},
		{Section: config.SectionRunners, Titel: "Runner",
			Warum:   "Der Prozess, mit dem `gewerk run` einen Agenten ausführt. Ein Runner ist ein Prozess, kein eingebauter Anbieter (ADR 0008).",
			Vorlage: `{"run": "sh .gewerk/runners/pi.sh", "timeout": "30m"}`},
	}
	for i := range out {
		switch out[i].Section {
		case config.SectionScopes:
			for _, n := range sortedKeysOf(cfg.Scopes) {
				sc := cfg.Scopes[n]
				kurz := strings.Join(sc.Read, ", ")
				if len(sc.Write) > 0 {
					kurz += "  schreibt: " + strings.Join(sc.Write, ", ")
				}
				out[i].Eintraege = append(out[i].Eintraege,
					configEintrag{Name: n, Kurz: kurz, Spec: spec(sc)})
			}
		case config.SectionBundles:
			for _, n := range sortedKeysOf(cfg.Bundles) {
				out[i].Eintraege = append(out[i].Eintraege, configEintrag{
					Name: n, Kurz: strings.Join(cfg.Bundles[n], ", "), Spec: spec(cfg.Bundles[n])})
			}
		case config.SectionToolsets:
			for _, n := range sortedKeysOf(cfg.Toolsets) {
				ts := cfg.Toolsets[n]
				kurz := strings.Join(ts.Tools, ", ")
				if len(ts.Bash) > 0 {
					kurz += "  Shell: " + strings.Join(ts.Bash, " · ")
				}
				out[i].Eintraege = append(out[i].Eintraege,
					configEintrag{Name: n, Kurz: kurz, Spec: spec(ts)})
			}
		case config.SectionRunners:
			for _, n := range sortedKeysOf(cfg.Runners) {
				out[i].Eintraege = append(out[i].Eintraege, configEintrag{
					Name: n, Kurz: cfg.Runners[n].Run, Spec: spec(cfg.Runners[n])})
			}
		}
	}
	return out
}

func sortedKeysOf[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
