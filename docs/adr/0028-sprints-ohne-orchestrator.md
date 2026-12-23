# ADR 0028 — Sprints ohne Orchestrator

- Status: akzeptiert
- Datum: 2026-12-04
- Betrifft: HANDOVER.md §1 und §4.8 (kein Orchestrator), [ADR 0016](0016-advance-das-gate-entscheidet-wohin.md), [ADR 0024](0024-judge-ein-lauf-im-gate.md), [ADR 0026](0026-werte-ueberschreiben.md)

## Kontext

Ein Sprint ist eine geordnete Liste von Aufgaben mit eigenen Grenzen
(`retries`, `budget`, `parallel`). Bisher startet ein Mensch jeden Lauf mit
`gewerk run`. Für einen Sprint soll das eine Schleife übernehmen, die Läufe
nacheinander oder nebeneinander startet, bis nichts mehr zu tun ist.

HANDOVER §1 verbietet einen Orchestrator. Eine Schleife, die Läufe startet,
sieht zunächst wie einer aus. Dieses ADR legt fest, was die Schleife
entscheidet und was nicht.

## Entscheidung

### 1. Die Schleife wählt wer und wann, nicht wohin

Die Schleife entscheidet genau zwei Dinge: **welche Rolle an welcher Aufgabe
als Nächstes läuft** und **wann Schluss ist**. Wohin eine Aufgabe geht,
entscheiden weiter die Gates und Router. Der Agent ruft dazu in seinem Lauf
selbst `gewerk task advance` auf (ADR 0016). Die Schleife bewegt keine
Aufgabe, und `ExecuteRun` tut es auch nicht.

Die Wahl ist mechanisch. Gewählt wird die erste Aufgabe des Sprints in der
Reihenfolge der Datei, die nicht im Endzustand steht, nicht zurückgestellt ist,
nicht wartet und für die eine Rolle Arbeit hat. Die Rolle ist die erste in
alphabetischer Reihenfolge, die in der Spalte handelt (`RoleActsIn`). Eine
Fanout-Perspektive, die schon geliefert hat, scheidet aus. Bei `parallel > 1`
läuft jede Aufgabe in höchstens einem Worker zugleich. Jeder Worker öffnet
eine eigene Projektinstanz. Parallele Läufe brauchen für jede arbeitende
Rolle einen `worktree`-Pfad und Branch mit `${id}`; gemeinsame oder fehlende
Isolation wird mit `SPRINT_INVALID` abgelehnt. Reine Judge-Rollen ohne eigene
Spalte brauchen keine Isolation.

`sprint run` ist nicht `AgentVisible` und `CLIOnly`. Ein Agent, der die Schleife
starten dürfte, wäre der Orchestrator, den §1 verbietet. Die generierte
HTTP-Route bleibt zur Registry-Parität bestehen, weist den Aufruf aber ab,
bevor der Vordergrundlauf starten kann.

### 2. Ausgang eines Versuchs (R-B)

Ein Versuch ist ein Lauf einer Rolle an einer Aufgabe innerhalb eines Sprints.
Nach jedem Lauf schreibt die Schleife `sprint_attempt` mit einem von vier
Ausgängen:

- **`fortschritt`:** Die Aufgabe steht danach in einer Spalte mit höherem Rang
  (Position in `board.states`) oder im Endzustand. Das gilt auch, wenn der Lauf
  danach scheiterte, denn der Zug ist geschehen und die Gates haben ihn
  geprüft.
- **`wartet`:** Der Lauf war ok, und die Aufgabe steht noch in ihrer Spalte.
  Dazu tragen alle vorwärts gerichteten Kanten aus dieser Spalte
  `requireHuman` (mindestens eine muss es geben), oder keine Rolle hat dort
  mehr Arbeit (Fanout geliefert). Das ist kein Scheitern. Bis zum nächsten Zug
  an der Aufgabe startet die Schleife sie nicht wieder.
- **`gescheitert`:** Der Lauf ist fehlgeschlagen.
- **`kein_fortschritt`:** alles andere, also dieselbe Spalte oder ein
  niedrigerer Rang (Nacharbeit).

Ein Fehler vor `run_started` — etwa ein fehlender Runner, ein Modellkonflikt
oder ein Projekt-/Logfehler — ist kein Versuch und verbraucht keine retries.
Die Schleife endet stattdessen mit `fehler`.

### 3. Zurückstellen (R-C)

Nach **n Versuchen in Folge**, die `gescheitert` oder `kein_fortschritt`
waren, schreibt die Schleife `task_deferred`. `n` kommt aus der Kaskade
Aufgabe > Spalte (die Spalte des Versuchs) > Sprint > Projekt > 3 (ADR 0026).
`wartet` zählt nicht mit und setzt nichts zurück. Der Zähler beginnt bei 0
nach `fortschritt`, nach einem menschlichen Zug und wenn eine Zurückstellung
endet.

Zurückgestellt gilt nur im jeweiligen Sprint. Die Zurückstellung endet durch
einen menschlichen Zug an der Aufgabe (`task_moved` mit `actor` = Mensch),
durch `sprint retry` oder dadurch, dass der Sprint geschlossen wird. Der Zug
eines Agenten beendet sie nicht. Prosa-Bearbeitungen ohne `task_moved` sind
nicht Teil dieses Log-Vertrags.

### 4. Offen bis geschlossen (R-D)

Ein Sprint ist offen, bis er geschlossen wird oder alle seine Aufgaben im
Endzustand stehen. Endet ein Durchgang der Schleife, bleibt der Sprint offen.
Er lässt sich erneut starten, etwa nachdem ein Mensch eine wartende Aufgabe
weitergeschoben hat. Einen geschlossenen Sprint lehnt `sprint run` ab.
`sprint close` ist idempotent und vollendet einen unterbrochenen Close, ohne
Ereignisse zu duplizieren. `sprint_closed` im Log hat auch bei `closed:false`
in der JSON Vorrang; ein erneuter Close repariert die Datei.

### 5. Sperre und Haltedatei (R-E)

Pro Sprint und pro Projekt läuft höchstens eine Schleife. Neben
`.gewerk/sprints/<name>.lock` nimmt sie `.gewerk/sprints/.loop.lock` mit
`flock(LOCK_EX|LOCK_NB)`; ist eine der Sperren besetzt, meldet `sprint run`
`SPRINT_RUNNING`. Der Kernel gibt die Sperren mit dem Prozess frei, auch nach
einem Absturz. Die Dateien bleiben liegen; würde man sie löschen, könnte eine
neue Schleife eine andere Datei sperren, während die alte noch läuft.

Eine kurze, blockierende `.gewerk/events/.state.lock` serialisiert Moves,
Membership-Änderungen, Defer und Close. Sie wird nicht für die ganze Schleife
gehalten, damit ein Agent seinen eigenen Move während des Laufs schreiben kann.
Der Dispatch-Zeitpunkt ist die Auswahl unter dieser Sperre; `sprint remove`
ist während einer laufenden Schleife mit `SPRINT_RUNNING` verboten. Close kann
nur künftige Dispatches stoppen, bereits ausgewählte Läufe laufen zu Ende.

`sprint stop` legt `.gewerk/sprints/<name>.stop` an. Die Schleife prüft die
Datei vor jedem neuen Lauf. Laufende Läufe bricht sie nicht ab, sondern
wartet sie ab und schreibt ihre Versuche. Eine Haltedatei vom letzten Mal
löscht die Schleife beim Start. Wird der Sprint während eines Durchgangs
geschlossen, startet die Schleife nach dem aktuellen Lauf keine neuen Läufe
mehr und endet mit `angehalten`.

Ein Durchgang endet mit `sprint_finished` und einem dieser Gründe: `fertig`,
`nichts_lauffaehig`, `angehalten`, `kostenlimit`, `budget_nicht_pruefbar` oder
`fehler`. Letzterer bezeichnet einen fatalen internen Fehler; der Kommando-
Aufruf bleibt dabei ein Fehler, das Abschlussereignis fehlt nicht.

### 6. Alles wird aus dem Log gezählt

Die Schleife hält keinen Zustand, der nicht im Log steht. Versuche in Folge,
Zurückstellungen, wartende Aufgaben und die ausgegebenen Kosten rechnet sie vor
jeder Entscheidung aus dem Log nach. Eine Schleife, die mitten im Sprint
beendet wird (Kill, Absturz, Rechner aus), macht beim nächsten Start dort
weiter. Zwei erfolglose Versuche vor dem Absturz plus einer danach ergeben
bei `retries` 3 eine Zurückstellung. Fehlt nach einem Absturz gerade das
`task_deferred`-Ereignis, rekonstruiert die nächste Schleife die Schwelle aus
dem Log und schreibt die Zurückstellung nach, bevor sie weitermacht. Ein
beendeter Lauf ohne `sprint_attempt` wird ebenso rekonstruiert. Ein offener
Lauf wird nicht automatisch als abgestürzt behandelt: Der Neustart wird mit
`SPRINT_RUNNING` abgelehnt, bis Runner und Prozessgruppe manuell geklärt sind.
Für die fachliche Reihenfolge
wird ein `sprint_attempt` an seinem `run_finished` einsortiert, nicht an seiner
später angehängten Logposition.

Dasselbe gilt für Menschen und andere Werkzeuge: Was die Schleife weiß, steht
im Log und lässt sich dort nachlesen. Die Sprint-Datei hält den Plan, das Log
hält, was geschah.

### 7. Kosten über `GEWERK_SPRINT` (R-F)

Ein Lauf gehört zum Sprint, wenn sein `run_started` das Attribut `sprint`
trägt. Die Schleife übergibt den Namen als `runner.Request.Sprint`. Der Runner
bekommt ihn als Umgebungsvariable `GEWERK_SPRINT`. Ein Richterlauf entsteht
nicht in der Schleife, sondern im `task advance` des Agenten. Dieser Prozess
erbt die Variable, und `ExecuteRun` übernimmt sie für einen Richterlauf, wenn
der Request keinen Sprint nennt. So schreibt auch der Richter `sprint` ins Log
und gibt die Variable an seinen eigenen Runner weiter. Gewöhnliche Läufe erben
sie nicht: Eine in der Shell gesetzte Variable macht einen manuellen Lauf nicht
zum Sprint-Lauf.

Die Kosten eines Sprints sind die `llm_request`-Ereignisse dieser Läufe, nach
der Preistabelle zum Zeitpunkt der Prüfung, über alle Durchgänge. Das Budget
steht nur in der Sprint-Datei, nicht als Geldbetrag im Log. Ist ein
`budget` gesetzt, prüft die Schleife es vor jedem neuen Lauf. Fehlt die
Preistabelle oder ein Preissatz für einen Lauf des Sprints, hält sie mit
`budget_nicht_pruefbar` an; eine unlesbare Preistabelle gilt dabei genauso.
Das ist dieselbe Strenge wie beim Budget eines Richters (ADR 0024): Ein Budget,
das bei unbekanntem Preis aufgeht, ist keines. Ein Lauf, der das Limit
überschreitet, läuft zu Ende; danach startet kein weiterer. Bei `parallel > 1`
ist das Limit eine Prüffrist vor neuen Läufen, keine harte Obergrenze für
bereits gestartete parallele Läufe. Die Prüfung ist Best Effort: Auch zwischen
Prüfung und Start kann ein anderer Prozess das Limit überschreiten.

## Folgen

- Ein Sprint läuft ohne Menschen, solange die Gates Fortschritt zulassen. Wo
  ein Mensch gebraucht wird, wartet die Aufgabe, statt Versuche zu verbrauchen.
- Eine Aufgabe, die zwischen zwei Spalten hin- und hergeht (Prüfung schickt
  zurück, Umsetzung reicht wieder ein), setzt den Zähler bei jedem Schritt nach
  vorn zurück. Ein längerer Abschnitt ohne solchen Schritt kann sie dennoch
  zurückstellen; Budget, Router-Regeln oder ein Mensch begrenzen weitere Zyklen.
- Hat eine Fanout-Spalte mehr Perspektiven als `retries`, zählen die
  Lieferungen vor der letzten als `kein_fortschritt`. Die Aufgabe kann
  zurückgestellt werden, bevor alle Perspektiven geliefert haben. Dann
  `retries` für diese Spalte erhöhen.
- Läuft die Schleife bei `parallel > 1`, schreiben mehrere Prozesse
  gleichzeitig ins Log. Das ist bereits der Normalfall (ADR 0027), und
  `Events.Append` sperrt mit `flock`.
