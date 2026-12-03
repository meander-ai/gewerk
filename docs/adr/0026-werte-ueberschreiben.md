# ADR 0026 — Werte überschreiben

- Status: akzeptiert
- Datum: 2026-11-28
- Betrifft: HANDOVER.md §2 (Invariante 5), [ADR 0017](0017-die-kaskade.md), [ADR 0018](0018-der-kaefig.md), Spec Frontend §5.2

## Kontext

Die Kaskade aus ADR 0017 kannte bisher zwei Verknüpfungsregeln: Rechte
schneiden sich, Prompts reihen sich. Mit `model` kommt ein Wert hinzu, der
weder das eine noch das andere ist. Ein Modell lässt sich nicht schneiden, und
aneinanderhängen ließe es sich erst recht nicht. Hier muss eine Ebene
entscheiden.

## Entscheidung

### 1. Eine dritte Regel: Werte überschreiben

**Die speziellere Ebene gewinnt.** Für `model` ist die Reihenfolge Board,
Gewerk, Spalte, Rolle — die Rolle sticht. Die Aufgabe als letzte Ebene folgt
mit Plan 3, wenn das Task-Schema sie trägt.

### 2. Invariante 5 bleibt unberührt

„Berechtigungen verengen sich nur … ohne Spezifitätsregeln" gilt weiter, und
zwar nur für Berechtigungen. `grant`, `deny` und `tools` schneiden sich,
kommutativ, ohne Vorrang. `model` ist kein Recht und folgt deshalb ausdrücklich
einer Spezifitätsregel. Wer die beiden verwechselt, bekommt entweder Rechte,
die eine Spalte aufweitet, oder ein Modell, das niemand wählen kann.

### 3. Ebenen je Wert

| Wert | Ebenen |
|---|---|
| `model`, `ask` | Board → Gewerk → Spalte → Rolle → Aufgabe |
| `retries` | Projekt → Sprint → Spalte → Aufgabe |
| `budget`, `parallel` | Projekt → Sprint |

Nicht jeder Wert nimmt jede Ebene. Ein Teil-Limit je Spalte hat bei `budget`
keine Bedeutung, `parallel` je Aufgabe ebenso wenig. Welche Ebenen ein Wert
kennt, ist Teil seiner Festlegung.

### 4. Zwei Gewerke, zwei Antworten: ein Fehler

Eine Rolle kann in einer Spalte unter mehreren Gewerken stehen
(`GewerkeFor`). Sagen zwei davon Verschiedenes, gibt es keine speziellere
Ebene, die entscheidet — ein stiller Gewinner wäre Zufall (Namensreihenfolge).
Deshalb `mehrdeutig: gewerk a sagt x, gewerk b sagt y`. Der Fehler zählt nur
dann, wenn weder Spalte noch Rolle einen Wert setzt; sobald eine speziellere
Ebene entscheidet, ist der Widerspruch darüber ohne Wirkung. Gleiche Werte
widersprechen sich nicht.

### 5. Das Log hält nur das Vorgesehene fest

`run_started` trägt `model_planned`, wenn die Kaskade etwas ergibt. Die
Herkunft (Ebene und Name) steht nicht im Log; `run.show` rechnet sie aus der
aktuellen Config. Das Benutzte steht in den Nutzungsereignissen — Vorgesehenes
und Benutztes dürfen auseinanderfallen, und genau das soll sichtbar bleiben.

`model` darf als `modell` oder als `anbieter/modell` geschrieben sein — so
erwartet es `pi.sh`. Pi meldet Anbieter und Modell getrennt; ein Aufruf passt
zum Vorgesehenen, wenn es dem Modell oder `anbieter/modell` entspricht. Sonst
schlüge die Abweichungswarnung bei richtig eingestellten Läufen an.

## Folgen

- Der Runner erfährt das Modell als `GEWERK_MODEL`. `pi.sh` nimmt es vor
  `GEWERK_PI_MODEL` und vor der eigenen Vorgabe: Config vor Umgebung vor
  Standard.
- Ein mehrdeutiges `model` lässt `gewerk run` mit `config_invalid` scheitern,
  bevor etwas gestartet wird.
- Weitere Werte (`ask`, `retries`) folgen derselben Regel und brauchen kein
  eigenes ADR, nur ihre Ebenenzeile in der Tabelle.
