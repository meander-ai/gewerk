# ADR 0027 — Die App lebt mit dem Log

- Status: akzeptiert
- Datum: 2026-12-03
- Betrifft: HANDOVER.md §2 (Invariante 3), [ADR 0001](0001-runtime.md), [ADR 0014](0014-ui-ist-ein-client.md), Spec Frontend §5

## Kontext

Das Board ist ein Client der Registry (ADR 0014). Geschrieben wird aber nicht
nur über das Board: Die CLI, Agentenläufe und der UI-Server selbst hängen
gleichzeitig Ereignisse an dasselbe Log. Eine geöffnete Seite zeigt deshalb
schnell einen veralteten Stand. Die App soll mitgehen, ohne dass jemand neu
lädt.

## Entscheidung

### 1. htmx und Server-Sent Events als Ergänzung zu ADR 0014

Die Seite öffnet `GET /events` und lädt ihre Bereiche nach, wenn der Strom
`log` meldet. Das Schreiben bleibt vollständig bei der Registry. Der Strom ist
ein Weckruf: Er liefert nichts als eine Zahl (die Größe des Logs), schreibt
nichts und ist deshalb **kein** Registry-Kommando. Was die Seite danach zeigt,
holt sie über die gewohnten Routen.

### 2. Dateigröße statt fsnotify

`event.Store.Stamp` summiert die Größen aller `*.jsonl` im Logverzeichnis. Das
Log ist append-only, die Zahl wächst mit jedem Ereignis und mit jeder neuen
Monatsdatei. Der Server fragt sie im Abstand `Server.Poll` ab (Standard 1 s)
und meldet jede Änderung.

- Keine Abhängigkeit; das Binary bleibt klein (ADR 0001).
- Mehrere schreibende Prozesse sind kein Sonderfall: Wer schreibt, ändert die
  Größe, gleich welcher Prozess es ist. Dateiwächter melden dagegen je nach
  Plattform unterschiedlich, und Monatsdateien tauchen neu auf.
- Eine verpasste Abfrage kostet nichts, weil der Vergleich mit dem letzten
  Stand gilt, nicht mit einem Zähler der Meldungen.

**Nichts geht zwischen Rendern und Verbinden verloren.** Jede Seite trägt den
Stand des Logs beim Rendern in die Adresse des Stroms
(`/events?seit=<stamp>`). Jede Meldung `event: log` führt dieselbe Zahl als
`id:`; der Browser schickt sie beim Wiederverbinden (Neustart des Servers,
Aufwachen des Rechners) als `Last-Event-ID`. Der Ausgangsstand des Handlers ist
`Last-Event-ID`, sonst `?seit=`, sonst der aktuelle Stand. Weicht er beim
Verbinden vom aktuellen Stand ab, geht sofort eine Meldung hinaus. Die
Begrüßung `: verbunden` folgt erst, nachdem der Stand gelesen ist.

Ein Lesefehler bricht den Strom nicht ab. Er erscheint als Kommentar
(`: fehler …`), die Verbindung bleibt, die nächste Abfrage versucht es neu.
Alle 15 s folgt ein Kommentar `: ping`, damit Zwischenstellen die Verbindung
nicht als tot ansehen. Der Handler endet, sobald der Client geht.

### 3. Eingebettet statt CDN

htmx und die SSE-Erweiterung liegen im Binary (`internal/ui/static`). Version
und Herkunft stehen in `internal/ui/static/HERKUNFT.md`. Ein CDN widerspräche
ADR 0001 und nähme dem Board die Rückschleife ohne Netz: Ein lokales Werkzeug
darf nicht stillstehen, weil ein fremder Server es tut.

### 4. Wo nicht live aktualisiert wird

- **Einstellungen:** Sie sind Formulare über Konfiguration, nicht über das Log.
  Ein Nachladen würde nichts Neues zeigen und könnte eine Eingabe zerstören.
- **Fokussierte Formulare:** Wer gerade tippt, verliert durch einen Austausch
  des umgebenden Bereichs Text und Cursor. Ein Bereich mit fokussiertem
  Eingabefeld wird übersprungen und beim nächsten Weckruf nachgeholt.

## Folgen

- Der Strom liest den Projektordner bei jeder Verbindung neu; ohne Projekt
  antwortet er mit 500 und einer deutschen Meldung.
- Ein Weckruf kann einen Bereich ohne sichtbare Änderung neu laden. Das ist
  gewollt: billiger als zu entscheiden, welche Ereignisse wen betreffen.
