# ADR 0010 — Aggregatabfragen statt Process Mining

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §1, §8 (M4)

## Kontext

§8 setzt für M4 an: „OCEL-Export, `gewerk cost`. Erfolg = pm4py öffnet den
Export, Kosten pro Rolle und Spalte sind abfragbar."

Der Auftraggeber möchte pm4py nicht nutzen und hat erwogen, ein eigenes
Process-Mining-Werkzeug zu schreiben.

## Entscheidung

**Weder noch — jedenfalls nicht als Process Mining.**

Process Mining im Fachsinn ist Prozessentdeckung (Inductive Miner, Heuristics
Miner) und Konformitätsprüfung (Token-Replay, Alignments). Das ist ein
Forschungsfeld. Ein halb richtiger Discovery-Algorithmus liefert plausible
falsche Modelle — die schlimmste Fehlerart für ein Projekt, das laut §1 von
Nachvollziehbarkeit handelt. Und es wäre ein drittes Ding, das gewerk laut §1
nicht sein soll:

> Das ist keine Workflow-Engine (kein LangGraph) und kein Issue-Tracker (kein
> Jira). Es ist eine schmale Zustandsmaschine mit scharfen Gates plus ein
> deterministischer Kontext-Renderer.

Was tatsächlich gebraucht wird, sind **Aggregatabfragen über das Log**. Das ist
kein Process Mining, das sind fünf Fragen:

| Frage | Quelle |
|---|---|
| Wo bleiben Aufgaben liegen? | Verweildauer je Spalte aus `task_moved` |
| Wie viel Nacharbeit? | Rückwärtskanten |
| Welches Gate lehnt am häufigsten ab? | `gate_evaluated` mit `pass: false` |
| Was kostet welche Rolle in welcher Spalte? | `llm_request` über `charged_to` |
| Wie oft wird am Prozess vorbeigearbeitet? | `drift_detected` — §6 nennt die Kennzahl selbst |

`gewerk stats` beantwortet sie. Die Auswertung ist eine reine Funktion über den
Ereignissen; für sie gilt dasselbe wie für den Renderer.

## Zwei Punkte, an denen es hätte falsch werden können

**Die Spalte zum Zeitpunkt des Aufrufs.** Nutzungsereignisse werden erst
*nach* einem Lauf geschrieben, und der Agent hat die Aufgabe da womöglich
längst weiterbewegt. Die naive Zuordnung nach dem Zustand zum Schreibzeitpunkt
schrieb den Verbrauch der falschen Spalte zu — in der Erprobung landete die
Arbeit aus `doing` unter `review`. Zugeordnet wird deshalb über den
auslösenden Lauf, der seinen Ausgangszustand kennt. §4.4 hat dafür
vorgesorgt:

> Die Board-Spalte ist kein Objekt, sondern ein zeitveränderliches Attribut
> von `task`. Nur so ist „welche Spalte war beim Request aktiv" auswertbar.

**Die Aufteilungsregel bei Divergenz.** §4.5 verlangt, Divergenz nicht beim
Schreiben aufzulösen: „Alle Relationen eintragen, Aufteilungsregel erst im
Analyseschritt." Hier ist der Analyseschritt. Die gewählte Regel — voller
Betrag an jede berührte Rolle-und-Spalte — steht deshalb **in der Ausgabe**,
zusammen mit der Zahl der betroffenen Aufrufe. Aufzuteilen hieße, eine
Genauigkeit zu erfinden, die die Daten nicht hergeben; sie stillschweigend zu
wählen wäre schlimmer als beides.

## Offen: der OCEL-Export

Nicht gebaut. Der Auftraggeber hat ihn aus dem Vorschlag herausgenommen, ohne
ihn abzulehnen — die Entscheidung steht noch aus.

Dafür spricht: OCEL 2.0 ist ein Standard, der Export hält die Tür zu jedem
konformen Werkzeug offen, und §4.4 hat das Log bereits danach modelliert.
Dagegen: ohne ein Werkzeug, das ihn liest, ist er totes Gewicht.

Falls er kommt, sollte das Abnahmekriterium aus §8 mitgeändert werden — von
„pm4py öffnet den Export" zu „ein konformer OCEL-2.0-Leser öffnet ihn",
geprüft gegen die Spezifikation statt gegen ein bestimmtes Werkzeug. Der Wert
liegt im Standard, nicht in pm4py.
