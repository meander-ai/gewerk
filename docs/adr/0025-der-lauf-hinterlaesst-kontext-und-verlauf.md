# ADR 0025 — Der Lauf hinterlässt Kontext und Verlauf

- Status: akzeptiert
- Datum: 2026-11-28
- Betrifft: HANDOVER.md §4.7, §7, [ADR 0008](0008-runner-als-prozess.md)

## Kontext

Bisher legte ein Lauf den gerenderten Kontext als Temp-Datei außerhalb des
Projekts ab und räumte sie danach auf. Begründung: Rendern ist rein
(Invariante 4), also ist der Kontext jederzeit rekonstruierbar. Wer einen Lauf
nachträglich ansehen will, kann das aber nicht: Config und Aufgabe haben sich
inzwischen geändert, ein erneutes Rendern liefert einen anderen Text als den,
den der Agent bekam. Dasselbe gilt für das, was der Agent getan hat — der
Verlauf des Gesprächs ging mit dem Prozess verloren.

## Entscheidung

### 1. Der Kontext wird festgehalten

Jeder Lauf bekommt ein Verzeichnis `.gewerk/runs/<lauf>/`. Darin liegt bei
Markdown `prompt.md`, beim opt-in `context_format=messages` dagegen
`messages.json` — jeweils die Serialisierung genau so, wie sie an den Runner
ging (ADR 0033). Rendern bleibt rein; festgehalten wird trotzdem, weil „rein"
nur heißt, dass dieselben Eingaben denselben Text ergeben — die Eingaben von
damals gibt es nicht mehr.

### 2. Der Hash im Log ist der Beweis

`run_started` trägt `context_sha256` (nur bei nicht leerem Kontext) und
`run_dir`, relativ zum Projekt. Bei expliziter Formatwahl kommt
`context_format` hinzu; fehlt es, ist es ein Markdown-Lauf. Das Log bleibt die
Wahrheit (Invariante 2); die Datei daneben ist Beleg, und der Hash über genau
deren Bytes zeigt, ob sie noch die verwendete Serialisierung ist.

### 3. `runs/` liegt außerhalb von Git, und das Löschen ist der Schalter

Beim erstmaligen Anlegen von `.gewerk/runs/` schreibt gewerk dort eine
`.gitignore` mit `*`. Verläufe können groß sein und Geheimnisse enthalten;
Voreinstellung ist deshalb, sie nicht einzuchecken. Wer sie versionieren will,
löscht die Datei. Weil sie nur zusammen mit dem Verzeichnis angelegt wird,
legt der nächste Lauf sie nicht wieder an.

### 4. gewerk nennt dem Runner den Verlaufspfad

Der Runner erfährt `run_dir` und `transcript` im Request und als
`GEWERK_RUN_DIR` und `GEWERK_TRANSCRIPT`. Das weicht vom ursprünglichen
Entwurf ab, in dem der Runner seinen Verlauf selbst irgendwo ablegt und
gewerk ihn nachträglich einsammelt. Dann müsste gewerk jedes Ablageformat
jedes Runners kennen — genau das, was §7 mit „Runner als Prozess" vermeiden
will. So bleibt es beim Prozess: gewerk legt den Ort fest, der Runner
schreibt hinein (`transcript.jsonl`).

### 5. Das Verlaufsformat

Was in `transcript.jsonl` steht, legt das Paket `internal/transcript` fest;
diese Entscheidung betrifft nur den Ort und den Namen der Datei.

Abgelehnte Werkzeugaufrufe (Käfig) stehen bewusst nicht als `tool_denied`-
Eintrag im Verlauf, sondern kommen aus dem Event-Log. Das Log ist die Wahrheit
(Invariante 2); der Runner schreibt den Verlauf selbst und könnte eine
Ablehnung weglassen oder erfinden. Die Laufansicht zeigt deshalb die
Ablehnungen aus dem Log, nicht aus dem Verlauf.

## Folgen

- Die Kontextdatei verschwindet nicht mehr nach dem Lauf.
- Lauf-Kennungen werden Verzeichnisnamen und müssen daher Hex sein
  (`^[0-9a-f]{1,64}$`); `engine.RunDir` lehnt alles andere ab.
- Seit ADR 0033 ist jede Lauf-Kennung eindeutig: Das Event-Log wird auf eine
  vorhandene Kennung geprüft und das Verzeichnis atomar reserviert. Jede
  Wiederverwendung wird abgelehnt, damit sich weder Kontextartefakte noch
  History-Einträge verschiedener Läufe vermischen.
