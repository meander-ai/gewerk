# gewerk

> Arbeitstitel (HANDOVER.md §1). Der Name lebt in `internal/brand`.

Board, Workflow und Kontext als lesbare Dateien im Repo. Der Zustand liegt in
einem append-only Event-Log; das Board ist eine Projektion darüber.

**Stand: M1** — der Kern schließt den Kreis. Kein Kontext-Renderer, keine
Agenten-Anbindung, keine Auswertung. Siehe HANDOVER.md §8.

## Bauen

```sh
go build -o gewerk ./cmd/gewerk
go test ./...
```

## Der Kreis in sechs Zeilen

```sh
gewerk init
gewerk task create 104 "OAuth Refresh"
gewerk task move 104 ready
gewerk task move 104 doing
gewerk task move 104 review     # läuft durch die Gates dieser Kante
gewerk board show
```

Jedes Kommando kennt `--json` und antwortet dann im Envelope `{ok, data, error}`
auf stdout. Fehler tragen eine Handlungsanweisung:

```json
{"ok": false, "error": {
  "code": "GATE_FAILED", "gate": "tests",
  "message": "gate \"tests\" hat den Übergang doing -> review abgelehnt: ...",
  "hint": "Ursache beheben und erneut versuchen; die Aufgabe bleibt in doing"}}
```

`allowed_next` trägt nur, was *ohne* die Ursache des Fehlers gangbar ist — ein
abgelehntes Gate nennt sein eigenes Ziel dort nie. Sonst versuchte ein Agent,
der der Auskunft glaubt, denselben Zug erneut.

Agenten sehen zwei Kommandos: `task move` und `task show`. Ein Board ist eine
Auswahl, und §5.2 lehnt genau die ab — der Agent bekommt eine Arbeitsanweisung.
Das Einstiegskommando dafür, `gewerk next`, kommt mit M3.

## Was in M1 steht

| Datei | Inhalt |
|---|---|
| `.gewerk/config.json` | Board, Übergänge, Gates. Der kanonische Eingang |
| `.gewerk/config.schema.json` | JSON Schema dazu — liefert Vervollständigung im Editor |
| `.gewerk/schema.json` | der Frontmatter-Vertrag |
| `.gewerk/events/YYYY-MM.jsonl` | das Log. Append-only, git-diffbar |
| `.gewerk/tasks/104-*.md` | Prosa plus Systemfelder im Frontmatter |

Ein Gate hängt an einer Kante:

```json
{ "from": "doing", "to": "review",
  "gates": [{ "name": "tests", "type": "cmd", "run": "npm test" }] }
```

Exitcode 0 heißt bestanden. Warum das von §4.3 abweicht, steht in
[ADR 0004](docs/adr/0004-cmd-gate-exitcode.md).

## Der Punkt, an dem alles hängt

Der `state` im Frontmatter ist ein **Cache**, nicht die Wahrheit. Wer ihn von
Hand ändert, ändert nichts:

```sh
$ sed -i 's/^state: ready/state: done/' .gewerk/tasks/7-drift.md
$ gewerk task show 7
7  Drift-Probe
  zustand      ready   (aus dem Event-Log)
  frontmatter  done   ABWEICHUNG — das Log gilt
```

Das ist HANDOVER.md §2, Invariante 2, und der Grund, warum `internal/projection`
existiert und nicht erst später dazukommt.

## Aufbau

```
cmd/gewerk/          Einstiegspunkt
internal/
  brand/             der Projektname, an genau einer Stelle
  config/            Config laden und gegen §4.2 prüfen
  task/              Frontmatter; setzt Invariante 1 durch
  event/             append-only JSONL
  projection/        events -> Board-Zustand (die Wahrheit)
  gate/              Gate-Protokoll §4.3, Typ `cmd`
  engine/            Zustandsmaschine
  registry/          Kommandos einmal als Daten (§5.1)
  cli/               Parser und Envelope, erzeugt aus der Registry
  scaffold/          `init`, mit eingebetteten Schemata
docs/adr/            Entscheidungen, die das Handover offen ließ
```

Die Reihenfolge ist die Abhängigkeitsrichtung: `cli` weiß nichts über einzelne
Kommandos, `registry` nichts über Argumentsyntax. §5.1 verlangt, dass später
MCP und UI Clients derselben Registry werden — deshalb gibt es sie ab dem
ersten Kommando und nicht ab dem zweiten Frontend.

## Entscheidungen

- [0001](docs/adr/0001-runtime.md) — Implementierungssprache: Go
- [0002](docs/adr/0002-config-json-schema.md) — Config ist JSON, Typisierung aus JSON Schema
- [0003](docs/adr/0003-strenge-der-zustandsmaschine.md) — was die Zustandsmaschine ablehnt
- [0004](docs/adr/0004-cmd-gate-exitcode.md) — `cmd` ist ein Adapter, nicht ein Protokoll-Gate

## Als Nächstes

M2 laut HANDOVER.md §8: `gewerk context --explain`, Layer, Scopes, `deny`.
Erfolgskriterium ist byte-identische Ausgabe bei gleicher Eingabe
(Golden-File-Tests). Vorbereitet ist dafür bereits, dass jede Stelle, an der
eine Map die Ausgabe berührt, explizit sortiert — Go randomisiert die
Map-Iteration, und das fällt sonst erst an flatterhaften Goldens auf.
