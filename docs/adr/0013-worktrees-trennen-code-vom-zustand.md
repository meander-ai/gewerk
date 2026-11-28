# ADR 0013 — Bei Isolation wandert der Code, nicht der Zustand

- Status: akzeptiert
- Datum: 2026-08-25
- Betrifft: HANDOVER.md §4.9, §2 (Invariante 2), §8 (M5)

## Kontext

§4.9 verlangt Isolation, sobald zwei Läufe schreiben, und nennt im selben
Absatz die Kosten:

> Worktrees kosten Plattenplatz, Setup-Zeit (Dependency-Install pro Worktree)
> und Debugging-Aufwand — nicht in den Kern legen, sondern als Eigenschaft der
> Ausführungsschicht.

Was der Absatz **nicht** sagt: welche Pfade dem Worktree folgen. Und daran
hängt alles. Ein Git-Worktree ist ein Auscheckstand desselben Repositorys —
also liegt dort auch ein `.gewerk/`, mitsamt Config und einem Stand des
Event-Logs von dem Commit, aus dem der Zweig abzweigt.

Liefe ein Lauf naiv in diesem Verzeichnis, schriebe die CLI in *dieses* Log.
Nach drei parallelen Läufen gäbe es vier Logs, die nichts voneinander wissen,
und Invariante 2 — „Das Event-Log ist die Wahrheit" — wäre nicht mehr haltbar.
Es gäbe keine Wahrheit mehr, sondern vier.

## Entscheidung

**Der Code wandert mit, der Zustand nicht.**

| | folgt dem Worktree | bleibt an der Wurzel |
|---|---|---|
| Quelldateien, die der Agent bearbeitet | ✓ | |
| Arbeitsverzeichnis des Runners | ✓ | |
| Event-Log (`.gewerk/events/`) | | ✓ |
| Config (`.gewerk/config.json`) | | ✓ |
| Task-Dateien und Artefakte | | ✓ |
| Runner-Adapter (`.gewerk/runners/`) | | ✓ |
| Gates | | ✓ |

Durchgesetzt wird das durch drei Dinge:

- **`GEWERK_ROOT`** steht in der Umgebung jedes Laufs und zeigt auf das echte
  Projekt. `engine.FindRoot` wertet es aus, also landet jeder `gewerk`-Aufruf
  des Agenten am richtigen Log — auch wenn er in einem Worktree steht und dort
  ein `.gewerk/` vorfindet.
- **`GEWERK_ARTIFACT` ist absolut.** Relativ wäre er im Worktree mehrdeutig
  und zeigte auf das mitausgecheckte `.gewerk/`.
- **`${root}` in der Runner-Befehlszeile.** Ohne das liefe ein isolierter Lauf
  den Adapter aus dem Worktree, also den *eingecheckten* Stand. Wer sein
  Skript bearbeitet und nicht committet, bekäme still das alte Verhalten. Das
  ist beim ersten Versuch genau so passiert.

Der Test dazu prüft alle drei Richtungen: die Wurzel bleibt unverändert, der
Worktree ändert sich, und im Worktree entsteht kein zweites Log.

### Nachtrag 2026-11-28: wo ein Gate läuft

„Gates bleiben an der Wurzel" galt für ihre *Definition* und den Zustand,
den sie lesen. Ein `cmd`-Gate lief aber auch dort — `go test` an der
Wurzel prüfte unter Isolation den alten Stand, nicht die Arbeit im
Worktree. Jetzt trägt die Gate-Anfrage beides getrennt:

- `root` — Aufgaben, Artefakte, Log. Daraus lesen `artifact`, `schema`,
  `quorum`.
- `workspace` — der Code. Dort läuft `cmd`, und darüber urteilt ein Richter
  (ADR 0024). Übernommen aus `GEWERK_WORKSPACE` des übergebenden Laufs, aber
  nur, wenn es im Projekt liegt.

Daraus folgt dieselbe Falle wie bei den Runnern: ein Gate-Skript unter
`.gewerk/gates/` liegt an der Wurzel, im Worktree nur in der eingecheckten
Fassung — oder gar nicht. Deshalb gilt `${root}` auch in der Zeile eines
Gates, und `GEWERK_ROOT` und `GEWERK_WORKSPACE` stehen in seiner Umgebung:

```json
{"name": "tests", "run": "sh ${root}/.gewerk/gates/npm-test.sh"}
```

Wer `sh .gewerk/gates/npm-test.sh` schreibt, bekommt unter Isolation eine
Ablehnung mit Exitcode 127 — sichtbar, nicht still. Der Test dazu arbeitet
mit einem echten `git worktree`.

Router laufen dagegen an der Wurzel: sie entscheiden über den Weg einer
Aufgabe, nicht über ihren Code. Wer den Code braucht, findet ihn unter
`${workspace}`.

Für Gate-Skripte, die das stdin-JSON lesen: `workspace` heißt jetzt „wo
der Code liegt"; Artefakte und Aufgaben findet ein Skript unter `root`.

## Zurückführen bleibt Menschensache

§4.9 ist ausdrücklich: „Für v1: Merge zurück ist **nicht** Agentensache."
`gewerk run` legt den Worktree an und lässt ihn stehen; die Ausgabe nennt
Pfad und Zweig. Aufgeräumt wird nicht — ein Worktree, den jemand wegräumt,
bevor der Mensch hingesehen hat, hat seinen Zweck verfehlt.

Ein vorhandener Worktree wird wiederverwendet, nicht ersetzt: er trägt die
Arbeit früherer Läufe derselben Aufgabe.

## Standard ist keine Isolation

§4.9: „Default ist `readonly()`." Wer nicht schreibt, braucht keinen Worktree,
und die Kosten aus dem Zitat oben fallen sonst für jeden Lauf an. Isolation
ist deshalb eine Angabe an der Rolle, kein Automatismus.

`.worktrees/` trägt `init` in die `.gitignore` ein: es sind
Arbeitsverzeichnisse, keine Quelle.

## Was offen bleibt

§4.9 nennt eine Alternative, die zu „v1 bewusst dumm" besser passe: parallele
Dev-Läufe nur bei disjunkten Scopes erlauben und per Gate prüfen, dass sich
die `scope`-Pfade laufender Tasks nicht überschneiden. Das ist nicht gebaut.

Es wäre kein Ersatz für Worktrees, sondern eine billigere Antwort auf dieselbe
Frage — und beide zugleich anzubieten hieße, dem Nutzer eine Entscheidung
aufzuerlegen, die er ohne Erfahrung mit dem eigenen Board nicht treffen kann.
Wer die Kosten aus §4.9 scheut, lässt Isolation weg; das Gate lässt sich
nachrüsten, wenn sich zeigt, dass es gebraucht wird.
