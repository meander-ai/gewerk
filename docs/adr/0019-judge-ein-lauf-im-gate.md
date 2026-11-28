# ADR 0019 — judge: ein Lauf im Gate

- Status: akzeptiert
- Datum: 2026-11-28
- Betrifft: HANDOVER.md §4.3, §4.8, §9 (Kostenbudget für judge)
- Folgt aus: [ADR 0004](0004-cmd-gate-exitcode.md), [ADR 0012](0012-fanout-und-quorum.md), [ADR 0016](0016-advance-das-gate-entscheidet-wohin.md), [ADR 0018](0018-der-kaefig.md)

## Kontext

§4.3 nennt vier Gate-Typen, darunter

> `judge(role, promptFile)` — Urteil, zwingend von einer **anderen** Rolle als
> der ausführenden

§4.8 sagt dagegen: kein Orchestrator, ein Mensch löst Läufe aus. Ein Gate, das
ein Modell urteilen lässt, ist ein Lauf, den kein Mensch angestoßen hat.

Die asynchrone Lesart — der Richter ist ein Fanout mit einer Rolle, ein
Mensch startet ihn, ein Quorum-Gate liest sein Ergebnis — gibt es seit
ADR 0012 schon. Sie hält §4.8 wörtlich, lässt die Aufgabe aber in der Spalte
liegen, bis jemand den Richter startet.

Entschieden hat der Projektinhaber: **synchron im Gate.**

## Entscheidung

### 1. Der Lauf steht in der Config, nicht im Ermessen

```json
{"from": "doing", "to": "review", "gates": [
  {"type": "judge", "role": "richter",
   "accept": "URTEIL: BESTANDEN", "reject": "URTEIL: ABGELEHNT",
   "budget": 0.50}
]}
```

Läuft ein Übergang über diese Kante, startet das Gate einen Lauf der Rolle
`richter`: gerenderter Kontext, eigener Runner, eigener Käfig, Nutzung im Log.
Das ist die eine Stelle, an der §4.8 nachgibt, und nur so weit: kein Agent
wählt den Lauf, keiner kann ihn auslassen, und er beginnt nur, wo die Config
es sagt. Ein Orchestrator entscheidet, *was* als Nächstes geschieht; hier ist
es festgelegt, bevor der erste Lauf beginnt.

Der Richterlauf steht wie jeder andere im Log: `run_started` mit
`kind: judge` und `gate`, seine `llm_request`-Ereignisse mit `charged_to` auf
die Aufgabe, `run_finished`.

### 2. Eine andere Rolle — zweimal geprüft

- **In der Config:** die urteilende Rolle darf nicht in der Ausgangsspalte
  arbeiten (`assign`, Gewerk, Fanout — `RoleActsIn`), und sie darf weder
  `task.move` noch `task.advance` führen. Ein Richter übergibt nicht.
- **Zur Laufzeit:** ist der Akteur des Übergangs die Rolle des Richters,
  ist das Gate defekt. Das ist zugleich die Sperre gegen Rekursion: ein
  Richter, der aus seinem Lauf heraus übergäbe, käme genau dort an.

Der Adapter erfährt über `GEWERK_KIND=judge`, dass er nur urteilt; `pi.sh`
gibt dann eine eigene Anweisung, ohne Schritt „übergib". Die Urteilsworte
kommen als `GEWERK_JUDGE_ACCEPT` und `GEWERK_JUDGE_REJECT` mit — geraten
trifft ein Modell sie nicht.

### 3. Je Lauf eine Urteilsdatei

`.gewerk/tasks/<id>/judge.<gate>.<lauf>.md`. Die Engine vergibt die
Laufkennung *vor* dem Lauf, kennt also den Pfad und liest genau diese Datei.
Ein Urteil aus einem früheren Lauf zählt nie — Invariante 6 gilt wörtlich,
und der Verlauf aller Urteile bleibt liegen.

Der Käfig lässt den Richter genau diese Datei schreiben (die Ausnahme für
die eigene Ergebnisdatei aus ADR 0018), sonst nach seinen Scopes nichts.
Was er von der Arbeit sieht, bringt der Layer `taskArtifacts`: die
Ergebnisdatei des ausführenden Laufs, ohne dass dafür ein Scope über
`.gewerk/tasks/**` nötig wäre.

### 4. Drei Ausgänge, und die Grenze dazwischen

`advance` liest eine Ablehnung als „diese Kante ist zu, nimm die nächste"
(ADR 0016). Deshalb ist hier besonders scharf getrennt:

| Ausgang | wann | Folge |
|---|---|---|
| bestanden | die Urteilsdatei enthält `accept` und nicht `reject` | Übergang |
| abgelehnt | sie enthält `reject` | `GATE_FAILED`; bei `advance` nächste Kante |
| defekt | kein Lauf-Starter, Runner gescheitert, keine oder unlesbare Datei, Budget nicht berechenbar | `GATE_BROKEN`, Aufgabe bleibt |
| Budget erschöpft | die bisherigen Richterläufe haben `budget` erreicht | `BUDGET_EXHAUSTED`, Aufgabe bleibt |

Steht beides in der Datei, gilt die Ablehnung — wie beim Quorum schlägt der
Einwand die Zustimmung. `accept` und `reject` dürfen einander nicht
enthalten; sonst wäre „NICHT BESTANDEN" auch ein „BESTANDEN".

Ein kaputter oder ein zahlungsunfähiger Richter lenkt eine Aufgabe also nie
still auf eine andere Kante.

### 5. Das Budget (§9)

§9 fragt, ob judge-Gates ein eigenes Kostenbudget brauchen, „damit ein
teurer Reviewer nicht unbemerkt das Task-Budget sprengt". Ja:

- **Je Aufgabe und Gate, kumulativ** über alle Richterläufe dieses Gates.
- **Geprüft vor jedem Lauf**, berechnet aus den `llm_request`-Ereignissen
  dieser Läufe nach der Preistabelle zum Zeitpunkt der Prüfung. Das Log
  speichert keinen Betrag; Token sind Fakten, Geld ist abgeleitet (§4.5).
  Gerechnet wird mit derselben Funktion wie in `gewerk stats`.
- **Fehlt ein Satz, ist das Budget nicht prüfbar** — ein Defekt. Unbekannt
  ist nicht null.
- **Es hält keinen laufenden Richter an.** Es verhindert den nächsten.

## Was offen bleibt

- **Ein hart beendeter ausführender Lauf beendet den Richter nicht.** Jeder
  Runner läuft in seiner eigenen Prozessgruppe, damit sein Timeout den
  ganzen Baum trifft. Der Richter startet aus dem Lauf des Ausführenden
  heraus, also in einer eigenen Gruppe. Wird der äußere Lauf mit SIGKILL
  beendet, stirbt das `gewerk`, das den Richter überwacht — der Richter läuft
  bis zu seinem natürlichen Ende weiter, ohne Timeout.
- **Gates prüfen an der Wurzel, der Richter nicht.** ADR 0013 lässt Gates an
  der Wurzel laufen. Der Richter bekommt dagegen den Arbeitsbereich des
  Akteurs (`GEWERK_WORKSPACE`), denn unter Isolation läge an der Wurzel der
  alte Stand. Für `cmd`-Gates unter Isolation gilt das noch nicht.
- **Ein Richter mit eigener Isolation** bekäme seinen eigenen Worktree statt
  des Stands, über den er urteilt. Richterrollen sollten keine `isolation`
  tragen.

## Geprüft

- `internal/config`: Rolle fehlt, Urteilsworte fehlen oder enthalten
  einander, Richter arbeitet selbst in der Spalte, Richter darf übergeben,
  unbekannte Rolle.
- `internal/cli/judge_test.go` mit einem Probe-Runner: Zustimmung,
  Ablehnung mit Begründung, drei Defekte (kein Urteil, unlesbares Urteil,
  Runner-Absturz), ein altes Urteil zählt nicht, Budget hält den dritten
  Lauf auf (ohne ihn zu starten), Budget ohne Preissatz ist unprüfbar.
- `TestLiveKreis` mit Sonnet 5.5, Entwickler und Richter: der Richter
  urteilte „URTEIL: BESTANDEN" mit Begründung, in seiner eigenen Datei; der
  Käfig verweigerte ihm die Shell, er urteilte durch Lesen.
