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

## Was nicht überprüft werden konnte

Auf dieser Maschine hat Pi für keinen Anbieter Zugangsdaten
(`pi auth check` meldet `credentials_not_configured`). Ein Lauf mit einem
echten Modell fand deshalb nicht statt. Geprüft sind: der Parser gegen einen
aufgezeichneten Strom, das Runner-Protokoll gegen Skript-Runner, und der
vollständige Kreis von `ready` nach `review` mit einem Runner, der tut, was
ein Agent täte. Ungeprüft bleibt allein, ob `pi.sh` die Flags richtig setzt.

## Konsequenzen

- Der Kern bleibt anbieterfrei; `internal/runner/runner.go` nennt Pi nicht.
- Die Zeitbegrenzung tötet die **Prozessgruppe**, nicht nur die Shell. Ohne
  das überlebten Kindprozesse ihre Frist und hielten die Ausgabekanäle offen —
  die Begrenzung wäre eine Zusage ohne Deckung gewesen, und ausgerechnet die
  ist die, an der ein hängender Lauf sonst das Board blockiert.
