# ADR 0018 — Der Käfig: gewerk entscheidet, der Harness setzt durch

- Status: akzeptiert
- Datum: 2026-11-28
- Betrifft: HANDOVER.md §2 (Invariante 5), §4.6, §6, §7
- Folgt aus: [ADR 0006](0006-berechtigungen.md), [ADR 0008](0008-runner-als-prozess.md), [ADR 0017](0017-die-kaskade.md)

## Kontext

Bis M5 war `deny` ein Kontextfilter. Die Rechteauflösung entschied, was in
einen Prompt darf — `scope.Access.CanWrite` hatte im ganzen Programm keinen
Aufrufer. Was ein Agent *tut*, entschied niemand: §6 hält ausdrücklich fest,
dass Pi kein eingebautes Permission-System hat und mit den Rechten des
startenden Users läuft.

§4.6 verlangt aber, dass `deny` eine **echte Sicherheitsgrenze** ist. Eine
Grenze, die nur den Prompt kürzt, ist keine; der Agent findet `.env.local`
über `read` auch, wenn sie in keinem Kontext stand.

## Entscheidung

### 1. Zwei Hälften, getrennt

`gewerk permit --tool <name> [--path <p>] [--arg <cmdline>]` beantwortet
eine Frage und tut sonst nichts. Exit 0 heißt erlaubt, 1 heißt nicht; mit
`--json` kommt der Envelope mit allen Gründen. Rolle, Spalte, Aufgabe und
Workspace kommen aus `GEWERK_ROLE`, `GEWERK_STATE`, `GEWERK_TASK` und
`GEWERK_WORKSPACE`, die der Runner ohnehin exportiert.

Durchgesetzt wird im Harness. Für Pi liefert `init` die Erweiterung
`.gewerk/runners/pi-permit.ts`, die auf `tool_call` jede Frage an `permit`
stellt und bei allem außer `ok: true` blockiert. `pi.sh` lädt sie mit
`--no-extensions -e` und startet nicht, wenn die Datei fehlt.

Grund für die Trennung: ADR 0008 hält Runner-Wissen aus dem Kern. Ein
Claude-Code-Hook oder ein anderer Harness ist eine weitere dünne Datei, die
dieselbe Frage stellt — die Regeln bleiben an einer Stelle.

### 2. Werkzeuge sind eine eigene Kaskade

```json
"toolsets": {
  "lesen":     { "tools": ["read", "grep", "find", "ls"] },
  "schreiben": { "tools": ["edit", "write"] },
  "uebergabe": { "tools": ["bash"], "bash": ["gewerk task advance *"] }
},
"roles":  { "dev": { "tools": ["lesen", "schreiben", "uebergabe"] } },
"states": { "review": { "tools": ["lesen"] } }
```

Dieselbe Regel wie bei Pfaden (ADR 0017): **nur die Rolle gewährt**, Board,
Gewerk, Spalte und Aufgabe verengen. Eine Rolle ohne `tools` hat keine
Werkzeuge. Werkzeugnamen sind für gewerk undurchsichtige Zeichenketten.

Kommandozeilen einer Shell werden als Tokenmuster geprüft, `*` nur als
letztes Token. Jede Kommandozeile mit Metazeichen (`;|&$`…, Quotes, Globs)
wird abgelehnt — ohne dieses Verbot umginge `go test; rm -rf /` jedes Muster.

Für die bekannten Werkzeugnamen wird zusätzlich der Pfad gegen Scope, Kaskade
und `deny` geprüft; schreibende (`edit`, `write`, …) brauchen Schreibrecht.

### 3. Unklarheit ist Ablehnung

Jeder Weg, auf dem die Antwort unsicher ist, endet in einer Ablehnung:

- fehlende Rolle oder Spalte, unbekannte Rolle
- ein Pfad-Werkzeug ohne Pfad, eine Shell ohne Kommandozeile
- eine genannte, aber unauffindbare Aufgabe (sie überspringen machte die
  Antwort weiter)
- in der Erweiterung: `gewerk` nicht aufrufbar, Zeitüberschreitung, eine
  Antwort, die kein JSON ist. Die Begründung sagt dann, dass es ein Fehler im
  Aufbau ist und keine Regel.

### 4. Pfade werden aufgeräumt, bevor ein Muster sie sieht

- Die Erweiterung löst wie Pi selbst auf (`@`-Präfix, `~`, Unicode-Leerzeichen,
  relativ zu `ctx.cwd`) und übergibt absolut. Sonst prüft gewerk `@.env` und
  das Werkzeug öffnet `.env`.
- `permit` rechnet gegen den Workspace (unter Isolation der Worktree), dann
  gegen die Wurzel.
- `..` verschwindet vor dem Abgleich: doublestars `**` überquert
  Schrägstriche, also träfe `src/web/**` auch `src/web/../../etc/passwd`.
- Symlinks werden aufgelöst, beim längsten existierenden Vorfahren — auch für
  eine Datei, die `write` erst anlegt. Sonst trifft `src/web/geheim` als Link
  auf `.env.local` den Scope.

Suchwerkzeuge ohne Pfad zeigen auf das Arbeitsverzeichnis. Liegt die ganze
Wurzel in keinem Scope, wird eine Suche über alles **abgelehnt**; der Agent
muss ein Verzeichnis nennen, das im Scope liegt. Das ist gewollt.

### 5. Die eigene Ergebnisdatei ist erlaubt — genau sie

§4.8 schreibt jedem Lauf eine Ergebnisdatei vor, und sie liegt unter
`.gewerk/tasks/<id>/` — in keinem Scope einer Rolle. Ohne Ausnahme sperrte der
Käfig genau den einen Write, ohne den das Gate den Übergang ablehnt; der Kreis
käme nie in `review` an.

`permit` erlaubt deshalb Lesen und Schreiben des einen Pfads in
`GEWERK_ARTIFACT` (vom Runner absolut gesetzt), auch in einer
`readonly`-Spalte — dort schreiben Reviewer ihren Befund. `deny` hat vorher
schon gesprochen und gewinnt auch hier.

Nicht gewählt: ein Scope über `.gewerk/tasks/**`. Er ließe einen Lauf die
Dateien anderer Läufe überschreiben, und Invariante 6 sagt, dass kein anderer
Lauf eine Ergebnisdatei anfasst.

### 6. Im Lauf handelt die Rolle

Die CLI nimmt innerhalb eines Laufs (`GEWERK_RUN` gesetzt) die Rolle aus
`GEWERK_ROLE` als Akteur und weist ein abweichendes `--actor` ab. Ohne das
reichte das freigegebene Muster `gewerk task advance *` für
`gewerk task advance 1 --actor human`, und der Agent umginge Kommandoprüfung
und `requireHuman` mit einem Wort.

`permit` selbst ist von der Kommandoprüfung ausgenommen: der Käfig stellt die
Frage aus dem Prozess des Laufs, also mit der Rolle als Akteur, und keine
Rolle führt `permit` in `commands`. Die Frage verrät nur ja oder nein.

### 7. Nur Ablehnungen kommen ins Log

Jede Ablehnung wird ein `tool_denied`-Ereignis mit Relation zu Aufgabe,
Rolle und Lauf. Erlaubnisse nicht: `Append` ist billig, aber `All()` liest
jede Monatsdatei, und jeden `read` zu protokollieren machte jedes
`board show` langsamer und die Kennzahl unlesbar. Eine Ablehnung ist eine
Prozesskennzahl im Sinne von §6 — wer versucht wiederholt, was er nicht darf.

`permit` liest das Event-Log nicht. Die Frage kommt einmal je Werkzeugaufruf.

## Was der Käfig nicht hält

Ehrlich aufgeschrieben, damit niemand mehr glaubt, als da ist:

- **Eine gewährte Shell ist ein Prozess mit den Rechten des Users.** Die
  Muster prüfen die Kommandozeile, nicht ihre Argumente: `cat *` erlaubt
  `cat .env`. Der Käfig für die Shell heißt Container. Wer `bash` gewährt,
  sollte die Muster so eng halten wie die Übergabe.
- **Eine Suche in einem erlaubten Verzeichnis liest jede Datei darin**, auch
  eine gesperrte, die dort liegt. `deny` wird gegen das Verzeichnis geprüft,
  nicht gegen jeden Treffer.
- **Bestehende Projekte haben ihn erst nach `gewerk runners update --write`.**
  `init` überschreibt ein vorhandenes `pi.sh` nie; das Update zeigt den Diff,
  behält die eigene Fassung als `.alt` und weist auf Rollen ohne `tools` hin.
- **Der Käfig hält so weit, wie die Erweiterung geladen wird.** Wer `pi.sh`
  umschreibt oder Pi ohne sie startet, hat keinen. `pi.sh` bricht ab, wenn die
  Datei fehlt, und Pi selbst bricht bei einem ungültigen `-e` ab — mehr lässt
  sich von innen nicht erzwingen.
- **Werkzeuge, die gewerk nicht kennt, werden nur nach dem Namen entschieden.**
  Ein eigenes Werkzeug mit Pfad-Feld trägt man in der Erweiterung nach.

## Geprüft

- `internal/cli`: Kaskade, Sperrliste, absolute und verlinkte Pfade,
  Verzeichnisse, Envelope, unauffindbare Aufgabe, Akteur im Lauf.
- `internal/scaffold/pi_permit_test.go`: die ausgelieferte Erweiterung gegen
  das echte Binary, Pi durch einen Harness ersetzt (15 Fälle, darunter `@`,
  `~`, `..`, Pipe, fehlendes `gewerk`).
- Von Hand ein echter Pi-Lauf mit `ollama/qwen3:14b`: `read .env.local` wurde
  blockiert, als `tool_denied` protokolliert, der Inhalt erschien nirgends im
  Strom; `read src/web/x.ts` ging durch.
- Der volle Kreis über `gewerk run` → `pi.sh` → Pi mit Käfig, ebenfalls
  `qwen3:14b`: der Agent reparierte `src/rechnen.py`, schrieb
  `.gewerk/tasks/1/umsetzung.md`, rief `gewerk task advance` auf, das
  Artefakt-Gate ließ durch, `doing → review` als `actor: dev`, drei
  Nutzungsereignisse, kein `tool_denied`. Die Lücke aus Punkt 5 fand eine
  `permit`-Probe vor diesem Lauf; er lief mit der Korrektur.
