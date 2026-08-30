package task

import "testing"

// vorlage ist der Rumpf, den `task create` anlegt.
const vorlage = "\n## Beschreibung\n\n\n## Akzeptanzkriterien\n\n- [ ] \n"

// TestAbschnittSchreibenLaesstDenRestInRuhe ist die tragende Zusage: geändert
// werden nur die Zeilen dieses Abschnitts.
//
// Die Datei neu zu setzen wäre einfacher, änderte aber jedes Mal auch das,
// wonach niemand gefragt hat — eine Task-Datei liegt im Repo und wird im
// Editor geöffnet.
func TestAbschnittSchreibenLaesstDenRestInRuhe(t *testing.T) {
	tk := &Task{Body: "\n## Eins\n\nalt\n\n## Zwei\n\n  eingerückt\n\ttab\n"}
	tk.SetSection("Eins", "neu")

	want := "\n## Eins\n\nneu\n\n## Zwei\n\n  eingerückt\n\ttab\n"
	if tk.Body != want {
		t.Errorf("body =\n%q\nerwartet\n%q", tk.Body, want)
	}
}

// TestNeuerAbschnittBekommtEineLeerzeile: ohne sie klebte die Überschrift an
// der letzten Zeile des Vorgängers — Markdown liest das anders, und ein
// Mensch auch.
func TestNeuerAbschnittBekommtEineLeerzeile(t *testing.T) {
	tk := &Task{Body: vorlage}
	tk.SetSection("Offene Fragen", "Welcher Endpunkt?")

	want := "\n## Beschreibung\n\n\n## Akzeptanzkriterien\n\n- [ ] \n\n## Offene Fragen\n\nWelcher Endpunkt?\n"
	if tk.Body != want {
		t.Errorf("body =\n%q\nerwartet\n%q", tk.Body, want)
	}
	if got, ok := tk.Section("Offene Fragen"); !ok || got != "Welcher Endpunkt?" {
		t.Fatalf("gelesen = %q, %v", got, ok)
	}
}

// TestAbschnittLeerenGehtAuch: ohne die Unterscheidung "kein Abschnitt
// genannt" gegen "Abschnitt auf leer setzen" ließe sich einer nie räumen.
func TestAbschnittLeerenGehtAuch(t *testing.T) {
	tk := &Task{Body: "\n## Eins\n\nsteht da\n\n## Zwei\n\nbleibt\n"}
	tk.SetSection("Eins", "")

	if got, ok := tk.Section("Eins"); !ok || got != "" {
		t.Fatalf("Eins = %q, %v", got, ok)
	}
	if got, _ := tk.Section("Zwei"); got != "bleibt" {
		t.Fatalf("Zwei = %q", got)
	}
}

// TestLetzterAbschnitt: ohne folgende Überschrift reicht der Abschnitt bis
// zum Dateiende.
func TestLetzterAbschnitt(t *testing.T) {
	tk := &Task{Body: "\n## Eins\n\nalt\n"}
	tk.SetSection("Eins", "neu\nzweizeilig")
	if got, _ := tk.Section("Eins"); got != "neu\nzweizeilig" {
		t.Fatalf("Eins = %q", got)
	}
	if len(Sections(tk.Body)) != 1 {
		t.Fatalf("aus einem Abschnitt wurden %d", len(Sections(tk.Body)))
	}
}

// TestAbschnittsnameIgnoriertGrossschreibung — wer "beschreibung" tippt,
// meint den Abschnitt, der da ist, und legt keinen zweiten an.
func TestAbschnittsnameIgnoriertGrossschreibung(t *testing.T) {
	tk := &Task{Body: vorlage}
	tk.SetSection("beschreibung", "text")
	if n := len(Sections(tk.Body)); n != 2 {
		t.Fatalf("%d Abschnitte, erwartet 2 — es wurde ein zweiter angelegt", n)
	}
	if got, _ := tk.Section("Beschreibung"); got != "text" {
		t.Fatalf("Beschreibung = %q", got)
	}
}

// TestSchreibenUndLesenSindUmkehrungen über mehrere Runden — sonst wüchse die
// Datei bei jeder Änderung um Leerzeilen.
func TestSchreibenUndLesenSindUmkehrungen(t *testing.T) {
	tk := &Task{Body: vorlage}
	tk.SetSection("Beschreibung", "eins")
	nach1 := tk.Body
	tk.SetSection("Beschreibung", "eins")
	if tk.Body != nach1 {
		t.Errorf("zweimal dasselbe zu schreiben ändert die Datei:\n%q\n%q", nach1, tk.Body)
	}
	tk.SetSection("Beschreibung", "zwei")
	tk.SetSection("Beschreibung", "eins")
	if tk.Body != nach1 {
		t.Errorf("hin und zurück ergibt nicht dasselbe:\n%q\n%q", nach1, tk.Body)
	}
}
