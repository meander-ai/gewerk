# gewerk

> Arbeitstitel (HANDOVER.md §1). Der Name lebt in `internal/brand`.

Board, Workflow und Kontext als lesbare Dateien im Repo. Der Zustand liegt in
einem append-only Event-Log; das Board ist eine Projektion darüber.

**Stand: M5** — alle fünf Meilensteine aus HANDOVER.md §8.

## In 60 Sekunden

gewerk koordiniert die Zusammenarbeit mit KI-Agenten — als Werkzeug in deinem
Repo, nicht als Dienst. Ein Agent bekommt eine Arbeitsanweisung, keine
Auswahl: `gewerk next` gibt genau eine Aufgabe samt Kontext, Gates entscheiden,
wohin sie wandert, und `git diff` zeigt jede Änderung. Die Binary läuft lokal,
die Daten bleiben deine Dateien.

```mermaid
flowchart TB
    A["Mensch & Agenten"] -->|schreiben über die CLI| L[("Event-Log, append-only")]
    L -->|Projektion| B["Board & UI im Browser"]
    L -->|Zustand| T["Task-Dateien: Prosa + Frontmatter"]
    G["Gates & Router"] -->|entscheiden Übergänge| L
```

Installiert mit einem Befehl, aktualisiert mit `gewerk update`:

```sh
curl -fsSL https://github.com/meander-ai/gewerk/releases/latest/download/install.sh | sh
```

Der ganze Kreis in sechs Zeilen steht unter [Der Kreis](#der-kreis-in-sechs-zeilen),
die Entscheidungen dahinter unter [Entscheidungen](#entscheidungen).

## Bauen

```sh
go build -o gewerk ./cmd/gewerk              # 6,1 MB
go build -tags sqlite -o gewerk ./cmd/gewerk # 12,2 MB, kann den OCEL-Export als SQLite
go test ./...
go test -tags sqlite ./...
```

### Design-Werkbank (nur Entwicklung)

Penpot und Storybook laufen getrennt, aber mit gemeinsamen Targets lokal:

```sh
make design-up      # Penpot: http://127.0.0.1:9001
                    # Storybook: http://127.0.0.1:6006
make design-status
make design-down    # Penpot-Volumes bleiben erhalten
```

Penpot bleibt die Designquelle, Storybook Katalog und Verifikation, Go die
produktive UI. Start, Cloud-Migration und Backup stehen in
[`penpot/README.md`](penpot/README.md); entschieden ist das in
[ADR 0037](docs/adr/0037-lokale-design-werkbank.md).

`go test ./...` ruft nie ein Modell auf. Den ganzen Kreis mit echtem Modell —
`gewerk run` → `pi.sh` → Pi mit Käfig → Artefakt → `task advance` → `review` —
fährt ein eigener Test, nur auf Zuruf:

```sh
GEWERK_LIVE=1 go test ./internal/cli -run Live -v                     # Sonnet 5.5, rund 2 Cent
GEWERK_LIVE=1 GEWERK_LIVE_MODEL=ollama/qwen3:14b go test ./internal/cli -run Live -v
```

Die Zugangsdaten liest Pi aus seiner eigenen Konfiguration
(`~/.pi/agent/auth.json`); ein Key gehört weder ins Repo noch in eine
exportierte Variable, die jeder Agent erbt. Der Test prüft auch, dass die
Preistabelle das Modell kennt.

## Der Kreis in sechs Zeilen

```sh
gewerk init
gewerk task create 104 "OAuth Refresh"
gewerk task move 104 ready
gewerk task move 104 doing
gewerk task move 104 review     # läuft durch die Gates dieser Kante
gewerk task advance 104         # oder: Router und Gates suchen das Ziel
gewerk board show
```

```sh
gewerk context --task 104 --role frontend-dev            # der gerenderte Kontext
gewerk context --task 104 --role frontend-dev --explain  # welche Regel was entschieden hat
gewerk context --task 104 --role frontend-dev --format messages  # dieselbe Blockliste als Message-Liste
gewerk kb suggest 104 frontend-dev                       # offline KB-Verweise vorschlagen, strikt lesend
gewerk event compact                                     # Board-Snapshot prüfen, nichts schreiben
gewerk event compact --write                             # abgeleiteten Board-Snapshot schreiben
gewerk team                                              # wer ist da, was darf er, womit läuft er

gewerk role set dev --spec '{"grant":["code"],"commands":["next","task.advance"]}'
gewerk role brief dev --text 'Du baust die Sache.'       # der roleBrief-Block des Prompts
gewerk role remove dev

gewerk task edit 104 --section Beschreibung --text 'Der Token läuft ab.'
gewerk task edit 104 --title 'OAuth: stille Erneuerung'

gewerk workflow                      # der Graph mit Gates, Routern, Tabelle
gewerk transition set doing done --spec '{"gates":[{"name":"tests","run":"go test ./..."}]}'
gewerk transition remove doing done
gewerk config set scopes code --spec '{"read":["src/**"],"write":["src/**"]}'
gewerk config set states review --spec '{"readonly": true}'
gewerk config remove runners pi
```

Die zusätzlichen Aufrufe ändern den Ausführungspfad nicht: `kb suggest`
ist strikt lesend, `event compact` schreibt höchstens den abgeleiteten
Snapshot und lässt die monatlichen JSONL-Dateien byte-identisch (nur
Board-Lesepfad, keine Speicherersparnis), und `--format messages` verändert
zunächst nur die `context`-Ausgabe.

`next` kann denselben Kontext-Bundle strukturiert zurückgeben; `run` und
`judge` können ihn strukturiert an einen Adapter übergeben (ADR 0033):

```json
"runners": {
  "structured": {
    "run": "sh .gewerk/runners/structured.sh",
    "context_format": "messages"
  }
}
```

Ohne `context_format` bleibt alles beim bisherigen Markdown-Pfad mit
`prompt.md`. Im Messages-Modus ist `messages` die einzige Kontextrepräsentation
im Request; `context_format` und `context_file` bleiben als Metadaten erhalten.
Dieselbe Liste liegt als `messages.json` im Laufverzeichnis; `run show` prüft
dessen Hash und liefert die Liste nur bei intaktem Hash wieder strukturiert
zurück. Jede Wiederverwendung einer Lauf-Kennung wird anhand des Event-Logs und
einer atomaren Verzeichnisreservierung abgelehnt. Der ausgelieferte `pi.sh` ist weiterhin ein Markdown-Adapter und lehnt `messages`
ausdrücklich ab, bis eine strukturerhaltende Pi-Injektion nachgewiesen ist.

`config set` bedient `scopes`, `bundles`, `states`, `runners` und `routers` —
fünf Abschnitte derselben Form, deshalb ein Kommando statt fünf fast gleicher.

`role set` ersetzt, es führt nicht zusammen. Der Pfad der Beschreibung kommt
aus dem `roleBrief`-Layer und nicht vom Aufrufer — `role brief` kann damit
genau die eine Datei schreiben und keine andere.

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
| `.gewerk/events/compact/board.json` | abgeleiteter Board-Snapshot; kein Rohlog, jederzeit löschbar |
| `.gewerk/tasks/104-*.md` | Prosa plus Systemfelder im Frontmatter |

Ein Gate hängt an einer Kante:

```json
{ "from": "doing", "to": "review",
  "gates": [{ "name": "tests", "type": "cmd", "run": "npm test" }] }
```

Exitcode 0 heißt bestanden. Warum das von §4.3 abweicht, steht in
[ADR 0004](docs/adr/0004-cmd-gate-exitcode.md).

## Ein Lauf ohne menschliches Zutun

```sh
gewerk next --role dev --json     # eine Aufgabe plus Kontext — keine Auswahl
gewerk run --task 104 --role dev  # startet den Agenten, zeichnet auf
```

`next` gibt genau *einen* Task. §5.2 lehnt eine Liste ausdrücklich ab: der
Agent bekommt eine Arbeitsanweisung. Die Antwort nennt auch, was zu schreiben
ist:

```
104  OAuth Refresh
  rolle        dev
  spalte       doing
  weiter nach  review
  zu schreiben .gewerk/tasks/104/umsetzung.md  (für review)
               Abschnitte: Umsetzungsnotiz
```

Ohne diese Datei lehnt das Artefakt-Gate den Übergang ab. Das ist die
tragende Bedingung dafür, dass es ohne Orchestrator geht (§4.8): kein Lauf
endet, ohne sein Ergebnis ins Dokument zu schreiben, sonst startet der
nächste Agent blind.

`gewerk run` bewegt nichts. Es startet den Agenten und schreibt auf, was
anfällt — den Übergang löst der Agent selbst über die CLI aus, und dort
prüfen die Gates.

## Parallele Reviews

```json
{ "from": "review", "to": "done",
  "fanout": ["reviewer-security", "reviewer-a11y"],
  "gates": [{ "type": "quorum", "artifact": "review.${role}.md",
              "require": "all", "blockOn": "any_reject", "reject": "ABGELEHNT" }],
  "requireHuman": true }
```

`review` bleibt **eine** Spalte mit Teilzuständen, nicht drei:

```
104  OAuth Refresh
  zustand      review
  perspektiven 1 von 2  (offen: a11y)
```

Jede Perspektive sieht die Befunde der anderen **nicht** — das ist der Grund,
warum das Verfahren etwas taugt, und es ist nicht abschaltbar:

```
.gewerk/tasks/104/review.a11y.md  --  deny: fanout: fremde Perspektive
.gewerk/tasks/104/review.sec.md   ok  layer.kb -> bundle:pruefen -> scope.alles
```

Die Sperre läuft über `deny`, nicht über den Scope. Wer seinen Scope
weitstellt, weil ihm Kontext fehlt, holt sich die Nachbarbefunde damit nicht
zurück — siehe [ADR 0012](docs/adr/0012-fanout-und-quorum.md).

## Isolation

```json
"roles": { "dev": { "isolation": { "type": "worktree", "base": "main" } } }
```

Der Code wandert in einen Git-Worktree, der Zustand nicht: Event-Log, Config
und Artefakte bleiben im echten Projekt. Andernfalls gäbe es nach drei
parallelen Läufen vier Logs, die nichts voneinander wissen — und keine
Wahrheit mehr, sondern vier. Siehe
[ADR 0013](docs/adr/0013-worktrees-trennen-code-vom-zustand.md).

Zurückführen ist Menschensache (§4.9). Der Worktree bleibt stehen; die Ausgabe
nennt Pfad und Zweig.

## Wohin als Nächstes? Das entscheidet nicht der Agent

```sh
gewerk task advance 104     # "ich bin fertig" — kein Ziel
```

§4.2 sagt: „Wer Verzweigung braucht, schreibt ein Gate, das die Entscheidung
trifft." Mit `task move` war das nur zur Hälfte wahr — der Aufrufer nannte das
Ziel, die Gates konnten es nur verhindern. `advance` dreht das um. Über das
Ziel entscheiden zwei Instanzen.

**Erstens die Reihenfolge der Kanten.** `transitions` ist eine Routing-Tabelle,
erste passende Zeile gewinnt:

```json
{ "from": "doing", "to": "review",  "gates": [{ "name": "tests",  "run": "go test ./..." }] },
{ "from": "doing", "to": "blocked", "gates": [{ "name": "frage",  "run": "test -f FRAGE" }] },
{ "from": "doing", "to": "design" }
```

Die Kante ohne Gates ist der Auffang und gehört ans Ende. Bleibt alles zu, sagt
die Meldung, woran es je Kante lag:

```
NO_ROUTE: aus "doing" ist zur Zeit keine Kante offen
  -> review: gate "tests" — `go test ./...` endete mit Exitcode 1
  -> blocked: gate "frage" — `test -f FRAGE` endete mit Exitcode 1
```

**Zweitens ein Router.** Er hängt an der *Spalte*, nicht an einer Kante — beim
Verlassen von `doing` ist ja noch keine gewählt:

```json
"routers": { "doing": { "run": "sh .gewerk/routers/urteil.sh" } }
```

Anders als ein `cmd`-Gate ist er ein Protokoll-Prozess nach §4.3: stdout ist
das Urteil. Er bekommt `allowed_next` und antwortet mit einem Ziel — oder hält
die Aufgabe zurück:

```sh
if [ -f RIESIGER_DIFF ]; then
  echo '{"pass": true, "next": "review", "reason": "grosse Aenderung, braucht Review"}'
elif [ -f UNKLAR ]; then
  echo '{"pass": false, "reason": "Akzeptanzkriterien sind nicht abgehakt"}'
else
  echo '{"pass": true, "reason": "kein Urteil, entscheide du"}'
fi
```

Das ist, was die Kantenreihenfolge nicht kann: **eine Entscheidung aus einer
Berechnung.** Ein Judge liest den Diff einmal und wählt; mit Gates allein
bräuchte es drei, die denselben Judge dreimal fragen.

Beides greift zusammen — der Router entscheidet *ob* und *wohin*, die Gates der
gewählten Kante bleiben ihr Türsteher:

```
  router   doing        wählt review — grosse Aenderung, braucht Review
  gate tests                bestanden
104  doing -> review  (e-22b52f95)
```

Zwei Regeln, die man einmal wissen muss:

- **Rückwärtskanten wählt `advance` nie von selbst.** Nacharbeit ist eine
  Entscheidung; sonst schöbe die Vorlage jede Aufgabe aus `review` zurück nach
  `doing`, bloß weil diese Kante dort weiter oben steht. Ein Router darf sie
  nennen — er sieht sie in `allowed_next`.
- **Für Agenten ersetzt `advance` das `move`.** `task.move` ist nicht mehr
  agentensichtbar: ein Ziel zu nennen ist eine Entscheidung, „ich bin fertig"
  ist eine Meldung, und §5.2 will das zweite. Menschen behalten `move`; wer die
  Entscheidung bewusst an eine Rolle geben will, trägt `task.move` in ihre
  `commands` ein.

([ADR 0016](docs/adr/0016-advance-das-gate-entscheidet-wohin.md))

## Die Kaskade

Ein Board besteht aus Spalten, die Spalten sind Gewerken zugeordnet, die
Gewerke bestehen aus Agenten. Jede dieser Ebenen trägt zweierlei bei — zum
Prompt und zu den Rechten:

```
Board  →  Gewerk  →  Spalte  →  Rolle  →  Aufgabe
```

**Rechte, eine Regel:** *Nur die Rolle gewährt. Board, Gewerk, Spalte und
Aufgabe verengen nur.*

```
Read  = Rolle ∩ Board ∩ Gewerk ∩ Spalte ∩ Aufgabe
Deny  = Projekt ∪ Gewerk ∪ Rolle          (überstimmt alles)
```

Das ist Invariante 5 wörtlich: Schnittmenge, kommutativ, keine
Spezifitätsregeln, keine Ebene holt etwas zurück. Wer nichts sagt, ist das
Universum und verengt nicht — außer der Rolle, denn §4.6 nennt für sie den
Standard „eng".

**Prompt, dieselbe Reihenfolge:**

```json
"board":   { "brief": "gewerk/board.md" },
"states":  { "review": { "readonly": true, "brief": "gewerk/spalten/review.md" } },
"gewerke": {
  "redaktion": {
    "roles":  ["lektor"],
    "states": ["entwurf", "review"],
    "grant":  ["text"],
    "brief":  "gewerk/gewerke/redaktion.md"
  }
}
```

Ergibt:

```
## Das Projekt          Wir bauen einen Webshop. Deutsch schreiben, knapp.
## Das Gewerk           Die Redaktion schreibt Texte. Keine Codeänderungen.
## In dieser Spalte     In review wird beurteilt, nicht gebaut.
## Rollenbeschreibung   Du bist Lektor. Achte auf Ton und Länge.
## Wissensbasis  ## Workflow  ## Aufgabe
```

Die ersten drei Blöcke stehen **nicht** in den `layers` der Rolle, und das ist
Absicht: sie gehören ihr nicht. Eine Aufgabe *ist* in einer Spalte, ein Agent
*ist* in seinem Gewerk. Wäre der Beitrag der Spalte abwählbar, könnte eine
Rolle die Regeln ihrer Spalte stillschweigend überhören — und genau dafür gibt
es den Text.

Ein Gewerk wirkt nur, **wo es zuständig ist**: eines, in dem die Rolle zwar
steht, das aber für eine andere Spalte gilt, trägt weder Text noch
Einschränkung bei.

**Die Aufgabe** ist die unterste Ebene: `grant: ["auth"]` in ihrem Frontmatter
heißt „hier geht es nur um diesen Teilbaum". Ein `deny` gibt es dort bewusst
nicht — §4.6 nennt deny die echte Sicherheitsgrenze und nur zentral änderbar;
über hunderte Aufgabendateien verteilt wäre es keine Grenze mehr.

**`next` findet Arbeit** in den Spalten der Gewerke einer Rolle. `assign` an
der Kante gilt daneben weiter: die grobe Zuordnung macht das Gewerk, die feine
die Kante.

Wer eingeschränkt hat, steht in `--explain`:

```
board      Prompt: gewerk/board.md
gewerk     redaktion: verengt auf adr, briefs · Prompt: gewerk/gewerke/redaktion.md
spalte     review: Prompt: gewerk/spalten/review.md · schreibgeschützt
rolle      lektor: gewährt adr, briefs, web
aufgabe    —

src/web/**    ok  role.lektor -> scope.web -> write
              !!  schreibgeschützt: state=review
              !!  verengt durch gewerk (redaktion: verengt auf adr, briefs) — kein Schreibrecht mehr
```

Eine Gewährung kann von mehr als einer Stelle zurückgenommen werden, und beide
stehen da — wer nur eine sieht, hebt sie auf und wundert sich
([ADR 0017](docs/adr/0017-die-kaskade.md)).

## Das Board wächst mit

Nichts am Board ist fest verdrahtet: `board.states` und `transitions` stehen in
`.gewerk/config.json`, und kein Spaltenname steht im Programmtext. Das Minimum
sind zwei Spalten — §4.2 verlangt genau einen Start- und einen Endzustand.

```sh
gewerk board add doing                  # vor dem Endzustand
gewerk board add review --after doing
gewerk board remove design --to doing   # nimmt die Aufgaben mit
```

Beide verdrahten mit. Eine Spalte ohne Kanten wäre keine gültige Config, und die
Kante, die aufgeschnitten wird, trägt womöglich etwas:

```
vorher:   review --requireHuman--> done
gewerk board add deploy
nachher:  review --> deploy --requireHuman--> done
```

**Eigenschaften wandern mit dem Ziel.** Gates, `assign` und `requireHuman`
beschreiben, was beim *Ankommen* gilt — wer eine Spalte vor `done` schiebt, will
nicht, dass der einzige menschliche Kontrollpunkt unbemerkt eine Spalte früher
greift. Beim Entfernen gilt dieselbe Regel rückwärts, weshalb `add x` und
`remove x` einander byteweise aufheben. Jede berührte Kante steht in der
Ausgabe; das Kommando ändert eine Datei, nach deren Inhalt niemand gefragt hat.

Geschrieben wird nur die Änderung: `board` und `transitions` werden ersetzt,
jeder andere Eintrag der Datei bleibt buchstäblich stehen — mit seinem Platz,
seinen Schlüsseln und seinen Zeilenumbrüchen. Der Unterschied nach einem
`board add` in einer Config mit Rollen, Scopes und Runnern:

```diff
-    "states": ["backlog", "doing", "review", "done"]
+    "states": ["backlog", "doing", "staging", "review", "done"]
-    { "from": "doing", "to": "review", "fanout": ["sec", "perf"] },
+    { "from": "doing", "to": "staging" },
+    { "from": "staging", "to": "review", "fanout": ["sec", "perf"] },
```

Mehr nicht ([ADR 0015](docs/adr/0015-spalten-aendern-ohne-die-config-zu-verlieren.md)).

### Wenn eine Spalte von Hand verschwindet

`.gewerk/config.json` ist eine Datei, die man im Editor öffnet. Wer dort eine
Spalte streicht, in der noch Aufgaben stehen, verliert sie beinahe: sie stehen
im Log, aber auf keinem Board, und aus einem Zustand, den die Config nicht
kennt, führt keine Kante.

```
$ gewerk board show
backlog (0)
done (0)

gestrandet — nicht mehr in board.states:
doing (1)
  1      Erste Aufgabe
  `gewerk board add doing` holt die Spalte zurück
  `gewerk board remove doing --to <spalte>` räumt sie ab
```

`task move` antwortet in dem Fall mit `TASK_STRANDED` statt mit einem
`NO_SUCH_TRANSITION`, das auf den Zug zeigt statt auf die Config. Beide Wege
hinaus stehen in der Handlungsanweisung; `board remove` nimmt dafür auch eine
Spalte an, die es in `board.states` gar nicht mehr gibt.

Der Umzug läuft über das Log, nicht daran vorbei — mit `source: "board_edit"`,
und `gewerk stats` liest das: ein Umzug aus einer entfernten Spalte zeigt zwar
rückwärts, ist aber kein Rückschritt im Prozess und zählt nicht als Nacharbeit.
Ohne `--to` wird abgelehnt, solange Aufgaben in der Spalte stehen.

Nennt ein `states`-Block der Config die Spalte, wird die Änderung abgelehnt,
statt Rechtekonfiguration ungefragt zu löschen — der Block muss zuerst weg.

Beide Kommandos sind Menschen vorbehalten (`agentVisible: false`). Das Board ist
der Vertrag, unter dem Agenten arbeiten; wer ihn ändern darf, arbeitet nicht
mehr darunter.

## Ein Board mitbringen

Ein Projekt, das schon Karten als Dateien hat, legt sie ins `tasks`-Verzeichnis
und hebt sie in vier Schritten ins Log. Jeder beseitigt genau einen Grund:

```sh
gewerk task import --write    # fremde Frontmatter-Felder unter `meta:` legen
gewerk task rename --write    # Dateien so benennen, dass sie auffindbar sind
gewerk migrate --write        # Dateien auf den Frontmatter-Vertrag heben
gewerk task adopt             # ansehen, mit welcher Spalte jede Karte ankommt
gewerk task adopt --write     # aufnehmen; die Dateien bleiben unberührt
gewerk reconcile              # still
```

Jedes der fünf ist trocken, bis `--write` kommt, und `gewerk task adopt` nennt
jeweils den nächsten fälligen Schritt.

Kommen die Karten aus einem anderen Werkzeug, tragen sie ihre Felder dort, wo
sie sie gewohnt sind — auf der obersten Ebene. Das lehnt das Schema ab
(Invariante 1), und zwar so gründlich, dass vorher keines der anderen
Kommandos weiterkommt:

```
$ gewerk task import
  210-auth.md                  prioritaet, labels

Eine Datei trägt fremde Felder; nichts geschrieben. Mit --write umziehen.
Verschoben wird der Wortlaut: Listen, Verschachtelung und Kommentare bleiben.
```

`task import` beseitigt genau diesen Grund und übersetzt kein Format: es
benennt nichts um, bildet keine Werte ab und bewegt keine Datei. Die
Einrückung kommt aus dem vorhandenen `meta:`-Block, nicht aus einer festen
Zwei — sonst lädt die Datei hinterher nicht
([ADR 0022](docs/adr/0022-fremdfelder-ziehen-um-das-schema-bleibt.md)).

### Dateinamen, unter denen die Datei auffindbar ist

Die Zustandsmaschine sucht die Datei zu einer Aufgabe über den **Dateinamen**
(`104-oauth-refresh.md`), die Kennung steht im **Frontmatter**. Sagen beide
Verschiedenes, ist die Karte für jeden Zug unerreichbar: `task advance` läuft
durch, ohne das Frontmatter nachzuziehen. `task adopt` lehnt solche Dateien
deshalb ab und nennt den Zielnamen; `task rename` stellt ihn her:

```
$ gewerk task rename
  auth-refresh.md              ->  210-oauth-refresh.md
! a.md                         die Kennung 213 steht in 2 Dateien

Eine Datei findet die Zustandsmaschine nicht; nichts umbenannt. Mit --write umbenennen.
```

Umbenannt wird **nur, was unauffindbar ist**. Eine Datei, die ihre Kennung
trägt, bleibt wie sie heißt — auch wenn ihr Slug längst nicht mehr zum Titel
passt. Sonst wanderten nach jedem `task edit --title` die Dateinamen, und jeder
Verweis darauf wäre regelmäßig falsch; ein Dateiname ist eine Adresse, und
Adressen sollen langweilig sein.

Der Zielname kommt aus derselben Quelle wie beim Anlegen (`task.FileName`), und
umbenannt wird mit `os.Rename`: git erkennt den Umzug am Inhalt, `git mv` wäre
nur ein Eingriff in den Index
([ADR 0023](docs/adr/0023-der-dateiname-traegt-die-kennung.md)).

```
$ gewerk task adopt
  210    review       Mitgebracht 210
         .gewerk/tasks/210-mitgebracht.md
! 211    gibtsnicht   Mitgebracht 211
         .gewerk/tasks/211-mitgebracht.md
         die Datei steht auf "gibtsnicht", und diese Spalte gibt es im Board nicht

2 Dateien fehlen im Log, nichts geschrieben. Mit --write aufnehmen.
Die eine Zeile mit ! käme so nicht durch.
Die Spalte kommt aus der Datei; durch ein Gate ist dabei keine gegangen.
```

Geschrieben wird je Datei ein `task_created` mit `source: manual_edit` — die
Karte ist entstanden, aber neben dem Prozess. `gewerk stats` zählt diese Karten
getrennt und sagt dazu, dass ihre Verweildauer erst ab dem Aufnehmen zählt: vor
ihrem ersten Ereignis haben sie keine Geschichte.

Von der Datei wird höchstens die Zeile `state` angefasst, und nur wenn sie
fehlt — sonst stünde die Karte sofort als Abweichung da. Prosa, `meta:`-Block
und Kommentare bleiben, wie sie sind.

Abgelehnt wird, was eine Entscheidung bräuchte: eine Spalte, die das Board
nicht hat; ein Dateiname, der die Kennung nicht trägt (`oauth.md` mit
`id: "210"` — die Zustandsmaschine findet die Datei dann nie); eine Datei, die
nicht lädt (ein eigenes Feld auf oberster Ebene lehnt das Schema ab, es gehört
unter `meta:`); zwei Dateien mit derselben Kennung. Solche Zeilen tragen ein
`!`, und mit `--write` endet der Lauf dann ungleich null.

Die Spalte kommt aus dem Frontmatter, nicht vom Anfang des Boards — ein
mitgebrachtes Board, das vollständig in `backlog` landet, ist kein übernommenes
Board. Das ist der eine Fall, in dem eine Datei einen Zustand bestimmt, und er
ist eng begrenzt: nur Menschen (`agentVisible: false`), nur Spalten, die es
gibt, und nur Karten, über die das Log noch nichts sagt. Danach gilt wieder das
Log ([ADR 0021](docs/adr/0021-eine-vorhandene-datei-wird-aufgenommen-nicht-ueberschrieben.md)).

`gewerk task create` legt dagegen eine **neue** Aufgabe an und lehnt ab, wenn zu
der Kennung schon eine Datei liegt — eine vorhandene Datei wird nie
überschrieben.

## Wenn der Vertrag sich ändert

Der Frontmatter- und der Config-Vertrag tragen eine Version. `migrate` führt
Dateien von einer älteren auf die aktuelle — es läuft ab Tag eins mit, weil
eine nicht migrierbare Version das Ende des Projekts wäre (§8):

```sh
gewerk migrate                # zeigen, was sich ändern würde; Exitcode 1, wenn etwas aussteht
gewerk migrate --write        # nachführen
```

```
$ gewerk migrate
MIGRATION_PENDING: 2 Dokumente stehen auf einer älteren Schemaversion
  .gewerk/config.json          0 -> 1: `version: 1` ergänzt
  .gewerk/tasks/210-...md      0 -> 1: `schema: 1` ergänzt
  `gewerk migrate --write` führt sie nach
```

Version 0 heißt „unversioniert": eine Datei, die nie durch die Hand des
Frameworks ging. Ein von Hand entstandenes Board kommt damit in einem Zug auf
den Vertrag.

Der `meta:`-Block bleibt dabei unberührt — samt Reihenfolge, Einrückung und
Kommentaren (Invariante 1). Ein Schritt arbeitet auf dem Dokument, nicht auf
der Struktur, und was er nicht anfasst, steht hinterher Byte für Byte so da
([ADR 0020](docs/adr/0020-migrate-schritte-als-daten-dokumente-statt-strukturen.md)).

Ein Schritt führt um genau **eine** Version weiter; der Weg von 1 nach 3 ist die
Kette 1→2→3. Fehlt ein Glied, wird das gemeldet statt übersprungen. Jedes
Dokument trägt seine Version selbst — ein Lauf, der abbricht, lässt die übrigen
Dateien auf der alten Version stehen, und der nächste nimmt genau die übrigen.
Das Event-Log wird nicht angefasst: es ist append-only, und ein älterer Client
darf ein neueres Log lesen (§4.4).

## Wenn das Werkzeug sich ändert

Installiert wird gewerk über ein Skript, aktualisiert über ein Kommando
([ADR 0029](docs/adr/0029-auslieferung-installation-und-update.md)):

```sh
curl -fsSL https://github.com/meander-ai/gewerk/releases/latest/download/install.sh | sh
gewerk update --check     # liegt ein neueres Release bereit? lädt nichts
gewerk update             # installieren und das aktuelle Projekt nachführen
```

Das Skript erkennt OS und Architektur, prüft die sha256 gegen die
`checksums.txt` des Releases und installiert nach `~/.local/bin`. Es ist
idempotent, und mit `--version <tag>` pinnt es eine Fassung — das ist der
Rollback-Weg.

`gewerk update` ersetzt die eigene Binary atomar (Temp-Datei + `rename`) und
lässt danach die **neue** Binary das aktuelle Projekt migrieren: erst der
Bericht, dann `--write`. Eine Binary migriert nie auf eine Version, die sie
nicht lesen kann — deshalb übernimmt der neue Prozess diesen Schritt.
Geschrieben wird nur auf sauberem Git-Baum; bei uncommitteten Änderungen
unter `.gewerk/` erscheint der Bericht mit Grund, und `gewerk migrate --write`
holt es später nach. Außerhalb eines Projekts aktualisiert das Kommando nur
die Binary und weist auf die Migration in den Projekten hin. Rollen weist es
ab — wer das Werkzeug ersetzt, arbeitet nicht mehr unter ihm.

Die Reihenfolge ist verbindlich: erst das Binary, dann die Dateien. Umgekehrt
meldet das alte Binary die neuen Dokumente als `SCHEMA_TOO_NEW`. Ein
Zurückrollen auf ein älteres Binary geht daher vor der Migration oder nach
`git checkout -- .gewerk`.

```
$ gewerk update
gewerk 0.25.0 → 0.26.0 installiert (gewerk_0.26.0_linux_amd64.tar.gz).
Projekt /home/ich/webshop:
  .gewerk/config.json          0 -> 1: `version: 1` ergänzt
  nachgeführt — `git diff` zeigt genau die geänderten Zeilen.
```

Releases baut GitHub Actions bei jedem Tag `v*` für linux/darwin ×
amd64/arm64 (`.github/workflows/release.yml`). Unter Windows ersetzt sich
eine laufende Binary nicht selbst; dort installiert das Skript bzw. das Asset
des Releases von Hand.

## Wenn jemand am Prozess vorbei arbeitet

Die Task-Datei ist eine Textdatei, und irgendwann schreibt jemand `state: done`
direkt hinein. Das wird nicht bekämpft, sondern aufgesogen (§6):

```sh
gewerk reconcile              # nur prüfen; Exitcode 1, wenn etwas abweicht
gewerk reconcile --write      # ins Log schreiben und die Dateien nachziehen
```

```
$ gewerk reconcile
DRIFT: 1 von 3 Aufgaben weichen vom Log ab
  104    frontmatter "done", log "review" — von Hand geändert
  `gewerk reconcile --write` schreibt die Abweichung ins Log und zieht die Dateien nach
```

Aufgesogen wird in genau **eine** Richtung: die Datei folgt dem Log. Aus
`state: done` im Frontmatter wird kein Zug — sonst wäre die Textdatei ein Weg
um jedes Gate ([ADR 0019](docs/adr/0019-reconcile-saugt-in-eine-richtung-auf.md)).
Geschrieben wird genau diese eine Zeile; der `meta:`-Block bleibt Byte für Byte
stehen, samt Reihenfolge und Kommentaren.

Wer den Handedit als Absicht meint, sagt es ausdrücklich:

```sh
gewerk reconcile --move       # erst als Zug durch die Gates versuchen
```

Dann wird jede Abweichung zuerst als `task move` versucht — mit denselben Gates,
`requireHuman` und einem Richter, falls einer an der Kante steht —, nur mit
`source: manual_edit`. Geht der Zug durch, folgt das Log der Datei; sonst gilt
die Regel oben, und die Datei folgt dem Log. Das ist kein Weg um die Gates,
sondern einer durch sie hindurch.

Ohne `--write` wird nichts angefasst — deshalb gehört die Prüfform in
`pre-commit` und in CI:

```sh
#!/bin/sh
gewerk reconcile || exit 1
```

Ein Hook mit `--write` änderte die Dateien nach dem `git add`; committet wäre
dann nicht das, was geprüft wurde.

`gewerk stats` zählt diese Ereignisse — §6 nennt die Häufigkeit selbst eine
Kennzahl, „wie oft wird am Prozess vorbeigearbeitet". Deshalb setzt `--write`
den Cache zurück: sonst zählte jeder Lauf dieselbe Änderung erneut.

Was `reconcile` **nicht** auflöst, meldet es und hält den Exitcode oben: eine
Aufgabe im Log ohne Datei, eine Datei ohne Eintrag im Log, ein kaputtes
Frontmatter, zwei Dateien mit derselben Kennung. Dafür gibt es keine Antwort,
die ein Kommando geben kann.

Für den zweiten Fall gibt es `task adopt` — siehe unten.

## Sprints

Ein Sprint ist eine geordnete Liste von Aufgaben mit eigenen Grenzen — eine
Datei in `.gewerk/sprints/`, von Hand lesbar. Die Schleife `sprint run`
arbeitet ihn ab, **ohne Orchestrator zu sein** (ADR 0028): sie wählt nur, *wer*
as Nächstes läuft und *wann* Schluss ist. Wohin eine Aufgabe geht, entscheiden
die Gates und Router beim `task advance` des Agenten selbst.

```sh
gewerk sprint create s1 --retries 3 --budget 5.0 --parallel 1
gewerk sprint add s1 104 105          # Aufgaben in Abarbeitungsreihenfolge
gewerk sprint start s1                # Schleife losgelöst im Hintergrund
gewerk sprint stop s1                 # Haltedatei: hält vor dem nächsten Lauf an
gewerk sprint show s1                 # Stand: Status je Aufgabe, Kosten
gewerk sprint retry s1 104            # Zurückstellung aufheben
gewerk sprint close s1                # Sprint schließen
```

**Werte und ihre Ebenen** (ADR 0026, die speziellere gewinnt): `retries`
Projekt → Sprint → Spalte → Aufgabe; `budget` und `parallel` Projekt →
Sprint; `model` Board → Gewerk → Spalte → Rolle → Aufgabe.

**Zurückgestellt** heißt: nach so vielen Versuchen in Folge ohne Fortschritt
(`gescheitert` oder `kein_fortschritt`) steht die Aufgabe still. Ein
menschlicher Zug, `sprint retry` oder das Schließen des Sprints beenden die
Zurückstellung. **Das Kostenlimit** hält die Schleife mit dem Grund
`kostenlimit` an; fehlt für einen Lauf ein Preissatz, mit
`budget_nicht_pruefbar` — unbekannte Kosten sind nicht null.

## Das Board im Browser

```sh
gewerk ui                    # http://127.0.0.1:7777
```

**Die Seite hat drei Teile.** Links eine schmale Leiste: **▶ Sprint** (`/`, die
Startseite), **Board** (`/board`), **Aufgaben**, **Läufe**, **Probleme** und
ganz unten die **Einstellungen**. In der Mitte steht der Inhalt, rechts immer
die Spalte **Probleme** — was ein Mensch ansehen sollte (dasselbe, was
`gewerk problems` auf der Kommandozeile ausgibt). Wo rechts kein Platz ist,
rutscht sie unter den Inhalt, und die Zahl sitzt an der Leiste. Auf dem Board
stand vorher, wie man Spalten anlegt; das ist eine Einstellung, und wer eine
Aufgabe bewegen will, hat damit nichts zu tun.

**Die Startseite `/`** (R-G) zeigt den Sprint, der gerade läuft — oder, wenn
keiner läuft, den zuletzt gestarteten mit seinem Ergebnis und dem Knopf
**Sprint planen**. `/sprint/` listet alle Sprints mit Fortschritt und Kosten
und legt einen an; `/sprint/<name>` zeigt die Sprint-Ansicht: Status je
Aufgabe, Knöpfe **Starten** / **Anhalten** / **Schließen**, und solange der
Sprint offen ist und nicht läuft, das Hinzufügen von Aufgaben, das Entfernen
und die Werte.

**Läufe** (`/lauf/`) ist die Liste aller Läufe, jüngste zuerst, Richterläufe
erkennbar; `/lauf/<id>` zeigt einen davon. Auf der Kommandozeile ist das
`gewerk run list`. **Probleme** (`/probleme`) ist dieselbe Liste als eigene
Seite.

**ADR.** `/adr/` listet die Entscheidungen unter `docs/adr` mit ihrer
Zeitfolge; `/adr/<id>` zeigt den Markdown-Text, ausgehende und eingehende
Verweise sowie den tatsächlichen Git-Änderungsverlauf der Datei. Über die
Formulare lassen sich ADRs anlegen, bearbeiten, mit einem datierten Nachtrag
ergänzen und ersetzen. Ersetzen legt eine neue ADR an und markiert die alte
mit Status „ersetzt“ sowie einem beidseitigen Verweis, statt sie zu löschen.
Dieselben Vorgänge stehen als `gewerk adr create <titel>`,
`gewerk adr edit <id>` und `gewerk adr replace <id> <titel>` zur Verfügung;
`adr list` und `adr show` bleiben die Lesekommandos. Die Übersicht filtert nach
Volltext, Status, Thema (`Betrifft`) und inklusivem Datumsbereich; dieselben
Optionen stehen als `adr list --q`, `--status`, `--topic`, `--from` und `--to`
zur Verfügung. Die Detailansicht zeigt zusätzlich einen SVG-Beziehungsgraphen
mit eingehenden und ausgehenden Verweisen. Schreiben geht über die Registry,
nicht über einen UI-eigenen Pfad. Die Seite aktualisiert sich nicht über den
Event-Strom, weil die Markdown-Dateien nicht im Log stehen; Commits bleiben wie
bei jeder anderen Repository-Änderung beim Nutzer.

**Live.** Board, Aufgaben, Läufe, Probleme und die Sprint-Seiten folgen dem
Log: schreibt irgendwer — ein zweites Terminal, ein Agent, ein Router —, holt
die Seite sich neu, ohne dass man lädt (htmx mit SSE, `/events`, ADR 0027). Sie holt genau die
Adresse, die offen ist, mit Query (`?lauf=…&tab=text`). Zwei Ausnahmen: die
**Einstellungen** bleiben stehen, weil man dort tippt, und solange der Cursor
in einem Formular des Inhalts steht, wird nichts ausgetauscht — ein
halbfertiger Text geht nicht verloren. Die Spalte Probleme rechts aktualisiert
sich davon unabhängig. Eine Seite mit ungespeicherter Eingabe — in einem Feld
steht Text, der nicht gespeichert ist, oder der Cursor sitzt darin — aktualisiert sich
erst wieder, wenn gespeichert oder neu geladen ist. Ein Tab im Hintergrund hält
keine Verbindung offen (Browser erlauben je Host nur sechs); wird er wieder
sichtbar, holt er in einem Zug nach, was seither geschah.

**Aufgaben** ist links eine Liste nach Spalten, rechts die gewählte Aufgabe mit
drei Reitern. **Verlauf** ist der Standard: links die Zeitleiste der Aufgabe
(angelegt, Züge, Läufe mit ✓/✗ oder ○ offen, Gates, Ablehnungen), rechts der gewählte Lauf
(`?lauf=<id>`, ohne Angabe der jüngste) mit Rolle, Runner, Dauer, Kosten, dem
benutzten Modell samt Provider und API gegen das laut Config vorgesehene, dem
Kontext, den der Agent bekam, und dem Gespräch. **Beschreibung** (`?tab=text`)
zeigt die Abschnitte, mit dem Vermerk, in wessen Prompt jeder landet, und
**Kontext** (`?tab=kontext`) den gerenderten Prompt oder den
`--explain`-Bericht, je Rolle. Den Kontext gibt es nicht mehr als eigenen
Reiter der Navigation — er ist eine Sicht *auf eine Aufgabe*, und ohne Aufgabe
gibt es ihn nicht.

Es hat keinen eigenen Schreibpfad. Jede Route entsteht aus der
Command-Registry — `task.move` wird zu `/api/task/move` —, und ein Test zählt
die Registry durch und verlangt, dass keine Route fehlt. Damit ist Invariante 3
eine Eigenschaft und keine Behauptung
([ADR 0014](docs/adr/0014-ui-ist-ein-client.md)).

Gebunden wird nur auf die Rückschleife: keine Anmeldung, jeder Aufruf schreibt
Zustand.

**Board.** Oben ein Formular zum Anlegen; die nächste freie Kennung steht schon
drin, vergeben wird sie nicht — §2 lässt sie dem Menschen. Je Aufgabe ein
**▸ weiter** (das ist `advance`, es nennt kein Ziel), die Spaltenknöpfe für
Menschen, und ein Verweis in die Kontextvorschau.

Spalten lassen sich genauso ändern wie auf der Kommandozeile: `+` am
Spaltenkopf fügt dahinter ein, `×` entfernt, und das Feld ganz rechts hängt eine
Spalte vor den Endzustand. Start und Ende tragen kein `×` — die Seite bietet
nicht an, was §4.2 ausschließt. Gestrandete Aufgaben bekommen einen eigenen
Block mit denselben zwei Knöpfen.

**Einstellungen** sind eine Seite mit zwei Spalten: links eine Liste, rechts der
gewählte Punkt. Die Liste folgt der Kaskade (ADR 0017):

```
PROJEKT     Board & Prompt
SPALTEN     backlog · entwurf · review (geschützt) · done
GEWERKE     redaktion                    1 Agent
AGENTEN     lektor                       redaktion
RECHTE      Scopes · Bundles
AUSFÜHRUNG  Runner
```

Jede Ebene der Kaskade bekommt rechts dasselbe Paar: oben ihr **Prompt-Beitrag**
zum Schreiben, darunter ihr **JSON** — dasselbe, das in der Config steht
(ADR 0002). Neue Gewerke und Agenten legt das Feld unter der jeweiligen Gruppe
an.

**Workflow** ist einer dieser Punkte. Der Graph, den `advance` liest: je Spalte ihre ausgehenden
Kanten, durchnummeriert — denn die Reihenfolge *ist* die Routing-Tabelle. Was
an einer Kante hängt, steht daneben: Gates, `assign`, `fanout`, `requireHuman`.
Rückwärtskanten sind als Nacharbeit markiert und tragen keine Nummer; über sie
entscheidet ein Router oder ein Mensch (ADR 0016). Jede Kante ist als JSON zu
ändern, und **hier entsteht eine Verzweigung** — `board add` hängt beim
Einfügen die Kanten um und baut deshalb immer eine Kette.

Dasselbe im Terminal:

```
entwurf
  router     sh routers/urteil.sh
  1.      -> review      gates: tests
  2.      -> blockiert
blockiert
  zurück  -> entwurf
```

**Gewerk.** Genauso: Beschreibung und JSON. Dazu der Satz, den man dabei
braucht — ein Gewerk gewährt nichts, sein `grant` verengt.

**Rechte und Ausführung** — Scopes, Bundles, Zustände, Runner, Router. Eine Rolle ohne Scope sieht nichts; sie anlegen zu
können, ohne das zu können, war eine Halbheit. Jeder Eintrag ist als JSON zu
ändern und lässt sich nicht wegnehmen, solange etwas darauf zeigt — die Meldung
nennt, wer.

Die **Zustände** sind die dritte Achse aus §4.6: was in einer Spalte gilt,
unabhängig davon, wer dort arbeitet. `readonly` nimmt jedes Schreibrecht,
`grant` verengt zusätzlich. Angesehen werden sie auf der Workflow-Seite — dort
stehen die Spalten —, geändert hier, weil sie Rechte sind.

Nur `deny` steht bewusst nicht zum Ändern da: §4.6 nennt es „nur zentral
änderbar", und das ist die Datei.

Und was `gewerk team` auch im Terminal sagt: je Rolle der Runner, die
Kommandofläche, die Prompt-Bausteine in ihrer Reihenfolge — und die Scopes
*aufgelöst bis zu den Mustern*. `grant: ["frontend"]` ist erst dann eine
Auskunft, wenn danebensteht, welche Pfade das sind. Dazu, wo die Rolle zum Zug
kommt: an welchen Kanten sie zugewiesen ist, in welchen Spalten `next` ihr
Arbeit holt. Darunter die Runner (samt Hinweis, wenn einen niemand benutzt),
die Router und die projektweite Sperrliste.

**Kontext.** Aufgabe und Rolle wählen, und es steht da: links **Prompt** — genau
das, was der Agent zu sehen bekommt —, rechts **Warum** mit dem
`--explain`-Bericht. Das ist die Frage nach jedem schiefgelaufenen Lauf, ohne
Terminal. Besonders die zweite Hälfte: warum etwas *nicht* drin ist. Ein Layer
rendert nur, was der Scope der Rolle abdeckt, und das sieht man sonst nirgends.

**Aufgabe.** Hinter jedem Titel auf dem Board. Der Titel, und je Abschnitt ein
Feld — die Prosa, die der `taskSections`-Layer in den Prompt holt (§4.7).

Aufgeführt sind nicht nur die Abschnitte, die in der Datei stehen, sondern auch
die, die eine Rolle **anfordert und die fehlen**. Genau die sind der Grund,
warum ein Prompt dünn bleibt, und in der Datei sieht man sie nicht: sie sind ja
nicht da. Über jedem Feld steht, in wessen Prompt es landet — oder dass es in
keinem landet.

Geschrieben werden nur die Zeilen des jeweiligen Abschnitts; der Rest der Datei
bleibt Zeichen für Zeichen stehen. Dieselbe Überlegung wie beim Config-Writer:
eine Task-Datei liegt im Repo und wird im Editor geöffnet.

**Agent.** Ein Punkt unter AGENTEN. Oben seine Beschreibung, darunter sein JSON.
Die Kopfzeile sagt, in welchem Gewerk er steht und in welchen Spalten er Arbeit
findet — steht er in keinem, sagt sie auch das.

Gespeichert wird **ersetzend**: was im JSON fehlt, fehlt danach. Eine Rolle ist
eine Beschreibung, keine Sammlung von Änderungen — §4.6 nennt als Standard
„eng", und eine halb übernommene Vorgängerfassung wäre genau die Art von Rest,
den niemand mehr findet.

Und die Warnung, die einem sonst nur `--explain` gibt: liegt die
Beschreibungsdatei in keinem Scope der Rolle, steht sie da und ist trotzdem
unsichtbar. Die Seite sagt es und nennt den Scope, der fehlt.

Auch die lesenden Seiten gehen durch die Registry, nicht an ihr vorbei — eine
Seite, die sich ihre Daten selbst zusammensucht, wäre die zweite Wahrheit, die
Invariante 3 ausschließt.

## Auswertung

```sh
gewerk stats                  # Verweildauer, Gates, Verbrauch, Nacharbeit
gewerk pricing learn          # Preissätze aus den gemeldeten Beträgen zurückrechnen
gewerk pricing learn --write  # die eindeutigen übernehmen
```

`stats` beantwortet fünf Fragen, für die das Log so gebaut ist:

```
SPALTEN
               BETRETEN  OFFEN       MEDIAN      LÄNGSTE  LÄNGSTE AUFGABE
  ready               2      0         4m0s         4m0s  210
  doing               2      0          10s          10s  104

GATES
  umsetzungsnotiz      3 Läufe, 1 abgelehnt (33 %)
                       zuletzt: .gewerk/tasks/104/umsetzung.md fehlt …

VERBRAUCH
  ROLLE        SPALTE       AUFRUFE        EIN        AUS CACHE-LESEN         GELD
  dev          doing             2       8420       1760      36800       4.5000
                            Anbieter meldet: 4.6200 (Gegenprobe, nicht verbindlich)

PROZESS
  Nacharbeit        0 Rückwärtsschritte
  Am Prozess vorbei 0 Abweichungen zwischen Frontmatter und Log
```

Das ist **kein** Process Mining — keine Prozessentdeckung, keine
Konformitätsprüfung. Warum das eine bewusste Grenze ist, steht in
[ADR 0010](docs/adr/0010-auswertung-statt-process-mining.md).

Die Zeile darunter ist der Punkt: eigene Rechnung 4,5000, Anbieter meldet
4,6200. Die Differenz heißt, dass sich ein Preis geändert hat und die Tabelle
veraltet ist. Ohne die Gegenprobe würde man das nie bemerken.

Ein Betrag erscheint nur, wenn **jeder** Aufruf der Zelle vollständig bepreist
war. Sonst nennt `stats` die fehlenden Klassen — eine Teilsumme, die wie eine
Gesamtsumme aussieht, wäre die schlechtere Antwort.

## Export für fremde Werkzeuge

```sh
gewerk ocel export                     # OCEL 2.0 als JSON
gewerk ocel export --format sqlite     # braucht ein Binary mit -tags sqlite
```

Eine reine Projektion — es entsteht nichts, was nicht schon im Log steht, und
eine vorhandene Datei wird ersetzt statt fortgeschrieben.

Erhalten bleibt dabei das, wofür §4.4 das Log so modelliert: die Board-Spalte
als zeitveränderliches Attribut der Aufgabe.

```
task-104
  1970-01-01T00:00:00.000Z  state = backlog     <- Anfangswert
  2026-08-24T19:17:32.252Z  state = ready
  2026-08-24T19:17:32.257Z  state = doing
```

Damit bleibt „in welcher Spalte stand die Aufgabe bei diesem Aufruf" auch
außerhalb von gewerk beantwortbar.

SQLite liegt hinter einem Baumarkierer, weil der Treiber das Binary von 6,1
auf 12,2 MB verdoppelt — siehe [ADR 0011](docs/adr/0011-ocel-export.md).

## Preissätze, die man nicht abtippen muss

Der Anbieter meldet die Kosten je Klasse. Aus jedem Paar aus Tokenzahl und
Betrag lässt sich der Satz zurückrechnen:

```
MODELL               KLASSE           BISHER BEOBACHTET  GRUNDLAGE
claude-opus-5        cache_read            —     0.5000* 3 Aufrufe, 1200000 Token
claude-opus-5        input            5.0000          ?  4 Aufrufe — WIDERSPRUCH: 5.0000 bis 6.0000
```

Der Widerspruch bleibt stehen und wird auch mit `--write` nicht übernommen:
Dort hat sich der Preis im Beobachtungszeitraum geändert, und ein Mittelwert
darüber wäre falscher als keine Zahl — er sähe nur wie eine aus.

## Was im Log über Kosten steht

```json
{"type":"llm_request","attrs":{
   "model":"claude-opus-5","provider":"anthropic",
   "input":4210,"output":880,"cache_read":18400,"cache_write":2100,
   "reasoning":310,"pricing_version":"2026-06"},
 "rel":[{"object":"run-ee04c8","qualifier":"emitted_by"},
        {"object":"role-dev","qualifier":"acting_as"},
        {"object":"task-104","qualifier":"charged_to"}]}
```

Dazu der vom Anbieter gemeldete Betrag als `provider_cost_*_micros` — unter
einem Namen, der seine Herkunft trägt, und als ganze Mikroeinheit, damit das
Log git-diffbar bleibt. §4.5 verbietet, *nur* einen Dollarbetrag zu speichern;
zusätzlich zu führen ist er die Gegenprobe für die eigene Rechnung.

Verbindlich sind die Token darüber, und die Preisversion sagt, mit welchen
Sätzen später zu rechnen ist. Die Klassen stehen einzeln, weil sie einzeln
kosten. `reasoning` ist dabei ein *Teil* von `output`, nicht zusätzlich dazu;
Aufsummieren zählte doppelt.

Staffelpreise stehen in `tiers`. `above_prompt` vergleicht die Summe aus
`input`, `cache_read` und `cache_write`; `cache_write_1h` ist darin bereits
enthalten. Erst ein größerer Prompt erreicht die Staffel. Erreichte Staffeln
werden aufsteigend angewendet, und ihre Sätze gelten für den **gesamten
Aufruf**, nicht nur für die Token oberhalb der Schwelle. Für Haiku 5.5 liegt
die Schwelle bei 100 000 Token; darüber gelten 0,50/2,50 statt 0,10/0,50 USD
je MTok für Input/Output, mit den entsprechenden Cache-Sätzen.

Bestehende Projekte holen neue Standard-Staffeln mit einem ausdrücklichen
Update nach. Ohne Flag bleibt es bei Bericht und Diff:

```sh
gewerk pricing update          # nichts schreiben
gewerk pricing update --write  # fehlende Staffeln und Schema ergänzen
```

Vorhandene Modelle, Sätze, Staffeln und die Tabellenversion bleiben
unverändert. Fehlt ein Modell oder weicht eine vorhandene Staffel ab, meldet
das Kommando das, statt zu überschreiben oder das Modell zu erfinden. Das
framework-eigene `pricing.schema.json` wird aktualisiert; alte Dateien liegen
nach `--write` als `.alt` daneben.

`pricing learn` übergeht Modelle mit Staffeln ausdrücklich, statt aus großen
Aufrufen einen falschen Grundpreis zu lernen. Die übergangenen Aufrufe werden
in der Ausgabe gezählt.

`compaction` ist ein eigener Ereignistyp mit Relation **nur zum Lauf** — sonst
verzerrte Kontext-Management die Kosten der Aufgabe.

## Agenten anschließen

Ein Runner ist ein Prozess, wie ein Gate:

```json
"runners": { "pi": { "run": "sh .gewerk/runners/pi.sh", "timeout": "30m" } },
"roles": {
  "dev": {
    "runner":   "pi",
    "commands": ["task.move", "task.show", "next"]
  }
}
```

Jeder Lauf bekommt ein Verzeichnis `.gewerk/runs/<id>/` (darin steht eine
`.gitignore` mit `*`; Verläufe gehören standardmäßig nicht in Git). Der Runner
erfährt es über die Umgebung: `GEWERK_RUN_DIR` ist das Verzeichnis,
`GEWERK_TRANSCRIPT` die Datei, in die er den Verlauf schreibt (eine JSON-Zeile
je Eintrag), und `GEWERK_MODEL` das vorgesehene Modell. Ein Runner ohne Verlauf
bleibt gültig; die Seite sagt dann, dass keiner aufgezeichnet ist.
`model` darf `modell` oder `anbieter/modell` heißen (so erwartet es `pi.sh`);
beim Vergleich mit dem Benutzten gelten beide Schreibweisen.
Der Agent selbst kann `.gewerk/runs/**` nie lesen oder schreiben: das ist eine
eingebaute Sperre (`laufaufzeichnung`), die kein Scope öffnet.

`commands` ist die Werkzeugoberfläche der Rolle. Sie wird an einer Stelle
geprüft, vor jedem Kommando — ein neu hinzugefügtes Kommando ist damit
standardmäßig geschützt statt standardmäßig offen.

`init` legt `.gewerk/runners/pi.sh` an und überschreibt es nie: Modell,
Denktiefe und Werkzeugwahl sind deine Entscheidungen. Was sich in der
ausgelieferten Fassung geändert hat, zeigt `gewerk runners update` als Diff;
`--write` übernimmt es und lässt die eigene Fassung als `pi.sh.alt` liegen.
So kommt auch ein bestehendes Projekt an den Käfig. Ein Adapter für einen
anderen Agenten ist eine weitere Datei — siehe
[ADR 0008](docs/adr/0008-runner-als-prozess.md).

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

## Der Käfig: was ein Agent tun darf

`deny` kürzt nicht nur den Prompt, es verhindert auch. Vor jedem
Werkzeugaufruf fragt die Pi-Erweiterung `.gewerk/runners/pi-permit.ts`:

```sh
$ GEWERK_ROLE=dev GEWERK_STATE=doing gewerk permit --tool read --path .env.local
TOOL_DENIED: "dev" darf `read` auf .env.local hier nicht benutzen
  .env.local ist gesperrt: deny **/.env* (projekt)
```

Welche Werkzeuge eine Rolle hat, steht in `toolsets` — wieder gewährt nur die
Rolle, alle anderen Ebenen verengen:

```json
"toolsets": {
  "lesen":     { "tools": ["read", "grep", "find", "ls"] },
  "schreiben": { "tools": ["edit", "write"] },
  "uebergabe": { "tools": ["bash"], "bash": ["gewerk task advance *"] }
},
"roles":  { "dev": { "tools": ["lesen", "schreiben", "uebergabe"] } },
"states": { "review": { "tools": ["lesen"] } }
```

Eine Rolle ohne `tools` hat keine Werkzeuge. Ihre eigene Ergebnisdatei
(`GEWERK_ARTIFACT`) darf sie immer schreiben, keine andere daneben. Eine Kommandozeile mit Pipe,
Verkettung, Substitution oder Quotes wird abgelehnt. Wer in einem Lauf
`--actor human` behauptet, wird abgewiesen. Alles, was unklar ist, ist eine
Ablehnung, und jede Ablehnung landet als `tool_denied` im Log.

Was der Käfig *nicht* hält — eine gewährte Shell, Suchen in erlaubten
Verzeichnissen, ein Pi ohne die Erweiterung — steht in
[ADR 0018](docs/adr/0018-der-kaefig.md).

## Bevor jemand anfängt

```json
{"from": "ready", "to": "doing", "gates": [{"type": "schema", "sections": ["Akzeptanzkriterien"]}]}
```

Das `schema`-Gate prüft die Aufgabendatei selbst: die genannten Abschnitte
müssen dastehen und Inhalt tragen. Die leere Checkbox `- [ ]` aus der Vorlage
zählt nicht als Inhalt — eine Aufgabe ohne Kriterien nach `doing` zu schicken
hieße, dass der Agent sie erfindet. Dieselbe Regel gilt für die Abschnitte
eines `artifact`-Gates.

## Ein Richter vor dem Übergang

```json
{"from": "doing", "to": "review", "gates": [
  {"type": "artifact", "artifact": "umsetzung.md", "sections": ["Umsetzungsnotiz"]},
  {"type": "judge", "role": "richter",
   "accept": "URTEIL: BESTANDEN", "reject": "URTEIL: ABGELEHNT", "budget": 0.50}
]}
```

Meldet sich der Entwickler mit `task advance` fertig, startet das Gate einen
Lauf der Rolle `richter`. Der Richter sieht die Umsetzungsnotiz über den Layer
`{"type": "taskArtifacts", "paths": ["umsetzung.md"]}`, schreibt sein Urteil
in eine eigene Datei je Lauf und übergibt nicht. Ein kaputter Richter ist ein
Defekt des Gates, kein Urteil; ein verbrauchtes Budget hält die Aufgabe an
(`BUDGET_EXHAUSTED`) und lenkt sie nicht auf eine andere Kante. Warum hier ein
Gate einen Lauf startet, obwohl §4.8 das Menschen vorbehält, steht in
[ADR 0024](docs/adr/0024-judge-ein-lauf-im-gate.md).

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
  config/            Config laden, gegen §4.2 prüfen, Spalten ein- und ausbauen
  task/              Frontmatter und Abschnitte; setzt Invariante 1 durch
  event/             append-only JSONL
  projection/        events -> Board-Zustand (die Wahrheit)
  snapshot/          abgeleiteter Board-Lesecache; Rohlog bleibt Wahrheit (ADR 0031)
  proc/              Prozessaufrufe, gemeinsam für Gates und Runner
  gate/              Gate-Protokoll §4.3, Typen `cmd`, `artifact`, `quorum`; Router
  runner/            Agenten-Adapter; hier und nur hier steht Pi-Wissen
  usage/             Token-Klassen plus gemeldeter Betrag als Gegenprobe
  pricing/           versionierte Preistabelle, Sätze zurückrechnen
  stats/             Auswertung des Logs, reine Funktion
  ocel/              Projektion auf OCEL 2.0; JSON immer, SQLite auf Wunsch
  worktree/          Isolation als Eigenschaft der Ausführungsschicht
  ui/                das Board; kennt keinen Kommandonamen
  scope/             Rechte: Schnittmenge und Sperrliste, getrennt
  render/            reine Funktion: Eingabe -> Blöcke -> Markdown und Messages (ADR 0032)
  prompt/            anbieterneutrale Message-Typen und Runner-Formate (ADR 0033)
  assemble/          sammelt ein, was render braucht; hier lebt jede Unreinheit
  engine/            Zustandsmaschine
  migrate/           Schemaversionen: Schritte als Daten, Dokumente statt Strukturen
  registry/          Kommandos einmal als Daten (§5.1)
  cli/               Parser und Envelope, erzeugt aus der Registry
  scaffold/          `init`, mit eingebetteten Schemata
docs/adr/            Entscheidungen, die das Handover offen ließ
```

Die Reihenfolge ist die Abhängigkeitsrichtung: `cli` weiß nichts über einzelne
Kommandos, `registry` nichts über Argumentsyntax. §5.1 verlangt, dass später
MCP und UI Clients derselben Registry werden — deshalb gibt es sie ab dem
ersten Kommando und nicht ab dem zweiten Frontend.

## Nachschlagen

- **[Design System](docs/design-system/coverage.md)** — Coverage, Drift und
  offene Designentscheidungen; der verbindliche Workflow steht in ADR 0034.
- **[Glossar](docs/GLOSSAR.md)** — 81 Begriffe: was sie bedeuten, wo sie im
  HANDOVER.md herkommen, und warum sie so geschnitten sind. Samt einer Liste
  der Begriffe, die es bewusst *nicht* gibt.

## Entscheidungen

- [0001](docs/adr/0001-runtime.md) — Implementierungssprache: Go
- [0002](docs/adr/0002-config-json-schema.md) — Config ist JSON, Typisierung aus JSON Schema
- [0003](docs/adr/0003-strenge-der-zustandsmaschine.md) — was die Zustandsmaschine ablehnt
- [0004](docs/adr/0004-cmd-gate-exitcode.md) — `cmd` ist ein Adapter, nicht ein Protokoll-Gate
- [0005](docs/adr/0005-rendering-format.md) — Blockliste ist die Schnittstelle, Markdown eine Serialisierung
- [0006](docs/adr/0006-berechtigungen.md) — der Nullwert ist das Universum
- [0007](docs/adr/0007-assign-haengt-an-der-ausgehenden-kante.md) — `assign` bindet an die ausgehende Kante
- [0008](docs/adr/0008-runner-als-prozess.md) — ein Runner ist ein Prozess
- [0009](docs/adr/0009-anbieterkosten-als-gegenprobe.md) — Anbieterkosten als Gegenprobe
- [0010](docs/adr/0010-auswertung-statt-process-mining.md) — Aggregatabfragen statt Process Mining
- [0011](docs/adr/0011-ocel-export.md) — OCEL-Export: JSON als Standard, SQLite optional
- [0012](docs/adr/0012-fanout-und-quorum.md) — Perspektiven sehen einander nicht
- [0013](docs/adr/0013-worktrees-trennen-code-vom-zustand.md) — bei Isolation wandert der Code, nicht der Zustand
- [0014](docs/adr/0014-ui-ist-ein-client.md) — das Board hat keinen eigenen Schreibpfad
- [0015](docs/adr/0015-spalten-aendern-ohne-die-config-zu-verlieren.md) — Eigenschaften wandern mit dem Ziel
- [0016](docs/adr/0016-advance-das-gate-entscheidet-wohin.md) — `advance`: das Gate entscheidet, wohin
- [0017](docs/adr/0017-die-kaskade.md) — die Kaskade: nur die Rolle gewährt, alle anderen verengen
- [0018](docs/adr/0018-der-kaefig.md) — der Käfig: gewerk entscheidet, der Harness setzt durch
- [0019](docs/adr/0019-reconcile-saugt-in-eine-richtung-auf.md) — `reconcile` saugt in genau eine Richtung auf
- [0020](docs/adr/0020-migrate-schritte-als-daten-dokumente-statt-strukturen.md) — `migrate`: Schritte als Daten, Dokumente statt Strukturen
- [0021](docs/adr/0021-eine-vorhandene-datei-wird-aufgenommen-nicht-ueberschrieben.md) — eine vorhandene Datei wird aufgenommen, nicht überschrieben
- [0022](docs/adr/0022-fremdfelder-ziehen-um-das-schema-bleibt.md) — Fremdfelder ziehen um, das Schema bleibt
- [0023](docs/adr/0023-der-dateiname-traegt-die-kennung.md) — der Dateiname trägt die Kennung, und ein Kommando stellt das her
- [0024](docs/adr/0024-judge-ein-lauf-im-gate.md) — judge: ein Lauf im Gate
- [0034](docs/adr/0034-design-system-workflow.md) — verbindlicher Workflow und Paritätsnachweis für das Design System

## Offen

**Aus §4.9 nicht gebaut:** das Gate auf disjunkte Scopes, das dort als
billigere Alternative zu Worktrees genannt wird. Begründet in
[ADR 0013](docs/adr/0013-worktrees-trennen-code-vom-zustand.md).

**Der Kreis ist durchgelaufen** — mit einem lokalen Modell über Ollama. Der
Agent schrieb sein Artefakt, rief selbst `gewerk task move` auf, das Gate
prüfte und ließ durch. Drei Fehler kamen dabei ans Licht, die kein Test
gefunden hätte; sie stehen als Nachträge in
[ADR 0008](docs/adr/0008-runner-als-prozess.md), zusammen mit einer Tabelle,
welche lokalen Modelle den Kreis tatsächlich schaffen.
