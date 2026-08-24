// Package usage beschreibt, was ein Runner über seinen Verbrauch meldet.
//
// HANDOVER.md §4.5 legt drei Regeln fest, die die Form dieses Pakets
// bestimmen:
//
//   - "Token sind Fakten, Geld ist abgeleitet. Niemals nur einen Dollarbetrag
//     speichern." Hier steht deshalb kein Kostenfeld. Pi meldet zwar Kosten
//     mit; sie werden verworfen, weil sie an eine Preistabelle gebunden sind,
//     die zum Zeitpunkt der Auswertung eine andere sein kann.
//   - "Token-Klassen einzeln speichern." Cache-Reads kosten grob ein Zehntel,
//     Cache-Writes ein Vielfaches — eine naive Input-Summe liegt bei
//     agentischen Workloads systematisch daneben.
//   - "Divergenz nicht beim Schreiben auflösen." Ein Aufruf, der mehrere
//     Aufgaben berührt, nennt sie alle; die Aufteilungsregel gehört in den
//     Analyseschritt.
package usage

// Record ist ein einzelner Provider-Aufruf.
//
// Zu den Teilmengen: `Reasoning` ist ein Teil von `Output`, nicht zusätzlich
// dazu, und `CacheWrite1h` ein Teil von `CacheWrite`. Beides wird getrennt
// geführt, weil es getrennt bepreist wird — aufsummieren würde doppelt zählen.
type Record struct {
	Model    string `json:"model"`
	Provider string `json:"provider,omitempty"`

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

	// Tasks nennt jede berührte Aufgabe. Mehrere sind erlaubt und werden
	// nicht aufgeteilt.
	Tasks []string `json:"tasks,omitempty"`
}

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
