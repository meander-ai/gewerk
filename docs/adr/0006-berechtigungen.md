# ADR 0006 — Der Nullwert ist das Universum

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §2 (Invariante 5), §4.6

## Kontext

Invariante 5 lautet:

> Berechtigungen verengen sich nur. Auflösung ist eine Schnittmenge,
> kommutativ, **ohne Spezifitätsregeln**. Keine Ebene kann etwas zurückholen.

Der naheliegende Bau wäre: jede Achse (Rolle, Zustand, Projekt) trägt eine
Menge bei; eine Achse, die nichts sagt, wird übersprungen. Das ist falsch, und
zwar genau an der Stelle, die der Satz ausschließt.

„Abwesend heißt überspringen" **ist** eine Spezifitätsregel. Das Ergebnis
hinge daran, *ob* eine Ebene gesprochen hat, nicht nur *was* sie gesagt hat.
Eine Achse, die `[]` schreibt, wirkte anders als eine, die schweigt, und die
Faltung ließe sich nicht mehr umordnen, ohne mitzuführen, welcher Fall
vorliegt.

## Entscheidung

Der Nullwert von `scope.Set` **ist** das Universum. Damit ist er das neutrale
Element der Schnittmenge, und `Intersect` ist eine Faltung ohne eine einzige
Fallunterscheidung:

```go
func Intersect(sets ...Set) Set {
	var terms [][]Pattern
	for _, s := range sets {
		terms = append(terms, s.terms...)
	}
	return Set{terms: canonTerms(terms)}
}
```

Welchen Standard eine Achse hat, entscheidet der Aufrufer beim Bau, nicht der
Operator. Eine Rolle ohne `grant` bekommt `Empty()` — §4.6 nennt als Standard
für scope ausdrücklich „eng". Ein Zustand ohne Eintrag bekommt `Universe()`.
Beides steht je einmal an der Stelle, an der die Achse entsteht.

Die Darstellung ist eine **Konjunktion von Musterlisten**: ein Pfad gehört
dazu, wenn er in jeder Liste auf mindestens ein Muster passt. Die Schnittmenge
zweier Globmengen lässt sich nicht wieder als Globmenge schreiben — die Frage
nach der Zugehörigkeit eines konkreten Pfades aber schon, und nur die wird
gebraucht.

`canonTerms` sortiert. Dadurch ist das Ergebnis nicht nur bedeutungsgleich,
sondern für jede Reihenfolge der Argumente **byte-gleich**. Erst das macht die
Kommutativität prüfbar statt behauptbar: der Test vergleicht alle
Permutationen mit `reflect.DeepEqual`, einschließlich der Fälle, in denen
Achsen schweigen.

## scope und deny sind zwei Typen

§4.6 verlangt:

> `scope` und `deny` sind begrifflich zu trennen und dürfen nie über denselben
> Mechanismus laufen. ... Wenn beides derselbe Mechanismus ist, lockert jemand
> eine Regel wegen zu wenig Kontext und lockert dabei versehentlich eine echte
> Grenze.

Umgesetzt als zwei Typen mit zwei Operationen, nicht als zwei Aufrufe
desselben:

| | `Set` | `Deny` |
|---|---|---|
| Operation | `Intersect` (Schnittmenge) | `Union` (Vereinigung) |
| Wirkung | verengt | überstimmt |
| Gegenrichtung | keine | keine |

Es gibt weder ein `Widen` noch ein `Allow`. Beides zu bauen wäre eine Zeile;
dass es sie nicht gibt, ist die Zusage.

## Konsequenzen

- Ein Layer kann nichts hereinholen, was die Rechte nicht hergeben. Ein
  `kb`-Layer, der auf einen Pfad außerhalb des Grants zeigt, wird von
  `context --explain` als verworfen ausgewiesen — und ist damit als
  Config-Fehler sichtbar, statt still zu wirken.
- Die Muster tragen ihre Herkunft mit (`Pattern.Source`). Ohne sie könnte
  §5.3 nicht sagen, *warum* eine Datei im Kontext liegt, sondern nur, *dass*
  sie es tut.
- Für die Verwerfungsgründe gibt es eine Rückwärtssuche über **alle** Scopes,
  auch die, die der fragenden Rolle fehlen. Nur so wird aus "fehlt" die Zeile,
  die §5.3 zeigt: „nicht in scope (nur brain über analysis)".
