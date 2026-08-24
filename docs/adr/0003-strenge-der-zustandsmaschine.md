# ADR 0003 — Was die Zustandsmaschine ablehnt

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §4.2

## Kontext

§4.2 beschreibt die Zustandsmaschine als „v1 bewusst dumm" und zählt auf, was
es *nicht* gibt: bedingte Verzweigungen, Schleifen im Übergang, Zeit-Trigger,
Sub-Boards. Die Begründung steht dabei:

> Sobald Verzweigung und Schleifen erlaubt sind, ist es eine Programmiersprache
> und konkurriert mit LangGraph statt mit Jira.

Das Dokument sagt aber nicht, ob diese Aufzählung nur beschreibend ist (wir
bauen es einfach nicht) oder normativ (eine Config, die es versucht, wird
abgelehnt). Der Unterschied ist erheblich: eine Config, deren Absicht
stillschweigend ignoriert wird, ist schlimmer als eine, die abgelehnt wird.

## Entscheidung

Normativ. `config.Load` lehnt ab und nennt den Grund. Konkret:

| Abgelehnt | Grund |
|---|---|
| Übergang von X nach X | §4.2 „keine Schleifen im Übergang" |
| ausgehender Übergang aus dem Endzustand | §4.2 „genau ein Endzustand" — ein Endzustand mit Ausgang ist keiner |
| zweimal dieselbe Kante | Mehrdeutig: welche Gates gälten? |
| Spalte ohne eingehenden Übergang (außer Start) | unerreichbar, fast immer ein Tippfehler |
| Spalte ohne ausgehenden Übergang (außer Ende) | Sackgasse, in der Aufgaben verschwinden |
| Gate-Typ außer `cmd` | siehe [ADR 0004](0004-cmd-gate-exitcode.md) |
| zwei Gates gleichen Namens an einer Kante | Gate-Namen stehen in Events und Fehlern; doppelte machen beides mehrdeutig |
| unbekanntes Feld in der Config | Invariante 1: das Schema gehört dem Framework |

## Ausdrücklich *nicht* abgelehnt

**Mehrere ausgehende Kanten aus einer Spalte.** Das ist keine „bedingte
Verzweigung" im Sinne von §4.2 — dort geht es um Bedingungen *innerhalb* eines
Übergangs. Mehrere Kanten sind der Graph selbst; `ready -> design` und
`ready -> doing` nebeneinander sind genau das, was §4.1 im Beispiel zeigt.

**Rückwärtskanten.** `review -> doing` ist erlaubt und notwendig: §4.7 nennt
`lastRejection()` als Layer „nur wenn aus review zurückgekommen". Ein Board
ohne Rückweg könnte das nie auslösen.

## Konsequenzen

- Ein Tippfehler in einem Spaltennamen wird beim Laden gemeldet, nicht erst,
  wenn eine Aufgabe hängen bleibt.
- Die Prüfungen sind zugleich die Zusicherung, auf die sich `AllowedNext`
  verlässt: was dort steht, ist tatsächlich gangbar.
- Erweiterungen späterer Meilensteine (Sub-Boards, Zeit-Trigger) müssen diese
  Prüfungen bewusst aufweichen. Das ist beabsichtigt — es zwingt zu einer
  Entscheidung statt zu einem Versehen.
