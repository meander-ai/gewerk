# ADR 0004 — `cmd` ist ein Adapter, nicht ein Protokoll-Gate

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §4.3

## Kontext

§4.3 legt das Gate-Protokoll fest:

```
stdin:   { task, from, to, workspace, event_log_tail }
stdout:  { pass: bool, reason: string, evidence?: [...] }
exit:    0 = Gate hat entschieden, !=0 = Gate selbst ist kaputt
```

und nennt im selben Abschnitt `cmd(...)` als eingebauten Typ, „deterministisch,
Shell", mit dem Beispiel `cmd("npm test")`.

Beides zusammen ist widersprüchlich. `npm test` gibt kein JSON auf stdout aus,
und es endet bei fehlgeschlagenen Tests mit Exitcode 1. Nach dem Wortlaut des
Protokolls wäre das „Gate selbst ist kaputt" — obwohl es genau das Urteil
gefällt hat, für das man es eingehängt hat.

§10.4 verlangt bei einem solchen Widerspruch, ihn zu benennen statt selbst zu
entscheiden. Er wird hiermit benannt; die getroffene Auflösung ist die einzige,
unter der das Beispiel aus §4.3 überhaupt funktioniert, und wird deshalb
umgesetzt statt zurückgestellt.

## Entscheidung

`cmd` ist ein **eingebauter Adapter auf Shell-Konventionen**, kein
Protokoll-Gate. Für ihn gilt:

- Exitcode 0 → bestanden
- Exitcode != 0 → **abgelehnt** (ein Urteil, kein Defekt)
- stdout/stderr → die letzten 20 nicht-leeren Zeilen werden `evidence`
- Das Gate kann gar nicht starten, oder es läuft in den Timeout → **Defekt**
  (Fehlercode `GATE_BROKEN`, nicht `GATE_FAILED`)

Die Eingabe nach §4.3 liegt trotzdem als JSON auf stdin, zusätzlich sind
`GEWERK_TASK`, `GEWERK_FROM`, `GEWERK_TO` und `GEWERK_GATE` gesetzt. Ein
Shell-Gate, das den Kontext braucht, kommt so ohne JSON-Parsing aus; eines, das
ihn nicht braucht, ignoriert stdin folgenlos.

Sobald ein Typ dazukommt, der stdout auswertet (in §4.3 wären das `schema`,
`judge`, `quorum`), gilt für ihn das Protokoll wörtlich, Exitcode-Semantik
eingeschlossen.

## Warum die Unterscheidung Urteil/Defekt zählt

Ein hängendes oder nicht startbares Gate als „abgelehnt" zu melden, schickt den
Nutzer in die falsche Richtung: er sucht den Fehler in seiner Aufgabe, während
das Gate kaputt ist. Deshalb zwei getrennte Fehlercodes, und deshalb ist ein
Timeout ausdrücklich ein Defekt.

## Konsequenzen

- `cmd("npm test")` aus §4.3 tut, was der Leser erwartet.
- Ein abgelehntes Gate wird als Event geschrieben, nicht nur gemeldet. Wie oft
  ein Gate ablehnt, ist eine Prozesskennzahl — §6 argumentiert genauso für die
  Häufigkeit von Handedits.
- Ein Gate-Typ, den M1 nicht kennt, wird beim Laden der Config abgelehnt. Ein
  `judge`-Gate, das stillschweigend nie liefe, wäre die gefährlichere Variante.
