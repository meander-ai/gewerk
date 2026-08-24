# gewerk

> Arbeitstitel (HANDOVER.md §1). Der Name lebt in `internal/brand`.

Board, Workflow und Kontext als lesbare Dateien im Repo. Der Zustand liegt in
einem append-only Event-Log; das Board ist eine Projektion darüber.

**Stand: M2** — Kern und Kontext-Renderer. Keine Agenten-Anbindung, keine
Auswertung, keine Parallelität. Siehe HANDOVER.md §8.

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

```sh
gewerk context --task 104 --role frontend-dev            # der gerenderte Kontext
gewerk context --task 104 --role frontend-dev --explain  # welche Regel was entschieden hat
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

## Was `--explain` beantwortet

Die erste Frage nach jedem schiefgelaufenen Lauf ist „was hat er eigentlich
gesehen". Eine Zeile pro Entscheidung, mit Verwerfungsgrund:

```
brain/patterns/forms.md         --  nicht in scope (nur brain über analysis)
docs/adr/0012-auth.md           ok  task.kb[] -> bundle:frontend -> scope.adr   ~20 tok
docs/glossary/Refresh-Token.md  ok  layer.kb -> bundle:frontend -> scope.glossary   ~20 tok
src/web/**                      ok  bundle:frontend -> scope.webCode -> write
                                !!  schreibgeschützt: state=review
.env.local                      --  deny: projekt
infra/main.tf                   --  deny: role.frontend-dev

                                ~193 tok gerendert, davon ~108 tok im cachefähigen Präfix
```

Vorbild ist der CSS-Inspektor, nicht die Kaskade: das berechnete Ergebnis plus
jede Regel, die mitgesprochen hat. Die Zeile zu `src/web/**` trägt zwei
Entscheidungen — die Gewährung und ihre Rücknahme durch den Zustand.

Die Zeile zu `brain/` beantwortet die andere Hälfte der Frage: nicht nur, was
drin ist, sondern warum etwas *nicht* drin ist. Dafür sucht der Bericht
rückwärts über alle Scopes des Projekts, auch die, die diese Rolle nicht hat.

## Rechte: zwei Mechanismen, die nie derselbe sein dürfen

```json
"deny": ["**/.env*", ".gewerk/events/**"],
"scopes": {
  "adr":     { "read":  ["docs/adr/**"] },
  "webCode": { "write": ["src/web/**"] }
},
"bundles": { "frontend": ["adr", "webCode"] },
"states":  { "review": { "readonly": true } },
"roles": {
  "frontend-dev": {
    "grant": ["frontend"],
    "deny":  ["infra/**"],
    "layers": [
      { "type": "kb", "paths": ["docs/conventions/**"] },
      { "type": "workflow" },
      { "type": "roleBrief", "path": "roles/frontend-dev.md" },
      { "type": "taskSections", "sections": ["Beschreibung", "Akzeptanzkriterien"] },
      { "type": "taskRefs" },
      { "type": "lastRejection" }
    ]
  }
}
```

`scope` ist Kontextkuration und wird geschnitten. `deny` ist die
Sicherheitsgrenze und wird vereinigt. Es gibt kein `allow` und kein `widen` —
dass es die nicht gibt, ist die Zusage aus Invariante 5. Warum der Nullwert
dabei das Universum ist und nicht die leere Menge, steht in
[ADR 0006](docs/adr/0006-berechtigungen.md).

Die Layer-Reihenfolge ist stabil → flüchtig. Das ist nicht kosmetisch: ein
identisches Präfix über viele Läufe lässt den Prompt-Cache greifen, und das
ist laut §4.7 der größte einzelne Kostenhebel im System. `--explain` weist
deshalb aus, wie groß das Präfix tatsächlich ist.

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
  scope/             Rechte: Schnittmenge und Sperrliste, getrennt
  render/            reine Funktion: Eingabe -> Blöcke -> Markdown
  assemble/          sammelt ein, was render braucht; hier lebt jede Unreinheit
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
- [0005](docs/adr/0005-rendering-format.md) — Blockliste ist die Schnittstelle, Markdown eine Serialisierung
- [0006](docs/adr/0006-berechtigungen.md) — der Nullwert ist das Universum

## Als Nächstes

M3 laut HANDOVER.md §8: `gewerk next`, Pi-Adapter, Usage-Events,
Artefakt-Write-Gate. Erfolgskriterium ist, dass ein Task ohne menschliches
Zutun von `ready` nach `review` läuft.

Vorbereitet ist dafür: `context` rendert bereits die Arbeitsanweisung, die
`next` mitliefern soll; die Command-Registry nimmt `next` als weiteren
Eintrag auf; und der Renderer ist rein, sodass sich der von einem Lauf
gesehene Kontext nachträglich exakt rekonstruieren lässt.
