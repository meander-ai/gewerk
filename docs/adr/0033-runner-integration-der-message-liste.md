# ADR 0033 — Runner-Integration der Message-Liste

- Status: akzeptiert
- Datum: 2027-01-01
- Betrifft: HANDOVER.md §4.7, §7, [ADR 0008](0008-runner-als-prozess.md),
  [ADR 0025](0025-der-lauf-hinterlaesst-kontext-und-verlauf.md),
  [ADR 0032](0032-message-liste-als-zweite-serialisierung.md)

## Kontext

ADR 0032 hat `render.Messages` als zweite Serialisierung derselben Blockliste
geschaffen, aber bewusst noch nicht an einen Runner angeschlossen. Ein
strukturierter Kontext nützt im Lauf erst etwas, wenn `next`, `run` und `judge`
dieselbe Liste tatsächlich übergeben und ein Adapter sie konsumieren kann.

Die Pi-Recherche zeigt zugleich eine Grenze: `context_with_system` wird vor
**jedem** Modellaufruf mit dem vollständigen Verlauf aufgerufen; der zurückgegebene
Verlauf wird direkt verwendet. Die führende Systemnachricht enthält bei Pi auch
Prompt- und Werkzeugdeklarationen. Ein Hook allein beweist deshalb noch nicht,
dass eine gewerk-Message-Liste einmalig, strukturerhaltend und ohne Verlust der
Pi-Werkzeuge injiziert werden kann. Diese Integration wird hier nicht behauptet.

## Entscheidung

### 1. Das Format ist eine Runner-Einstellung, standardmäßig Markdown

Jeder Eintrag unter `runners` erhält das optionale Feld `context_format`:

```json
"runners": {
  "structured": {
    "run": "sh .gewerk/runners/structured.sh",
    "context_format": "messages"
  }
}
```

Erlaubt sind `markdown` und `messages`. Fehlt das Feld, gilt `markdown`.
Unbekannte Werte werden beim Laden der Config abgelehnt. Die Einstellung gehört
zum Adapter, nicht zur Rolle: Derselbe Adapter kann für mehrere Rollen verwendet
werden, und eine Rolle ohne Runner behält bei `next` den Markdown-Standard.

### 2. Eine Anfrage enthält genau eine Kontextrepräsentation

`runner.Request` bekommt `context_format` und `messages` zusätzlich zu den
bisherigen Feldern. Die Message-Typen liegen im anbieterneutralen Paket
`internal/prompt`; `render.Message` bleibt als Alias und `render.Messages` als
Serializer über der Blockliste bestehen.

- **Markdown:** `context` enthält den bisherigen Text, `messages` fehlt.
  `context_file` zeigt auf `prompt.md`.
- **Messages:** `context` fehlt, `messages` enthält die strukturierte Liste und
  `context_format` ist `"messages"`. `context_file` zeigt auf `messages.json`.

Ein leeres `context_format` bedeutet ebenfalls Markdown. Die Engine,
`runner.Run` und das JSON-Marshaling weisen eine Anfrage mit beiden
Repräsentationen oder mit unbekanntem Format ab. So kann ein Adapter nicht versehentlich Markdown und Messages als
zwei Kontextkopien an ein Modell weiterreichen. Die Datei und das strukturierte
Feld sind zwei Zugänge zur **derselben** Messages-Serialisierung, nicht zwei
verschiedene Kontexte.

`GEWERK_CONTEXT_FILE` zeigt weiterhin auf die ausgewählte Kontextdatei;
`GEWERK_CONTEXT_FORMAT` trägt das Format (leer beziehungsweise `markdown` für
den alten Pfad, `messages` für die neue Form).

### 3. `next`, `run` und `judge` verwenden denselben Bundle

Alle drei Pfade bauen den Kontext weiterhin genau einmal über `buildBundle`.
Die Runner-Config wählt daraus entweder `b.Markdown` oder
`render.Messages(b.Input)`; es gibt kein zweites Assemble und keine
abweichende Rollen- oder Layerlogik.

`next` liefert im Messages-Modus `messages` statt `context` und kennzeichnet das
Format additiv mit `context_format`. Die Human-Ausgabe zeigt dieselbe Liste als
deterministisches JSON. Das `context`-Feld wird formatabhängig serialisiert:
Markdown behält es auch bei leerem Text, Messages lässt es weg. Im Standardmodus
bleiben Feldinhalt und Human-Ausgabe unverändert. `run` und `judge` übergeben die gewählte Form an `ExecuteRun`;
der Richterlauf unterscheidet sich weiterhin nur in seinen bisherigen
Judge-Feldern.

### 4. Laufartefakt, Hash und Lesepfad wissen das Format

Die Engine schreibt bei Markdown weiterhin `prompt.md`, bei Messages dagegen
`messages.json` mit der deterministischen JSON-Serialisierung. Beide Dateien
werden mit Modus `0600` angelegt. `run_started.context_sha256` hasht genau die
Bytes der ausgewählten Datei; `run_started.context_format` wird bei einer
expliziten Formatangabe mit protokolliert. Fehlt das Attribut, ist der Lauf
ein Markdown-Lauf — so bleiben alte Logs lesbar.

`run show` wählt anhand des protokollierten Formats die richtige Datei und
prüft den Hash wie bisher. Die geparste `messages`-Liste wird nur bei
erfolgreichem Hash und lesbarem, nicht leerem JSON veröffentlicht. `context`
bleibt der Rohtext des festgehaltenen Artefakts für die bestehende Anzeige;
bei einem Hash-Mismatch ist er nur Diagnose und keine verifizierte Liste. Er
ist keine zweite Runner-Eingabe. Fehlt die Datei, ist sie verändert oder ist
das Messages-JSON unlesbar, zeigt der bekannte `context_state` das an. Die
Task-History selbst bleibt eine Projektion des Event-Logs und benötigt keinen
zweiten Kontextpfad.

Lauf-Kennungen sind eindeutig. Vor der Reservierung prüft die Engine das
Event-Log auf ein vorhandenes `run_started` mit dieser Kennung; ein gelöschtes
Verzeichnis gibt sie daher nicht wieder frei. Danach reserviert sie das
Verzeichnis vor der Isolation mit einem atomaren `Mkdir`, das parallele neue
Läufe auseinanderhält. Jede Wiederverwendung wird abgelehnt,
bevor ein zweiter Worktree, ein zweites Artefakt oder `run_started` entsteht.
Das gilt auch bei leerem Kontext, nach dem Löschen von Artefakten, bei
gleichem Format und bei parallelen Starts. Eine frische Reservierung wird bei
einem Fehler vor `run_started` wieder entfernt; nach erfolgreichem `run_started`
bleibt das Verzeichnis auch bei einem fehlgeschlagenen Runner erhalten. So
können weder `prompt.md` und `messages.json` nebeneinander stehen noch zwei
Läufe in der History zu einer Kennung verschmelzen.

### 5. Pi bleibt in diesem Schritt ein Markdown-Adapter

Das ausgelieferte `pi.sh` wird nicht auf eine unbewiesene Hook-Injektion
umgestellt. Es nimmt den bisherigen Markdown-Pfad unverändert und lehnt
`GEWERK_CONTEXT_FORMAT=messages` vor dem Start mit einer klaren Fehlermeldung ab,
statt JSON still als Systemprompt zu verwenden. Bestehende Projekte und der
Standardlauf ändern sich nicht.

Eine spätere Pi-Integration braucht einen versionsfixierten Test mit einem
Pi-Harness, der mindestens nachweist: führende Systemnachricht und Tools bleiben
erhalten, die stabile Reihenfolge bleibt erhalten, die Injektion erfolgt nur
einmal und spätere Assistant-/Tool-History wird nicht überschrieben. Erst dann
darf der Adapter `messages` als unterstützt ausweisen.

## Was bewusst nicht Teil ist

- Keine echten Provider- oder Modellläufe und keine `GEWERK_LIVE`-Tests.
- Keine provider-spezifischen `cache_control`-Markierungen oder API-Umbauten.
- Keine automatische Umwandlung der gewerk-Metadaten (`kind`, `title`,
  `stable`) in Anbieterfelder. Ein Adapter muss diese Abbildung selbst und
  nachweisbar vornehmen.
- Keine nachträgliche Migration alter `prompt.md`-Artefakte.

## Konsequenzen

- Der Standard bleibt byte-kompatibel: Ohne `context_format` gehen weiterhin
  Markdown, `prompt.md` und die bisherigen Request-Felder an den Runner.
- Der neue Pfad ist opt-in und mit einem Fake-Runner ende-zu-ende prüfbar;
  ein unbenutztes Struct-Feld allein gilt nicht als Integration.
- ADR 0032, README, HANDOVER und GLOSSAR werden auf den jetzt vorhandenen
  Transport verwiesen; die Pi-Grenze bleibt sichtbar.
