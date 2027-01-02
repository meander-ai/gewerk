# ADR 0034 — Verbindlicher Workflow für das Design System

- Status: akzeptiert
- Datum: 2027-01-02
- Betrifft: [ADR 0014](0014-ui-ist-ein-client.md), `storybook/README.md`,
  `docs/evaluierung-penpot.md`,
  [Design-System-Coverage](../design-system/coverage.md)

## Kontext

Penpot hat die sichtbare Qualität der Pilotansichten verbessert. Storybook
bildet bisher vor allem den Message-/KB-Kontext ab. Die gemeinsame Einbindung
der produktiven CSS-Dateien verhindert bereits eine zweite Stylesheet-Wahrheit;
HTML, Fixtures und Interaktionslogik existieren dagegen weiterhin getrennt in
Storybook und Go.

Die Bestandsaufnahme in der Coverage-Matrix zeigt außerdem fehlende States und
sichtbare Abweichungen zwischen Penpot, Storybook und Go. Ein vollständig
wirkender Katalog wäre daher irreführend, wenn er nur eine dritte Designwahrheit
hinzufügt.

## Entscheidung

### 1. „Vollständig“ bezeichnet Abdeckung, nicht Story-Anzahl

Das Design System umfasst vier Ebenen:

1. **Foundations:** Farben und Themes, Typografie, Abstände, Radien, Rahmen,
   Breakpoints und weitere gemeinsam genutzte Grundlagen.
2. **Komponenten:** wiederverwendbare Bausteine mit ihren fachlich und
   visuell relevanten Varianten und States.
3. **Patterns:** zusammengesetzte Bausteine wie Sprintzeile, Message,
   KB-Vorschlag, Empty/Error/Loading und Takeover.
4. **Templates:** die kritischen Seiten und Flows, insbesondere Start, Board,
   Lauf, Kostenlimit, Kontext und deren mobile Formen.

Nicht jede Zustandskombination braucht eine eigene Story. Args, Controls und
gesonderte visuelle Matrizen werden nach ihrem tatsächlichen Prüfnutzen
eingesetzt. Bestehende produktive Bereiche außerhalb des Penpot-Piloten bleiben
in der Coverage-Matrix als Legacy oder Migrationsarbeit sichtbar, bis sie
bewusst aufgenommen wurden.

### 2. Jede Quelle hat genau eine Verantwortlichkeit

- **Penpot** ist die Quelle für visuelles Design, Komponentenaufbau und
  Prototyp-Flows. Die verwendete Dateirevision wird bei Design-Entscheidungen
  festgehalten.
- **Go-Templates und produktive CSS/Statics** sind die Quelle für die
  ausgelieferte Implementierung. Storybook wird nicht in das Go-Binary
  eingebettet und erzeugt keine produktive Route.
- **Storybook** ist Katalog, Dokumentation und Verifikationswerkzeug. Es ist
  weder ein zweites produktives Frontend noch eine dauerhafte dritte
  Komponentenimplementierung.
- **Die Coverage-Matrix** ist der Nachweis über Abdeckung, Drift und offene
  Entscheidungen. Sie wird mit jeder Design-System-Änderung aktualisiert.

Eine Änderung darf nicht stillschweigend in nur einer dieser Quellen
vorgenommen und anderswo als bereits synchron dargestellt werden.

### 3. Tokens werden versioniert und gegeneinander geprüft

Penpot-Tokens beschreiben die Designentscheidung; CSS-Variablen sind ihre
produktive Form. Ein versioniertes, neutrales JSON-Austauschformat hält Sets
und Themes fest. Ein automatisierter Check vergleicht dieses Format mit den
produktiven CSS-Variablen. Die Penpot-Revision und ein manueller Design-Abgleich
bleiben zusätzlich erforderlich, solange kein zuverlässiger Penpot-Export in CI
verfügbar ist.

Die frühere ignorierte und unvollständige Token-JSON ist durch das
versionierte Format ersetzt. Storybook liest weiterhin die produktiven CSS-
Variablen und definiert keine eigenen Farb-, Font- oder Abstandswerte.

### 4. Neue Stories beweisen Parität, statt nur Markup zu duplizieren

Gemeinsame produktive CSS ist Pflicht. Für Markup und Interaktion gilt
folgendes Vorgehen:

- Zielbild sind aus den tatsächlichen Go-Templates erzeugte Storybook-Fixtures.
- Bis dieser Generator vorhanden ist, sind Storybook-Renderer nur eine
  ausdrücklich als Übergang geltende Ausnahme. Sie benötigen strukturelle
  Paritätstests gegen die Go-Templates und bleiben in der Matrix als Drift
  sichtbar, solange die Parität nicht bewiesen ist.
- Keine neue dauerhafte HTML-Komponente wird allein in Storybook gepflegt.
- Fachliche Initialzustände werden von visuellen States getrennt: Eine
  Selected-Story bedeutet nicht, dass die produktive Auswahl initial selected
  ist; eine Takeover-Story mit Beispieldaten bedeutet nicht, dass produktiv
  bereits Daten vorhanden sind.

### 5. Der verbindliche Ablauf ist design-first mit Gegenprobe

Der Regelfall lautet:

`Penpot → Coverage-Matrix → Storybook und States → Go-Umsetzung → Paritäts-, Interaktions-, Responsive- und Browser-Checks → Matrix nachführen`

Ein in der Produktion entdeckter Fehler darf den umgekehrten Weg nehmen. Dann
wird die Designentscheidung ausdrücklich reviewt und Penpot nachgezogen; der
Code wird nicht stillschweigend zur neuen Designquelle erklärt.

Externe Änderungen an der geteilten Penpot-Datei sind von Repository-Commits
getrennt und benötigen eine eigene Freigabe. Insbesondere das Umbauen
bestehender Komponenten in echte Penpot-Varianten oder das Umschalten von
Themes ist nicht nebenbei Teil eines Storybook-Builds.

### 6. Definition of Done für jeden Baustein

Ein Baustein gilt erst als paritätsgeprüft, wenn zutreffend nachgewiesen ist:

- Penpot-Komponente, Varianten und Tokens sind benannt; nicht zutreffende
  States sind begründet ausgenommen.
- Storybook zeigt die relevanten States sowie Light/Dark und mobil/Desktop und
  dokumentiert Verwendung und fachliche Grenzen.
- Go-Markup, CSS und Interaktion verwenden dieselbe Komponentenentscheidung
  und dieselben Tokens.
- Strukturelle Parität und relevante Interaktionen sind automatisiert geprüft;
  Browser-, Responsive- und Barrierefreiheitsprüfungen sind dokumentiert.
- Die Coverage-Matrix nennt den Nachweis und verbleibende Drift.

### 7. Werkzeugfeatures folgen dem Nutzen

Echte Penpot-Varianten werden dort eingeführt, wo sie getrennte State-
Komponenten zusammenführen und Pflege reduzieren. Themes, Tokens und
Prototyp-Interaktionen werden entsprechend ihrem tatsächlichen Anwendungsfall
verwendet. Storybook-Add-ons für Controls, Docs, Barrierefreiheit oder visuelle
Regression werden erst mit ihrem konkreten Prüfzweck aktiviert. „Alle Features
nutzen“ ist kein Selbstzweck.

## Ergänzung durch ADR 0037

Der frühere Ausschluss von Self-Hosting und einem zusätzlichen Betriebsstack
ist durch [ADR 0037](0037-lokale-design-werkbank.md) ersetzt. Penpot und
Storybook laufen danach als gemeinsame lokale Entwicklungswerkbank. Alle
Verantwortlichkeiten, Paritätsnachweise und übrigen Grenzen dieses ADR
bleiben unverändert gültig.

## Was bewusst nicht Teil ist

- Keine npm-, Vite- oder Storybook-Laufzeit im ausgelieferten Go-Binary.
- Kein automatischer Export von Penpot nach Go-Templates.
- Kein Big-Bang-Redesign aller Legacy-Seiten.
- Keine unbegründete Behauptung, dass vorhandene Stories bereits Parität
  beweisen.

## Konsequenzen

- Die bisherige Penpot-Evaluierung wird als historisches Dokument markiert;
  dieser ADR ersetzt ihre offene Workflow-Empfehlung.
- Die Coverage-Matrix wird zum pflichtigen Begleitdokument für Design-System-
  Änderungen.
- Bestehende Kontext-Stories bleiben nutzbar, verlieren aber nicht durch ihr
  Vorhandensein allein den Status „Drift“.
- Der erste Umsetzungsschritt koncentriert sich auf Foundations sowie Button,
  Feld und Status. Sprintzeilen und mobile Navigation folgen nach Klärung ihrer
  unterschiedlichen produktiven Formen.
