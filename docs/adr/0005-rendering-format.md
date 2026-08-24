# ADR 0005 — Blockliste ist die Schnittstelle, Markdown eine Serialisierung

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §4.7, §9
- Beantwortet eine offene Frage aus §9

## Kontext

§9 lässt offen:

> Rendering-Format: ein Markdown-Block oder strukturierte Message-Liste?
> Beeinflusst Cache-Verhalten

Die Frage ist echt und mit heutigem Wissen nicht zu entscheiden. Eine
Message-Liste erlaubt manchen Anbietern feineres Cachen, eine
Markdown-Fläche ist einfacher, überall gleich und leichter zu prüfen. Welche
Variante billiger ist, hängt am Anbieter und wird sich ändern.

M2 braucht trotzdem *eine* Ausgabe, und §8 verlangt Golden-File-Tests darauf.

## Entscheidung

Die Frage wird nicht entschieden, sondern **verlagert**.

`render.Blocks(Input) []Block` ist die Schnittstelle. Ein Block trägt seine
Herkunft (`Kind`), seinen Titel, seinen Text und die Angabe, ob er stabil ist.
`render.Markdown` ist eine Serialisierung dieser Liste — die erste, nicht die
einzige. Eine Message-Liste wäre eine zweite Funktion über derselben Liste,
kein Umbau.

Die Golden-Files prüfen die Markdown-Fassung, weil sie die ist, die es gibt.
Die `Stable`-Markierung wird getrennt geprüft, damit die Cache-Eigenschaft
nicht an der Serialisierung hängt.

## Was dabei festgelegt wurde

- **Reihenfolge stabil → flüchtig**, wie §4.7 verlangt. `kb`, `workflow` und
  `roleBrief` sind stabil; `taskSections`, `taskRefs` und `lastRejection`
  hängen an der Aufgabe. `StablePrefix` zählt die führenden stabilen Blöcke,
  und ein Test prüft, dass sie ein zusammenhängendes Präfix bilden — sonst
  bräche der Cache, laut §4.7 "der größte einzelne Kostenhebel im System".
- **Die Aufgabenkennung steht am Ende.** Naheliegend wäre "Aufgabe 104" als
  Überschrift. Sie ist aber der flüchtigste Teil überhaupt und zerschlüge vorn
  das gemeinsame Präfix aller Läufe derselben Rolle.
- **Ein Dokument erscheint einmal.** Taucht dasselbe Dokument in einem frühen
  und einem späten Layer auf, gewinnt der frühe: das hält das cachefähige
  Präfix größer.
- **Ein leerer Abschnitt verschwindet nicht**, sondern wird als "(noch nicht
  geschrieben)" ausgewiesen. §4.8 lässt die Task-Datei abschnittsweise
  wachsen; ein weggelassener Abschnitt sähe für den Agenten aus, als sei er
  nicht vorgesehen.

## Konsequenzen

- Der Wechsel auf eine Message-Liste kostet eine neue Funktion und neue
  Golden-Files, aber keine Änderung an `Blocks` und keine an den Aufrufern.
- Die Schätzung `~N tok` ist eine Schätzung (Zeichen durch vier) und trägt
  deshalb eine Tilde. §4.5 verlangt für Nutzungsdaten "Token sind Fakten" —
  das ist eine andere Zahl aus einer anderen Quelle und darf nicht so
  aussehen, als wäre sie gemessen.
