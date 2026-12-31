// Package stats wertet das Event-Log aus.
//
// Kein Process Mining im Fachsinn — keine Prozessentdeckung, keine
// Konformitätsprüfung. Das sind Aggregatabfragen über das Log, und sie
// beantworten die Fragen, für die HANDOVER.md das Log überhaupt so gebaut hat:
// wo bleiben Aufgaben liegen, welches Gate lehnt ab, was kostet welche Rolle
// in welcher Spalte, wie oft wird am Prozess vorbeigearbeitet (§6).
//
// Die Auswertung ist eine reine Funktion über den Ereignissen. Damit gilt für
// sie dasselbe wie für den Renderer: gleiche Eingabe, gleiches Ergebnis.
package stats

import (
	"sort"
	"time"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
)

// SplitRule beschreibt, wie ein Aufruf zugeordnet wird, der mehrere Aufgaben
// berührt.
//
// §4.5 verlangt, Divergenz *nicht* beim Schreiben aufzulösen: alle Relationen
// eintragen, "Aufteilungsregel erst im Analyseschritt". Hier ist der
// Analyseschritt, also gehört die Regel hierher — und in die Ausgabe, damit
// ein Leser sie sieht statt sie zu erraten.
const SplitRule = "Ein Aufruf, der mehrere Aufgaben berührt, wird jeder berührten " +
	"Rolle-und-Spalte voll zugerechnet. Die Spaltensummen können deshalb über der " +
	"Gesamtsumme liegen; aufzuteilen hieße, eine Genauigkeit zu erfinden, die die Daten nicht hergeben."

// Column ist die Auswertung einer Spalte.
type Column struct {
	State string `json:"state"`
	// Entered zählt, wie oft eine Aufgabe die Spalte betreten hat.
	Entered int `json:"entered"`
	// Open ist die Zahl der Aufgaben, die am Ende des Logs darin stehen.
	Open int `json:"open"`
	// MedianDwell und MaxDwell in Sekunden, über abgeschlossene Aufenthalte.
	MedianDwell float64 `json:"median_dwell_s"`
	MaxDwell    float64 `json:"max_dwell_s"`
	// LongestTask ist die Aufgabe mit dem längsten Aufenthalt.
	LongestTask string `json:"longest_task,omitempty"`
}

// Gate ist die Auswertung eines Gates.
type Gate struct {
	Name      string  `json:"name"`
	Runs      int     `json:"runs"`
	Rejected  int     `json:"rejected"`
	Rate      float64 `json:"reject_rate"`
	LastCause string  `json:"last_cause,omitempty"`
}

// Tokens ist eine Tokensumme nach Klassen.
type Tokens struct {
	Input        int `json:"input"`
	Output       int `json:"output"`
	CacheRead    int `json:"cache_read"`
	CacheWrite   int `json:"cache_write"`
	CacheWrite1h int `json:"cache_write_1h,omitempty"`
	Reasoning    int `json:"reasoning,omitempty"`
}

func (t *Tokens) add(e event.Event) {
	t.Input += attrInt(e, "input")
	t.Output += attrInt(e, "output")
	t.CacheRead += attrInt(e, "cache_read")
	t.CacheWrite += attrInt(e, "cache_write")
	t.CacheWrite1h += attrInt(e, "cache_write_1h")
	t.Reasoning += attrInt(e, "reasoning")
}

// Cost ist der Verbrauch einer Rolle in einer Spalte.
type Cost struct {
	Role  string `json:"role"`
	State string `json:"state"`
	Calls int    `json:"calls"`

	Tokens Tokens `json:"tokens"`

	// Money ist aus der Preistabelle abgeleitet. Fehlt für eine benutzte
	// Klasse ein Satz, bleibt es nil und Missing nennt die Klassen — §4.5:
	// Geld ist abgeleitet, und über eine Lücke hinwegzurechnen ergäbe eine
	// Zahl, die niemand prüfen kann.
	Money   *float64 `json:"money"`
	Missing []string `json:"missing_rates,omitempty"`

	// ProviderMoney ist die Summe der vom Anbieter gemeldeten Beträge, als
	// Gegenprobe. Nie die verbindliche Zahl.
	//
	// Sie bleibt leer, wenn in dieser Zelle mehrere Währungen vorkommen oder
	// eine, die nicht die der Preistabelle ist. Eine Summe über zwei
	// Währungen stünde neben der eigenen Rechnung und sähe aus wie eine
	// Gegenprobe — dort richtet eine falsche Zahl den größten Schaden an.
	ProviderMoney *float64 `json:"provider_money,omitempty"`
	// ProviderCurrencies nennt die Währungen, falls es mehr als eine war.
	ProviderCurrencies []string `json:"provider_currencies,omitempty"`
}

// Report ist die vollständige Auswertung.
type Report struct {
	Columns []Column `json:"columns"`
	Gates   []Gate   `json:"gates"`
	Cost    []Cost   `json:"cost"`

	Currency string `json:"currency,omitempty"`

	// Rework zählt Rückwärtsschritte — Arbeit, die noch einmal gemacht wird.
	Rework      int      `json:"rework_moves"`
	ReworkTasks []string `json:"rework_tasks,omitempty"`

	// Drift zählt, wie oft am Prozess vorbeigearbeitet wurde (§6).
	Drift int `json:"drift"`

	// Adopted zählt die Aufgaben, die als vorhandene Datei ins Log gehoben
	// wurden (`task adopt`, ADR 0021). Sie sind neben dem Prozess entstanden
	// und haben keine Geschichte vor ihrem ersten Ereignis — ihre
	// Verweildauer zählt erst ab dem Aufnehmen, und wer die Zahlen liest,
	// muss wissen, wie viele davon betroffen sind.
	Adopted int `json:"adopted"`

	Runs       int `json:"runs"`
	RunsFailed int `json:"runs_failed"`

	// Divergent zählt Aufrufe, die mehr als eine Aufgabe berührt haben.
	Divergent int    `json:"divergent_calls"`
	SplitRule string `json:"split_rule"`

	// Unpriced zählt Aufrufe ohne Modell in der Preistabelle.
	Unpriced int `json:"unpriced_calls"`
}

type stay struct {
	state string
	since time.Time
	ok    bool
}

type costKey struct{ role, state string }

// Compute wertet das Log aus.
func Compute(evs []event.Event, cfg *config.Config, table *pricing.Table) Report {
	rep := Report{SplitRule: SplitRule}
	if table != nil {
		rep.Currency = table.Currency
	}

	rank := map[string]int{}
	for i, s := range cfg.Board.States {
		rank[s] = i
	}

	// Zustand jeder Aufgabe im Zeitverlauf. §4.4: "Die Board-Spalte ist kein
	// Objekt, sondern ein zeitveränderliches Attribut von task. Nur so ist
	// 'welche Spalte war beim Request aktiv' auswertbar." Genau das wird hier
	// eingelöst.
	now := map[string]*stay{}
	entered := map[string]int{}
	dwells := map[string][]float64{}
	longest := map[string]struct {
		d    float64
		task string
	}{}
	reworked := map[string]bool{}

	// Zustand je Lauf, aus run_started. Er wird gebraucht, weil
	// Nutzungsereignisse erst *nach* dem Lauf geschrieben werden — und der
	// Agent hat die Aufgabe da womöglich längst weiterbewegt. Der Zustand
	// zum Schreibzeitpunkt wäre also der falsche.
	//
	// §4.4 nennt die Spalte ein zeitveränderliches Attribut von task, "nur so
	// ist auswertbar, welche Spalte beim Request aktiv war". Die zeitliche
	// Angabe liefert hier der Lauf, der den Aufruf ausgelöst hat: er ist über
	// `emitted_by` verknüpft und kennt seinen Ausgangszustand.
	runState := map[string]string{}

	gates := map[string]*Gate{}
	costs := map[costKey]*Cost{}
	providerMicros := map[costKey]int64{}
	money := map[costKey]float64{}
	currencies := map[costKey]map[string]bool{}
	priced := map[costKey]bool{}
	missing := map[costKey]map[string]bool{}

	leave := func(id string, at time.Time) {
		s := now[id]
		if s == nil || !s.ok {
			return
		}
		d := at.Sub(s.since).Seconds()
		if d < 0 {
			d = 0
		}
		dwells[s.state] = append(dwells[s.state], d)
		if l := longest[s.state]; d > l.d {
			longest[s.state] = struct {
				d    float64
				task string
			}{d, id}
		}
	}

	for _, e := range evs {
		at, ok := parseTime(e.Time)
		switch e.Type {
		case event.TypeTaskCreated:
			id := subject(e)
			if id == "" {
				continue
			}
			if attrString(e, "source") == event.SourceManualEdit {
				rep.Adopted++
			}
			st := attrString(e, "state")
			entered[st]++
			now[id] = &stay{state: st, since: at, ok: ok}

		case event.TypeTaskMoved:
			id := subject(e)
			if id == "" {
				continue
			}
			from, to := attrString(e, "from"), attrString(e, "to")
			leave(id, at)
			entered[to]++
			now[id] = &stay{state: to, since: at, ok: ok}
			// §6 zählt mit Nacharbeit, "wie oft wird am Prozess vorbei
			// gearbeitet". Ein Umzug aus einer entfernten Spalte zeigt zwar
			// rückwärts, ist aber kein Rückschritt *im* Prozess — der Prozess
			// selbst wurde geändert. Ihn mitzuzählen machte jede
			// Boardänderung zu einer Reihe gescheiterter Reviews.
			if rank[to] < rank[from] && attrString(e, "source") != event.SourceBoardEdit {
				rep.Rework++
				reworked[id] = true
			}

		case event.TypeGateEvaluated:
			name := attrString(e, "gate")
			if name == "" {
				continue
			}
			g := gates[name]
			if g == nil {
				g = &Gate{Name: name}
				gates[name] = g
			}
			g.Runs++
			if pass, _ := e.Attrs["pass"].(bool); !pass {
				g.Rejected++
				g.LastCause = attrString(e, "reason")
			}

		case event.TypeDriftDetected:
			rep.Drift++

		case event.TypeRunStarted:
			rep.Runs++
			if id := relOf(e, "subject", "run-"); id != "" {
				runState[id] = attrString(e, "state")
			}

		case event.TypeRunFinished:
			if okAttr, present := e.Attrs["ok"].(bool); present && !okAttr {
				rep.RunsFailed++
			}

		case event.TypeLLMRequest:
			role := roleOf(e)
			touched := chargedTo(e)
			if len(touched) > 1 {
				rep.Divergent++
			}
			if table != nil {
				if _, known := table.Models[attrString(e, "model")]; !known {
					rep.Unpriced++
				}
			}
			// Der Zustand des auslösenden Laufs geht vor. Nur wenn ein
			// Aufruf zu keinem bekannten Lauf gehört, bleibt der zuletzt
			// projizierte Zustand der Aufgabe als Näherung.
			fromRun := runState[relOf(e, "emitted_by", "run-")]
			for _, id := range touched {
				state := fromRun
				if state == "" {
					if s := now[id]; s != nil {
						state = s.state
					}
				}
				k := costKey{role: role, state: state}
				c := costs[k]
				if c == nil {
					c = &Cost{Role: role, State: state}
					costs[k] = c
				}
				c.Calls++
				c.Tokens.add(e)
				if m := attrInt64(e, "provider_cost_total_micros"); m > 0 {
					providerMicros[k] += m
					cur := attrString(e, "provider_cost_currency")
					if cur == "" {
						cur = rep.Currency
					}
					if currencies[k] == nil {
						currencies[k] = map[string]bool{}
					}
					currencies[k][cur] = true
				}

				m, lacking := deriveEvent(e, table)
				if len(lacking) > 0 {
					if missing[k] == nil {
						missing[k] = map[string]bool{}
					}
					for _, l := range lacking {
						missing[k][l] = true
					}
					continue
				}
				money[k] += m
				priced[k] = true
			}
		}
	}

	// Offene Aufenthalte zählen als offen, nicht als Verweildauer null.
	open := map[string]int{}
	for _, s := range now {
		open[s.state]++
	}

	for _, st := range cfg.Board.States {
		col := Column{State: st, Entered: entered[st], Open: open[st]}
		if d := dwells[st]; len(d) > 0 {
			sort.Float64s(d)
			col.MedianDwell = d[len(d)/2]
			col.MaxDwell = d[len(d)-1]
			col.LongestTask = longest[st].task
		}
		rep.Columns = append(rep.Columns, col)
	}

	for _, name := range sortedKeys(gates) {
		g := gates[name]
		if g.Runs > 0 {
			g.Rate = float64(g.Rejected) / float64(g.Runs)
		}
		rep.Gates = append(rep.Gates, *g)
	}

	for _, k := range sortedCostKeys(costs) {
		c := costs[k]
		// Ein Betrag wird nur ausgewiesen, wenn *jeder* Aufruf dieser Zelle
		// vollständig bepreist war. Sonst wäre er eine Teilsumme, die wie
		// eine Gesamtsumme aussieht.
		if len(missing[k]) == 0 && priced[k] {
			v := money[k]
			c.Money = &v
		} else {
			c.Missing = sortedKeys(missing[k])
		}
		if m := providerMicros[k]; m > 0 {
			seen := sortedKeys(currencies[k])
			switch {
			case len(seen) == 1 && (rep.Currency == "" || seen[0] == rep.Currency):
				v := float64(m) / 1e6
				c.ProviderMoney = &v
			default:
				// Gemischt oder fremd: keine Gegenprobe, aber die Währungen
				// werden genannt, damit der Grund sichtbar ist.
				c.ProviderCurrencies = seen
			}
		}
		rep.Cost = append(rep.Cost, *c)
	}

	rep.ReworkTasks = sortedKeys(reworked)
	return rep
}

// deriveEvent rechnet einen Aufruf in Geld um — die eine Richtung, die §4.5
// zulässt.
//
// Je Ereignis und nicht über die Summe, weil Sätze je Modell gelten: eine
// Spalte, in der zwei Modelle liefen, hat keine gemeinsame Tokensumme, aus der
// sich ein Betrag bilden ließe.
//
// Zwei Teilmengen brauchen Sorgfalt. `reasoning` steckt schon in `output` und
// wird deshalb *nicht* eigens berechnet. `cache_write_1h` steckt in
// `cache_write`, kostet aber anders — der Rest wird zum Standardsatz
// gerechnet, der Anteil mit langer Vorhaltung zu seinem eigenen.
func deriveEvent(e event.Event, table *pricing.Table) (float64, []string) {
	if table == nil || table.Per <= 0 {
		return 0, []string{"keine Preistabelle"}
	}
	// Die Promptschwelle zählt alle Eingabe-Token einschließlich Cache. Der
	// 1h-Anteil steckt bereits in cache_write und darf nicht noch einmal
	// addiert werden. Überschreitet die Summe eine Staffel, gilt deren Satz
	// für den gesamten Aufruf, nicht nur für die Token oberhalb der Schwelle.
	prompt := attrInt64(e, "input") + attrInt64(e, "cache_read") + attrInt64(e, "cache_write")
	rates, known := table.RatesFor(attrString(e, "model"), prompt)
	if !known {
		return 0, []string{"modell nicht in der Tabelle"}
	}
	per := float64(table.Per)

	var sum float64
	var missing []string
	take := func(class string, tokens int, rate *float64) {
		if tokens <= 0 {
			return
		}
		if rate == nil {
			missing = append(missing, class)
			return
		}
		sum += float64(tokens) * *rate / per
	}

	take("input", attrInt(e, "input"), rates.Input)
	take("output", attrInt(e, "output"), rates.Output)
	take("cache_read", attrInt(e, "cache_read"), rates.CacheRead)

	write, long := attrInt(e, "cache_write"), attrInt(e, "cache_write_1h")
	if long > write {
		long = write
	}
	take("cache_write", write-long, rates.CacheWrite)
	take("cache_write_1h", long, rates.CacheWrite1h)

	if len(missing) > 0 {
		return 0, missing
	}
	return sum, nil
}

func parseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

func subject(e event.Event) string { return relOf(e, "subject", "task-") }
func roleOf(e event.Event) string  { return relOf(e, "acting_as", "role-") }

func relOf(e event.Event, qualifier, prefix string) string {
	for _, r := range e.Rel {
		if r.Qualifier == qualifier && len(r.Object) > len(prefix) && r.Object[:len(prefix)] == prefix {
			return r.Object[len(prefix):]
		}
	}
	return ""
}

func chargedTo(e event.Event) []string {
	var out []string
	for _, r := range e.Rel {
		if r.Qualifier == "charged_to" && len(r.Object) > 5 && r.Object[:5] == "task-" {
			out = append(out, r.Object[5:])
		}
	}
	return out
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

func sortedCostKeys(m map[costKey]*Cost) []costKey {
	out := make([]costKey, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].role != out[j].role {
			return out[i].role < out[j].role
		}
		return out[i].state < out[j].state
	})
	return out
}

// EventCost ist der Betrag eines llm_request-Ereignisses nach der Tabelle.
//
// Exportiert für das Budget eines judge-Gates (ADR 0024): dieselbe Rechnung
// wie in der Auswertung, nicht eine zweite. Fehlt ein Satz, nennt missing,
// welcher — dann ist der Betrag nicht bekannt, und null wäre gelogen.
func EventCost(e event.Event, table *pricing.Table) (amount float64, missing []string) {
	return deriveEvent(e, table)
}
