# ADR 0011 — OCEL-Export: JSON als Standard, SQLite hinter einem Baumarkierer

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §4.4, §8 (M4), [ADR 0001](0001-runtime.md), [ADR 0010](0010-auswertung-statt-process-mining.md)

## Kontext

§4.4 nennt den Export beim Namen:

> Lesepfad: Konverter `log → OCEL 2.0 SQLite` als reine Projektion, für pm4py.
> OCEL nicht als Schreibformat verwenden — JSON/XML sind Dokumente, SQLite ist
> in Git nicht diffbar.

Der Satz nennt SQLite. Sein *Argument* betrifft aber den Schreibpfad: JSON und
XML taugen nicht als Log, weil sie Dokumente sind (man schreibt sie ganz neu,
statt anzuhängen), und SQLite taugt nicht als Log, weil Git es nicht diffen
kann. Für den **Lesepfad** sagt der Satz nur, dass es einen geben soll.

OCEL 2.0 kennt drei Formate: relational (SQLite), XML und JSON. Alle drei sind
Teil desselben Standards, und gängige Werkzeuge lesen mehrere davon.

## Die Zahl, die entschieden hat

Der einzige reine Go-Treiber für SQLite (`modernc.org/sqlite`) verdoppelt das
Binary:

| Bauart | Größe |
|---|---|
| `go build` | 6,1 MB |
| `go build -tags sqlite` | 12,2 MB |

ADR 0001 hat sich für Go entschieden, weil das Werkzeug in *fremde* Repos
wandert und dort wenig wiegen soll. Diese Last jedem aufzuerlegen, der nur
einen Export braucht, den ein Werkzeug seiner Wahl öffnet, widerspräche der
eigenen Begründung.

Ein cgo-Treiber wäre schlimmer: er brächte die statische Verlinkung und die
Cross-Kompilierung zu Fall, also genau die zwei Eigenschaften, die ADR 0001
zugesagt hat.

## Entscheidung

**JSON ist der Standard.** `gewerk ocel export` schreibt OCEL-2.0-JSON und
braucht dafür keine Abhängigkeit.

**SQLite bleibt, hinter `-tags sqlite`.** Wer den Export in einem Werkzeug
braucht, das SQL spricht, baut ihn ein. Fragt jemand mit einem Binary ohne
Markierer nach SQLite, nennt die Meldung den Bauweg und die Alternative —
§5.2 verlangt Fehler mit Handlungsanweisung, und „Format unbekannt" wäre hier
schlicht falsch: es ist bekannt, nur nicht eingebaut.

**Das Modell ist formatfrei.** `ocel.Project` erzeugt eine Datenstruktur, und
die beiden Schreiber sind Sichten darauf — dasselbe Verhältnis wie zwischen
`render.Blocks` und `render.Markdown` ([ADR 0005](0005-rendering-format.md)).
Ein dritter Schreiber (XML) wäre eine Datei, kein Umbau.

## Was der Export erhält

Die Attributgeschichte der Objekte ist der Punkt, an dem sich §4.4 auszahlt:

> Die Board-Spalte ist kein Objekt, sondern ein zeitveränderliches Attribut von
> `task`. Nur so ist „welche Spalte war beim Request aktiv" auswertbar.

Im Export wird daraus die Attributgeschichte von `task`: eine Anfangszeile mit
dem Epochenstempel und je eine Zeile pro Spaltenwechsel. Damit bleibt die
Frage auch außerhalb von gewerk beantwortbar — in SQL:

```sql
SELECT state FROM object_task
WHERE ocel_id = 'task-104' AND state IS NOT NULL AND ocel_time <= ?
ORDER BY ocel_time DESC LIMIT 1
```

Ebenso bleiben die Qualifier erhalten. §4.4 nennt sie bedeutungstragend
(„`charged_to` vs. `subject` löst später Divergenz auf"); gingen sie verloren,
wäre der Export eine Liste statt eines Modells.

## Objekt-zu-Objekt: eine Beziehung, nicht null

OCEL kennt neben E2O auch Beziehungen zwischen Objekten. Die Tabelle leer zu
lassen wäre spezifikationskonform gewesen — es gibt hier aber echte Daten
dafür: **ein Lauf ist an seine Aufgabe gebunden, und zwar dauerhaft.** Nicht
nur im Augenblick von `run_started`, sondern über seine ganze Lebenszeit.

Als reine Ereignisbeziehung ginge das verloren: `event_object` sagt, dass der
Startvorgang die Aufgabe berührt hat, nicht dass der Lauf *für* sie da ist.
§4.4 führt `run` und `task` als getrennte Objekttypen genau deshalb.

Weitere O2O-Beziehungen gibt es derzeit nicht. Rolle und Gate stehen in keiner
dauerhaften Beziehung zu einem einzelnen Objekt — sie treten je Ereignis auf,
und dort gehören sie hin.

## Abnahme

§8 nennt als Kriterium „pm4py öffnet den Export". Der Auftraggeber möchte
pm4py nicht nutzen, und das Kriterium wird deshalb ersetzt durch: **der Export
entspricht der Spezifikation**, geprüft gegen sie statt gegen ein Werkzeug.

Geprüft wird für SQLite, dass alle Tabellen der Spezifikation da sind, dass die
Anfangswerte den Epochenstempel und ein leeres `ocel_changed_field` tragen,
dass jede Änderungszeile ihr Feld nennt, und dass sich Ereignisse über die
Qualifier mit Objekten verknüpfen lassen. Für JSON, dass die vier
Spitzenlisten (`eventTypes`, `objectTypes`, `events`, `objects`) da sind und
die Attributgeschichte erhalten bleibt.

Der Wert liegt im Standard, nicht in einem bestimmten Leser.

## Konsequenzen

- Das Standard-Binary bleibt bei 6,1 MB. ADR 0001s Zusage hält.
- Ein Export ist ein Abbild: eine vorhandene Datei wird ersetzt, nie
  fortgeschrieben. Zwei Exporte desselben Logs sind byte-gleich.
- Der Export gehört nicht ins Repo. Bei SQLite ist das §4.4s eigenes Argument;
  bei JSON gilt es der Sache nach genauso, weil er jederzeit neu entsteht.
