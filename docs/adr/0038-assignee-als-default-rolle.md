# ADR 0038 — Assignee: Der Agent steht im Frontmatter, nicht das Modell

- Status: experimentell (Feature-Branch `vibe/assignee-field`)
- Datum: 2027-01-02
- Betrifft: HANDOVER.md §4.6 (Rollen, Gewerke, Berechtigungen), §4.8 (Kein Orchestrator), [ADR 0017](0017-die-kaskade.md), [ADR 0026](0026-werte-ueberschreiben.md), [ADR 0007](0007-assign-haengt-an-der-ausgehenden-kante.md)

## Kontext

Die Rollen tragen seit [ADR 0026](0026-werte-ueberschreiben.md) ihre Modelle
(Junior/Senior-Paare etwa `mistral/mistral-5-nano` und
`mistral/mistral-large-4`). Wer eine Aufgabe einem Agenten zuweisen will, hat
dafür bisher zwei Wege: die Rolle bei jedem Aufruf explizit nennen
(`gewerk run 104 dev-junior`) oder ein `model` ins Frontmatter der Aufgabe
schreiben — die stärkste Ebene der Kaskade.

Beides ist unbefriedigend. Die explizite Nennung bei jedem Aufruf ist
wiederholbar und vergesslich; das `model`-Feld koppelt die Aufgabe direkt an
einen Modellnamen. Damit stünde in hunderten Task-Dateien, welches Modell
draufläuft — und jeder Modellwechsel wäre eine Massenänderung an Aufgaben
statt einer Änderung an der Rolle. Die Abstraktion soll umgekehrt laufen:
Aufgaben nennen Agenten, Agenten tragen Modelle.

## Entscheidung

Ein neues Systemfeld `assignee` im Frontmatter der Aufgabe nennt die Rolle,
die die Aufgabe standardmäßig bearbeitet. Es wirkt als **Default**: Eine
explizit über die CLI genannte Rolle geht immer vor.

- `gewerk run 104` läuft mit dem assignee der Aufgabe; `gewerk run 104
  dev-senior` überschreibt ihn. Fehlt beides, scheitert der Aufruf mit einem
  Handlungs-Hinweis, bevor irgendetwas ausgeführt wird.
- `gewerk next` ohne Rolle gibt die älteste Aufgabe mit wirkendem assignee
  samt Kontext — ein Mensch-Werkzeug. Agenten nennen ihre Rolle explizit
  (GEWERK_ROLE/--actor); ein nackiges `next` wird für sie abgewiesen, damit
  die Auswahl ihre eigene bleibt und kein Agent Kontexte fremder Rollen
  ziehen kann.
- `context` und `kb suggest` lösen ohne Rollenangabe ebenfalls über den
  assignee auf.
- Die Sprint-Schleife (`WorkingRole`) bevorzugt den assignee und fällt ohne
  brauchbaren auf die bisherige Auswahl zurück.

Geprüft wird der Wert bei der Verwendung (die Task-Datei kennt die Config
nicht): Eine undefinierte Rolle meldet `run` laut, `next` und die Schleife
fallen robust zurück, und `gewerk problems` führt die Aufgabe als
`assignee_unknown`. `task edit --assignee <rolle>` validiert gegen die
definierten Rollen, nimmt mit leerem Wert den assignee wieder heraus, und
`task show` weist ihn aus.

Die Argument-Slots der CLI wurden dafür erweitert: Optionale Argumente
können positionsfähig sein (`Slots()`), ohne dass die explizite Form —
positionell wie als Flag — ihre Gestalt verliert.

## Konsequenzen

- Modellnamen erscheinen nicht mehr in Task-Dateien; ein Modellwechsel ist
  eine Änderung an der Rolle, nicht an den Aufgaben.
- **Rollout:** Ältere Binaries lehnen das unbekannte Feld auf den
  Task-Ladepfaden ab (`NO_SUCH_TASK`). `assignee` darf erst in echte
  Aufgaben, nachdem ein Binary mit diesem Feld installiert ist.
- Der assignee ist ein Default, keine Zuweisung im Sinn von `assign` an der
  Kante ([ADR 0007](0007-assign-haengt-an-der-ausgehenden-kante.md)): Er
  schränkt nicht ein, wer eine Aufgabe übernehmen darf.

## Was bewusst offen bleibt

- Die Zusammenführung mit `assign` an Kanten ist mit
  [ADR 0039](0039-uebergang-mit-assign-uebergibt-den-assignee.md) entschieden:
  Eine Kante mit `assign` schreibt ihre Rolle beim Übergang als assignee.
- Eine Anzeige des assignee in der Board-UI bleibt offen; das Formularfeld im
  Aufgaben-Editor der UI sowie `task show` und `task edit --assignee` decken
  den Komfort auf UI und CLI ab.
