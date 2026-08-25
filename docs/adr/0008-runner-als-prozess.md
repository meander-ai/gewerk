# ADR 0008 — Ein Runner ist ein Prozess, Pi-Wissen liegt an einer Stelle

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §4.3, §4.5, §7

## Kontext

§7 verlangt einen Pi-Adapter und im selben Abschnitt: "Runner-Adapter halten:
Claude Code und andere müssen später ohne Kernumbau anschließbar sein."

Beides zugleich geht nur, wenn der Kern nichts über Pi weiß.

## Entscheidung

Ein Runner ist ein **Prozess** — dieselbe Bauform, die §4.3 für Gates wählt,
und aus demselben Grund ("damit das Framework nichts über Sprachen, Frameworks
oder Modelle wissen muss"):

```
stdin:  { run, task, role, state, context, allowed_next, artifacts, commands }
stdout: { usage: [...], compactions: [...], note }
exit:   0 = gelaufen, != 0 = der Runner ist kaputt
```

Zusätzlich stehen `GEWERK_RUN`, `GEWERK_TASK`, `GEWERK_ROLE`, `GEWERK_STATE`,
`GEWERK_CONTEXT_FILE`, `GEWERK_ALLOWED_NEXT` und `GEWERK_ARTIFACT` in der
Umgebung — ein Shell-Adapter kommt so ohne JSON-Parsing aus.

**Ein Exitcode ungleich null ist hier kein Urteil**, anders als bei einem
`cmd`-Gate ([ADR 0004](0004-cmd-gate-exitcode.md)). Ein Runner entscheidet
nichts über die Aufgabe; das tun die Gates an dem Übergang, den der Agent
selbst über die CLI auslöst. §4.8 ist dabei ausdrücklich: es gibt keinen
Orchestrator, und `gewerk run` ist keiner — es startet und protokolliert.

## Wo Pi-Wissen liegt

An genau zwei Stellen, beide klar benannt:

| Ort | Inhalt |
|---|---|
| `internal/runner/pi.go` | Pis Ereignisstrom → Nutzungsbericht |
| `.gewerk/runners/pi.sh` | Aufruf von `pi`, Modell- und Werkzeugwahl |

Das Skript gehört dem Nutzer und wird von `init` nur angelegt, nie
überschrieben. Es ruft `gewerk usage --from pi` auf; deshalb gibt dieses
Kommando den *nackten* Bericht aus statt des Envelopes — ein Adapter soll
nichts auspacken müssen.

Ein Adapter für einen anderen Agenten ist eine weitere Datei und ein weiterer
Eintrag unter `runners`. Kein Kernumbau, wie §7 fordert.

## Was am echten Pi überprüft wurde

§7 beschreibt Pis Schnittstelle aus zweiter Hand. Nachgesehen wurde in der
installierten Fassung (`@earendil-works/pi-coding-agent` 0.84.3):

- `pi --print --mode json` liefert Ereignisse als JSON-Zeilen.
- `message_end` trägt die vollständige Assistant-Nachricht mit `provider`,
  `model` und **eigenem** `usage`. Das kumulative `usage` an `message_update`
  wird bewusst nicht genommen — es addiert sich über die Nachrichten auf.
- `compaction_start` / `compaction_end` gibt es; §4.5 verlangt dafür einen
  eigenen Ereignistyp.
- Pis `Usage` dokumentiert zwei Teilmengen, die §4.5 nur andeutet:
  `reasoning` ist ein Teil von `output`, nicht zusätzlich dazu, und
  `cacheWrite1h` ein Teil von `cacheWrite` mit anderem Satz. Sie werden
  getrennt geführt und nie addiert — sonst zählte man doppelt.
- Pi meldet auch **Kosten**. Sie werden verworfen. §4.5: "Token sind Fakten,
  Geld ist abgeleitet. Niemals nur einen Dollarbetrag speichern." Ein Test
  prüft, dass kein Betrag ins Log durchrutscht.

## Nachtrag: was der erste echte Lauf ergab

Am 2026-08-25 wurde der Adapter erstmals gegen ein echtes Modell gefahren
(Claude Haiku 4.5, OAuth über ein Pro/Max-Konto). Zwei Ergebnisse:

**Die Flags stimmen.** Pi hat alle fünf akzeptiert (`--print`, `--mode json`,
`--model`, `--thinking`, `--append-system-prompt`), den Kontext angehängt und
die Anfrage gestellt. Damit ist die letzte offene Stelle des Adapters geprüft.

**Ein Fehler, den nur ein echter Lauf zeigen konnte.** Die API lehnte mit 400
ab — das Konto hatte kein Guthaben für Drittanwendungen. Pi endete trotzdem
mit **Exitcode 0**: aus seiner Sicht lief alles, der Fehler steckte in der
Nachricht (`stopReason: "error"`, `errorMessage`).

gewerk verbuchte den Lauf daraufhin als gelungen, mit einem Aufruf und null
Token. Im Log war das nicht von einem Lauf zu unterscheiden, der stattfand
und nichts verbrauchte — die schlechteste Sorte Fehler.

In M3 war der Exitcode bereits durchgereicht worden, statt ihn mit `|| true`
zu verschlucken. Das reichte nicht: Pi meldet den Fehlschlag gar nicht über
den Exitcode.

Der Nutzungsbericht trägt deshalb jetzt ein Feld `errors`. Ein Runner kann
damit sagen: *ich lief, aber das Modell hat nicht geantwortet.* Das ist etwas
anderes als ein kaputter Runner, und die beiden Hinweise halten es
auseinander — beim einen ist der Adapter zu prüfen, beim anderen der Anbieter.

## Nachtrag: der vollständige Lauf, und zwei weitere Fehler

Am 2026-08-25 lief der Kreis erstmals ganz durch — mit einem lokalen Modell
über Ollama (`qwen3:14b`, GPU). Der Agent schrieb sein Artefakt, rief selbst
`gewerk task move` auf, das Artefakt-Gate prüfte und ließ durch:

```
-> write  .gewerk/tasks/1/umsetzung.md  "## Umsetzungsnotiz\n…"
-> bash   gewerk task move 1 review --actor dev
   => gate notiz  bestanden
   => 1  doing -> review
```

Der Weg dahin förderte zwei Fehler im ausgelieferten Adapter zutage, die
kein Test gefunden hätte:

**Der Kontext wurde zweimal gesendet.** Das Runner-Protokoll legt die
Lauf-Beschreibung als JSON auf stdin — und `pi` liest stdin und stellt es der
Nutzernachricht voran. Der gerenderte Kontext landete damit ein zweites Mal im
Prompt: einmal im stabilen Präfix, wo er hingehört, und einmal als JSON-Klumpen
im flüchtigen Teil. Das verdoppelt die Eingabetoken und zerschlägt genau den
Prompt-Cache, den §4.7 „den größten einzelnen Kostenhebel im System" nennt.
`pi.sh` schließt stdin jetzt mit `< /dev/null`; alles Nötige steht in den
GEWERK_*-Variablen.

**Der Agent erfuhr nicht, welche Abschnitte verlangt sind.** Die Umgebung
nannte den Dateinamen, nicht die Struktur. Das Modell schrieb die Datei mit
richtigem Inhalt, aber ohne Überschrift — und das Gate lehnte zu Recht ab. Der
Agent konnte die Bedingung nicht erfüllen, weil er sie nicht kannte. Es gibt
jetzt `GEWERK_ARTIFACT_SECTIONS`, und `pi.sh` nennt sie im Prompt.

Beides ist die Sorte Fehler, die nur ein echter Lauf zeigt: der erste hätte im
Betrieb still das Doppelte gekostet, der zweite hätte jeden Übergang blockiert.

## Zur Modellwahl

Der Kreis verlangt zwei mechanische Handlungen: eine Datei schreiben und ein
Kommando aufrufen. Erprobt wurde:

| Modell | Werkzeugaufrufe | Anweisung befolgt |
|---|---|---|
| `qwen2.5-coder:7b` | nein — gibt sie als Text aus | — |
| `llama3.1:8b` | ja | unzuverlässig, Überschrift falsch platziert |
| `qwen3:14b` | ja | ja |

`qwen2.5-coder` meldet in Ollama die Fähigkeit `tools`, gibt den Aufruf aber
als Fließtext aus (erkennbar daran, dass es Name und Beschreibung des
Werkzeugs zu einem Namen verklebt). Die gemeldete Fähigkeit sagt also nichts.

Ein Lauf gegen ein Modell der Anthropic-API steht weiterhin aus: dafür braucht
das Konto Guthaben für Drittanwendungen (claude.ai/settings/usage). Für die
Prüfung des Adapters ist das nicht mehr nötig.

## Konsequenzen

- Der Kern bleibt anbieterfrei; `internal/runner/runner.go` nennt Pi nicht.
- Die Zeitbegrenzung tötet die **Prozessgruppe**, nicht nur die Shell. Ohne
  das überlebten Kindprozesse ihre Frist und hielten die Ausgabekanäle offen —
  die Begrenzung wäre eine Zusage ohne Deckung gewesen, und ausgerechnet die
  ist die, an der ein hängender Lauf sonst das Board blockiert.
