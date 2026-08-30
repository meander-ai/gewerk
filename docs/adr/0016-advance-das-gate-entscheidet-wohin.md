# ADR 0016 — `advance`: das Gate entscheidet, wohin

- Status: akzeptiert
- Datum: 2026-08-30
- Betrifft: HANDOVER.md §4.2, §4.3, §5.2
- Folgt aus: [ADR 0003](0003-strenge-der-zustandsmaschine.md), [ADR 0004](0004-cmd-gate-exitcode.md)

## Kontext

§4.2 zählt auf, was die Zustandsmaschine nicht kann, und schließt mit einem
Satz, der bisher nur zur Hälfte eingelöst war:

> Wer Verzweigung braucht, schreibt ein Gate, das die Entscheidung trifft

Ein Gate konnte keine Entscheidung treffen. Das Protokoll aus §4.3 gibt
`{ pass, reason, evidence? }` zurück — ein Boolean. `task move 104 review`
nennt das Ziel, die Engine sucht die Kante, deren Gates sagen ja oder nein.

Wer also entschied, war der Aufrufer; das Gate legte Veto ein. Für einen
Menschen ist das richtig. Für einen Agenten widerspricht es §5.2:

> Der Agent bekommt eine Arbeitsanweisung, keine Auswahl.

Ein Ziel zu nennen *ist* eine Auswahl. Und es ist die falsche Frage an einen
Agenten: er weiß, ob er fertig ist; wohin die Arbeit dann gehört, ist eine
Eigenschaft des Prozesses, nicht seiner Zuständigkeit.

## Entscheidung

`gewerk task advance <task>` — der Aufrufer meldet, dass er fertig ist, und
nennt kein Ziel. Über das Ziel entscheiden zwei Instanzen in dieser Reihenfolge.

### 1. Der Router der Spalte

```json
"routers": {
  "doing": { "run": "sh .gewerk/routers/urteil.sh", "timeout": "5m" }
}
```

Ein Router hängt an der **Spalte**, nicht an einer Kante. Das ist der Kern:
beim Verlassen von `doing` ist noch keine Kante gewählt — das ist ja gerade die
Frage. Ein Router an eine Kante zu binden hieße, ihn an eine der Antworten zu
hängen, über die er entscheiden soll.

Anders als ein `cmd`-Gate ist er ein **Protokoll-Prozess nach §4.3**: stdout
trägt das Urteil, ein Exitcode != 0 ist ein Defekt. ADR 0004 hat genau diesen
Fall offengelassen — „sobald ein Typ dazukommt, der stdout auswertet, gilt für
ihn das Protokoll wörtlich". Deshalb trägt ein Router auch kein `type`: es gäbe
nur eines.

| stdin | stdout |
|---|---|
| `{ task, from, workspace, allowed_next, event_log_tail }` | `{ pass, reason, next?, evidence? }` |

`allowed_next` ist der Unterschied zu einem Gate. Ohne die Liste könnte ein
Router nur raten, welche Spalten zur Wahl stehen, und ein geratener Name wäre
ein Defekt, den er nicht verschuldet hat.

Drei Antworten:

- `pass: false` → die Arbeit ist noch nicht so weit, die Spalte zu verlassen.
  Ein Urteil wie jedes Gate-Urteil, die Aufgabe bleibt stehen.
- `pass: true, next: "review"` → diese Spalte.
- `pass: true` ohne `next` → „entscheide du", es greift Punkt 2. Leer heißt
  ausdrücklich nicht „nirgendwo".

### 2. Die Reihenfolge der Kanten

Ohne Router — oder wenn er kein Ziel nennt — ist `transitions` eine
Routing-Tabelle: die erste Kante, deren Gates alle bestehen, gewinnt.

```json
{ "from": "doing", "to": "review",  "gates": [tests, lint] },
{ "from": "doing", "to": "blocked", "gates": [braucht-entscheidung] },
{ "from": "doing", "to": "design" }
```

Erste passende Zeile gewinnt, die Kante ohne Gates ist der Auffang und steht
zuletzt. Deklarationsreihenfolge und nicht Spaltenfolge: die Reihenfolge in der
Datei gehört dem Nutzer, und seit ADR 0015 hält der Config-Writer sie stabil.

### Beides zusammen, nicht als Alternative

Der Router entscheidet *ob* und *wohin*; die Gates der gewählten Kante bleiben
ihr Türsteher. Fallen sie durch, wird **nicht** weitergesucht — eine getroffene
Entscheidung stillschweigend zu übergehen wäre schlimmer, als sie zu melden.

### Rückwärtskanten wählt `advance` nicht von selbst

Die Tabelle enthält nur vorwärts führende Kanten. Eine Rückwärtskante ist
Nacharbeit, und Nacharbeit ist eine Entscheidung, kein Standardweg.

Ohne diese Regel schöbe `advance` in der ausgelieferten Vorlage jede Aufgabe
aus `review` zurück nach `doing` — nur weil `review -> doing` dort vor
`review -> done` steht. Das wurde beim Ausprobieren gefunden, nicht beim
Entwerfen, und es ist der Grund, warum die Regel existiert.

Ein Router darf eine Rückwärtskante nennen. Er sieht sie in `allowed_next`, und
„zurück an die Arbeit" ist genau eine der Entscheidungen, für die es ihn gibt.

### `advance` ersetzt `move` für Agenten

`task.move` ist `agentVisible: false`, `task.advance` ist `agentVisible: true`.
Die Fläche bleibt gleich groß (§5.2 nennt 6–8 Verben), sagt aber etwas anderes:
ein Ziel zu nennen ist eine Entscheidung, „ich bin fertig" ist eine Meldung.

`agentVisible` regelt das Angebot, nicht das Recht. Wer die Entscheidung
bewusst an eine Rolle geben will, trägt `task.move` in ihre `commands` ein.

## Was das *nicht* aufweicht

§4.2 verbietet bedingte Verzweigungen. Verboten ist eine Bedingung *innerhalb*
eines Übergangs; ADR 0003 hält ausdrücklich fest, dass mehrere ausgehende
Kanten der Graph selbst sind und nicht darunterfallen. `advance` fügt der
Zustandsmaschine nichts hinzu — es wählt unter Kanten, die ohnehin da sind.

Auch das Gate-Protokoll bleibt, wie es war. `next` gibt es nur beim Router, und
der ist ein neuer Prozesstyp, kein geänderter Vertrag. Bestehende Gates laufen
unverändert.

## Konsequenzen

- Ein Agent kann kein Ziel mehr wählen. Er meldet und arbeitet weiter; wohin,
  steht im Board und in den Routern.
- Die Reihenfolge in `transitions` bekommt Bedeutung, die sie vorher nicht
  hatte. Eine Kante ohne Gates fängt alles ab, was vor ihr steht — sie gehört
  ans Ende.
- Gates laufen pro Kandidatenkante. Steht `go test` an drei Kanten aus
  derselben Spalte, läuft es dreimal. Kein Cache: ein Gate sieht `to` und darf
  darauf reagieren, ein Ergebnis über Ziele hinweg wiederzuverwenden wäre
  stillschweigend falsch. Wer eine teure Entscheidung einmal treffen will,
  schreibt einen Router — dafür ist er da.
- `advance` berichtet, wie das Ziel zustande kam, samt der Kanten, die vorher
  zublieben. Ohne diese Auskunft wäre es eine Blackbox.
