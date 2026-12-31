package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/meander-ai/gewerk/internal/assemble"
	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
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
			{Name: "role", Type: TypeStr, Required: true, Desc: "Rolle, deren Leserecht in dieser Spalte gilt"},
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
	// ohnehin über ihre Layer (Rollen-/Spalten-Kaskade) im Kontext hat.
	// Sie werden gemeldet, statt einen Schein-Mehrwert zu behaupten: ein
	// `kb:`-Verweis auf sie änderte den Prompt nicht (collect entdoppelt
	// über `seen`). Darum stehen sie nicht in Suggestions.
	AlreadyInContext []KBSuggestion `json:"already_in_context,omitempty"`

	// AlreadyReferenced sind Dokumente, die das `kb:` des Tasks schon
	// referenziert. Sie werden nicht noch einmal vorgeschlagen.
	AlreadyReferenced []string `json:"already_referenced,omitempty"`
}

// KBSuggestion ist ein einzelner Vorschlag mit nachvollziehbarer Begründung.
type KBSuggestion struct {
	Path  string `json:"path"`
	Score int    `json:"score"`
	// Reason benennt die übereinstimmenden Begriffe und wo sie im Dokument
	// stehen — der Grund, aus dem der Score entsteht.
	Reason string `json:"reason"`
	// ContextVia ist der Layer, über den die Rolle das Dokument ohnehin im
	// Kontext hat. Nur gesetzt in AlreadyInContext.
	ContextVia string `json:"context_via,omitempty"`
}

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
			if !referenced[m] {
				referenced[m] = true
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
	return v, nil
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
		b.WriteString("\ndirekt übernehmbar in das frontmatter der task-datei:\n\n")
		b.WriteString("kb:\n")
		for _, s := range v.Suggestions {
			fmt.Fprintf(&b, "  - %s\n", kbYAMLScalar(s.Path))
		}
	}
	if len(v.AlreadyInContext) > 0 {
		b.WriteString("\nbereits über die layer im kontext — ein `kb:`-verweis änderte den prompt nicht:\n")
		for _, s := range v.AlreadyInContext {
			fmt.Fprintf(&b, "  - %s  score %d  (layer %q)\n", s.Path, s.Score, s.ContextVia)
			fmt.Fprintf(&b, "    %s\n", s.Reason)
		}
	}
	if len(v.Suggestions) == 0 {
		b.WriteString("\nalle treffer sind bereits über die layer im kontext; nichts zu übernehmen.\n")
	}
	return b.String()
}
