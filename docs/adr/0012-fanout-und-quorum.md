# ADR 0012 — Perspektiven sehen einander nicht

- Status: akzeptiert
- Datum: 2026-08-25
- Betrifft: HANDOVER.md §4.1, §4.3, §4.9, §8 (M5)

## Kontext

§4.9 beschreibt parallele Reviews und nennt dabei den Grund, warum das
Verfahren überhaupt etwas taugt:

> Jeder Reviewer bekommt seine Perspektive gerendert **ohne** die Befunde der
> anderen. Sonst Ankereffekte — drei Varianten desselben Arguments statt drei
> Perspektiven. Das ist der konkrete Qualitätsvorteil des orchestratorfreien
> Ansatzes.

Das ist keine Bequemlichkeit, sondern die Begründung des ganzen Aufbaus. Ein
Orchestrator, der die Befunde einsammelt und weiterreicht, kann es nicht
leisten; ein System, in dem jeder Lauf seinen Kontext deterministisch gerendert
bekommt, schon.

## Entscheidung

**Die Sperre läuft über `deny`, nicht über eine Scope-Verengung, und sie ist
nicht abschaltbar.**

§4.6 unterscheidet die beiden Mechanismen genau dafür:

| | `scope` | `deny` |
|---|---|---|
| Zweck | Relevanz, Kontextkuration | echte Sicherheitsgrenze |
| Änderbar durch | jede Ebene | nur zentral |
| Bei Konflikt | verengt | überstimmt alles |

Über den Scope gelöst wäre die Sperre aushebelbar: Wer seinen Scope weitstellt,
weil ihm Kontext fehlt — der wahrscheinlichste Grund, das überhaupt zu tun —,
holte sich die Nachbarbefunde versehentlich zurück. Genau davor warnt §4.6:

> Wenn beides derselbe Mechanismus ist, lockert jemand eine Regel wegen zu
> wenig Kontext und lockert dabei versehentlich eine echte Grenze.

Es gibt auch keinen Schalter. Eine Config-Option „Ankereffekte erlauben" wäre
eine Einladung, den Qualitätsvorteil wegzukonfigurieren, den §4.9 als den
tragenden benennt.

Der Test dazu ist bewusst hart gebaut: die Rolle bekommt `read: ["**"]` und
einen Layer, der *ausdrücklich alle* Befunde anfordert. Die Sperre muss
trotzdem greifen, und `context --explain` nennt den Grund („deny: fanout:
fremde Perspektive"), statt die Datei nur wegzulassen.

Das Muster deckt alle Aufgaben ab, nicht nur die bearbeitete: der Befund einer
*anderen* Aufgabe wäre derselbe Ankereffekt.

## Eine Spalte, keine drei

§4.9 ist ausdrücklich: „`review` ist eine Spalte mit Teilzuständen ('2 von 3'),
nicht drei Spalten." Umgesetzt heißt das:

- `fanout` steht an der Kante, nicht am Gate. Die Rollen darin handeln *in* der
  Ausgangsspalte.
- `next` überspringt eine Perspektive, die schon geliefert hat — die Aufgabe
  bleibt für die anderen offen.
- `task show`, `next` und `board show` zeigen „2 von 3" samt der offenen Namen.

Koordiniert wird über Datei-Existenz, wie §4.9 vorgibt: es wird nachgesehen,
nicht gesperrt und nicht abgestimmt.

## Was "all" bedeutet

`require: "all"` meint die Rollen, die **heute** im Fanout stehen. Die Config
ist der Vertrag, die Dateien auf der Platte sind ihr Niederschlag. Wird eine
Rolle aus dem Fanout entfernt, sinkt die Schwelle sofort.

Die Gegenvariante — „so viele, wie je einmal genannt waren" — hinge an einer
Vorgeschichte, die in der Config nicht sichtbar ist. Ein Gate, dessen Urteil
man der Config nicht ansieht, ist das Gegenteil dessen, wofür dieses Projekt
gebaut ist.

## Ablehnung schlägt Zahl

§4.1 zeigt beides nebeneinander: `require: "all"` und `blockOn: "any_reject"`.
Eine einzelne Ablehnung hält den Übergang auf, auch wenn die Schwelle erreicht
ist. Andernfalls ließe sich ein Einwand durch Mehrheit überstimmen — und eine
Perspektive, die überstimmt werden kann, ist keine.

Woran eine Ablehnung erkannt wird, sagt die Config (`reject`). Eine feste
Zeichenkette im Code wäre eine Sprachannahme über fremde Projekte.
