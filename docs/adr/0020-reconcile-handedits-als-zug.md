# ADR 0020 — reconcile: ein Handedit ist ein Zug, der durch die Gates muss

- Status: akzeptiert
- Datum: 2026-11-28
- Betrifft: HANDOVER.md §2 (Invariante 2 und 3), §6
- Folgt aus: [ADR 0004](0004-cmd-gate-exitcode.md), [ADR 0019](0019-judge-ein-lauf-im-gate.md)

## Kontext

§6:

> Handedits werden nicht bekämpft, sondern aufgesogen: `gewerk reconcile`
> erkennt eine Abweichung zwischen Frontmatter-Cache und Log-Projektion und
> schreibt einen Event mit `actor: human, source: manual_edit`.

Offen bleibt, was „aufgesogen" heißt, wenn jemand `state: ready` von Hand auf
`state: review` setzt. Drei Lesarten:

1. **Unbedingt übernehmen** — der Mensch hat entschieden, das Log folgt. Am
   wörtlichsten, aber jede Hand am Frontmatter umginge Gates, `schema` und
   `judge`. Die Gates sind das Produkt (§2); ein Weg an ihnen vorbei, der
   nur einen Texteditor braucht, nähme sie zurück.
2. **Nur festhalten** — das Log gilt, das Frontmatter wird zurückgesetzt.
   Sicher, aber das ist bekämpfen, nicht aufsaugen.
3. **Als Zug versuchen** — der Handedit ist die Absicht eines Menschen, die
   Aufgabe zu bewegen, und wird geprüft wie jede andere.

Entschieden hat der Projektinhaber: **die dritte.**

## Entscheidung

`gewerk reconcile` vergleicht jede Aufgabendatei mit dem Log.

| Fall | ohne `--write` | mit `--write` |
|---|---|---|
| Frontmatter = Log | nichts | nichts |
| offene Kante, Gates bestehen | „würde ziehen", mit den Gates | `task_moved` mit `source: manual_edit`, actor human |
| keine Kante, unbekannte Spalte, Gate lehnt ab oder ist defekt | „würde zurücksetzen" mit Grund | Frontmatter folgt wieder dem Log |
| Datei ohne Eintrag im Log | „würde anlegen" | `task_created` in der Startspalte, `source: manual_edit`; weicht die Datei davon ab, folgt der Abgleich |

- **Derselbe Weg wie `task move`:** `prepare`, `tryGates`, `commit` — nur die
  Herkunft am Ereignis ist eine andere. Es gibt keinen zweiten Schreibpfad
  ins Log (Invariante 3).
- **Jede Abweichung steht im Log,** ob aufgesogen oder zurückgesetzt, als
  `drift_detected` mit `source: manual_edit`. Ihre Häufigkeit ist die
  Kennzahl aus §6; `gewerk stats` zählt sie unter „Am Prozess vorbei".
- **Ohne `--write` wird nur berichtet.** Ein Gate kann kosten — ein
  `judge`-Gate startet einen Richterlauf —, und die Vorschau nennt das, bevor
  es geschieht.
- **Nicht agentensichtbar.** Ein Agent, der seine eigenen Frontmatter-Edits
  aufsaugen ließe, umginge die CLI über einen Umweg durch sie.

## §6, Punkt 2

„Pi-Hook auf write/edit gegen `.gewerk/events/**` und Systemfelder, mit
Meldung ‚nutze `gewerk task move`'". Der Käfig (ADR 0018) sperrt diese Pfade
schon, weil sie in keinem Scope liegen. Die Ablehnung eines schreibenden
Werkzeugs unter `.gewerk/` nennt jetzt zusätzlich den richtigen Weg:
`gewerk task advance <id>`.

## Was offen bleibt

- **Punkt 3 aus §6, `pre-commit` als Netz darunter:** `gewerk reconcile
  --check` endet bei einer Abweichung mit `DRIFT`. Der Hook selbst gehört
  dem Nutzer, nicht `init` — er ist eine Zeile:

  ```sh
  # .git/hooks/pre-commit
  exec gewerk reconcile --check
  ```
- **Prosa-Edits** sind kein Thema für reconcile: Prosa gehört der Datei.
