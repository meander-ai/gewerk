// Package usage beschreibt, was ein Runner über seinen Verbrauch meldet.
//
// HANDOVER.md §4.5 legt drei Regeln fest, die die Form dieses Pakets
// bestimmen:
//
//   - "Token sind Fakten, Geld ist abgeleitet. Niemals *nur* einen
//     Dollarbetrag speichern." Der Betrag des Anbieters wird deshalb
//     zusätzlich geführt, nie statt der Token: als Gegenprobe für die eigene
//     Rechnung und als Quelle, aus der `pricing learn` Sätze zurückrechnet.
//     Verbindlich ist er nie — er entstand mit der Preistabelle des Anbieters
//     zum Zeitpunkt des Laufs, und die lässt sich später nicht mehr prüfen.
//   - "Token-Klassen einzeln speichern." Cache-Reads kosten grob ein Zehntel,
//     Cache-Writes ein Vielfaches — eine naive Input-Summe liegt bei
//     agentischen Workloads systematisch daneben.
//   - "Divergenz nicht beim Schreiben auflösen." Ein Aufruf, der mehrere
//     Aufgaben berührt, nennt sie alle; die Aufteilungsregel gehört in den
//     Analyseschritt.
package usage

import "math"

// Record ist ein einzelner Provider-Aufruf.
//
// Zu den Teilmengen: `Reasoning` ist ein Teil von `Output`, nicht zusätzlich
// dazu, und `CacheWrite1h` ein Teil von `CacheWrite`. Beides wird getrennt
// geführt, weil es getrennt bepreist wird — aufsummieren würde doppelt zählen.
type Record struct {
	Model    string `json:"model"`
	Provider string `json:"provider,omitempty"`
	// API ist die Schnittstellenfamilie des Aufrufs (etwa "anthropic-messages").
	API string `json:"api,omitempty"`

	Input      int `json:"input"`
	Output     int `json:"output"`
	CacheRead  int `json:"cache_read"`
	CacheWrite int `json:"cache_write"`
	// CacheWrite1h ist der Anteil mit einstündiger Vorhaltung. Er kostet mehr
	// als der Rest von CacheWrite; nur manche Anbieter melden die Aufteilung.
	CacheWrite1h int `json:"cache_write_1h,omitempty"`
	// Reasoning ist der Denkanteil von Output, sofern der Anbieter ihn nennt.
	Reasoning int `json:"reasoning,omitempty"`

	LatencyMs int `json:"latency_ms,omitempty"`

	// Cost ist die vom Anbieter gemeldete Aufteilung, falls er eine liefert.
	Cost *Cost `json:"cost,omitempty"`

	// Tasks nennt jede berührte Aufgabe. Mehrere sind erlaubt und werden
	// nicht aufgeteilt.
	Tasks []string `json:"tasks,omitempty"`
}

// Cost ist eine anbietergemeldete Kostenaufteilung.
//
// In Mikroeinheiten der Währung (millionstel), als ganze Zahl. Kommazahlen
// wären hier falsch: das Log ist git-diffbar gedacht (§4.4), und 0.42 kann auf
// zwei Rechnern als 0.42000000000000004 herauskommen. Unterhalb eines
// Millionstels ist ohnehin nichts mehr bedeutungstragend.
type Cost struct {
	Currency   string `json:"currency,omitempty"`
	Input      int64  `json:"input_micros,omitempty"`
	Output     int64  `json:"output_micros,omitempty"`
	CacheRead  int64  `json:"cache_read_micros,omitempty"`
	CacheWrite int64  `json:"cache_write_micros,omitempty"`
	Total      int64  `json:"total_micros,omitempty"`
}

// Micros wandelt einen Betrag in Mikroeinheiten.
func Micros(v float64) int64 { return int64(math.Round(v * 1e6)) }

// Compaction ist ein Kontext-Zusammenzug.
type Compaction struct {
	Before int `json:"tokens_before,omitempty"`
	After  int `json:"tokens_after,omitempty"`
}

// Report ist, was ein Runner am Ende auf stdout schreibt.
type Report struct {
	Usage       []Record     `json:"usage,omitempty"`
	Compactions []Compaction `json:"compactions,omitempty"`
	// Note ist eine Zeile für Menschen; sie landet im Abschlussereignis.
	Note string `json:"note,omitempty"`

	// Errors meldet, dass die Modellaufrufe des Agenten gescheitert sind.
	//
	// Das ist etwas anderes als ein kaputter Runner: der Prozess lief, aber
	// das Modell hat nicht geantwortet. Ohne dieses Feld sähe so ein Lauf im
	// Log aus wie einer, der stattfand und nichts verbraucht hat — und genau
	// das ist beim ersten echten Lauf passiert.
	Errors []string `json:"errors,omitempty"`

	// Unparsed nennt message_end-Ereignisse, die zwar JSON waren, aber nicht
	// ins Schema des Adapters passten (etwa Token als Kommazahl oder Cost als
	// nackte Zahl). Sie wurden nicht gezählt — Stillschweigen hieße, den
	// Bericht zu unterzählen, und „unbekannt ist nicht null" (§4.5). Der
	// Eintrag nennt Zeile und Grund; die Summen über Usage zählen diese
	// Ereignisse bewusst nicht mit.
	Unparsed []string `json:"unparsed,omitempty"`
}

// Totals summiert die Token-Klassen. Bewusst ohne Gesamtsumme über die
// Klassen hinweg: die gibt es nicht sinnvoll, weil die Klassen verschieden
// kosten.
type Totals struct {
	Input        int `json:"input"`
	Output       int `json:"output"`
	CacheRead    int `json:"cache_read"`
	CacheWrite   int `json:"cache_write"`
	CacheWrite1h int `json:"cache_write_1h"`
	Reasoning    int `json:"reasoning"`
	Calls        int `json:"calls"`
}

// Sum zählt die Aufrufe zusammen.
func Sum(rs []Record) Totals {
	var t Totals
	for _, r := range rs {
		t.Input += r.Input
		t.Output += r.Output
		t.CacheRead += r.CacheRead
		t.CacheWrite += r.CacheWrite
		t.CacheWrite1h += r.CacheWrite1h
		t.Reasoning += r.Reasoning
		t.Calls++
	}
	return t
}
