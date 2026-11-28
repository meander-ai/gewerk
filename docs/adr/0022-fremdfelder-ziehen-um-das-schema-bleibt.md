# ADR 0022 — Fremdfelder ziehen um, das Schema bleibt

- Status: akzeptiert
- Datum: 2026-11-28
- Betrifft: HANDOVER.md §2 (Invariante 1), §8
- Folgt aus: [ADR 0020](0020-migrate-schritte-als-daten-dokumente-statt-strukturen.md), [ADR 0021](0021-eine-vorhandene-datei-wird-aufgenommen-nicht-ueberschrieben.md)

## Kontext

Eine Karte aus einem anderen Werkzeug trägt ihre Felder dort, wo sie sie
gewohnt ist: auf der obersten Ebene des Frontmatters.

```yaml
id: "210"
state: review
prioritaet: hoch        # gehört dem alten Board
labels: [backend]       # gehört dem alten Board
```

`task.Load` lehnt das ab, und zwar richtig: §2, Invariante 1 sagt, dass das
Framework das Schema besitzt und Nutzerdaten unter `meta:` leben. Die Folge war
aber, dass **keines** der drei vorhandenen Kommandos weiterkam. `migrate`
meldete `MIGRATION_BLOCKED`, `task adopt` eine Datei, die nicht lädt,
`reconcile` einen Befund — alle drei mit derselben Ursache und keines mit einem
Ausweg. Für ein Projekt, das 104 solcher Karten mitbringt, war das die Wand
hinter ADR 0021.

## Entscheidung

Ein Kommando `task import`: es legt Felder, die das Framework nicht kennt,
unter `meta:`. Trocken, bis `--write` kommt.

### Es beseitigt einen Grund, es übersetzt kein Format

Was `import` **nicht** tut: Felder umbenennen, Werte abbilden, Spalten
übersetzen, Dateien umbenennen oder verschieben, Karten anlegen. Es verschiebt
Felder, die dem Nutzer gehören, an den Platz, an dem sie ihm gehören dürfen.
Mehr wäre eine Abbildung zwischen zwei Prozessmodellen, und die kann kein
Framework erraten — wer `prioritaet: hoch` in eine Spalte übersetzt haben will,
schreibt ein Skript oder ein Gate.

Daraus folgt die Reihenfolge, in der ein fremdes Board hereinkommt. Jedes
Kommando beseitigt genau einen Grund:

| Schritt | Beseitigt |
|---|---|
| `task import --write` | Felder, die das Schema nicht kennt (dieses ADR) |
| `migrate --write` | eine fehlende Schemaversion (ADR 0020) |
| `task adopt --write` | den fehlenden Eintrag im Log (ADR 0021) |
| `reconcile` | sagt, dass nichts mehr aussteht (ADR 0019) |

Vier Kommandos für einen Import sind mehr als eines. Sie sind aber auch vier
verschiedene Fragen, und jede hat eine eigene Antwort, die man einzeln ansehen
und einzeln zurücknehmen kann (`git diff`). Ein `gewerk import --alles` hätte
die vier Entscheidungen zu einer gemacht und die Nachvollziehbarkeit genau dort
gekostet, wo das Projekt sie verspricht.

### Es gibt kein Ziel außerhalb des Verzeichnisses

`import` arbeitet an den Dateien, die im `tasks`-Verzeichnis liegen, und nicht
von einem Quellverzeichnis in das Repo. Wer seine Karten hereinkopiert, hat
genau einen Handgriff, den `git status` zeigt; ein Kommando mit Quelle und Ziel
hätte Dateinamen, Kennungen und Kollisionen mitentscheiden müssen, und keine
dieser Entscheidungen gehört ihm.

### Verschoben wird der Wortlaut

Gearbeitet wird auf `task.Front` (ADR 0019): Zeilenumbrüche, Listen,
verschachtelte Zuordnungen und Kommentare bleiben erhalten, nur um die
Einrückung des Zielblocks versetzt. Ein Kommentar unmittelbar über einem Feld
zieht mit — er steht über dem, was er erklärt, und bliebe sonst über etwas
anderem stehen.

Die Einrückung kommt aus dem vorhandenen `meta:`-Block und ist nicht fest zwei
Leerzeichen. YAML verlangt, dass alle Felder einer Zuordnung gleich weit
eingerückt sind; wer seinen Block mit vier geschrieben hat, bekäme von einer
festen Zwei eine Datei, die nicht mehr lädt — genau der Fehler, den dieses
Kommando beseitigen soll. Gibt es den Block noch nicht, wird er mit zwei
Leerzeichen angelegt, an seinem Platz nach `Canonical`.

### Die Liste der Systemfelder hat eine Quelle

`task.Canonical` ist ab jetzt beides: die Reihenfolge der Systemfelder **und**
die Liste der Felder, die das Framework besitzt. Vorher stand die Liste zweimal
da — einmal in `UnmarshalYAML`, einmal als Reihenfolge. Zwei Listen hätten
irgendwann ein Feld ergeben, das die Prüfung ablehnt und der Importeur für ein
Systemfeld hält, oder umgekehrt eines, das unter `meta:` geschoben wird,
obwohl der Vertrag es selbst führt.

### Drei Fälle werden abgelehnt, einer übergangen

Abgelehnt, mit `!` im Bericht:

- **`meta:` führt den Namen schon.** Welcher der beiden Werte gilt, kann nur
  der Autor sagen. Dann bleibt die ganze Datei stehen.
- **`meta:` trägt einen Wert statt einer Zuordnung** (`meta: hallo`). Dort
  kann nichts einziehen.
- **Die Datei lädt auch nach dem Umzug nicht**, etwa weil `id` fehlt. Dann ist
  es kein Fremdfeld mehr, sondern ein Schaden in der Datei, und sie bleibt
  unberührt: ein halber Umzug verdeckte den Grund.

Übergangen, aber genannt: eine Datei **ohne Frontmatter**. Sie ist keine Karte,
und was dort fehlt, kann kein Kommando erraten. Sie hält den Exitcode
ausdrücklich **nicht** oben — sonst bliebe ein Projekt mit einer Notizdatei im
`tasks`-Verzeichnis für immer rot, obwohl die Arbeit getan ist. `reconcile`
nennt sie, und dort gehört sie hin.

### Trocken ist der Standard, aber dies ist kein Gate

Wie `task adopt` (ADR 0021): der trockene Lauf antwortet mit dem Bericht und
Exitcode 0, auch wenn eine Datei darin nicht durchkommt — eine einzelne Karte
darf den Plan für die anderen hundert nicht verdecken. Mit `--write` hält eine
abgelehnte Datei den Exitcode oben, und die Meldung nennt beides: was umgezogen
ist und was nicht.

### Nur Menschen

`agentVisible: false`. Welche Felder dem Nutzer gehören, entscheidet der
Nutzer. Und wie `migrate` läuft es ohne geladenes Projekt (`NeedsProject:
false`) — eine Karte mit Feldern auf oberster Ebene lädt nicht, und dieses
Kommando ist genau das, was man dann aufruft.

## Konsequenzen

- Ein fremdes Board kommt in vier Schritten herein, und jeder Schritt ist für
  sich ansehbar. Ein Test geht den Weg vollständig, bis zum ersten
  `task advance` danach.
- Invariante 1 wird nicht aufgeweicht, sondern durchgesetzt: nach dem Umzug
  lehnt `Load` nichts mehr ab, weil nichts mehr daneben steht.
- Was `import` nicht löst: **der Dateiname.** `task adopt` verlangt
  `<kennung>-<slug>.md`, weil die Zustandsmaschine die Datei über den Namen
  sucht (ADR 0021). Karten aus einem fremden Board heißen anders.

  **Nachtrag vom selben Tag:** hier stand, das Umbenennen sei ein `git mv` und
  ein Kommando dafür wäre vorgebaut. Das war falsch gewichtet — für ein Board
  mit 104 Karten sind es 104 Handgriffe nach genau der Regel, die das
  Framework selbst kennt. Es gibt dafür jetzt `task rename`
  ([ADR 0023](0023-der-dateiname-traegt-die-kennung.md)), und zwar als eigenes
  Kommando und nicht als Flag an `import`: eine Datei zu verschieben ist eine
  andere Art von Änderung, als ein Feld in ihr zu verschieben.
- Wer Felder *umbenennen* will (`prioritaet` → `meta.priority`), tut das nach
  dem Umzug in seiner eigenen Datei. `import` nimmt die Namen, wie sie sind.
