package registry

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/runner"
	"github.com/meander-ai/gewerk/internal/usage"
)

func init() {
	commands = append(commands, Command{
		Name:    "advance-check",
		Summary: "prüft den Ereignisstrom eines Laufs: darf der Runner die Aufgabe selbst übergeben?",
		Args: []Arg{
			{Name: "from", Type: TypeStr, Required: true, Desc: "Format des Stroms, etwa `pi`"},
		},
		NeedsProject: false,
		NeedsStdin:   true,
		// Runner-internes Werkzeug (Folge zu ADR-0026): es entscheidet nicht
		// über die Aufgabe — das tut weiterhin allein `task advance` mit
		// seinen Gates —, es sagt nur, ob die Voraussetzungen für einen
		// runner-seitigen Advance vorliegen. Auf der Agentenfläche hätte es
		// nichts zu suchen: ein Agent, der die Prüfung selbst aufruft, prüft
		// sich selbst.
		AgentVisible: false,
		Effect:       doAdvanceCheck,
		Human:        advanceCheckHuman,
	})
}

// AdvanceCheck ist das Ergebnis einer bestandenen Prüfung.
type AdvanceCheck struct {
	Calls int `json:"calls"`
	// Model ist das Soll-Modell aus GEWERK_MODEL, sofern die Config eines
	// nennt. Leer heißt: die Kaskade sagt nichts, der Vergleich entfällt.
	Model string `json:"model,omitempty"`
	// SpentUSD und BudgetUSD sind nur gesetzt, wenn GEWERK_BUDGET_USD ein
	// Limit nennt — nur dann werden die gemeldeten Beträge summiert.
	SpentUSD  float64 `json:"spent_usd,omitempty"`
	BudgetUSD float64 `json:"budget_usd,omitempty"`
}

// doAdvanceCheck verdrahtet die Ströme; die Prüfung selbst steht in
// advanceCheckFrom, damit sie sich ohne Prozess prüfen lässt.
func doAdvanceCheck(c *Ctx, a Args) (any, error) {
	if from := a.Str("from"); from != "pi" {
		return nil, &engine.Error{
			Code:    engine.CodeInternal,
			Message: fmt.Sprintf("unbekanntes Format %q", from),
			Hint:    "bekannt: pi",
		}
	}
	return advanceCheckFrom(os.Stdin, os.Getenv)
}

// advanceCheckFrom prüft den Strom eines Laufs fail-closed darauf, ob ein
// runner-seitiger Advance vertretbar ist. Exit 0 (hier: kein Fehler) heißt
// "Advance erlaubt", jeder Ablehnungsgrund geht als Fehler heraus — die CLI
// schreibt ihn nach stderr und endet mit Exit 1.
//
// Geprüft wird gegen denselben Parser, den `usage` und der Run-Report
// benutzen (ParsePiAll): eine zweite Lesart des Stroms in Shell wäre eine
// Duplikation mit eigenem Fehlerprofil. Die Prüfung advancet nicht selbst —
// das tut der Runner mit genau einem `task advance`, damit Permit und Gates
// unverändert greifen.
//
// Fail-closed heißt hier wie überall im Haus: Unbekannt ist nicht null. Ein
// Limit, das bei fehlender Kostenangabe still aufgeht, ist keines (so auch
// checkJudgeBudget). Umgekehrt gilt wie beim judge- und Sprint-Budget: Was
// nicht konfiguriert ist, wird nicht geprüft — ohne GEWERK_BUDGET_USD gibt
// es kein Limit und damit keine Budget-Prüfung, ohne GEWERK_MODEL kein
// Soll-Modell und damit keinen Modell-Vergleich.
func advanceCheckFrom(in io.Reader, getenv func(string) string) (*AdvanceCheck, error) {
	deny := func(format string, args ...any) (*AdvanceCheck, error) {
		return nil, &engine.Error{
			Code:    engine.CodeAdvanceDenied,
			Message: fmt.Sprintf(format, args...),
			Hint:    "die Aufgabe bleibt stehen; ein Mensch kann den Übergang selbst auslösen",
		}
	}

	rep, _, err := runner.ParsePiAll(in, "")
	if err != nil {
		return deny("der Strom ist unlesbar: %v", err)
	}
	if len(rep.Unparsed) > 0 {
		// Unlesbare Ereignisse bedeuten: Usage, Modell und Kosten sind
		// unvollständig erfasst. Auf unvollständiger Grundlage wird nicht
		// advance — „unbekannt ist nicht null".
		return deny("%d message_end-Ereignisse unlesbar — Usage, Modell- und Budgetprüfung wäre unvollständig", len(rep.Unparsed))
	}
	if len(rep.Usage) == 0 {
		return deny("der Strom enthält keinen Modellaufruf (message_end mit role assistant) — ohne Aufrufe ist nichts prüfbar")
	}
	if len(rep.Errors) > 0 {
		return deny("der Lauf meldet %d gescheiterte Modellaufrufe: %s",
			len(rep.Errors), strings.Join(rep.Errors, "; "))
	}

	// Pflichtfeld: Jeder Aufruf muss ein Modell nennen. Fehlt es, ist auch
	// ein konfiguriertes Soll-Modell nicht prüfbar.
	for i, r := range rep.Usage {
		if strings.TrimSpace(r.Model) == "" {
			return deny("Aufruf %d ohne Modellangabe — das Soll-Modell ist nicht prüfbar", i+1)
		}
	}

	// Modell-Vergleich, nur wenn die Kaskade ein Soll nennt (ADR 0026).
	// Normalisiert wird beidseitig: Provider-Präfix abstreifen und
	// kleinschreiben — "anthropic/claude-opus-5-5" und "Claude-Opus-5-5"
	// sind dasselbe Modell, ein rein schreibtechnischer Unterschied wäre
	// ein falscher Alarm.
	if soll := strings.TrimSpace(getenv("GEWERK_MODEL")); soll != "" {
		for i, r := range rep.Usage {
			if normModel(r.Model) != normModel(soll) {
				return deny("Aufruf %d lief mit Modell %q, vorgesehen ist %q", i+1, r.Model, soll)
			}
		}
	}

	res := &AdvanceCheck{Calls: len(rep.Usage), Model: strings.TrimSpace(getenv("GEWERK_MODEL"))}

	// Budget, nur wenn eines konfiguriert ist. Gesetzt heißt: jeder Aufruf
	// muss eine Provider-Kostenangabe tragen, sonst ist das Limit nicht
	// prüfbar — keine stille Substitution durch eine eigene Token-Rechnung.
	raw := strings.TrimSpace(getenv("GEWERK_BUDGET_USD"))
	if raw == "" {
		return res, nil
	}
	budget, err := strconv.ParseFloat(raw, 64)
	if err != nil || budget <= 0 {
		return deny("GEWERK_BUDGET_USD ist kein positiver Betrag (%q) — ein gesetztes, unlesbares Limit ist nicht prüfbar", raw)
	}
	var spent int64
	for i, r := range rep.Usage {
		if r.Cost == nil {
			return deny("Budget nicht prüfbar: Aufruf %d (Modell %s) meldet keine Kosten — unbekannt ist nicht null", i+1, r.Model)
		}
		if cur := r.Cost.Currency; cur != "" && cur != "USD" {
			return deny("Budget nicht prüfbar: Aufruf %d meldet %s statt USD", i+1, cur)
		}
		// Mancher Provider meldet die Klassen, aber keine Summe. Beides sind
		// dieselben gemeldeten Daten — die Klassen zu nehmen ist keine
		// Substitution, sondern die gleiche Quelle.
		t := r.Cost.Total
		if t == 0 {
			t = r.Cost.Input + r.Cost.Output + r.Cost.CacheRead + r.Cost.CacheWrite
		}
		spent += t
	}
	res.SpentUSD = float64(spent) / 1e6
	res.BudgetUSD = budget
	if spent >= usage.Micros(budget) {
		return nil, &engine.Error{
			Code:    engine.CodeBudgetExhausted,
			Message: fmt.Sprintf("die gemeldeten Kosten von %.6f USD erreichen das Budget von %.6f USD", res.SpentUSD, budget),
			Hint:    "die Aufgabe bleibt stehen; ein Mensch entscheidet, ob das Budget erhöht wird",
		}
	}
	return res, nil
}

// normModel macht Modell-IDs vergleichbar: kleingeschrieben und ohne den
// ersten Pfadabschnitt, der den Provider nennt. Pi meldet je nach Anbieter
// mal mit, mal ohne Präfix; die Kaskade (GEWERK_MODEL) nennt ihn meist mit.
func normModel(m string) string {
	m = strings.ToLower(strings.TrimSpace(m))
	if i := strings.IndexByte(m, '/'); i >= 0 {
		m = m[i+1:]
	}
	return m
}

func advanceCheckHuman(val any) string {
	v := val.(*AdvanceCheck)
	var b strings.Builder
	fmt.Fprintf(&b, "advance erlaubt: %d Modellaufrufe", v.Calls)
	if v.Model != "" {
		fmt.Fprintf(&b, ", Modell %s", v.Model)
	}
	if v.BudgetUSD > 0 {
		fmt.Fprintf(&b, ", %.6f USD von %.6f USD Budget", v.SpentUSD, v.BudgetUSD)
	}
	b.WriteString("\n")
	return b.String()
}
