package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/meander-ai/gewerk/internal/assemble"
	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/render"
	"github.com/meander-ai/gewerk/internal/scope"
	"github.com/meander-ai/gewerk/internal/task"
)

// `kb suggest` ist das Gegenstück zu §4.7: "Kein Agent durchsucht die KB zur
// Prompt-Bauzeit". Das Kommando durchsucht sie auch nicht im Lauf — es läuft
// offline, streng lesend und deterministisch, und schlägt einem *Menschen*
// Verweise vor. Die Entscheidung landet im Task-Dokument, nicht im Lauf.
//
// Bewusst in einer eigenen Datei registriert (init-Append wie adr.go,
// sprint.go), damit parallele Arbeit nicht dieselbe Registry-Stelle berührt.
func init() {
	commands = append(commands, Command{
		Name:    "kb.suggest",
		Summary: "schlägt offline und lesend KB-Verweise für eine Aufgabe vor",
		Args: []Arg{
			{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe"},
			{Name: "role", Type: TypeStr, Positional: true, Desc: "Rolle, deren Leserecht in dieser Spalte gilt; ohne Angabe gilt der assignee der Aufgabe"},
		},
		NeedsProject: true,
		// §4.7: die Entscheidung landet im Dokument, nicht im Lauf. Ein Agent,
		// der Vorschläge erhielte, läge einen Schritt davon, sie selbst ins
		// Frontmatter zu schreiben — dann suchte die KB zur Prompt-Bauzeit
		// doch, nur über einen Umweg. Deshalb: nur für Menschen.
		AgentVisible: false,
		Effect: func(c *Ctx, a Args) (any, error) {
			return kbSuggest(c, a)
		},
		Human: kbSuggestHuman,
	})
}

// KBSuggestView ist die Antwort von `kb suggest`.
type KBSuggestView struct {
	Task  string `json:"task"`
	Role  string `json:"role"`
	State string `json:"state"`

	// Suggestions ist die rangierte Liste der Vorschläge, beste zuerst.
	// Stabil sortiert: Score absteigend, bei Gleichstand der Pfad
	// aufsteigend. Leer (nicht nil), wenn nichts passt — ein leerer
	// Bericht ist ein normales Ergebnis, kein Fehler.
	Suggestions []KBSuggestion `json:"suggestions"`

	// AlreadyInContext nennt Treffer, die die Rolle in dieser Spalte
	// ohnehin über ihre Layer im Kontext hat und bei denen ein zusätzlicher
	// `kb:`-Verweis den gerenderten Kontext nachweislich nicht ändert
	// (Blöcke und Markdown mit und ohne Verweis verglichen, siehe
	// kbRefWirkung). Treffer, bei denen der Verweis etwas ändern würde —
	// etwa eine Verschiebung in ein früher stehendes taskRefs —, stehen
	// stattdessen in Suggestions mit Begründung.
	AlreadyInContext []KBSuggestion `json:"already_in_context,omitempty"`

	// AlreadyReferenced sind Dokumente, die das `kb:` des Tasks schon
	// referenziert und die diese Rolle lesen darf. Zur Entdopplung zählen
	// alle Treffer der Referenzen; sichtbar werden nur lesbare Pfade, damit
	// ein Glob wie `docs/**` keine deny-ausgeschlossenen Pfade auflistet.
	AlreadyReferenced []string `json:"already_referenced,omitempty"`

	// TakeOver bildet den Übernehmen-Block ab, den die Human-Ausgabe
	// ausgibt. Nil, wenn es nichts zu übernehmen gibt.
	TakeOver *KBTakeOver `json:"take_over,omitempty"`
}

// KBSuggestion ist ein einzelner Vorschlag mit nachvollziehbarer Begründung.
type KBSuggestion struct {
	Path  string `json:"path"`
	Score int    `json:"score"`
	// Reason benennt die übereinstimmenden Begriffe und wo sie im Dokument
	// stehen — der Grund, aus dem der Score entsteht. Bei Treffern, die
	// schon im Kontext liegen, aber durch den Verweis verschoben würden,
	// kommt die Verschiebung als Grund hinzu.
	Reason string `json:"reason"`
	// ContextVia ist der Layer, über den die Rolle das Dokument ohnehin im
	// Kontext hat. Nur gesetzt in AlreadyInContext.
	ContextVia string `json:"context_via,omitempty"`
}

// KBTakeOver ist die Übernahmestruktur des Human-Blocks und seines
// JSON-Abbilds.
type KBTakeOver struct {
	// Mode sagt, wie übernommen wird: "create" legt einen neuen
	// `kb:`-Schlüssel mit vollständigem Block an, "append" ergänzt unter
	// einem vorhandenen Schlüssel nur die neuen Einträge.
	Mode string `json:"mode"` // kbModeCreate | kbModeAppend
	// Entries sind in beiden Modi nur die neuen Vorschlagspfade. Bei
	// "append" werden die Original-Einträge bewusst nicht wiederholt: So
	// erscheint kein gesperrter Originalverweis in der Ausgabe. Die
	// Human-Ausgabe verlangt dann eine manuelle Übernahme, weil vorhandene
	// Blöcke unterschiedliche YAML-Stile und Einrückungen haben können.
	Entries []string `json:"entries"`
}

const (
	kbModeCreate = "create"
	kbModeAppend = "append"
)

// Die Bewertung ist bewusst einfach und nachzählbar: jeder Begriff aus Titel
// oder Text der Aufgabe, der im Dokument vorkommt, zählt — je nachdem, wo.
// Begriffe aus dem Aufgabentitel wiegen doppelt, er sagt am stärksten, worum
// es geht. Kein LLM, keine Uhr, keine Zufallsreihenfolge.
const (
	kbWeightPath    = 3 // Begriff steht im Pfad
	kbWeightHeading = 2 // Begriff steht in der ersten Überschrift
	kbWeightContent = 1 // Begriff steht im Text
	kbTitleBoost    = 2 // ... und stammt aus dem Aufgabentitel
	// kbMinScore verwirft Treffer, die nur aus einem einzelnen Textbegriff
	// bestehen: ein Treffer braucht einen nachvollziehbaren Grund, und der
	// ist ein Begriff aus dem Titel oder ein Begriff in Pfad/Überschrift.
	kbMinScore = 2
	// kbSuggestLimit begrenzt die Zahl der Vorschläge je Liste.
	kbSuggestLimit = 5
)

func kbSuggest(c *Ctx, a Args) (*KBSuggestView, error) {
	id, roleName := a.Str("task"), a.Str("role")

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
	tk, err := task.Find(c.Project.TasksDir(), id)
	if err != nil {
		return nil, &engine.Error{
			Code:    engine.CodeNoSuchTask,
			Message: err.Error(),
			Hint:    "die Vorschläge rechnen mit Titel und Text der Task-Datei",
		}
	}
	// Ohne explizite Rollenangabe gilt der assignee der Aufgabe.
	if roleName == "" {
		roleName = tk.Assignee
		if roleName == "" {
			return nil, missingRole(id)
		}
	}
	if _, ok := c.Project.Config.Roles[roleName]; !ok {
		return nil, &engine.Error{
			Code:    engine.CodeNoSuchRole,
			Message: fmt.Sprintf("rolle %q ist nicht definiert", roleName),
			Hint:    "bekannt: " + strings.Join(c.Project.Config.RoleNames(), ", "),
		}
	}

	tree, err := assemble.Walk(c.Project.Root)
	if err != nil {
		return nil, err
	}
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	// Derselbe Aufbau wie `context`: assemble.Build löst die Access-Kaskade
	// für task+role+state auf (inklusive deny und task grant) und liefert
	// zugleich, welche Dokumente die Layer ohnehin in den Kontext legen.
	res, err := assemble.Build(assemble.Request{
		Tree: tree, Config: c.Project.Config, Task: tk,
		State: pt.State, Role: roleName, Events: evs,
	})
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeConfigInvalid, Message: err.Error()}
	}

	// Schon im Kontext: Pfad -> Layer-Typ. Wie collect entdoppelt über
	// `seen` zählt der erste Layer, der das Dokument hereinholt.
	inContext := map[string]string{}
	for _, l := range res.Input.Layers {
		for _, d := range l.Docs {
			if _, seen := inContext[d.Path]; !seen {
				inContext[d.Path] = l.Type
			}
		}
	}

	// `kb:`-Referenzen auflösen (§4.7, Priorität 1) — dieselbe Lesart wie
	// assemble.taskRefPatterns: ein Eintrag ohne Endung, der nichts trifft,
	// versucht zusätzlich `.md`.
	referenced := map[string]bool{}
	var refList []string
	for _, r := range tk.KB {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		p := scope.Pattern{Glob: r, Source: "task.kb[]"}
		matches := tree.Match([]scope.Pattern{p})
		if len(matches) == 0 && filepath.Ext(r) == "" {
			p.Glob = r + ".md"
			matches = tree.Match([]scope.Pattern{p})
		}
		for _, m := range matches {
			if referenced[m] {
				continue
			}
			// Zur Entdopplung zählt jeder Treffer der Referenz. Sichtbar
			// werden nur Pfade, die diese Rolle in dieser Spalte lesen
			// darf: ein Glob wie `docs/**` darf keine deny- oder
			// grant-ausgeschlossenen Pfade auflisten, die der Kontext nie
			// zeigen würde.
			referenced[m] = true
			if res.Access.CanRead(m) {
				refList = append(refList, m)
			}
		}
	}
	sort.Strings(refList)

	// Die eigene Task-Datei ist die Frage, nicht ein Kandidat.
	ownFile := ""
	if rel, err := filepath.Rel(c.Project.Root, tk.Path); err == nil {
		ownFile = filepath.ToSlash(rel)
	}

	// Ob ein `kb:`-Schlüssel existiert, entscheidet das Frontmatter selbst
	// (task.LoadFront/Front.Has), nicht len(tk.KB): auch ein leerer
	// Schlüssel (`kb:` oder `kb: []`) zählt als vorhanden. Schlägt das
	// Lesen fehl — die Datei lud vorhin über task.Find bereits —, gilt die
	// konservative Lesart über die geparste Liste.
	hasKBKey := len(tk.KB) > 0
	if front, _, err := task.LoadFront(tk.Path); err == nil {
		hasKBKey = front.Has("kb")
	}

	v := &KBSuggestView{
		Task: id, Role: roleName, State: pt.State,
		Suggestions:       []KBSuggestion{},
		AlreadyReferenced: refList,
	}

	for _, f := range tree.Files {
		// Bereits referenziert wird nicht doppelt vorgeschlagen.
		if referenced[f] {
			continue
		}
		if f == ownFile {
			continue
		}
		// Der Framework-eigene Zustand unter .gewerk/ (Log, Läufe, Config)
		// ist keine Wissensbasis (§3); ein Verweis dorthin wäre Rauschen.
		if strings.HasPrefix(f, brand.Dir+"/") {
			continue
		}
		// Die Sichtbarkeitsgrenze ist genau die des Kontexts: CanRead
		// inklusive deny und task grant.
		if !res.Access.CanRead(f) {
			continue
		}
		content, err := kbReadDoc(filepath.Join(c.Project.Root, filepath.FromSlash(f)))
		if err != nil {
			// Nicht lesbar, zu groß (assemble.MaxDocBytes) oder kein Text:
			// in den Kontext könnte die Datei ohnehin nicht.
			continue
		}
		score, reason := kbScore(tk.Title, tk.Body, f, kbHeading(content), content)
		if score < kbMinScore {
			continue
		}
		s := KBSuggestion{Path: f, Score: score, Reason: reason}
		if via, ok := inContext[f]; ok {
			// Nicht pauschal als wertlos einsortieren: Steht taskRefs vor
			// dem bisherigen Layer, verschiebt ein zusätzlicher Verweis das
			// Dokument nach vorn — Kind/Stable und damit das Cache-Präfix
			// können sich ändern. Darum wird der Kontext mit und ohne den
			// Verweis gerendert und verglichen (ADR 0030). Nur nachweislich
			// unveränderte Treffer bleiben als already_in_context
			// gekennzeichnet; jede echte Änderung wird ein Vorschlag mit
			// Begründung. Ein Fehler des Vergleichs wird nach oben
			// propagiert, nie als Gleichheit behandelt.
			changed, note, err := kbRefWirkung(c, tree, res, tk, pt.State, roleName, evs, f, via)
			if err != nil {
				return nil, &engine.Error{Code: engine.CodeConfigInvalid,
					Message: fmt.Sprintf("kontextvergleich für %s fehlgeschlagen: %s", f, err)}
			}
			if changed {
				s.Reason = reason + "; " + note
				v.Suggestions = append(v.Suggestions, s)
				continue
			}
			s.ContextVia = via
			v.AlreadyInContext = append(v.AlreadyInContext, s)
			continue
		}
		v.Suggestions = append(v.Suggestions, s)
	}

	kbRank(v.Suggestions)
	kbRank(v.AlreadyInContext)
	if len(v.Suggestions) > kbSuggestLimit {
		v.Suggestions = v.Suggestions[:kbSuggestLimit]
	}
	if len(v.AlreadyInContext) > kbSuggestLimit {
		v.AlreadyInContext = v.AlreadyInContext[:kbSuggestLimit]
	}

	// Die Übernahmestruktur nennt nur die neuen Vorschlagspfade. Bei
	// vorhandenem `kb:`-Schlüssel (auch leerem) ist der Modus "append":
	// Die Original-Einträge werden nicht wiederholt, und die Human-Ausgabe
	// verweist auf die manuelle Übernahme in die rangierte Liste. So bleibt
	// jeder vorhandene YAML-Stil unangetastet und kein gesperrter
	// Originalverweis erscheint. Ohne Schlüssel wird ein vollständiger
	// neuer Block ausgegeben ("create").
	if len(v.Suggestions) > 0 {
		to := &KBTakeOver{Mode: kbModeCreate}
		if hasKBKey {
			to.Mode = kbModeAppend
		}
		for _, s := range v.Suggestions {
			to.Entries = append(to.Entries, s.Path)
		}
		v.TakeOver = to
	}
	return v, nil
}

// kbRefWirkung prüft, was ein zusätzlicher `kb:`-Verweis auf path im
// gerenderten Kontext ändern würde. Dazu wird derselbe Kontext ein zweites
// Mal gebaut — mit dem Verweis in der `kb:`-Liste der Aufgabe — und beides
// verglichen: die Blöcke (Kind, Stable, Reihenfolge, Inhalt) und das
// Markdown. Nur ein byte- und inhaltsgleicher Kontext rechtfertigt die
// Einstufung als "bereits im Kontext"; jede echte Änderung ist ein
// Vorschlag mit Begründung. Ein Fehler des zweiten Builds wird als error
// zurückgegeben und nie als nachweisliche Gleichheit behandelt.
func kbRefWirkung(c *Ctx, tree *assemble.Tree, res *assemble.Result, tk *task.Task, state, roleName string, evs []event.Event, path, via string) (bool, string, error) {
	clone := *tk
	clone.KB = append(append([]string(nil), tk.KB...), path)
	res2, err := assemble.Build(assemble.Request{
		Tree: tree, Config: c.Project.Config, Task: &clone,
		State: state, Role: roleName, Events: evs,
	})
	if err != nil {
		return false, "", err
	}
	blocksBefore := render.Blocks(res.Input)
	blocksAfter := render.Blocks(res2.Input)
	if render.Markdown(res.Input) == render.Markdown(res2.Input) &&
		reflect.DeepEqual(blocksBefore, blocksAfter) {
		return false, "", nil
	}
	// Wo steht das Dokument nach dem Verweis?
	newVia := via
	for _, l := range res2.Input.Layers {
		for _, d := range l.Docs {
			if d.Path == path {
				newVia = l.Type
			}
		}
	}
	if newVia == via {
		return true, "würde den gerenderten kontext ändern (blöcke oder markdown)", nil
	}
	// Die Begründung nennt nur, was der Vergleich tatsächlich gesehen hat:
	// nicht jeder Layerwechsel ändert Stable oder die Präfixlänge, darum
	// werden beide aus den Blöcken abgeleitet statt pauschal behauptet.
	note := fmt.Sprintf("würde das dokument von layer %q nach %q verschieben", via, newVia)
	var facts []string
	if sb, sa, ok := kbBlockStable(blocksBefore, blocksAfter, path); ok && sb != sa {
		facts = append(facts, fmt.Sprintf("stable %t→%t", sb, sa))
	}
	if pb, pa := render.StablePrefix(blocksBefore), render.StablePrefix(blocksAfter); pb != pa {
		facts = append(facts, fmt.Sprintf("cache-präfix %d→%d blöcke", pb, pa))
	}
	if len(facts) > 0 {
		note += " (" + strings.Join(facts, ", ") + ")"
	}
	return true, note, nil
}

// kbBlockStable sucht den Block des Dokuments in beiden Blocklisten und
// liefert dessen Stable-Flag vorher und nachher.
func kbBlockStable(before, after []render.Block, path string) (bool, bool, bool) {
	find := func(blocks []render.Block) (bool, bool) {
		for _, b := range blocks {
			if b.Title == path {
				return b.Stable, true
			}
		}
		return false, false
	}
	sb, okBefore := find(before)
	sa, okAfter := find(after)
	return sb, sa, okBefore && okAfter
}

// kbRank sortiert stabil: Score absteigend, bei Gleichstand der Pfad
// aufsteigend. Eine Map-Reihenfolge darf hier nie durchscheinen.
func kbRank(list []KBSuggestion) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].Score != list[j].Score {
			return list[i].Score > list[j].Score
		}
		return list[i].Path < list[j].Path
	})
}

// kbReadDoc liest ein Kandidatendokument unter denselben Grenzen, die
// assemble.readDoc für den Kontext anlegt: Größenlimit und Lesbarkeit.
// Zusätzlich werden Nicht-Text-Dateien verworfen — ein Bild ist kein
// Dokument, aus dem man Begriffe ziehen kann.
func kbReadDoc(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st.Size() > assemble.MaxDocBytes {
		return "", fmt.Errorf("zu groß: %d KiB (Grenze %d KiB)", st.Size()/1024, assemble.MaxDocBytes/1024)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(raw) {
		return "", fmt.Errorf("kein Text (ungültiges UTF-8)")
	}
	return string(raw), nil
}

var kbHeadingRE = regexp.MustCompile(`(?m)^#{1,6}[ \t]+(.+?)[ \t#]*$`)

// kbHeading liefert die erste ATX-Überschrift des Dokuments. Sie ist der
// Titel, den ein Mensch dem Dokument geben würde — ein stärkeres Signal als
// der laufende Text.
func kbHeading(content string) string {
	m := kbHeadingRE.FindStringSubmatch(content)
	if m == nil {
		return ""
	}
	return m[1]
}

// kbStopwords sind Wörter, die in jedem Text vorkommen und deshalb nichts
// über Relevanz aussagen. Die Liste ist klein und fest — erweiterbar nur mit
// Begründung, sonst wird das Ranking undurchsichtig.
var kbStopwords = map[string]bool{
	"der": true, "die": true, "das": true, "den": true, "dem": true, "des": true,
	"und": true, "oder": true, "aber": true, "mit": true, "für": true, "auf": true,
	"von": true, "vom": true, "zu": true, "zum": true, "zur": true, "in": true,
	"im": true, "am": true, "an": true, "aus": true, "bei": true, "nach": true,
	"vor": true, "über": true, "unter": true, "ist": true, "sind": true, "war": true,
	"wird": true, "werden": true, "nicht": true, "kein": true, "keine": true,
	"auch": true, "als": true, "wie": true, "hier": true, "diese": true,
	"dieser": true, "dieses": true, "einen": true, "einer": true, "einem": true,
	"man": true, "kann": true, "soll": true, "muss": true, "sein": true,
	"the": true, "and": true, "or": true, "but": true, "with": true, "for": true,
	"on": true, "of": true, "to": true, "at": true, "by": true, "from": true,
	"is": true, "are": true, "was": true, "be": true, "not": true, "no": true,
	"this": true, "that": true, "these": true, "those": true, "it": true,
	"its": true, "we": true, "you": true, "they": true, "can": true, "will": true,
	"how": true, "what": true, "when": true, "where": true, "who": true,
	"why": true, "all": true, "any": true, "each": true, "into": true,
	"about": true, "over": true, "between": true, "through": true,
	"before": true, "after": true, "out": true, "off": true, "then": true,
	"than": true, "too": true, "very": true, "just": true, "also": true,
	"new": true, "use": true, "used": true, "using": true, "via": true,
	"per": true, "docs": true, "doc": true, "md": true, "markdown": true,
	"http": true, "https": true, "www": true, "com": true, "org": true,
}

// kbTokens zerlegt einen Text in seine Bedeutung tragenden Begriffe:
// kleingeschrieben, ohne Stoppwörter und ohne Schnipsel unter drei
// Buchstaben. Eine Menge, keine Folge — die Reihenfolge im Text sagt über
// Relevanz nichts.
func kbTokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		w := strings.ToLower(f)
		if utf8.RuneCountInString(w) < 3 || kbStopwords[w] {
			continue
		}
		out[w] = true
	}
	return out
}

// kbScore vergleicht Aufgabe und Dokument und liefert den Score samt
// Begründung. Jeder gemeinsame Begriff zählt genau einmal — dort, wo er im
// Dokument am stärksten steht (Pfad vor Überschrift vor Text).
func kbScore(taskTitle, taskBody, path, heading, content string) (int, string) {
	titleTerms := kbTokens(taskTitle)
	bodyTerms := kbTokens(taskBody)
	pathTerms := kbTokens(path)
	headTerms := kbTokens(heading)
	contentTerms := kbTokens(content)

	type match struct {
		term   string
		where  string
		points int
	}
	var matches []match
	score := 0
	for term := range titleTerms {
		points, where := kbWhere(term, pathTerms, headTerms, contentTerms)
		if points == 0 {
			continue
		}
		points *= kbTitleBoost
		score += points
		matches = append(matches, match{term, where, points})
	}
	for term := range bodyTerms {
		if titleTerms[term] {
			continue // schon über den Titel gezählt
		}
		points, where := kbWhere(term, pathTerms, headTerms, contentTerms)
		if points == 0 {
			continue
		}
		score += points
		matches = append(matches, match{term, where, points})
	}

	// Die Begründung ist deterministisch: Punkte absteigend, bei Gleichstand
	// der Begriff aufsteigend — nie die Map-Reihenfolge.
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].points != matches[j].points {
			return matches[i].points > matches[j].points
		}
		return matches[i].term < matches[j].term
	})
	parts := make([]string, 0, len(matches))
	for _, m := range matches {
		parts = append(parts, fmt.Sprintf("%s (%s)", m.term, m.where))
	}
	return score, "begriffe: " + strings.Join(parts, ", ")
}

// kbWhere sagt, wo ein Begriff im Dokument steht, und gewichtet den Ort.
func kbWhere(term string, path, head, content map[string]bool) (int, string) {
	switch {
	case path[term]:
		return kbWeightPath, "pfad"
	case head[term]:
		return kbWeightHeading, "titel"
	case content[term]:
		return kbWeightContent, "text"
	}
	return 0, ""
}

var kbPlainYAML = regexp.MustCompile(`^[A-Za-z0-9_./+~-]+$`)

// kbYAMLScalar schreibt einen Pfad als YAML-Skalar: plain, wenn er es
// verträgt, sonst doppelgequotet. Der Block soll unverändert in ein
// Frontmatter übernehmen lassen.
func kbYAMLScalar(s string) string {
	if kbPlainYAML.MatchString(s) {
		return s
	}
	return strconv.Quote(s)
}

func kbSuggestHuman(val any) string {
	v := val.(*KBSuggestView)
	var b strings.Builder
	fmt.Fprintf(&b, "task %s · rolle %s · spalte %s\n", v.Task, v.Role, v.State)
	if len(v.AlreadyReferenced) > 0 {
		fmt.Fprintf(&b, "bereits in `kb:` referenziert, nicht erneut vorgeschlagen: %s\n",
			strings.Join(v.AlreadyReferenced, ", "))
	}
	if len(v.Suggestions) == 0 && len(v.AlreadyInContext) == 0 {
		b.WriteString("\nkeine treffer: kein lesbares dokument teilt begriffe mit titel oder text der aufgabe.\n")
		return b.String()
	}
	if len(v.Suggestions) > 0 {
		b.WriteString("\nvorschläge (rangiert, mit begründung):\n")
		for i, s := range v.Suggestions {
			fmt.Fprintf(&b, "  %d. %s  score %d\n", i+1, s.Path, s.Score)
			fmt.Fprintf(&b, "     %s\n", s.Reason)
		}
		if v.TakeOver != nil {
			if v.TakeOver.Mode == kbModeAppend {
				// Vorhandene kb-Blöcke können Flow-Stil oder eine andere
				// Einrückung haben. Eine feste YAML-Ergänzungsliste wäre
				// darin nicht allgemein parsebar; die Übernahme bleibt
				// deshalb ausdrücklich Handarbeit an der rangierten Liste.
				b.WriteString("\ndie vorschläge oben manuell in die vorhandene `kb:`-liste übernehmen; deren YAML-schreibweise und vorhandene einträge bleiben unverändert.\n")
			} else {
				b.WriteString("\ndirekt übernehmbar in das frontmatter der task-datei:\n\n")
				b.WriteString("kb:\n")
				for _, e := range v.TakeOver.Entries {
					fmt.Fprintf(&b, "  - %s\n", kbYAMLScalar(e))
				}
			}
		}
	}
	if len(v.AlreadyInContext) > 0 {
		b.WriteString("\nbereits über die layer im kontext — mit zusätzlichem `kb:`-verweis unverändert gerendert (blöcke und markdown verglichen):\n")
		for _, s := range v.AlreadyInContext {
			fmt.Fprintf(&b, "  - %s  score %d  (layer %q)\n", s.Path, s.Score, s.ContextVia)
			fmt.Fprintf(&b, "    %s\n", s.Reason)
		}
	}
	if len(v.Suggestions) == 0 {
		b.WriteString("\nalle treffer bleiben mit zusätzlichem verweis unverändert im kontext; nichts zu übernehmen.\n")
	}
	return b.String()
}
