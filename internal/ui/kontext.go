package ui

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/meander-ai/gewerk/internal/registry"
	renderpkg "github.com/meander-ai/gewerk/internal/render"
)

// kontextMessage ist die reine Präsentationsform einer bereits vom Renderer
// serialisierten Message. Reihenfolge, Role, Kind und Stable werden nicht
// verändert; die UI rekonstruiert keinen Kontext aus Markdown.
type kontextMessage struct {
	Meta      string `json:"meta"`
	Title     string `json:"title"`
	Body      string `json:"body,omitempty"`
	Footer    string `json:"footer"`
	Tone      string `json:"tone"`
	Badge     string `json:"badge,omitempty"`
	Compact   bool   `json:"compact,omitempty"`
	TitleMono bool   `json:"titleMono"`
}

func kontextMessageViews(messages []renderpkg.Message) []kontextMessage {
	out := make([]kontextMessage, 0, len(messages))
	for _, message := range messages {
		view := kontextMessage{
			Meta:      strings.ToUpper(message.Role + " · " + message.Kind),
			Title:     message.Title,
			Body:      message.Content,
			Tone:      "warning",
			Badge:     "FLÜCHTIG",
			Footer:    message.Role + " · außerhalb des Cache-Präfix",
			TitleMono: true,
		}
		if message.Stable {
			view.Tone = "info"
			view.Badge = "STABIL"
			view.Footer = message.Role + " · stabil im Cache-Präfix"
		}
		switch message.Kind {
		case renderpkg.KindRole:
			view.Meta = "SYSTEM · ROLE"
			view.Title = message.Content
			view.Body = ""
			view.Footer = "stabil · einleitender Cache-Kopf"
			view.Tone = "info"
			view.Badge = ""
			view.Compact = true
			view.TitleMono = false
		case renderpkg.KindAuftrag:
			view.Meta = "USER · AUFTRAG"
			view.Title = message.Content
			view.Body = ""
			view.Footer = "user · bewusst am Ende der Message-Liste"
			view.Tone = "warning"
			view.Badge = ""
			view.Compact = true
			view.TitleMono = false
		default:
			if view.Title == "" {
				view.Title = message.Kind
			}
		}
		out = append(out, view)
	}
	return out
}

// kontextMessageTokens schätzt genau die in der Message-Liste sichtbaren
// Titel und Inhalte. Im Gegensatz zu den Block-Kennzahlen enthält sie den
// stabilen Rollenkopf und den flüchtigen Auftrag genau einmal. Stable zählt
// nur das zusammenhängende führende Präfix, nicht verstreute spätere Flags.
func kontextMessageTokens(messages []renderpkg.Message) (total, stable int) {
	inPrefix := true
	for _, message := range messages {
		tokens := renderpkg.EstimateTokens(message.Title) + renderpkg.EstimateTokens(message.Content)
		total += tokens
		if inPrefix && message.Stable {
			stable += tokens
			continue
		}
		inPrefix = false
	}
	return total, stable
}

// kontextURL erhält die aktuelle Kontext-Auswahl über Filter und Retry hinweg.
// forceDesktop wird nur vom ausdrücklichen Desktop-Link verwendet.
func kontextURL(d aufgabenData, forceDesktop bool) string {
	query := url.Values{"tab": []string{"kontext"}}
	if d.Role != "" {
		query.Set("role", d.Role)
	}
	if d.Format != "" {
		query.Set("format", d.Format)
	}
	if d.Explain {
		query.Set("explain", "1")
	}
	if d.Desktop || forceDesktop {
		query.Set("desktop", "1")
	}
	return "/aufgabe/" + url.PathEscape(d.ID) + "?" + query.Encode()
}

// kontextTakeover ist eine unverbindliche Code-Vorschau. Sie enthält keine
// Apply-Aktion: Das Übernehmen in das Frontmatter bleibt bewusste Handarbeit.
type kontextTakeover struct {
	Mode   string `json:"mode"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Code   string `json:"code"`
	Footer string `json:"footer"`
}

// ctxSummaryDaten speist das Partial ctxSummary. Produktion und Fixture-
// Generator füllen dieselben Felder; die Kennzahlen kommen unverändert aus
// dem Registry-Kontext.
type ctxSummaryDaten struct {
	Format       string `json:"format"`
	Tokens       int    `json:"tokens"`
	StableTokens int    `json:"stableTokens"`
	MessageCount int    `json:"messageCount"`
	BlockCount   int    `json:"blockCount"`
}

// CtxSummary speist das Summary-Partial mit genau den Kennzahlen, die die
// Kontextseite ohnehin trägt.
func (d aufgabenData) CtxSummary() ctxSummaryDaten {
	return ctxSummaryDaten{
		Format: d.Format, Tokens: d.Tokens, StableTokens: d.StableTokens,
		MessageCount: d.MessageCount, BlockCount: d.BlockCount,
	}
}

// ctxEmptyDaten speist das Partial ctxEmpty (kontext.html) mit den
// produktiven Texten des KB-Leerzustands. Produktion und Fixture-Generator
// füllen dieselben Felder; die Texte stehen genau einmal hier und nicht
// zusätzlich im Template oder in Storybook.
type ctxEmptyDaten struct {
	Title  string `json:"title"`
	Body   string `json:"body"`
	Footer string `json:"footer"`
}

// kbLeerDaten sind die produktiven Texte des KB-Leerzustands.
func kbLeerDaten() ctxEmptyDaten {
	return ctxEmptyDaten{
		Title:  "Keine KB-Vorschläge",
		Body:   "Kein lesbares Dokument teilt Begriffe mit Titel oder Text der Aufgabe.",
		Footer: "Normaler Leerzustand · der Kontext bleibt sichtbar.",
	}
}

// ctxErrorDaten speist das Partial ctxError (kontext.html): Titel, Meldung
// und Retry-URL kommen typisiert aus der Produktion, das Hüllen-Markup steht
// genau einmal im Partial und verwendet ctxErrorActions weiter.
type ctxErrorDaten struct {
	Title    string `json:"title"`
	Message  string `json:"message"`
	RetryURL string `json:"retryUrl"`
}

const (
	// kontextFehlerTitel und kbFehlerTitel sind die produktiven Titel der
	// beiden Fehlerhüllen; beide Varianten rendern dasselbe Partial ctxError.
	kontextFehlerTitel = "Kontext konnte nicht geladen werden"
	kbFehlerTitel      = "KB-Vorschläge konnten nicht geladen werden"
	// kbStandMismatchMeldung meldet den fail-closed verworfenen KB-Stand.
	kbStandMismatchMeldung = "Kontext und KB-Vorschläge stammen aus unterschiedlichen Ständen; bitte neu laden."
)

// KontextErrorDaten speist ctxError für den Kontextfehler (die Registry
// konnte den Kontext nicht laden); die Retry-URL erhält den View-State.
func (d aufgabenData) KontextErrorDaten() ctxErrorDaten {
	return ctxErrorDaten{Title: kontextFehlerTitel, Message: d.Err, RetryURL: kontextURL(d, false)}
}

// KBErrorDaten speist ctxError für den KB-Fehler (kb.suggest schlug fehl
// oder der Stand mismatchte); gleiche Hülle, eigener Titel.
func (d aufgabenData) KBErrorDaten() ctxErrorDaten {
	return ctxErrorDaten{Title: kbFehlerTitel, Message: d.KBError, RetryURL: kontextURL(d, false)}
}

// kbCardDaten speist die KB-Karten-Partials ctxKBSuggestion und ctxKBAlready.
// Selected wird produktiv nie gesetzt — die Auswahl startet leer und
// ungecheckt; das Feld existiert für ausdrücklich benannte Beispiel-Fixtures
// des Nach-Interaktionszustands.
type kbCardDaten struct {
	Path       string `json:"path"`
	Score      int    `json:"score,omitempty"`
	Reason     string `json:"reason"`
	ContextVia string `json:"contextVia,omitempty"`
	InputID    string `json:"inputId,omitempty"`
	Selected   bool   `json:"selected,omitempty"`
}

// kbSuggestionCard baut die Kartendaten eines KB-Vorschlags; der Index
// vergibt die produktive Input-ID.
func kbSuggestionCard(index int, s registry.KBSuggestion) kbCardDaten {
	return kbCardDaten{
		Path: s.Path, Score: s.Score, Reason: s.Reason,
		InputID: fmt.Sprintf("ctx-kb-%d", index),
	}
}

// kbAlreadyCard baut die Kartendaten einer Already-Karte. Sie hat bewusst
// kein Eingabefeld und keinen data-yaml-Übernahmeswert.
func kbAlreadyCard(s registry.KBSuggestion) kbCardDaten {
	return kbCardDaten{Path: s.Path, Reason: s.Reason, ContextVia: s.ContextVia}
}

var kontextPlainYAML = regexp.MustCompile(`^[A-Za-z0-9_./+~-]+$`)

// kontextYAMLScalar wird für die sichtbaren Create- und Append-Vorschauen
// benötigt. Die Pfade kommen ausschließlich aus kb.suggest; hier wird kein
// Frontmatter gelesen oder geschrieben.
func kontextYAMLScalar(path string) string {
	if kontextPlainYAML.MatchString(path) {
		return path
	}
	return strconv.Quote(path)
}

func kontextTakeoverCode(appendMode bool, entries []string) string {
	if len(entries) == 0 {
		if appendMode {
			return "Keine neuen Pfade ausgewählt."
		}
		return "kb: []"
	}
	if appendMode {
		lines := []string{"Neue Pfade (nicht automatisch geschrieben):"}
		for _, path := range entries {
			lines = append(lines, "- "+kontextYAMLScalar(path))
		}
		return strings.Join(lines, "\n")
	}
	lines := []string{"kb:"}
	for _, path := range entries {
		lines = append(lines, "  - "+kontextYAMLScalar(path))
	}
	return strings.Join(lines, "\n")
}

// kontextTakeoverMode übernimmt ausschließlich die beiden vom Backend
// definierten Modi. Nil und unbekannte Werte bleiben fail-closed ohne Vorschau.
func kontextTakeoverMode(view *registry.KBSuggestView) string {
	if view == nil || view.TakeOver == nil {
		return ""
	}
	switch view.TakeOver.Mode {
	case "create", "append":
		return view.TakeOver.Mode
	default:
		return ""
	}
}

// kontextTakeoverView baut genau den tatsächlichen Backend-Modus. Die Auswahl
// startet bewusst leer; die Einträge aus TakeOver werden nicht still als
// bestätigte menschliche Auswahl vorausgesetzt.
func kontextTakeoverView(view *registry.KBSuggestView) (string, kontextTakeover) {
	mode := kontextTakeoverMode(view)
	switch mode {
	case "create":
		return mode, kontextTakeover{
			Mode:   mode,
			Title:  "Übernahme vorbereiten",
			Body:   "Die Vorschläge werden nicht automatisch geschrieben. Prüfe den Block und übernimm ihn bewusst ins Frontmatter.",
			Code:   kontextTakeoverCode(false, nil),
			Footer: "Modus: create · Block vor dem Übernehmen prüfen",
		}
	case "append":
		return mode, kontextTakeover{
			Mode:   mode,
			Title:  "Übernahme manuell ergänzen",
			Body:   "Der vorhandene KB-Block behält seine YAML-Schreibweise. Übernimm nur die neuen Pfade bewusst von Hand.",
			Code:   kontextTakeoverCode(true, nil),
			Footer: "Modus: append · vorhandene Einträge bleiben unverändert",
		}
	default:
		return "", kontextTakeover{}
	}
}

// ctxTakeoverControlsDaten speist das Partial ctxTakeoverControls
// (kontext.html): den produktiven Registry-Modus und die vorhandene
// kontextTakeover-Vorschau. Das Partial ruft ctxTakeover mit denselben Daten
// weiter auf; Produktion und Fixture-Generator füllen dieselben Felder.
type ctxTakeoverControlsDaten struct {
	TakeoverMode string          `json:"takeoverMode"`
	Takeover     kontextTakeover `json:"takeover"`
}

// CtxTakeoverControlsDaten speist das Partial ctxTakeoverControls mit genau
// dem produktiven Modus und der produktiven Takeover-Vorschau. Der Fall
// „Registry-Modus fehlt oder unbekannt“ bleibt außerhalb des Partials: Bei
// leerem Modus rendert die Seite weiterhin ihre separate Alert-Zeile.
func (d aufgabenData) CtxTakeoverControlsDaten() ctxTakeoverControlsDaten {
	return ctxTakeoverControlsDaten{TakeoverMode: d.TakeoverMode, Takeover: d.Takeover}
}

// ctxControlsDaten speist das Partial ctxControls (kontextshell.html): das
// produktive GET-Formular mit Rollen-, Format- und Sichtwechsel. Die
// Desktop-URL wird vorab über denselben produktiven Pfad berechnet wie der
// ausdrückliche Desktop-Link (kontextURL mit forceDesktop); Produktion und
// Fixture-Generator füllen dieselben Felder.
type ctxControlsDaten struct {
	ID         string   `json:"id"`
	Roles      []string `json:"roles"`
	Role       string   `json:"role"`
	Format     string   `json:"format"`
	Explain    bool     `json:"explain"`
	Desktop    bool     `json:"desktop"`
	DesktopURL string   `json:"desktopUrl"`
}

// CtxControlsDaten speist das Partial ctxControls mit genau den produktiven
// Auswahlwerten der Kontextseite. Das Partial selbst trägt die
// Rollen-Guard nicht — die Aufrufstelle behält {{if .Roles}} wie bisher.
func (d aufgabenData) CtxControlsDaten() ctxControlsDaten {
	return ctxControlsDaten{
		ID: d.ID, Roles: d.Roles, Role: d.Role, Format: d.Format,
		Explain: d.Explain, Desktop: d.Desktop, DesktopURL: kontextURL(d, true),
	}
}

// ctxTabsDaten speist das Partial ctxTabs (kontextshell.html): die
// Aufgabenbereiche-Navigation mit Verlauf, Beschreibung und dem aktiven
// Kontext-Link. Die Kontext-URL erhält den vollständigen View-State über
// denselben produktiven Pfad wie Retry und Desktop-Link.
type ctxTabsDaten struct {
	ID         string `json:"id"`
	KontextURL string `json:"kontextUrl"`
}

// CtxTabsDaten speist das Partial ctxTabs mit der Aufgaben-ID und der
// produktiven Kontext-URL ohne Desktop-Erzwingung.
func (d aufgabenData) CtxTabsDaten() ctxTabsDaten {
	return ctxTabsDaten{ID: d.ID, KontextURL: kontextURL(d, false)}
}

// kontextGleicherStand verhindert, dass ein erkennbarer Task-, Rollen- oder
// Spaltenwechsel zwischen den beiden lesenden Registry-Aufrufen still zu einer
// gemischten Sicht und einer irreführenden Übernahme wird. Dokument- und
// Config-Änderungen ohne diese Merkmale erkennt die kleine Prüfung nicht;
// die UI behauptet keinen atomaren Snapshot.
func kontextGleicherStand(view *registry.ContextView, kb *registry.KBSuggestView) bool {
	return view != nil && kb != nil &&
		view.Task == kb.Task && view.Role == kb.Role && view.State == kb.State
}

// loadKontext lädt beide Sichten über dieselbe geöffnete Registry wie die
// übrigen Aufgabenseiten. KB-Vorschläge werden nur für die normale Prompt-Sicht
// und nicht für Explain geladen; die aufwendigeren Kontextvergleiche laufen
// damit on demand statt bei jeder Live-Aktualisierung.
func (s *Server) loadKontext(ctx *registry.Ctx, d *aufgabenData, r *http.Request) {
	s.loadKontextWithHook(ctx, d, r, nil)
}

// loadKontextWithHook hält genau eine Testmutation zwischen context und
// kb.suggest möglich. Produktiv ist afterContext immer nil.
func (s *Server) loadKontextWithHook(ctx *registry.Ctx, d *aufgabenData, r *http.Request, afterContext func()) {
	d.Role = r.URL.Query().Get("role")
	d.Explain = r.URL.Query().Get("explain") != ""
	d.Format = r.URL.Query().Get("format")
	if d.Explain || (d.Format != registry.FormatMarkdown && d.Format != registry.FormatMessages) {
		d.Format = registry.FormatMarkdown
	}
	if d.Role == "" && len(d.Roles) > 0 {
		d.Role = d.Roles[0]
	}
	if d.Role == "" {
		return
	}

	args := registry.Args{"task": d.ID, "role": d.Role}
	if d.Explain {
		args["explain"] = "true"
	} else {
		args["format"] = d.Format
	}
	data, err := s.runWith(ctx, "context", args)
	if err != nil {
		d.Err = err.Error()
		return
	}
	view, ok := data.(*registry.ContextView)
	if !ok || view == nil {
		d.Err = "unerwartete Antwort von context"
		return
	}
	d.View = view
	d.Tokens, d.StableTokens = view.Tokens, view.StableTokens
	d.MessageCount = len(view.Messages)
	d.BlockCount = len(view.Blocks)
	if view.Explain != nil {
		d.Report = view.Explain.Text()
	}
	if d.Format == registry.FormatMessages {
		d.Messages = kontextMessageViews(view.Messages)
		d.Tokens, d.StableTokens = kontextMessageTokens(view.Messages)
	}
	if d.Explain {
		return
	}
	if afterContext != nil {
		afterContext()
	}

	data, err = s.runWith(ctx, "kb.suggest", registry.Args{"task": d.ID, "role": d.Role})
	if err != nil {
		d.KBError = err.Error()
		return
	}
	kb, ok := data.(*registry.KBSuggestView)
	if !ok || kb == nil {
		d.KBError = "unerwartete Antwort von kb.suggest"
		return
	}
	if !kontextGleicherStand(view, kb) {
		d.KBError = kbStandMismatchMeldung
		return
	}
	d.KB = kb
	d.TakeoverMode, d.Takeover = kontextTakeoverView(kb)
}
