package pricing

import (
	"math"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/event"
)

// Klassen, für die sich ein Satz zurückrechnen lässt.
var classes = []struct {
	name   string
	tokens string // Attribut mit der Tokenzahl
	micros string // Attribut mit dem gemeldeten Betrag
}{
	{"input", "input", "provider_cost_input_micros"},
	{"output", "output", "provider_cost_output_micros"},
	{"cache_read", "cache_read", "provider_cost_cache_read_micros"},
	{"cache_write", "cache_write", "provider_cost_cache_write_micros"},
}

// MinTokensForSpread ist die Tokenzahl, ab der eine einzelne Beobachtung für
// die Streuungsprüfung taugt.
//
// Beträge liegen als ganze Mikroeinheiten vor. Bei zehn Token und fünf Dollar
// je Million sind das fünfzig Mikroeinheiten, und die Rundung allein macht ein
// Prozent aus. Kleine Beobachtungen fließen deshalb in die Summe ein, aber
// nicht in die Frage, ob sich zwei Sätze widersprechen.
const MinTokensForSpread = 1000

// ToleranceRatio ist die zulässige relative Streuung, bis zu der zwei
// Beobachtungen als derselbe Satz gelten.
const ToleranceRatio = 0.02

// Proposal ist ein zurückgerechneter Satz.
type Proposal struct {
	Model string `json:"model"`
	Class string `json:"class"`

	// Rate ist aus den Summen gebildet, nicht als Mittel der Einzelsätze:
	// so mitteln sich die Rundungsfehler der kleinen Beobachtungen heraus.
	Rate float64 `json:"rate"`

	Samples int `json:"samples"`
	Tokens  int `json:"tokens"`

	// Conflict heißt: die aussagekräftigen Beobachtungen widersprechen sich.
	// Dann wird kein Satz vorgeschlagen — ein Mittelwert über einen
	// Preiswechsel hinweg wäre schlechter als gar keine Zahl.
	Conflict bool    `json:"conflict"`
	SpreadLo float64 `json:"spread_lo,omitempty"`
	SpreadHi float64 `json:"spread_hi,omitempty"`

	// Current ist der Wert, der bisher in der Tabelle steht.
	Current *float64 `json:"current"`
	// Versions nennt die Preisversionen, unter denen beobachtet wurde.
	Versions []string `json:"pricing_versions,omitempty"`
}

// Differs sagt, ob der Vorschlag von der Tabelle abweicht.
func (p Proposal) Differs() bool {
	if p.Conflict {
		return false
	}
	if p.Current == nil {
		return true
	}
	return relDiff(*p.Current, p.Rate) > ToleranceRatio
}

// LearnResult trägt alle Vorschläge.
type LearnResult struct {
	Per       int        `json:"per"`
	Currency  string     `json:"currency"`
	Proposals []Proposal `json:"proposals"`
	// Skipped zählt Nutzungsereignisse ohne gemeldeten Betrag.
	Skipped int `json:"skipped_without_cost"`
	// SkippedCurrency zählt Beträge in einer anderen Währung als der der
	// Tabelle. Sie fließen in nichts ein: aus Euro einen Dollarsatz
	// zurückzurechnen ergäbe eine Zahl, die wie ein Satz aussieht.
	SkippedCurrency int `json:"skipped_wrong_currency"`
	// OtherCurrencies nennt die dabei gesehenen Währungen.
	OtherCurrencies []string `json:"other_currencies,omitempty"`
	// SkippedTiers zählt Aufrufe für Modelle mit Staffelpreisen. Sie fließen
	// nicht in Grundpreise ein, weil die historische Staffel je Beobachtung
	// unbekannt sein kann.
	SkippedTiers int `json:"skipped_tiers"`
}

type bucket struct {
	tokens   int
	micros   int64
	samples  int
	rates    []float64 // nur aussagekräftige Beobachtungen
	versions map[string]bool
}

// Learn rechnet aus beobachteten Token-/Betragspaaren Sätze zurück.
//
// HANDOVER.md §4.5 verlangt eine versionierte Preistabelle im Repo und die
// Umrechnung beim Auswerten. Woher die Sätze kommen, lässt es offen. Der
// Anbieter meldet sie je Klasse mit; daraus lassen sie sich erschließen,
// statt sie abzutippen.
//
// Das Ergebnis ist ausdrücklich ein *Vorschlag*. §4.7 beschreibt dasselbe
// Muster für `kb suggest`: "läuft offline und schlägt einem Menschen Verweise
// vor. Die Entscheidung landet im Dokument, nicht im Lauf."
func Learn(evs []event.Event, table *Table) LearnResult {
	res := LearnResult{Per: 1000000, Currency: "USD"}
	if table != nil {
		if table.Per > 0 {
			res.Per = table.Per
		}
		if table.Currency != "" {
			res.Currency = table.Currency
		}
	}

	buckets := map[string]*bucket{}
	others := map[string]bool{}
	for _, e := range evs {
		if e.Type != event.TypeLLMRequest {
			continue
		}
		model := attrString(e, "model")
		if model == "" {
			continue
		}
		if !hasAnyCost(e) {
			res.Skipped++
			continue
		}
		// Eine fremde Währung ist keine Grundlage. Fehlt die Angabe, wird
		// die der Tabelle unterstellt — ältere Adapter melden keine, und
		// deren Daten zu verwerfen wäre die schlechtere Wahl.
		if cur := attrString(e, "provider_cost_currency"); cur != "" && cur != res.Currency {
			res.SkippedCurrency++
			others[cur] = true
			continue
		}
		// Ein großer Aufruf darf nicht als neuer Grundpreis erscheinen. Ohne
		// die zu jedem Ereignis gehörende historische Staffel wäre das Raten;
		// daher werden Staffelmodelle sichtbar übergangen statt falsch gelernt.
		if table.hasTiers(model) {
			res.SkippedTiers++
			continue
		}
		for _, c := range classes {
			tokens := attrInt(e, c.tokens)
			micros := attrInt64(e, c.micros)
			// Null Token oder null Betrag sagen nichts über den Satz.
			// Insbesondere ist "keine Cache-Writes, keine Kosten" kein
			// Beleg für einen Satz von null.
			if tokens <= 0 || micros <= 0 {
				continue
			}
			key := model + "\x00" + c.name
			b := buckets[key]
			if b == nil {
				b = &bucket{versions: map[string]bool{}}
				buckets[key] = b
			}
			b.tokens += tokens
			b.micros += micros
			b.samples++
			if v := attrString(e, "pricing_version"); v != "" {
				b.versions[v] = true
			}
			if tokens >= MinTokensForSpread {
				b.rates = append(b.rates, rateOf(micros, tokens, res.Per))
			}
		}
	}

	res.OtherCurrencies = keysOf(others)

	for _, key := range sortedKeys(buckets) {
		b := buckets[key]
		model, class, _ := strings.Cut(key, "\x00")
		p := Proposal{
			Model: model, Class: class,
			Rate:    rateOf(b.micros, b.tokens, res.Per),
			Samples: b.samples, Tokens: b.tokens,
			Current:  currentRate(table, model, class),
			Versions: keysOf(b.versions),
		}
		if lo, hi, conflict := spread(b.rates); conflict {
			p.Conflict, p.SpreadLo, p.SpreadHi = true, lo, hi
		}
		res.Proposals = append(res.Proposals, p)
	}
	return res
}

func rateOf(micros int64, tokens, per int) float64 {
	return (float64(micros) / 1e6) / float64(tokens) * float64(per)
}

// spread prüft, ob sich die aussagekräftigen Beobachtungen widersprechen.
func spread(rates []float64) (lo, hi float64, conflict bool) {
	if len(rates) < 2 {
		return 0, 0, false
	}
	sorted := append([]float64(nil), rates...)
	sort.Float64s(sorted)
	lo, hi = sorted[0], sorted[len(sorted)-1]
	if lo <= 0 {
		return lo, hi, true
	}
	return lo, hi, (hi-lo)/lo > ToleranceRatio
}

func relDiff(a, b float64) float64 {
	if a == 0 && b == 0 {
		return 0
	}
	base := math.Max(math.Abs(a), math.Abs(b))
	return math.Abs(a-b) / base
}

func currentRate(t *Table, model, class string) *float64 {
	if t == nil {
		return nil
	}
	r, ok := t.Models[model]
	if !ok {
		return nil
	}
	switch class {
	case "input":
		return r.Input
	case "output":
		return r.Output
	case "cache_read":
		return r.CacheRead
	case "cache_write":
		return r.CacheWrite
	}
	return nil
}

// Apply trägt die widerspruchsfreien Vorschläge in die Tabelle ein.
func (t *Table) Apply(res LearnResult) int {
	n := 0
	for _, p := range res.Proposals {
		if p.Conflict || !p.Differs() {
			continue
		}
		if t.Models == nil {
			t.Models = map[string]Rates{}
		}
		r := t.Models[p.Model]
		v := round(p.Rate)
		switch p.Class {
		case "input":
			r.Input = &v
		case "output":
			r.Output = &v
		case "cache_read":
			r.CacheRead = &v
		case "cache_write":
			r.CacheWrite = &v
		default:
			continue
		}
		t.Models[p.Model] = r
		n++
	}
	return n
}

// round schneidet auf vier Nachkommastellen. Sätze werden in Dollar je
// Million angegeben; darunter ist nichts mehr bedeutungstragend, und die
// Tabelle bleibt für Menschen lesbar.
func round(v float64) float64 { return math.Round(v*10000) / 10000 }

func hasAnyCost(e event.Event) bool {
	for _, c := range classes {
		if attrInt64(e, c.micros) > 0 {
			return true
		}
	}
	return attrInt64(e, "provider_cost_total_micros") > 0
}

func attrString(e event.Event, key string) string {
	if e.Attrs == nil {
		return ""
	}
	s, _ := e.Attrs[key].(string)
	return s
}

func attrInt(e event.Event, key string) int { return int(attrInt64(e, key)) }

func attrInt64(e event.Event, key string) int64 {
	if e.Attrs == nil {
		return 0
	}
	switch v := e.Attrs[key].(type) {
	case int:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	}
	return 0
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func keysOf(m map[string]bool) []string {
	out := sortedKeys(m)
	if len(out) == 0 {
		return nil
	}
	return out
}

// Save schreibt die Tabelle zurück.
func (t *Table) Save(root string) error {
	raw, err := marshalTable(t)
	if err != nil {
		return err
	}
	return writeFile(Path(root), raw)
}
