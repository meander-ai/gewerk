package assemble

import (
	"fmt"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/scope"
)

// Die Marken aus §5.3.
const (
	MarkIn   = "ok" // aufgenommen
	MarkOut  = "--" // verworfen
	MarkWarn = "!!" // aufgenommen, aber eingeschränkt
)

// MaxDenyLines begrenzt die Sperrliste in der Ausgabe. Wird sie länger, sind
// die Muster zu weit gefasst — und das ist selbst die nützlichere Auskunft.
const MaxDenyLines = 12

// MaxMissLines begrenzt die Liste der Dateien, die ein anderer Scope
// abdeckt, diese Rolle aber nicht bekommt.
const MaxMissLines = 12

// Cont ist eine Folgezeile zu einem Eintrag.
//
// §5.3 zeigt sie ausdrücklich: ein Schreibrecht wird gewährt *und* im selben
// Atemzug vom Zustand eingeschränkt. Das sind zwei Entscheidungen zu einem
// Eintrag, und "eine Zeile pro Entscheidung" heißt dann zwei Zeilen.
type Cont struct {
	Mark   string `json:"mark"`
	Reason string `json:"reason"`
}

// Entry ist eine Zeile des Berichts — über eine Datei oder über ein Muster.
type Entry struct {
	Path   string `json:"path"`
	Mark   string `json:"mark"`
	Reason string `json:"reason"`
	Tokens int    `json:"tokens,omitempty"`
	Cont   []Cont `json:"cont,omitempty"`
}

// Report ist die Antwort von `context --explain`.
//
// Vorbild ist laut §5.3 der CSS-Inspektor, nicht die Kaskade: das berechnete
// Ergebnis plus jede Regel, die mitgesprochen hat, mit Verwerfungsgrund.
type Report struct {
	Task  string `json:"task"`
	Role  string `json:"role"`
	State string `json:"state"`

	// Files sind die Entscheidungen über einzelne Dateien.
	Files []Entry `json:"files"`
	// Writes sind die Entscheidungen über Schreibmuster.
	Writes []Entry `json:"writes,omitempty"`
	// Missed sind Dateien, die ein anderer Scope abdeckt, diese Rolle aber
	// nicht bekommt.
	Missed []Entry `json:"missed,omitempty"`
	// Denied sind die Dateien, die die Sperrliste erwischt hat.
	Denied []Entry `json:"denied,omitempty"`

	// Tokens ist die geschätzte Gesamtgröße des aufgenommenen Kontexts.
	// Cascade nennt die Ebenen, die mitgesprochen haben (ADR 0017).
	Cascade []CascadeLine `json:"cascade,omitempty"`

	Tokens int `json:"tokens"`
	// StableTokens ist der Anteil, der über Läufe hinweg gleich bleibt —
	// §4.7 nennt das cachefähige Präfix den größten Kostenhebel im System.
	StableTokens int `json:"stable_tokens"`

	cfg      *config.Config
	roleRead scope.Set
	seen     map[string]bool
}

func (r *Report) add(e Entry) {
	if r.seen == nil {
		r.seen = map[string]bool{}
	}
	if r.seen[e.Path] {
		return
	}
	r.seen[e.Path] = true
	r.Files = append(r.Files, e)
}

// reasonOut nennt den Grund, aus dem eine Datei draußen bleibt — und zwar
// nicht bloß "fehlt", sondern welche Regel sie ausgeschlossen hat.
//
// §5.3 verlangt genau das: "brain/patterns/forms.md -- nicht in scope
// (analysis-only)". Dafür braucht es eine Rückwärtssuche über *alle* Scopes,
// auch die, welche die fragende Rolle nicht hat.
//
// Zwei Fälle, die sich anfühlen wie einer und es nicht sind: die Rolle hatte
// den Pfad nie — oder sie hätte ihn, und der Zustand hat ihn genommen. Beide
// gleich zu melden wäre die falsche Auskunft: der Leser prüfte seinen Grant,
// während die Ursache im Zustand liegt.
func (r *Report) reasonOut(path string) string {
	if r.cfg != nil && r.roleRead.Contains(path) {
		return fmt.Sprintf("nicht in scope (state=%s verengt; die Rolle hätte den Pfad)", r.State)
	}
	return notInScope(r.cfg, path)
}

func notInScope(c *config.Config, path string) string {
	if c == nil {
		return "nicht in scope"
	}
	owners := c.ScopeOwners(path)
	if len(owners) == 0 {
		return "nicht in scope (kein Scope deckt diesen Pfad ab)"
	}
	var via []string
	for _, o := range owners {
		if bundles := c.BundlesWith(o); len(bundles) > 0 {
			via = append(via, fmt.Sprintf("%s über %s", o, strings.Join(bundles, "/")))
			continue
		}
		via = append(via, o)
	}
	return "nicht in scope (nur " + strings.Join(via, ", ") + ")"
}

// finish ergänzt die Entscheidungen, die nicht beim Einsammeln der Dokumente
// anfallen: Schreibmuster und Sperrliste.
func (r *Report) finish(c *config.Config, t *Tree, access scope.Access, state string) {
	sort.SliceStable(r.Files, func(i, j int) bool { return r.Files[i].Path < r.Files[j].Path })

	readonly := c.States[state].Readonly

	// Schreibrechte werden als Muster ausgewiesen, nicht als Dateiliste —
	// §5.3 zeigt `src/web/**` als eine Zeile. Eine Aufzählung aller Dateien
	// darunter beantwortete die Frage "darf ich hier schreiben" schlechter.
	for _, p := range c.RoleWritePatterns(r.Role) {
		e := Entry{Path: p.Glob, Mark: MarkIn, Reason: p.Source + " -> write"}
		if readonly {
			e.Cont = append(e.Cont, Cont{Mark: MarkWarn, Reason: "schreibgeschützt: state=" + state})
		}
		// Seit der Kaskade (ADR 0017) kann eine Gewährung von mehr als einer
		// Stelle zurückgenommen werden. Wird nur die eine gezeigt, die man
		// schon kennt, sucht man die andere in der Rolle — und dort steht
		// sie nicht.
		if !access.Write.Contains(probeOf(p.Glob)) {
			for _, l := range r.Cascade {
				// Auch neben `readonly`: beide Gründe gelten, und wer nur
				// den einen sieht, hebt ihn auf und wundert sich.
				if by := narrowedBy(l); by != "" {
					e.Cont = append(e.Cont, Cont{Mark: MarkWarn,
						Reason: "verengt durch " + by + " — kein Schreibrecht mehr"})
					break
				}
			}
		}
		r.Writes = append(r.Writes, e)
	}

	// Dateien, die ein Scope des Projekts abdeckt, diese Rolle aber nicht
	// bekommt. §5.3 zeigt genau so eine Zeile:
	//
	//	brain/patterns/forms.md    --  nicht in scope (analysis-only)
	//
	// Ohne sie beantwortete --explain nur "was ist drin", nicht "warum ist
	// das nicht drin" — und die zweite Frage ist nach einem schiefgelaufenen
	// Lauf meist die dringendere. Es werden nur Pfade gemeldet, die
	// überhaupt ein Scope abdeckt; alles andere wäre eine Aufzählung des
	// Repos.
	missed := 0
	for _, f := range t.Files {
		if r.seen[f] || access.CanRead(f) {
			continue
		}
		if _, blocked := access.Deny.Blocks(f); blocked {
			continue // die Sperrliste bekommt eigene Zeilen
		}
		if len(c.ScopeOwners(f)) == 0 {
			continue
		}
		missed++
		if len(r.Missed) < MaxMissLines {
			r.Missed = append(r.Missed, Entry{Path: f, Mark: MarkOut, Reason: r.reasonOut(f)})
		}
	}
	if missed > len(r.Missed) {
		r.Missed = append(r.Missed, Entry{
			Path: fmt.Sprintf("… und %d weitere", missed-len(r.Missed)),
			Mark: MarkOut, Reason: "nicht in scope",
		})
	}

	// Übersprungene Symlinks bekommen eine Zeile, sofern ein Scope sie
	// abdeckt. Sie stillschweigend wegzulassen wäre derselbe Fehler wie oben:
	// ein ganzes verlinktes docs/ fehlte im Kontext, und das Kommando, dessen
	// Aufgabe "was hat er eigentlich gesehen" ist, sagte nichts dazu.
	for _, l := range t.Symlinks {
		if r.seen[l] || len(c.ScopeOwners(l)) == 0 {
			continue
		}
		r.Missed = append(r.Missed, Entry{
			Path: l, Mark: MarkOut,
			Reason: "symlink wird nicht verfolgt (könnte aus dem Projekt hinausführen)",
		})
	}

	// Die Sperrliste bekommt eigene Zeilen. Sie ist die Sicherheitsgrenze;
	// was sie erwischt hat, gehört sichtbar gemacht, auch wenn kein Scope die
	// Datei je hereingelassen hätte.
	n := 0
	for _, f := range t.Files {
		pat, blocked := access.Deny.Blocks(f)
		if !blocked || r.seen[f] {
			continue
		}
		n++
		if len(r.Denied) < MaxDenyLines {
			r.Denied = append(r.Denied, Entry{Path: f, Mark: MarkOut, Reason: "deny: " + pat.Source})
		}
	}
	if n > len(r.Denied) {
		r.Denied = append(r.Denied, Entry{
			Path: fmt.Sprintf("… und %d weitere", n-len(r.Denied)),
			Mark: MarkOut, Reason: "deny",
		})
	}
}

// Text rendert den Bericht in der Form aus §5.3: eine Zeile pro Entscheidung,
// Pfad links, Marke, Grund, Umfang rechts.
func (r *Report) Text() string {
	var b strings.Builder
	// Die Kaskade zuerst: welche Ebenen überhaupt mitgesprochen haben. Ohne
	// sie beantwortet der Bericht "warum ist diese Datei drin", aber nicht
	// "wer hat hier eigentlich eingeschränkt" — und seit ADR 0017 sind das
	// bis zu fünf Ebenen.
	if len(r.Cascade) > 0 {
		for _, l := range r.Cascade {
			fmt.Fprintf(&b, "%-10s %s\n", l.Level, l.Note)
		}
		b.WriteByte('\n')
	}
	b.WriteString(r.files())
	return b.String()
}

// probeOf macht aus einem Muster einen Pfad, mit dem sich prüfen lässt, ob
// das Muster noch etwas trifft. Kein Ersatz für eine Mengenoperation, aber die
// Frage lautet hier nur "ist dieses Recht noch da".
func probeOf(glob string) string {
	p := strings.ReplaceAll(glob, "**", "x")
	p = strings.ReplaceAll(p, "*", "x")
	return strings.Trim(p, "/")
}

// narrowedBy nennt die Ebene, wenn sie verengt hat.
func narrowedBy(l CascadeLine) string {
	if strings.Contains(l.Note, "verengt auf") {
		return l.Level + " (" + strings.SplitN(l.Note, " ·", 2)[0] + ")"
	}
	return ""
}

// CascadeLine ist eine Ebene der Kaskade im Bericht.
type CascadeLine struct {
	Level string `json:"level"`
	Note  string `json:"note"`
}

func (r *Report) files() string {
	var all []Entry
	all = append(all, r.Files...)
	all = append(all, r.Missed...)
	all = append(all, r.Writes...)
	all = append(all, r.Denied...)

	width := 0
	for _, e := range all {
		if n := len([]rune(e.Path)); n > width && n <= 44 {
			width = n
		}
	}
	if width < 24 {
		width = 24
	}

	var b strings.Builder
	for _, e := range all {
		fmt.Fprintf(&b, "%-*s  %s  %s", width, e.Path, e.Mark, e.Reason)
		if e.Tokens > 0 {
			fmt.Fprintf(&b, "   ~%s tok", human(e.Tokens))
		}
		b.WriteByte('\n')
		for _, c := range e.Cont {
			// Folgezeile: Pfadspalte bleibt leer, die Entscheidung gehört
			// sichtbar zum Eintrag darüber.
			fmt.Fprintf(&b, "%-*s  %s  %s\n", width, "", c.Mark, c.Reason)
		}
	}
	fmt.Fprintf(&b, "\n%-*s  ~%s tok gerendert, davon ~%s tok im cachefähigen Präfix\n",
		width, "", human(r.Tokens), human(r.StableTokens))
	return b.String()
}

func human(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	return fmt.Sprintf("%.1fk", float64(n)/1000)
}
