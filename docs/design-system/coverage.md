# Design-System-Coverage

- Stand: 2027-01-02
- Designquelle: Penpot-Datei **Startseite Pilot**, live gelesen; Token-Revision 286
- Codequelle: `main` nach Merge von PR #12 (`54422fa`) plus aktuelle Arbeitsänderung
- Katalogstand: 56 Stories (26 Bestand, 7 Foundations, 23 Button/Feld/Status)
- Verbindlicher Workflow: [ADR 0034](../adr/0034-design-system-workflow.md)

Diese Matrix ist ein Arbeitsstand, kein Qualitätsversprechen. **Vorhanden**
bedeutet, dass Penpot, Go und Storybook einen Baustein grundsätzlich abbilden.
**Paritätsgeprüft** bedeutet zusätzlich, dass Markup, Zustände, Tokens und
Interaktion automatisch oder nachweisbar manuell abgeglichen wurden. Ein
vorhandener Baustein kann also weiterhin Drift enthalten.

## Legende

- **abgedeckt:** eigene oder ausdrücklich kombinierte Story sowie Go-Template
  und produktive CSS sind vorhanden; Parität ist nicht automatisch bewiesen.
- **strukturell geprüft:** Markup oder Token-Werte werden automatisiert
  verglichen; Browser-, Responsive- und A11y-Parität kann trotzdem offen sein.
- **kataloggeprüft:** Die Story ist zusätzlich in Desktop und Mobil sowie mit
  axe-core geprüft. Das beweist noch keine Parität mit dem Go-Template.
- **Drift/unklar:** State fehlt, eine eigene Story fehlt oder Penpot, Storybook
  und Go weichen sichtbar voneinander ab.
- **nur Penpot:** kein eindeutiger produktiver oder Storybook-Gegenpart.
- **nur Go:** produktiver Bestand außerhalb des bisherigen Penpot-Piloten.

## Penpot: 39 Komponenten und States

| # | Penpot-Komponente | Go / CSS | Storybook | Status und offene Prüfung |
|---:|---|---|---|---|
| 1 | Button / Primary / Default | `sprints.html`, `board.html`, `kontext.html`; `.button.primary` | `button.stories.js` | **kataloggeprüft**; Markup aus geteiltem Partial `dsButton` (Fixtures); produktive Primary-Knöpfe mit `onclick` bleiben außerhalb der Fixture-Parität |
| 2 | Button / Primary / Focus | allgemeines `:focus-visible` plus Primary-Regel | `button.stories.js` mit echtem Fokus | **kataloggeprüft**; Penpot-Tokens plus bewusstem Outline, Go-Focus-Parität offen |
| 3 | Button / Primary / Disabled | native Disabled-Nutzung in `kontext.html`; generische CSS | `button.stories.js` | **kataloggeprüft**; Disabled-Fixture aus `dsButton`; produktive Disabled-Nutzung in `kontext.html` (data-action) bleibt inline, weitere Einsatzorte offen |
| 4 | Button / Primary / Loading | kein produktiver Anwendungsfall | `button.stories.js` mit `aria-busy` | **kataloggeprüft**, aber weiter **Design-first** ohne produktiven Anwendungsfall; Fixture aus `dsButton` (`aria-busy`), keine Go-Paritätsbehauptung |
| 5 | Button / Secondary / Default | `.button.secondary`; produktive Submit-Knöpfe in `board.html`, `sprints.html` über Partial `dsButton` | `button.stories.js` | Katalog **browser-/axe-geprüft**; Bytegleichheit Fixture ↔ Board-Anlegen-Knopf go-getestet; Knöpfe mit `onclick` außerhalb |
| 6 | Button / Danger / Default | neue produktive Klasse `.button.danger` | `button.stories.js` | **kataloggeprüft**; Fixture aus `dsButton`; fachliche Go-Einsatzorte weiter offen |
| 7 | Feld / Default | generische `.field`-CSS statt Planungsscope | `field.stories.js` | Tokens strukturell geprüft; **kataloggeprüft**; Markup aus `dsField`-Fixtures; produktive Default-Anwendung weiter offen |
| 8 | Feld / Focus | `.field input:focus-visible` | `field.stories.js` mit echtem Fokus | **kataloggeprüft**; Go-Focus-Parität offen |
| 9 | Feld / Error | `.field.error`, `aria-invalid`, beschriebene Hilfe | `field.stories.js` | **kataloggeprüft**, aber weiter **Design-first** ohne produktiven Anwendungsfall; Error-Fixture aus `dsField` (`aria-invalid`) vorhanden |
| 10 | Feld / Disabled | native Disabled-CSS; Readonly separat in `sprints.html` | `field.stories.js` für beide States | **kataloggeprüft**; Disabled design-first; Readonly-Feld rendert produktiv über `dsField`, Bytegleichheit go-getestet |
| 11 | Status / Bereit | `statusTone`, `.status-badge.neutral` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus`; Fixture-Bytegleichheit in Planungszeilen go-getestet; **kataloggeprüft**; Penpot-Sync der A11y-Textfarbe offen |
| 12 | Status / Laeuft | `statusTone`, `.status-badge.info` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus` (Fixture mit produktivem Text `läuft`); **kataloggeprüft**; Penpot-Sync der A11y-Textfarbe offen |
| 13 | Status / Fertig | `statusTone`, `.status-badge.success` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus` (Fixture `fertig`); **kataloggeprüft**; Penpot-Sync der A11y-Textfarbe offen |
| 14 | Status / Wartet | `statusTone`, `.status-badge.warning` | `status.stories.js` | Go-Mapping inklusive „wartet auf Mensch“ aus `dsStatus`-Fixtures; **kataloggeprüft**; Penpot-Sync offen |
| 15 | Status / Zurueckgestellt | `statusTone`, `.status-badge.danger` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus` (Fixture `zurückgestellt`); **kataloggeprüft**; Penpot-Sync der A11y-Textfarbe offen |
| 16 | Status / Kostenlimit | `sprints.html`, `.budget-status` | `status.stories.js` | Fixture ableitet über `mobileSprintStatus` (wie mobile Startkarte), Bytegleichheit go-getestet; Budgetansicht nutzt `dsStatus` mit Klasse `budget-status`; **kataloggeprüft**; weiter außerhalb von `statusTone`; Penpot-Sync offen |
| 17 | Sprintzeile / Bereit | `sprints.html:234,401`; `.planning-task`, `.running-task` | — | Drift/unklar: zwei productive Markup-Formen |
| 18 | Sprintzeile / Laeuft | wie #17 | — | Drift/unklar: zwei productive Markup-Formen |
| 19 | Sprintzeile / Fertig | wie #17 | — | Drift/unklar: zwei productive Markup-Formen |
| 20 | Sprintzeile / Zurueckgestellt | wie #17 plus Retry | — | Drift/unklar: Aktion und zwei Markup-Formen prüfen |
| 21 | Sprintzeile / Wartet | wie #17 | — | Drift/unklar: zwei productive Markup-Formen |
| 22 | Mobil / Kopf | `chrome.html:105`; `mobile.css:49` | im Kontext-Prototyp | Drift/unklar: Menü und Links weichen ab |
| 23 | Mobil / Navigation / Sprint | `chrome.html:117`; `mobile.css:119` | im Prototyp inaktiv | Drift/unklar: aktiver State fehlt als eigene Story |
| 24 | Mobil / Navigation / Board | `chrome.html:118` | im Prototyp aktiv | Drift/unklar: Go-Kontext aktiviert „Aufgaben“ |
| 25 | Kontext / Message / System Stable | `kontext.html:1`, `kontext.go`; `.ctx-message` | `message.stories.js` | abgedeckt; Klassenparität weiterhin testen |
| 26 | Kontext / Message / User Fluechtig | wie #25 | `message.stories.js` | abgedeckt; Klassenparität weiterhin testen |
| 27 | Kontext / Message / Rolle | wie #25 | Kombistory `RolleAuftrag` | abgedeckt |
| 28 | Kontext / Message / Auftrag | wie #25 | Kombistory `RolleAuftrag` | abgedeckt |
| 29 | Kontext / Mobile Message / System | `kontext.html`, `mobile.css:662` | Kombistory `MobileVarianten` | abgedeckt |
| 30 | Kontext / Mobile Message / User | wie #29 | Kombistory `MobileVarianten` | abgedeckt |
| 31 | Kontext / KB Vorschlag / Default | `kontext.html:128`; `.ctx-kb` | `kb.stories.js` | abgedeckt; `data-yaml`-Pfad angleichen |
| 32 | Kontext / KB Vorschlag / Selected | Checkbox und JS in `kontext.html` | `kb.stories.js` | abgedeckt; Initialzustand nicht mit Selected vermischen |
| 33 | Kontext / KB Already | `kontext.html:142`; `.ctx-already` | `kb.stories.js` | abgedeckt |
| 34 | Kontext / Summary | `kontext.html:86`; `.ctx-summary` | `states.stories.js` | Drift/unklar: Go setzt stets `ctx-mobile` und Footer; Storybook nicht |
| 35 | Kontext / State / Loading | produktive CSS `.ctx-loading`, `.ctx-skeleton` | `states.stories.js` | Drift/unklar: Go-Markup fehlt |
| 36 | Kontext / State / Empty | KB-Leerzustand `kontext.html:150` | `states.stories.js` | abgedeckt für den konkreten KB-Empty |
| 37 | Kontext / State / Error | `kontext.html:70,118` | `states.stories.js` | Drift/unklar: Go Retry-Link versus Storybook-Button |
| 38 | Kontext / Takeover / Create | `kontext.html:13`, `kontext.go` | `takeover.stories.js` | Drift/unklar: Story mit zwei Pfaden, produktiver Start leer |
| 39 | Kontext / Takeover / Append | wie #38 | `takeover.stories.js` | Drift/unklar: Initialstate und Registry-Ist-Modus trennen |

**Ergebnis:** Die Basis-States #1–16 haben eigene Stories, die seit dem
Fixture-Generator ausschließlich Markup aus den geteilten Partials in
`internal/ui/components.html` rendern. #4 und #9 sind weiter Design-first ohne
produktiven Anwendungsfall (ihre Fixtures entstehen aus denselben Partials);
#6 hat produktive CSS, aber noch keine festgelegten Einsatzorte. #17–24 haben
weiterhin keine eigene Story. Die 25 bisherigen ProduktStories konzentrierten
sich auf den Kontext. **Kataloggeprüft** ersetzt nicht die Parität mit dem
Go-Template; die Fixture-Parität gilt nur für die tatsächlich gerenderten
Varianten (siehe nächster Abschnitt).

## Generierte Fixtures (Template-Parität)

Produktion und Storybook rendern Button, Feld und Status aus denselben
Go-Partials (`dsButton`, `dsField`, `dsStatus` in
`internal/ui/components.html`). Der Generator `cmd/fixtures` erzeugt
deterministische Fixtures unter `storybook/src/generated/` (committed; der
Node-Container braucht kein Go). `TestGenerierteFixturesSindAktuell` meldet
veraltete oder verwaiste Dateien; `TestFixtureMarkupErscheintInProduktion`
prüft Bytegleichheit von Fixture-Markup in produktiven Seiten
(Board-Anlegen-Knopf, Readonly-Feld der Sprint-Planung, bereit-Statuszeile,
Kostenlimit der mobilen Startkarte).

Grenzen: Die Parität gilt nur für die gerenderten Varianten und Daten. Knöpfe
mit `onclick`/`data-action`, Link-Buttons und die `running-status`-Zeilen
bleiben außerhalb der Partial-Parität; Browser-, Responsive- und A11y-Prüfungen
sind davon unberührt und bleiben eigenständig nachzuweisen.

## Produktive Bereiche außerhalb des Penpot-Piloten

| Bereich | Produktiver Ort | Status |
|---|---|---|
| Legacy-App-Shell, Desktop-Leiste, Probleme-Aside, Tabellen und Tags | `internal/ui/chrome.html` | nur Go |
| Sprint-Desktop: Leer, Header/Live, Planung, Werte, Lauf, Metriken, Budget | `internal/ui/sprints.html`, `app.css:212-838` | Penpot-Screens vorhanden, Stories und Parität fehlen |
| Mobile Sprint-Startkarte und Formulare | `internal/ui/sprints.html:49-110`, `mobile.css` | Penpot vorhanden, Stories und Parität fehlen |
| Sprint-Liste und Anlegeformular | `internal/ui/sprints.html:1-42` | nur Go |
| Mobile Board und Legacy-Board einschließlich Recovery | `internal/ui/board.html`, `mobile.css:472-659` | teilweise Penpot, Stories und Parität fehlen |
| Kontext-Shell, Controls, Tabs, Markdown und Explain | `internal/ui/kontext.html` | nur teilweise in Storybook; Drift |
| Weitere Kontext-Zustände und KB-Fehlerfälle | `internal/ui/kontext.html:64-78,118-126,157-182` | eigene States fehlen |
| ADR-Liste, Detail, Editor, Graph und Historie | `internal/ui/adrs.html` | nur Go |
| Einstellungen und Workflow-Detail | `internal/ui/einstellungen.html`, `detail.html` | nur Go |
| Probleme: Sidebar, Tabelle, Empty und Error | `internal/ui/probleme.html`, `chrome.html` | nur Go |
| Aufgaben-Detail außerhalb des Kontexts | `internal/ui/aufgaben.html` | nur Go |
| Verlauf, Läufe, Filter und Transkript | `internal/ui/verlauf.html`, `laeufe.html` | nur Go |

Diese Bestandsbereiche werden nicht stillschweigend als „Design System“
umetikettiert. Sie werden entweder bewusst in den Penpot-Piloten aufgenommen
oder als Legacy mit eigenem Migrationsplan geführt.

## Festgestellte Markup- und Interaktionsdrift

1. **Message:** `storybook/src/context.js` und `internal/ui/kontext.html`
   setzen `ctx-mobile` und `ctx-mobile-compact` unterschiedlich.
2. **KB und Takeover:** Go verwendet `data-yaml`; Storybook berechnet YAML aus
   `data-path`. Die interaktive Story ist vorausgewählt, die produktive
   Auswahl startet leer und disabled.
3. **Summary, Loading, Error und Takeover:** Footer, fehlende Go-Loading-
   Darstellung, Link versus Button sowie unterschiedliche Initialdaten sind
   offene Paritätsfälle.
4. **Desktop-/Mobile-Hüllen:** Controls, Tabs, aktive Navigation und Device-
   Rahmen sind nicht deckungsgleich.
5. **Button, Feld und Status (größtenteils erledigt):** Die Übergangsrenderer
   in `storybook/src/components.js` sind durch generierte Fixtures aus den
   geteilten Go-Partials ersetzt (siehe Abschnitt „Generierte Fixtures“).
   Offen bleiben produktive Knöpfe mit `onclick`/`data-action` und Link-Formen
   außerhalb der Partial-Parität sowie die Drift-Punkte 1–4.

## Token- und Variantenschulden

- Penpot-Revision 286 enthält zwei Sets mit je 49 Tokens. Die jetzt
  versionierte `docs/design-tokens/gewerk.tokens.json` bildet beide Sets und
  die Themes ab. `tokens.test.js` vergleicht sie mit Light/Dark-CSS und mit
  den 49 Katalognamen; produktive Font-Fallbacks werden separat geprüft.
  Der automatische Abgleich ersetzt nicht die nächste Penpot-Revision.
- Penpot-Varianten sind als einzelne Komponenten angelegt; echte Variant
  Container werden nicht verwendet. Die Umstellung erfolgt nur mit gesonderter
  Freigabe an der externen Penpot-Datei.
- **Offene Gegenrichtung:** Die axe-Befunde haben die Status-Textfarbe in der
  produktiven CSS auf `color-text-default` geändert; die Punkte behalten die
  semantischen Farben. Diese durch axe ausgelöste Abweichung ist in Penpot
  noch nicht nachgezogen und bleibt bis zum Design-Review ausdrücklich offen.
- Fehlt ein produktiver State, wird er in Storybook als **offen** markiert und
  nicht durch eine erfundene zweite Designwahrheit versteckt.

## Verifikation am 2027-01-02

- `npm test`: 44 Tests bestanden; `npm run build`: erfolgreich.
- `go test ./...`: vollständig bestanden, einschließlich der neuen
  Status-Mapping-Tests.
- Alle 30 neuen Stories bei 1440×1000 und 390×844 px: keine Overflows,
  doppelten IDs, fehlenden Label-/ARIA-Referenzen oder Renderfehler.
- axe-core für alle 30 neuen Stories: keine Verstöße gegen `wcag2a`, `wcag2aa`
  und `wcag21aa`. Docs, Controls und Accessibility wurden im Manager inklusive
  Preview-Iframe geprüft; keine schweren Konsolenfehler.
- Frischer Node-22-Container über `run-dev`: `npm ci`, 44 Tests und Build
  erfolgreich. Der separate Image-Bau ist am Buildah-Overlay des Hosts
  gescheitert und wird nicht als verifiziert ausgegeben.

### Fixture-Generator (nachgereicht am 2027-01-02)

- `go test ./...`: vollständig bestanden (28 Pakete), einschließlich
  `TestGenerierteFixturesSindAktuell` (Veraltet-Erkennung auch negativ
  geprüft: manipulierte Datei wird gemeldet) und
  `TestFixtureMarkupErscheintInProduktion`.
- `npm test`: 46 Tests bestanden; `npm run build`: erfolgreich (Host).
- Node-22-Container über `run-dev` (ohne Go im Image): `npm ci`,
  `npm test` (46/46) und `npm run build` erfolgreich.
- Browser (headless Chromium gegen den `run-dev`-Container): Button
  Primary/Default und Light/Dark, Feld Readonly, Error und Light/Dark,
  Status Kostenlimit und Light/Dark gerendert; das DOM enthält das
  Fixture-Markup, die Feld-Matrix-IDs sind je Theme eindeutig. Grenze:
  Storybook rendert die Primary-Story auf der Docs-Seite doppelt; die
  Playground-Fixture-IDs erscheinen dort zweimal (wie bereits zuvor).
- Render-Diff gegen `839b454` über zehn Szenarien (Start leer, Sprint-Liste,
  Board, Planung, mobil offen/laufend/Kostenlimit, Lauf, Budget, Aufgabe):
  sieben Seiten byte-identisch (nach Normalisierung der Tempdir-Pfade),
  drei nur in Whitespace verschieden (Feld-Block-Einrückung, eine führende
  Leerzeile aus `components.html`); kompaktiert alle identisch.

## Nächste Iteration

1. **Templates:** Den Fixture-Generator auf weitere Komponenten ausdehnen
   (das Kontext-Markup in `kontext.html`/`context.js` ist noch getrennt
   gepflegt) und prüfen, ob produktive Knöpfe mit `onclick`/`data-action`
   partiable bleiben. Katalogprüfungen werden nicht mit Template-Parität
   gleichgesetzt.
2. **Design-first-States:** Für Button Loading/Danger sowie Feld Error/Disabled
   die tatsächlichen produktiven Anwendungsfälle bestimmen und erst dann als
   implementiert markieren.
3. **Sprintzeile und mobile Navigation:** erst nach Klärung ihrer zwei
   produktiven Markup-Formen beziehungsweise aktiven States parallelisieren.
4. **Kontext-Drift:** Summary, Loading, Error, Takeover, KB-YAML und aktive
   Navigation gegen die produktiven Initialzustände abgleichen.
5. **Penpot-Abgleich:** Status-Textfarben und echte Varianten nur nach
   gesonderter Freigabe an der externen Datei ändern; Repository-Builds
   verändern keine Penpot-Themes oder Komponenten.
