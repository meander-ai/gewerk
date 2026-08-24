# ADR 0007 — `assign` bindet an die ausgehende Kante

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §4.1, §5.2, §8

## Kontext

§4.1 zeigt `assign` an einem Übergang:

```ts
.transition("ready", "doing", { assign: "dev", gates: [...] })
```

und sagt nicht, an welchem Ende es hängt. Zwei Lesarten sind sprachlich
gleich naheliegend:

1. **Eingehend** — "wer in `doing` landet, gehört dem dev". Eine Aufgabe
   gehört der Rolle, die sie zuletzt zugewiesen bekam.
2. **Ausgehend** — "diesen Übergang führt der dev aus". Eine Aufgabe ist für
   eine Rolle da, solange aus ihrer Spalte eine dieser Rolle zugewiesene Kante
   führt.

Der Unterschied ist nicht akademisch: er entscheidet, was `gewerk next
--role=dev` findet, und damit, welche Aufgaben ein Agent überhaupt sieht.

## Entscheidung

**Ausgehend.** Entschieden nicht nach Geschmack, sondern durch §8:

> **M3 — Agenten-Anbindung** … Erfolg = ein Task läuft ohne menschliches Zutun
> von `ready` nach `review`.

Unter Lesart 1 ist in `ready` niemand zuständig: die einzige Kante *nach*
`ready` ist `backlog -> ready`, und die trägt kein `assign`. Ein Agent fände
dort nie etwas, und das Kriterium wäre nicht erfüllbar — auch nicht mit einer
anders geschriebenen Config, denn `ready` bekäme sein `assign` dann von einer
Kante, die den Zustand *verlässt* und damit wieder Lesart 2 wäre.

Lesart 2 macht das Kriterium erreichbar und ergibt zugleich die
natürlichere Aussage: `assign` benennt, wer arbeitet, nicht, wo etwas liegt.

## Folge: ein Prädikat, keine Zuordnung

Aus einer Spalte können mehrere Kanten mit verschiedenen Rollen führen — aus
`ready` etwa der Analyst nach `design` und der Entwickler nach `doing`. Es
gibt deshalb keine Funktion "die zuständige Rolle dieser Spalte", sondern ein
Prädikat:

```go
func (c *Config) RoleActsIn(state, role string) bool
```

Das ist keine Mehrdeutigkeit, sondern schlicht Arbeit für beide. Eine
Funktion, die *eine* Rolle zurückgeben müsste, hätte hier raten müssen.

## Auswahlregel von `next`

§5.2 verlangt, dass `next` *einen* Task liefert, keine Auswahl. Die Regel
lautet: unter den Aufgaben, aus deren Spalte eine dieser Rolle zugewiesene
Kante führt, die am längsten wartende; bei gleichem Zeitstempel die mit der
kleineren Kennung.

Die Gleichstandsregel ist nicht kosmetisch. Zwei Aufgaben können im selben
Ereignisstapel in dieselbe Spalte gekommen sein und tragen dann denselben
Zeitstempel; ohne zweites Kriterium hinge die Antwort daran, in welcher
Reihenfolge die Projektion sie gerade liefert — und Go randomisiert
Map-Iteration.

## Konsequenzen

- Eine Aufgabe kann gleichzeitig für mehrere Rollen anliegen. Das ist
  gewollt und bildet ab, was §4.6 mit drei unabhängigen Achsen meint.
- Eine Spalte ohne ausgehende `assign`-Kante ist für Agenten unsichtbar.
  `next` sagt das ausdrücklich und nennt die Spalten, in denen die Rolle
  handelt — sonst wäre "nichts zu tun" nicht von "falsch konfiguriert" zu
  unterscheiden.
- Der Endzustand hat per §4.2 keine ausgehende Kante und gehört damit
  niemandem. Das ist richtig: dort ist nichts mehr zu tun.
