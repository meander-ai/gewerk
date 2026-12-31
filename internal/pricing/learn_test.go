package pricing

import (
	"testing"

	"github.com/meander-ai/gewerk/internal/event"
)

// call baut ein Nutzungsereignis mit Token und gemeldetem Betrag.
func call(model string, tokens map[string]int, micros map[string]int64, version string) event.Event {
	attrs := map[string]any{"model": model}
	for k, v := range tokens {
		attrs[k] = v
	}
	for k, v := range micros {
		attrs["provider_cost_"+k+"_micros"] = v
	}
	if version != "" {
		attrs["pricing_version"] = version
	}
	return event.Event{Type: event.TypeLLMRequest, Attrs: attrs}
}

// tok baut Token und den dazu passenden Betrag zu einem gegebenen Satz.
func at(tokens int, ratePerMillion float64) int64 {
	return int64(float64(tokens) / 1e6 * ratePerMillion * 1e6)
}

func find(t *testing.T, res LearnResult, model, class string) Proposal {
	t.Helper()
	for _, p := range res.Proposals {
		if p.Model == model && p.Class == class {
			return p
		}
	}
	t.Fatalf("kein Vorschlag für %s/%s in %+v", model, class, res.Proposals)
	return Proposal{}
}

func rate(v float64) *float64 { return &v }

func table() *Table {
	return &Table{Version: "t", Currency: "USD", Per: 1000000, Models: map[string]Rates{
		"m": {Input: rate(5.0), Output: rate(25.0)},
	}}
}

// TestSaetzeWerdenZurueckgerechnet ist der Zweck des Kommandos: die Klassen,
// die in der Tabelle als null stehen, aus den gemeldeten Beträgen erschließen.
func TestSaetzeWerdenZurueckgerechnet(t *testing.T) {
	evs := []event.Event{
		call("m", map[string]int{"input": 120000, "cache_read": 400000},
			map[string]int64{"input": at(120000, 5.0), "cache_read": at(400000, 0.5)}, "2026-06"),
		call("m", map[string]int{"input": 90000, "cache_read": 300000},
			map[string]int64{"input": at(90000, 5.0), "cache_read": at(300000, 0.5)}, "2026-06"),
	}
	res := Learn(evs, table())

	cr := find(t, res, "m", "cache_read")
	if cr.Conflict {
		t.Fatalf("Widerspruch, wo keiner ist: %+v", cr)
	}
	if round(cr.Rate) != 0.5 {
		t.Fatalf("cache_read = %v, erwartet 0.5", cr.Rate)
	}
	if cr.Current != nil {
		t.Fatal("die Tabelle hatte für cache_read nichts — Current müsste leer sein")
	}
	if !cr.Differs() {
		t.Fatal("ein Satz, wo bisher keiner war, weicht ab")
	}

	// Was schon in der Tabelle steht und bestätigt wird, weicht nicht ab.
	in := find(t, res, "m", "input")
	if in.Differs() {
		t.Fatalf("bestätigter Satz als Abweichung gemeldet: %+v", in)
	}
}

// TestWiderspruchWirdNichtGemittelt ist der Fall, für den die Prüfung da ist:
// ändert sich der Preis im Beobachtungszeitraum, wäre ein Mittelwert falscher
// als gar keine Zahl.
func TestWiderspruchWirdNichtGemittelt(t *testing.T) {
	evs := []event.Event{
		call("m", map[string]int{"input": 120000}, map[string]int64{"input": at(120000, 5.0)}, "2026-06"),
		call("m", map[string]int{"input": 120000}, map[string]int64{"input": at(120000, 6.0)}, "2026-07"),
	}
	res := Learn(evs, table())
	in := find(t, res, "m", "input")
	if !in.Conflict {
		t.Fatalf("Preiswechsel nicht erkannt: %+v", in)
	}
	if round(in.SpreadLo) != 5.0 || round(in.SpreadHi) != 6.0 {
		t.Fatalf("Spanne = %v bis %v", in.SpreadLo, in.SpreadHi)
	}
	if in.Differs() {
		t.Fatal("ein Widerspruch darf nicht als übernehmbare Abweichung gelten")
	}
	// Und er wird auch nicht geschrieben.
	tab := table()
	if n := tab.Apply(res); n != 0 {
		t.Fatalf("%d Sätze übernommen, obwohl widersprüchlich", n)
	}
	if *tab.Models["m"].Input != 5.0 {
		t.Fatalf("der alte Satz wurde überschrieben: %v", *tab.Models["m"].Input)
	}
	// Die beteiligten Preisversionen gehören in den Befund.
	if len(in.Versions) != 2 {
		t.Fatalf("Versionen = %v", in.Versions)
	}
}

// TestKleineBeobachtungenBegruendenKeinenWiderspruch: Beträge liegen als ganze
// Mikroeinheiten vor. Bei wenigen Token macht die Rundung allein Prozente aus
// — daraus darf kein Preiswechsel gefolgert werden.
func TestKleineBeobachtungenBegruendenKeinenWiderspruch(t *testing.T) {
	evs := []event.Event{
		call("m", map[string]int{"input": 11}, map[string]int64{"input": 55}, ""),
		call("m", map[string]int{"input": 13}, map[string]int64{"input": 66}, ""),
		call("m", map[string]int{"input": 200000}, map[string]int64{"input": at(200000, 5.0)}, ""),
	}
	res := Learn(evs, table())
	if in := find(t, res, "m", "input"); in.Conflict {
		t.Fatalf("Rundung kleiner Beobachtungen als Widerspruch gewertet: %+v", in)
	}
}

// TestNullBelegtKeinenSatz: "keine Cache-Writes, keine Kosten" ist kein Beleg
// für einen Satz von null.
func TestNullBelegtKeinenSatz(t *testing.T) {
	evs := []event.Event{
		call("m", map[string]int{"input": 100000, "cache_write": 0},
			map[string]int64{"input": at(100000, 5.0), "cache_write": 0}, ""),
	}
	res := Learn(evs, table())
	for _, p := range res.Proposals {
		if p.Class == "cache_write" {
			t.Fatalf("aus null Token wurde ein Satz gefolgert: %+v", p)
		}
	}
}

// TestOhneBetragKeinVorschlag: ein Adapter, der keine Kosten meldet, liefert
// keine Grundlage — und das wird gezählt statt verschwiegen.
func TestOhneBetragKeinVorschlag(t *testing.T) {
	evs := []event.Event{
		call("m", map[string]int{"input": 100000}, nil, ""),
		call("m", map[string]int{"input": 100000}, nil, ""),
	}
	res := Learn(evs, table())
	if len(res.Proposals) != 0 {
		t.Fatalf("Vorschläge ohne Grundlage: %+v", res.Proposals)
	}
	if res.Skipped != 2 {
		t.Fatalf("Skipped = %d, erwartet 2", res.Skipped)
	}
}

func TestApplySchreibtNurEindeutiges(t *testing.T) {
	evs := []event.Event{
		call("m", map[string]int{"cache_read": 400000}, map[string]int64{"cache_read": at(400000, 0.5)}, ""),
		call("m", map[string]int{"cache_read": 200000}, map[string]int64{"cache_read": at(200000, 0.5)}, ""),
	}
	tab := table()
	res := Learn(evs, tab)
	if n := tab.Apply(res); n != 1 {
		t.Fatalf("%d Sätze übernommen, erwartet 1", n)
	}
	got := tab.Models["m"].CacheRead
	if got == nil || *got != 0.5 {
		t.Fatalf("cache_read = %v", got)
	}
	// Zweimal anwenden ändert nichts mehr.
	if n := tab.Apply(Learn(evs, tab)); n != 0 {
		t.Fatalf("%d Sätze beim zweiten Lauf", n)
	}
}

// TestFremdeWaehrungWirdNichtVerrechnet: aus einem Euro-Betrag einen
// Dollarsatz zurückzurechnen ergäbe eine Zahl, die wie ein Satz aussieht.
func TestFremdeWaehrungWirdNichtVerrechnet(t *testing.T) {
	eur := call("m", map[string]int{"cache_read": 400000},
		map[string]int64{"cache_read": at(400000, 0.4)}, "")
	eur.Attrs["provider_cost_currency"] = "EUR"
	usd := call("m", map[string]int{"cache_read": 400000},
		map[string]int64{"cache_read": at(400000, 0.5)}, "")
	usd.Attrs["provider_cost_currency"] = "USD"

	res := Learn([]event.Event{eur, usd}, table())
	if res.SkippedCurrency != 1 {
		t.Fatalf("SkippedCurrency = %d", res.SkippedCurrency)
	}
	if len(res.OtherCurrencies) != 1 || res.OtherCurrencies[0] != "EUR" {
		t.Fatalf("OtherCurrencies = %v", res.OtherCurrencies)
	}
	cr := find(t, res, "m", "cache_read")
	if cr.Conflict {
		t.Fatal("die Euro-Beobachtung hat einen Widerspruch erzeugt")
	}
	if round(cr.Rate) != 0.5 {
		t.Fatalf("Satz = %v — die fremde Währung ist eingeflossen", cr.Rate)
	}
	if cr.Samples != 1 {
		t.Fatalf("Beobachtungen = %d, erwartet 1", cr.Samples)
	}
}

// TestOhneWaehrungsangabe: ältere Adapter melden keine. Ihre Daten zu
// verwerfen wäre die schlechtere Wahl als die Währung der Tabelle zu
// unterstellen.
func TestOhneWaehrungsangabe(t *testing.T) {
	res := Learn([]event.Event{
		call("m", map[string]int{"cache_read": 400000},
			map[string]int64{"cache_read": at(400000, 0.5)}, ""),
	}, table())
	if res.SkippedCurrency != 0 {
		t.Fatalf("SkippedCurrency = %d", res.SkippedCurrency)
	}
	if cr := find(t, res, "m", "cache_read"); round(cr.Rate) != 0.5 {
		t.Fatalf("Satz = %v", cr.Rate)
	}
}

func TestStaffelmodelleWerdenNichtAlsGrundpreisGelernt(t *testing.T) {
	tab := table()
	tab.Tiers = []Tier{{
		Model: "m", AbovePrompt: 100000,
		Rates: Rates{Input: rate(10), Output: rate(50)},
	}}
	evs := []event.Event{
		call("m", map[string]int{"input": 50000}, map[string]int64{"input": at(50000, 5)}, "t"),
		call("m", map[string]int{"input": 100001}, map[string]int64{"input": at(100001, 10)}, "t"),
	}

	res := Learn(evs, tab)
	if res.SkippedTiers != 2 {
		t.Fatalf("SkippedTiers = %d, erwartet 2", res.SkippedTiers)
	}
	if len(res.Proposals) != 0 {
		t.Fatalf("Staffelpreise erzeugten Grundpreisvorschläge: %+v", res.Proposals)
	}
	if n := tab.Apply(res); n != 0 {
		t.Fatalf("%d Sätze übernommen, erwartet 0", n)
	}
	if got := *tab.Models["m"].Input; got != 5 {
		t.Fatalf("Grundpreis wurde verändert: %v", got)
	}
}
