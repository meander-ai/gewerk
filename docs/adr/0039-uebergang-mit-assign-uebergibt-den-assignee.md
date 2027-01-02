# ADR 0039 — Übergang mit `assign` übergibt den assignee

- Status: experimentell (Feature-Branch `vibe/assignee-field`)
- Datum: 2027-01-02
- Betrifft: [ADR 0007](0007-assign-haengt-an-der-ausgehenden-kante.md), [ADR 0038](0038-assignee-als-default-rolle.md), HANDOVER.md §4.6, §9

## Kontext

[ADR 0038](0038-assignee-als-default-rolle.md) führte den `assignee` als
Default-Rolle der Aufgabe ein und ließ offen, ob er mit `assign` an
Übergangskanten ([ADR 0007](0007-assign-haengt-an-der-ausgehenden-kante.md))
zusammengeführt wird. Beide Mechanismen benennen eine Rolle, aber an
verschiedenen Orten: Die Kante vermerkte ihre Rolle bisher nur im Event-Log
(`assigned_to`), der assignee stand nur in der Datei — von Hand gesetzt oder
gar nicht. Wer den Workflow entlanggehen wollte, musste jede Übergabe
zusätzlich von Hand in die Aufgabe schreiben.

## Entscheidung

Nimmt eine Aufgabe eine Kante mit `assign: <rolle>`, schreibt der Übergang
diese Rolle als `assignee` ins Frontmatter — überschreibt einen vorhandenen
Wert. Das geschieht im `commit` der Engine, also auf dem gemeinsamen Weg von
`move`, `advance` und `reconcile`.

- Kanten **ohne** `assign` lassen einen vorhandenen assignee unangetastet.
- Der assignee bleibt ein **Default**, keine Zugriffsbeschränkung: Wer eine
  Aufgabe übernehmen darf, entscheiden weiter Scopes, Gewerke und die
  Judge-Regeln; eine explizit aufgerufene Rolle geht vor (ADR 0038).
- Die Judge-Trennung bleibt an den Kanten geprüft (`validateJudges`); die
  Übergabe ändert daran nichts.
- In Konfigurationen **ohne** Rollen wird `assign` nicht gegen definierte
  Rollen geprüft (Bestand). Eine solche Kante schreibt dann einen
  undefinierten assignee — `gewerk problems` führt die Aufgabe als
  `assignee_unknown`, statt dass die Zuweisung ins Leere still bliebe.

## Konsequenzen

- Der Dogfooding-Loop läuft ohne manuelles Zuweisen: `refiner` schiebt eine
  Aufgabe nach `design`, die Kante übergibt an `designer-senior`, und ein
  nackiges `gewerk next` findet die Aufgabe für genau diese Rolle.
- Frontmatter und Log bleiben konsistent im Sinne von Invariante 2: Das Log
  ist die Wahrheit (dort steht `assigned_to` schon heute), die Datei cachet
  ihn wie den `state`.
- Handgesetzte assignee überleben nur Kanten ohne `assign`; wer eine
  dauerhafte Default-Rolle will, die keine Kante überschreibt, trägt sie an
  einer Kante ohne `assign` ein oder setzt sie nach dem Übergang neu.

## Was bewusst offen bleibt

- Nichts mehr aus der Ursprungsfassung: Die Anzeige des assignee auf den
  Board-Karten ist nachgezogen (Chip auf der Karte in `board.html`; `board.show`
  reicht ihn wie den Titel aus der Datei nach).
