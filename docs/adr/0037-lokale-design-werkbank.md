# ADR 0037 — Lokale Design-Werkbank mit Penpot und Storybook

- Status: akzeptiert
- Datum: 2027-01-02
- Betrifft: [ADR 0034](0034-design-system-workflow.md),
  `Makefile`, `penpot/README.md`, `storybook/README.md`,
  [Design-System-Coverage](../design-system/coverage.md)

## Kontext

Penpot lief bisher in der Cloud, Storybook lokal. Der design-first Workflow
aus ADR 0034 hat sich bewährt; ersetzt werden soll Storybook ausdrücklich
nicht. Gewünscht sind stattdessen beide Werkzeuge lokal und eine bessere,
nachvollziehbare Integration in gewerk.

ADR 0034 schloss Self-Hosting und einen zusätzlichen Betriebsstack noch aus.
Diese Entscheidung wird hiermit gezielt geändert. Die Verantwortlichkeiten
der Quellen und die Paritätsnachweise bleiben davon unberührt.

## Entscheidung

### 1. Zwei lokale Werkzeuge, unveränderte Verantwortlichkeiten

- **Penpot** bleibt Quelle für visuelles Design, Komponentenaufbau, Tokens
  und Prototyp-Flows.
- **Storybook** bleibt Katalog, Dokumentation und Verifikationswerkzeug.
- **Go-Templates und produktive CSS/Statics** bleiben Quelle der
  ausgelieferten Implementierung.
- **Die Coverage-Matrix** bleibt Nachweis für Abdeckung, Drift und offene
  Entscheidungen.

Penpot wird weder in das Go-Binary noch als zweite produktive Komponenten-
implementierung eingebettet. Storybook wird nicht durch Penpot ersetzt.

### 2. Eine gemeinsame, ausschließlich lokale Werkbank

Das Repo-Root bietet `make design-up`, `make design-status` und
`make design-down`. Penpot 2.19.6 läuft über die versionierte
`penpot/compose.yaml` auf `127.0.0.1:9001`; das vorhandene Storybook-Setup
läuft weiter auf `127.0.0.1:6006`. Ein bereits laufendes Storybook wird
erkannt statt doppelt gestartet.

Die Penpot-Konfiguration verwendet ein lokal erzeugtes, gitignoriertes
Secret, Loopback-Ports, deaktivierte Telemetrie und keinen automatischen
Container-Neustart. Benannte Volumes halten PostgreSQL und Assets persistent;
`design-down` löscht sie nicht. Die Werkbank ist nicht für eine öffentliche
Bereitstellung freigegeben.

### 3. Migration ist ein geprüfter Wechsel der Designquelle

Die Cloud-Datei **Startseite Pilot** wird als `.penpot`-Datei einschließlich
ihrer Libraries exportiert und lokal importiert. Zum Entscheidungszeitpunkt
galt Cloud-Revision 307; für den aktuellen Integrationsstand sind
**Designrevision 317** der Cloud-Datei und **Token-Exportrevision 307** der
Token-JSON getrennt maßgeblich (siehe Coverage-Kopf und `penpot/README.md`).
Vor Import und Sichtprüfung bleibt die Cloud-Datei führend; die lokale
Migration ist vorbereitet, aber nicht verbucht. Erst nach dem Vergleich von
Seiten, Komponenten/Varianten, States, Tokens, Prototypen und
Library-Verknüpfungen wird die lokale Datei führend.

Der Wechsel wird gleichzeitig in `docs/design-tokens/gewerk.tokens.json`
(`source.instance` und `source.revision`) und in der Coverage-Matrix
festgehalten. Die Cloud-Datei wird nicht automatisch gelöscht.

### 4. Verlinkung statt behaupteter automatischer Synchronisation

Die Storybook-Workflow-Story verlinkt auf die lokale Penpot-Instanz. Im
lokalen Penpot-Prototyp wird eine **Open URL**-Interaktion auf diese Story
als Rücklink ergänzt. Die dabei entstehende neue Designrevision ist zu
reviewen und zu dokumentieren.

Tokens bleiben ein manuell gepflegter, versionierter Austauschstand. Die
vorhandenen Tests vergleichen sie mit produktivem CSS. Ein automatischer
Export aus Penpot nach JSON, CSS, Storybook oder Go ist nicht Teil dieser
Entscheidung.

## Was bewusst nicht Teil ist

- Kein Ersatz von Storybook durch Penpot und kein Big-Bang-Redesign.
- Keine automatische Token-/Komponenten-Synchronisation über MCP oder API.
- Kein automatischer Export von Penpot nach Go-Templates.
- Keine öffentliche Penpot-Bereitstellung und keine produktive Go-Abhängigkeit
  von Penpot, npm, Vite oder Storybook.
- Kein implizites Löschen von Penpot-Volumes oder Cloud-Dateien.

## Konsequenzen

- Der bisherige Ausschluss von Self-Hosting in ADR 0034 wird durch diesen ADR
  ersetzt; alle anderen Entscheidungen aus ADR 0034 bleiben gültig.
- gewerk akzeptiert einen zusätzlichen, ausschließlich lokalen
  Entwicklungsstack und dessen Backup-Verantwortung.
- Die Migration besitzt einen sichtbaren Zwischenzustand: Vor der
  Sichtprüfung darf keine lokale Synchronisation oder Parität behauptet
  werden.
- Eine spätere Token-Automatisierung benötigt einen eigenen Änderungsvorschlag
  mit reproduzierbarem Export, Revisionsvergleich und Negativtests.
