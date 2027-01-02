# Design-System-Coverage

- Stand: 2027-01-02
- Designquelle: Penpot-Datei **Startseite Pilot** in `https://design.penpot.app`, Token-Revision 307; die Migration zur lokalen Instanz ist vorbereitet, aber noch nicht als erfolgt verbucht
- Lokale Zielinstanz: http://127.0.0.1:9001 (Penpot 2.19.6); nach Import und Sichtprüfung wird sie zusammen mit der neuen Revision hier und in der Token-JSON führend
- Codequelle: Branch `vibe/fix-visual-regression-bugs` auf `vibe/design-system-a11y` (Basis-Merge `6d650b3`, PR #19); Review-Nachzug zur visuellen Regression als Follow-up-PR auf diese Basis
- Katalogstand: 134 Stories (7 Foundations, 33 Button/Feld/Status/Sprintzeile, 45 Kontext/Mobil/Workflow, 8 Sprint-Liste, 8 Sprint-Start, 7 Board, 7 Mobile Startkarte, 7 Sprint-Detail, 12 Mobil Board); 135 generierte Fixtures
- Verbindlicher Workflow: [ADR 0034](../adr/0034-design-system-workflow.md) und [ADR 0037](../adr/0037-lokale-design-werkbank.md); lokale Startanleitung: [`penpot/README.md`](../../penpot/README.md)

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

## Penpot: 39 logische States in 18 Library-Einträgen

Die 39 Matrixzeilen bezeichnen weiterhin die fachlichen Design-States. Seit
Revision 307 sind sie in Penpot in **18 Library-Einträgen** organisiert:
**9 Standardkomponenten und 9 echte Variant-Gruppen**. Die Zeilenbezeichnungen
benennen also logische States, nicht mehr ausschließlich separate Komponenten.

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
| 11 | Status / Bereit | `statusTone`, `.status-badge.neutral` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus`; Fixture-Bytegleichheit in Planungszeilen go-getestet; **kataloggeprüft**; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 12 | Status / Laeuft | `statusTone`, `.status-badge.info` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus` (Fixture mit produktivem Text `läuft`); **kataloggeprüft**; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 13 | Status / Fertig | `statusTone`, `.status-badge.success` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus` (Fixture `fertig`); **kataloggeprüft**; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 14 | Status / Wartet | `statusTone`, `.status-badge.warning` | `status.stories.js` | Go-Mapping inklusive „wartet auf Mensch“ aus `dsStatus`-Fixtures; **kataloggeprüft**; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 15 | Status / Zurueckgestellt | `statusTone`, `.status-badge.danger` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus` (Fixture `zurückgestellt`); **kataloggeprüft**; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 16 | Status / Kostenlimit | `sprints.html`, `.budget-status` | `status.stories.js` | Fixture ableitet über `mobileSprintStatus` (wie mobile Startkarte), Bytegleichheit go-getestet; Budgetansicht nutzt `dsStatus` mit Klasse `budget-status`; **kataloggeprüft**; weiter außerhalb von `statusTone`; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 17 | Sprintzeile / Bereit | `sprints.html` (Partial `sprintTask`, Mode `planning`); `.planning-task` | `sprintzeile.stories.js` `Bereit` | **strukturell geprüft + kataloggeprüft**: gemeinsames Partial mit Lauf/Budget, Fixture bytegleich auf der produktiven Planungsseite (Go-Test); `bereit` ist nur Fallback für eine unveränderte Aufgabe, kein globaler Initialstate |
| 18 | Sprintzeile / Laeuft | wie #17, Mode `running`; `.running-task` | `Laeuft` (Laufvariante) | **strukturell geprüft + kataloggeprüft**: Registry-basierter visueller State; Fixture bytegleich auf Lauf- und Budgetseite |
| 19 | Sprintzeile / Fertig | wie #17 | `Fertig` | **strukturell geprüft + kataloggeprüft**: wie #17/#18 |
| 20 | Sprintzeile / Zurueckgestellt | wie #17 plus Retry je Modus | `ZurueckgestelltPlanung`, `ZurueckgestelltLauf` | **strukturell geprüft + kataloggeprüft**: „Erneut versuchen“ in beiden Modi nur bei zurückgestellt; „Entfernen“ nur in der Planung (Registry lehnt während Lauf ab, `sprintRemove`/CodeSprintRunning, registry-seitig getestet); Byte-Parität beider Varianten go-getestet |
| 21 | Sprintzeile / Wartet | wie #17 | `Wartet` | **strukturell geprüft + kataloggeprüft**: Fixture mit unbekannten Kosten zeigt die Planungsform „Kosten unbekannt“ der Kosten-Modusvariante |
| 21a | Sprintzeile / WartetAufMensch (produktiv) | wie #17; Status aus `taskStatus`/`onlyHumanAhead` (`sprintstart.go`) | `WartetAufMensch` | **nur Go/Storybook**: separater produktiver Status neben `wartet` ohne eigene Penpot-Variante — die Penpot-Zählung (39 States) bleibt unverändert; als produktiver Zusatzstate sichtbar gemacht, nicht als Penpot-Logik umgedeutet |
| 22 | Mobil / Kopf | `chrome.html` (Partial `mobileKopf`); `mobile.css` | `mobil-kopf.stories.js` | **strukturell geprüft**: Fixture bytegleich auf produktiven Seiten (Go-Test); Marke als Startlink, Menü ADR/Einrichten wie produktiv; kataloggeprüft (Browser/axe) |
| 23 | Mobil / Navigation / Sprint | `chrome.html` (Partial `mobileNavigation`); `mobile.css` | `mobil-navigation.stories.js` `NavigationSprintAktiv` | **strukturell geprüft**: genau ein aktiver Link mit `aria-current="page"` (Go- und Storybook-Test); Fixture bytegleich auf `/sprint`; kataloggeprüft |
| 24 | Mobil / Navigation / Board | wie #23 | `NavigationBoardAktiv`, `NavigationAufgabenAktivKontext` | **strukturell geprüft**: Im Kontext ist produktiv „Aufgaben“ aktiv, nie Board; aktiver Link mit `aria-current`; Fixture bytegleich auf der Kontextseite; kataloggeprüft |
| 25 | Kontext / Message / System Stable | `kontext.html` (Partial `ctxMessage`), `kontext.go`; `.ctx-message` | `message.stories.js` `SystemStable` | **strukturell geprüft**: Markup aus geteiltem Partial, Fixture bytegleich auf der Produktivseite; Klassenmodell go- und storybook-getestet (Basis immer `ctx-mobile`) |
| 26 | Kontext / Message / User Fluechtig | wie #25 | `message.stories.js` `UserFluechtig` | wie #25 |
| 27 | Kontext / Message / Rolle | wie #25 | Kombistory `RolleAuftrag` | wie #25; compact ergänzt `ctx-compact ctx-mobile-compact` |
| 28 | Kontext / Message / Auftrag | wie #25 | Kombistory `RolleAuftrag` | wie #27 |
| 29 | Kontext / Mobile Message / System | `kontext.html`, `mobile.css` | `message.stories.js` `MobileVarianten` | **strukturell geprüft**: dieselben Fixtures wie Desktop, Mobil nur über Scope `data-mobile`; kataloggeprüft |
| 30 | Kontext / Mobile Message / User | wie #29 | `MobileVarianten`, `MobileKompakt` | wie #29 |
| 31 | Kontext / KB Vorschlag / Default | `kontext.html` (Partial `ctxKBSuggestion`); `.ctx-kb` | `kb.stories.js` `VorschlagInitial` | **strukturell geprüft**: `data-yaml` kanonischer Übernahmeswert (Fixture bytegleich auf Produktivseite); Initial ungecheckt; jsdom-Integrationstest Attribut→Auswahl→Code |
| 32 | Kontext / KB Vorschlag / Selected | Checkbox und JS in `kontext.html` | `kb.stories.js` `SelectedBeispiel` | **strukturell geprüft**: Selected nur als ausdrücklicher Nach-Interaktions-/Beispielstate; produktiver Initialzustand leer/disabled (Integrationstest) |
| 33 | Kontext / KB Already | `kontext.html` (Partial `ctxKBAlready`); `.ctx-already` | `kb.stories.js` `AlreadyInContext` | abgedeckt; byte-identische Partial-Extraktion ohne Designänderung; Already-Karten ohne Eingabefeld stören die Bindung nicht (Integrationstest); strukturelle Gegenprobe |
| 34 | Kontext / Summary | `kontext.html` (Partial `ctxSummary`); `.ctx-summary` | `states.stories.js` `Summary`/`SummaryMobile` | **strukturell geprüft**: Storybook wie Go immer `ctx-mobile` und Footer, Desktop/Mobil nur über Scope `data-mobile`; Fixture bytegleich. **Offen (Penpot-Review):** ob Penpot Desktop ohne Footer zeigt — visuelle Designfrage, nicht als gelöst behauptet |
| 35 | Kontext / State / Loading | `kontext.html` (Partial `ctxLoading`); `.ctx-loading`, `.ctx-skeleton` | `states.stories.js` `Loading` | **strukturell geprüft + browser-belegt**: Reload-/Navigationsindikator an GET-Formularen und Retry-Links mit `aria-busy`, `pageshow` stellt wieder her; Browser-Test mit verzögerter lokaler Antwort bestanden. **Offen:** SSR-Cold-Start bleibt ausdrücklich offen |
| 36 | Kontext / State / Empty | Partial `ctxKbEmpty` (`kontextstates.html`), Fixture `kb-empty` | `states.stories.js` `Empty` | **produktiv seit D1 (2027-01-02) partiabel**: bytegleiche Extraktion, Fixture bytegleich auf Template- und echter Handler-Seite (Aufgabe 105, TestKontextZustaendeFixturesErscheinenInProduktion); wie vereinbart keine produktive Designänderung. **Storybook-Seite seit D2 (2027-01-02) auf Fixtures umgestellt**: `empty()` rendert das Fixture `kb-empty` bytegleich statt einer Hand-Kopie; die strukturelle Gegenprobe heißt jetzt „Empty-Fixture und Already-Karte bleiben strukturell deckungsgleich“ (Texte gegen `ctxKbEmpty` in `kontextstates.html` und gegen das Fixture, `empty()` === Fixture, keine JS-Kopie mehr in `context.js`) und ist grün |
| 37 | Kontext / State / Error | Partiale `ctxStateError`/`ctxKbError` (`kontextstates.html`) mit `ctxErrorActions`, Fixtures `state-error`/`kb-error` | `states.stories.js` `Error` | **strukturell geprüft**: produktiver Retry-**Link** kanonisch, Storybook-Fixture `error-actions` daraus; bestehende Retry-URL-Tests erhalten; seit D1 (2027-01-02) liegen beide Fehlerhüllen bytegleich in eigenen Partialen mit Fixtures (Parität auf Template- und Handler-Ebene, echte Fehlerseite mit Rolle gibtsnicht; `kb-error` als benannter Beispielstate auf Template-Ebene). **Storybook-Seite seit D2 (2027-01-02) auf Fixtures umgestellt**: `errorState(message)` parametrisiert die Hülle aus dem Fixture `state-error` — die feste Beispiel-Meldung inkl. Retry-URL (Rolle gibtsnicht) wird durch die variable Meldung und das bestehende `error-actions`-Fixture ersetzt (Entscheidung dokumentiert in `context.js` und im D2-Abschnitt); die Probe „Produktive Templates verwenden die geteilten Kontext-/Chrome-Partials“ erwartet den `ctxErrorActions`-Aufruf jetzt in `ctxStateError`/`ctxKbError` in `kontextstates.html` (Zählproben über beide Dateien) und ist grün |
| 38 | Kontext / Takeover / Create | `kontext.html` (Partial `ctxTakeover`), `kontext.go`; seit D1 die Modus-Fußnote aus `ctxTakeoverModeNote` (`kontextstates.html`) | `takeover.stories.js` `CreateInitial`/`CreateBeispiel` | **strukturell geprüft**: produktiver Initialstate leer (`kb: []`), Beispielstate ausdrücklich benannt; Fixture bytegleich; Beispielpfade aus tatsächlichen Registry-Suggestions; seit D1 (2027-01-02) liegt die umgebende Modus-Fußnote bytegleich im Partial `ctxTakeoverModeNote` (Fixture `takeover-mode-note-create`, Handler-Parität auf der echten Create-Seite); seit D2 (2027-01-02) rendert die Storybook-Hülle `kbInteractive()` die Modus-Fußnote aus dem Fixture `takeover-mode-note-create` (bytegleich zur bisherigen Inline-Form), `bindKbInteractive` bleibt als Verhaltens-Bindung dokumentierter Restpunkt |
| 39 | Kontext / Takeover / Append | wie #38 | `takeover.stories.js` `AppendInitial`/`AppendBeispiel` | wie #38; Modusvergleich nur als ausdrücklich benannte `TakeoverModeMatrix`; Interaktion mit genau einem Modus; seit D1 (2027-01-02) zusätzlich Fixture `takeover-mode-note-append` mit Handler-Parität auf dem Bestandsprojekt mit vorhandenem KB-Block sowie `takeover-none-note` (fehlender Registry-Modus) als ausdrücklich benannter Beispielstate auf Template-Ebene; seit D3 (2027-01-02) rendern `takeover-mode-note-append`/`takeover-none-note` in der Matrix-Story `ZustaendeMatrix` (`states.stories.js`, Details im D3-Abschnitt) und die Matrix-Fußnote der `TakeoverModeMatrix` bleibt bewusst inline (Storybook-only, kein 1:1-Produktionsblock) |

**Ergebnis:** Die Basis-States #1–16 haben eigene Stories, die seit dem
Fixture-Generator ausschließlich Markup aus den geteilten Partials in
`internal/ui/components.html` rendern. #4 und #9 sind weiter Design-first ohne
produktiven Anwendungsfall (ihre Fixtures entstehen aus denselben Partials);
#6 hat produktive CSS, aber noch keine festgelegten Einsatzorte. #17–21
(Sprintzeile) haben seit der Sprintzeilen-Parität eigene Stories und ein
gemeinsames Partial `sprintTask` mit explizitem `Mode=planning|running`;
#21a macht den produktiven Zusatzstatus `WartetAufMensch` sichtbar, ohne die
Penpot-Zählung zu verändern. #22–24 (Mobil/Kopf und Navigation) haben seit den
Drift-Korrekturen eigene Stories aus den geteilten Chrome-Partials. #25–39
rendern überwiegend generierte Fixtures aus den Kontext-Partials in
`kontext.html`; verbleibende Übergangsrenderer sind unten ehrlich aufgelistet.
**Kataloggeprüft** ersetzt nicht die Parität mit dem Go-Template; die
Fixture-Parität gilt nur für die tatsächlich gerenderten Varianten (siehe
nächster Abschnitt).

## Generierte Fixtures (Template-Parität)

Produktion und Storybook rendern Button, Feld und Status aus denselben
Go-Partials (`dsButton`, `dsField`, `dsStatus` in
`internal/ui/components.html`). Seit den Drift-Korrekturen gelten dieselben
Prinzipien für die Chrome- und Kontext-Partials: `mobileKopf` und
`mobileNavigation` in `internal/ui/chrome.html` sowie `ctxMessage`,
`ctxTakeover`, `ctxErrorActions`, `ctxSummary`, `ctxKBSuggestion`,
`ctxKBAlready` und `ctxLoading` in `internal/ui/kontext.html` und seit dem
Kontext-Shell-Slice `ctxShellHeader`, `ctxControls` und `ctxTabs` in
`internal/ui/kontextshell.html`. Seit dem D1-Slice (2027-01-02) kommen die Kontext-Zustands- und Inhaltsblöcke aus den Partialen `ctxStateNoRole`, `ctxStateError`, `ctxExplainReport`, `ctxListHeading`, `ctxMarkdownBlock`, `ctxTokensFootnote`, `ctxExchangeFootnote`, `ctxKbError`, `ctxKbEmpty`, `ctxTakeoverModeNote`, `ctxTakeoverReadonlyNote` und `ctxTakeoverNoneNote` in `internal/ui/kontextstates.html` hinzu. Seit der
Sprintzeilen-Parität kommt die Sprintzeile aus dem Partial `sprintTask` in
`internal/ui/sprints.html` hinzu (fachlicher Kanon `registry.SprintTaskView`,
expliziter `Mode=planning|running`), seit dem Hüllen-Slice (2027-01-02) die
Sprint-Detail-Hüllen aus den Partialen `sprintRunningCard`, `sprintBudgetCard`,
`sprintPlanningCard` und `sprintMetrics` in `internal/ui/sprintcards.html`,
seit dem Header-Slice (2027-01-02) die Sprint-Header und der Leer-Zustand aus
den Partialen `sprintStartHeader`, `sprintStartEmpty`, `sprintListeHeader`,
`sprintRunningHeader`, `sprintBudgetHeader` und `sprintPlanningHeader` in
`internal/ui/sprintheader.html` und seit dem Mobil-Board-Slice (2027-01-02) das
mobile Board aus den Partialen `mobileBoardNewTask`, `mobileBoardTask`,
`mobileBoardColumn` und `mobileBoard` in `internal/ui/mobileboard.html` und
seit dem B6-Slice (2027-01-02) die Recovery-Warnkarte aus dem Partial
`boardStranded` in `internal/ui/boardrecovery.html`. Der Generator
`cmd/fixtures` parst alle Template-Dateien und erzeugt deterministische
Fixtures unter `storybook/src/generated/` (committed; der Node-Container
braucht kein Go). `TestGenerierteFixturesSindAktuell` meldet veraltete oder
verwaiste Dateien; `TestFixtureMarkupErscheintInProduktion`,
`TestKontextFixturesErscheinenInProduktion`,
`TestKontextShellFixturesErscheinenInProduktion`,
seit dem D1-Slice `TestKontextZustaendeFixturesErscheinenInProduktion`,
`TestSprintTaskFixturesErscheinenInProduktion`, seit dem Hüllen-Slice
`TestSprintKartenFixturesErscheinenInProduktion`, seit dem Header-Slice
`TestSprintHeaderFixturesErscheinenInProduktion` und seit dem Mobil-Board-Slice
`TestMobileBoardFixturesErscheinenInProduktion` prüfen Bytegleichheit von
Fixture-Markup in produktiven Seiten (Board-Anlegen-Knopf, Readonly-Feld und
Statuszeile der Sprint-Planung, Kostenlimit der mobilen Startkarte sowie
Message-Karten, Summary, KB-Karten, Takeover-Initialstate, mobiler Kopf und
Navigation auf den Kontext-/Board-/Sprint-Seiten, die Kontext-Shell auf
Messages-/Explain-/Desktop-Seiten, seit dem D1-Slice die extrahierten Kontext-Zustände und Inhaltsblöcke (Hüllen, Listen-Köpfe, Markdown-Block, Explain-Bericht, Fußnoten, Takeover-Fußnoten) auf Messages-/Markdown-/Explain-/Fehler-/KB-leer-/Append-/Ohne-Rollen-Seiten, die Sprintzeilen auf
Planungs-, Lauf- und Budgetseite, die Sprint-Detail-Hüllen auf
Planungs-, Lauf- und Budgetseite inklusive des Beispielstates ohne
Preistabelle, seit dem Header-Slice die Sprint-Header und den Leer-Zustand
auf Start-, Listen-, Planungs-, Lauf- und Budgetseite, das mobile Board auf
/board auf Template- und Handler-Ebene, seit dem B5-Slice (2027-01-02) die
Fanout-Karte auf /board in einem echten Registry-Szenario mit Quorum-Gate und
seit dem B6-Slice (2027-01-02) die Recovery-Warnkarte auf /board auf
Template- und Handler-Ebene über `TestBoardRecoveryFixtureErscheinenInProduktion`). Randnotiz zum naiven Hex-Farben-Scan in
`components.test.js`: Gerendertes Fixture-HTML enthält Aufgaben-Referenzen
wie `#104` (produktives Markup `#{{.ID}}`), die zufällig nur aus Hex-Ziffern
bestehen; der Scan von `generated/fixtures.json` nimmt dezimale
Task-Referenzen vor dem Vergleich heraus (Inhalt, keine Farbquelle, mit
Negativproben abgesichert) — die CSS- und Story-Dateien bleiben unverändert
scharf geprüft.

Grenzen: Die Parität gilt nur für die gerenderten Varianten und Daten. Knöpfe
mit `onclick`/`data-action` und Link-Buttons bleiben außerhalb der
Partial-Parität (die Sprintzeilen-Aktionen mit `onclick` rendert das Partial
`sprintTask` selbst, bytegleich in Produktion und Fixture); Browser-,
Responsive- und A11y-Prüfungen sind davon unberührt und bleiben eigenständig
nachzuweisen. Die KB-Matrix- und Sprintzeilen-Matrix-Fixtures tragen eigene
HTML-IDs bzw. Task-IDs (wie die Feld-Fixtures), damit Matrizen und Docs-Seite
keine doppelten IDs zeigen; `kb-vorschlag`, `kb-already` und die
Sprintzeilen-Katalog-Fixtures (Tasks 1–12) spiegeln dagegen die produktiven
IDs für die Byte-Parität. Die statische ID `mobile-probleme-zahl` des
Navigations-Partials verbietet eine Light/Dark-Matrix der Navigation (bewusst
keine angelegt).

## Produktive Bereiche außerhalb des Penpot-Piloten

| Bereich | Produktiver Ort | Status |
|---|---|---|
| App-Shell: Desktop-Leiste, Probleme-Aside, generische Elemente (Tabellen, Tags, Formularfelder, #out) | `internal/ui/chrome.html` (inline nur noch `{{block "stil"}}`), `internal/ui/static/app.css` (Shell-Basis am Dateianfang, body.pilot-Nachzug) | **migriert** (2027-01-02): Das Legacy-Inline-CSS aus `chrome.html` ist wörtlich an den Anfang von `app.css` verlagert (Kaskade erhalten: Shell-Basis vor den Pilot-Regeln, `mobile.css` lädt danach); `chrome.html` behält nur das minimale `<style>` mit dem seitenspezifischen `{{block "stil"}}` (gepinnte Regeln wie `.richter {`/`.rot {` bleiben inline). Generische Elemente, die auf Pilot-Seiten nur über die Legacy-Regeln gestaltet waren, sind unter `body.pilot` mit Design-Tokens nachgezogen — Details, Pin-Befund und offene Punkte im Abschnitt **„App-Shell“** unter Seiten-Migration. Penpot „04 Seiten“ verifiziert: Die Shell (Navigation, Trenner, Problemefläche, Problemezahl) ist auf allen Seiten-Boards designt, keine neuen Boards nötig. Browser-/Responsive-Prüfung der Nachzüge **erfolgt** (2027-01-02, produktive Prüfung über sechs Breiten, siehe Abschnitt „Produktive Browser-Prüfung“); die Storybook-Gates bleiben davon unberührt. **Paket E (2027-01-02):** #out-Feinjusterung 901–1200px vermessen — pixelgenaue Ausrichtung auf den Rasterkanten bei allen Breiten (640–1440px), kein Fix nötig; die sieben wcag2aa-Kontrastpunkte behoben (Details siehe „Produktive Browser-Prüfung“) |
| Sprint-Desktop: Leer, Header/Live, Planung, Werte, Lauf, Metriken, Budget | `internal/ui/sprints.html`, `internal/ui/sprintcards.html` (Partiale `sprintRunningCard`, `sprintBudgetCard`, `sprintPlanningCard`, `sprintMetrics`), `internal/ui/sprintheader.html` (Partiale `sprintStartHeader`, `sprintStartEmpty`, `sprintListeHeader`, `sprintRunningHeader`, `sprintBudgetHeader`, `sprintPlanningHeader`), `app.css:212-838` | **Hüllen/Metriken/Header nachgeholt** (2027-01-02): Lauf-Karte, Budget-Karte mit `budget-alert`, Planungs-Karte (inkl. `value-cards`) und der gemeinsame Metrik-Block sind bytegleich aus der Inline-Form in `sprints.html` in eigene Partiale nach `sprintcards.html` extrahiert (eigene Datei wie `mobilecards.html`/`boardtask.html`/`kontextshell.html`; in `page()` in sprints.go und `fixtureTemplates()` registriert) — alle Sprint-Bestands-Tests unverändert grün, die Aufgabenzeilen-Partiale `sprintTask`/`runningTasks` bleiben in `sprints.html` und werden nur eingebunden. 5 Fixtures aus Beispieldaten, die echte Handler-Szenarien spiegeln (Planung/Lauf/Budget wie die Bestands-Tests; „Kosten unbekannt“ als ausdrücklich benannter Beispielstate fehlende Preistabelle), mit Byte-Parität auf Template- und Handler-Ebene (TestSprintKartenFixturesErscheinenInProduktion); Stories `sprint-detail.stories.js` (7 Stories) mit jsdom-Gegenprobe `sprint-detail.test.js`. **Header-Slice (2027-01-02):** Start-Header, Leer-Zustand (empty-card), Listen-Kopf und die drei Detail-Header (running/budget/planung) sind bytegleich in eigene Partiale nach `sprintheader.html` extrahiert (Render-Diff über acht Szenarien byte-identisch; in `page()` in sprints.go und `fixtureTemplates()` registriert, Allowlist erweitert); 6 Fixtures mit Byte-Parität auf Template- und Handler-Ebene (TestSprintHeaderFixturesErscheinenInProduktion); Stories `sprint-start.stories.js` (8 Stories: Playground, StartHeader, LeerZustand, ListenKopf, RunningHeader, BudgetHeader, PlanningHeader, HeaderLightDark) mit jsdom-Gegenprobe `sprint-start.test.js`. Penpot „02 Prototype“ → **„02 · Geplant“** (Planungskarte mit Name-Feld, Wert-Karten Versuche/Budget/Parallel, Start-Knopf, Aufgabenliste), **„03 · Laeuft“** (Laufkarte mit Status-Badge, drei Metrik-Karten Kosten/Fortschritt/Läufe, Anhalten-Knopf, Aufgabenliste) und **„04 · Kostenlimit“** (Fehlerbanner „Kostenlimit erreicht“ = budget-alert, Metrik-Karten, Budget-anpassen-Knopf) — running-card/budget-card/planning-card/metric-card sind dort designt, kein Ergänzungs-Board nötig. **Bewusst ohne Stories (ehrlich benannt):** das SSE-Grundskript (createEventSource, visibilitychange, htmx.process) bleibt chrome-Bestand in `chrome.html` (gepinnt durch TestStromHaengtAmUmschlag; eine Auslagerung würde die Pins brechen oder das Skript duplizieren); die Legacy-Detailansicht (Nicht-Pilot-Zweig in `detail`) ist produktiv weiter erreichbar — auf `/` mit Sprint-Detail (`direct=false` in sprintDetail) und auf `/sprint/<name>` bei geschlossenem Sprint — und bleibt bewusst ohne Stories (Bestands-Markup, gepinnt durch die Legacy-Tests in ui_test.go/fixtures_test.go); keine kombinierende Matrix- oder LightDark-Story der ID-tragenden Hüllen (doppelte IDs `aufgabe-*`/`sprint-budget`/`hinzu-*`/`empty-title`/`sprint-live-status`, Vorfall wie bei der mobilen Navigation — nur die ID-freien Metriken haben eine LightDark-Story); die ID-freien Header haben seit Paket E (2027-01-02) die gemeinsame LightDark-Story `HeaderLightDark` (der frühere Light-Kontrastpunkt der Live-Pille ist behoben, siehe „Produktive Browser-Prüfung“); Browser-/Responsive-/A11y-Prüfung der neuen Stories erfolgt über das Story-Gate (204 Checks), visuelle Baselines kennen sie noch nicht. **Beobachteter Drift:** Die Penpot-Boards zeigen deutsche €-Beträge (z. B. „2,84 €“), die Desktop-Metriken das technische Format („1.25 USD“) — wie die dokumentierte Kostenformat-Frage #17–21, kein still vereinheitlichter Stand |
| Mobile Sprint-Startkarte und Formulare | `internal/ui/mobilecards.html` (Partiale `mobileSprintCard`, `mobileAddCard`, `mobileValuesCard`, `mobileProblemsLink`), `sprints.html`, `mobile.css` | **nachgeholt** (2027-01-02): Markup unverändert aus der Inline-Form in eigene Partiale extrahiert (mobile_test.go bleibt grün); 4 Fixtures aus geteilten Beispieldaten (mobileBeispielDaten, abgeleitet über mobileSprintStatus wie Produktion) mit Byte-Parität gegen die gerenderte Detailseite (TestMobileKartenFixturesErscheinenInProduktion); Stories `mobil-startkarte.stories.js` im Scope data-mobile="start" mit jsdom-Gegenprobe; Penpot „07 · Mobil Startseite“ vorhanden. Real-Seiten-Byte-Parität der Handler-Daten bleibt über die mobilen Bestands-Tests gepinnt |
| Sprint-Liste und Anlegeformular | `internal/ui/sprints.html` (`liste`, `sprintListeZeile`), `app.css` (`.card`, `.ds-table`, `.form-grid`) | **migriert** (2027-01-02): Penpot „04 Seiten“ → „Sprint-Liste · Desktop/Mobil“; Pilot-Scope auf `/sprint/`; Zeilen-Partial `sprintListeZeile` mit 5 Fixtures und Byte-Parität (TestSprintListeFixturesErscheinenInProduktion), Badge-Abbildung gepinnt (TestSprintListeBadgeDesignSystem), Stories `sprint-liste.stories.js` mit jsdom-Gegenprobe; mobiler Scope bewusst weiter aus (TestMobileScopeNurStartUndBoard), schmale Ansicht über responsive Pilot-Regeln mit gestapelter Tabelle (data-label) |
| Mobile Board und Legacy-Board einschließlich Recovery | `internal/ui/board.html`, `boardtask.html`, `mobileboard.html`, `mobile.css` | **Desktop migriert** (2027-01-02): Penpot „04 Seiten“ → „Board · Desktop“/„Board · Recovery“; Pilot-Scope auf `/board`; Karten-Partial `boardTask` mit 3 Fixtures und Real-Seiten-Byte-Parität (TestBoardTaskFixturesErscheinenInProduktion), Stories `board.stories.js` mit jsdom-Gegenprobe; **mobiles Board nachgeholt** (2027-01-02): Markup bytegleich aus der Inline-Form in `mobileboard.html` extrahiert (Partiale `mobileBoardNewTask`/`mobileBoardTask`/`mobileBoardColumn`/`mobileBoard`; in `page()` in board.go und `fixtureTemplates()` registriert; Wrapper und `{{if .Mobile}}`-Guard in board.html bleiben, mobileTeil greift weiter), Render-Diff über fünf Szenarien byte-identisch, alle mobilen Bestands-Tests unverändert grün; 9 Fixtures aus geteilten Beispieldaten (mobileBoardBeispielDaten spiegelt TestMobileBoardSpaltenUndAktionen) mit Byte-Parität auf Template- und Handler-Ebene (TestMobileBoardFixturesErscheinenInProduktion), Stories `mobil-board.stories.js` (12) mit jsdom-Gegenprobe `mobil-board.test.js` im Scope data-mobile="board"; Penpot „08 · Mobil Board“ verifiziert, fehlendes geöffnetes Anlege-Formular als „Mobil Board · Anlegeformular“ (x=18000, „04 Seiten“) ergänzt; Recovery als Warnkarte umgebaut, mobile.css-Haken (.stranded .col/.task) erhalten; seit dem B6-Slice (2027-01-02) liegt das Recovery-Markup bytegleich im Partial `boardStranded` (`boardrecovery.html`) mit Fixture `board-stranded` und Story `Recovery`. **Erledigt (2027-01-02):** B5-Fanout-Real-Seiten-Parität (echtes Registry-Szenario in TestBoardTaskFixturesErscheinenInProduktion) und B6-eigene Recovery-Story; die Board-Stories sind seit dem Gate-Ausbau im Browser-Gate (Story-Gate, jetzt 94 IDs/188 Checks) grün. **Offen:** Fanout-Zeile der mobilen Karte ohne eigenes Fixture (wie B5, Desktop-Parität jetzt belegt), Responsive-Prüfung über die zwei Gate-Viewports hinaus **erledigt** (2027-01-02: produktive Browser-Prüfung auf /board über sechs Breiten 320–1440px; das Storybook-Gate bleibt bei zwei Viewports) |
| Kontext-Shell, Controls, Tabs, Markdown und Explain | `internal/ui/kontextshell.html` (Partiale `ctxShellHeader`, `ctxControls`, `ctxTabs`), `internal/ui/kontext.html` | **Shell nachgeholt** (2027-01-02): Header mit Eyebrow/Titel/Subtitle, das Controls-GET-Formular (Rollen-/Format-/Sicht-Selects mit onchange-Submit, Desktop-Link über `kontextURL`, noscript-Knopf, Roles-Guard) und die Tabs-Navigation sind aus der Inline-Form in `kontext.html` in eigene Partiale nach `kontextshell.html` extrahiert (eigene Datei wie `mobilecards.html`/`boardtask.html`; in `page()` in aufgaben.go und `fixtureTemplates()` registriert). Markup bytegleich: alle Kontext-Bestands-Tests unverändert grün, zusätzlich Byte-Vergleich alt gegen neu über sieben Shell-Zustände (messages mit KB, ohne Rollen, Fehler, Explain, Desktop/Markdown, ohne View, KB-Fehler). 6 Fixtures aus geteilten Beispieldaten (`kontextShellBeispielDaten`, spiegelt das Kontext-Testprojekt 104/dev/backlog, URLs über `kontextURL` wie die Produktion) mit Byte-Parität auf Template- und Handler-Ebene (TestKontextShellFixturesErscheinenInProduktion); Stories `kontext-shell.stories.js` (9 Stories) mit jsdom-Gegenprobe `kontext-shell.test.js`. Die Storybook-Hüllen spiegeln Controls/Tabs nicht mehr von Hand: `desktopPrototype()` und der Loading-Interaktionstest kombinieren die Shell-Fixtures. Penpot „04 Seiten“ → **„Kontext · Shell“** (x=16500, 1440×900: App-Shell mit aktivem Nav-Punkt „Aufgaben“ — produktiv ist im Kontext Aufgaben aktiv —, ctx-Header mit Eyebrow „AUFGABE / KONTEXT“, Controls-Zeile Rolle/Format/Sicht mit Desktop-Link, Tabs mit aktivem „Kontext“); der Prototyp „Proto / Kontext / Desktop“ auf „03 Kontext“ zeigt Header/Controls/Tabs bereits als Komponentenprototyp (ohne Sicht-Select und ohne App-Shell), das neue Board ist deshalb kein Duplikat. **Produktive Seite seit D1 (2027-01-02) partiabel:** Markdown-/Explain-Darstellung, Listen-Köpfe, Fußnoten, Zustands-Hüllen und Takeover-Fußnoten liegen bytegleich in `kontextstates.html` (12 Partiale, 15 Fixtures, Parität auf Template- und Handler-Ebene — Details im Abschnitt „Kontext-Zustände produktiv partiabel (D1, 2027-01-02)“). **Storybook-seitig seit D2 (2027-01-02) auf die D1-Fixtures umgestellt (#36–#39):** `empty()`/`errorState()`, Listen-Köpfe und Fußnoten in `context.js` rendern aus den Fixtures; die zwei seit D1 roten strukturellen Proben in `context.test.js` sind angepasst und grün (Testnamen im D2-Abschnitt). Bewusst inline bleiben die Hüllen ohne eigenes Partial (mobile Titelzeile, Device-Rahmen, KB-Überschrift mit Zählern, Takeover-Knopf/-Panel, Matrix-Fußnote) sowie die Interaktions-Bindung `bindKbInteractive` |
| Weitere Kontext-Zustände und KB-Fehlerfälle | `internal/ui/kontextstates.html` (Partiale `ctxStateNoRole`, `ctxStateError`, `ctxExplainReport`, `ctxListHeading`, `ctxMarkdownBlock`, `ctxTokensFootnote`, `ctxExchangeFootnote`, `ctxKbError`, `ctxKbEmpty`, `ctxTakeoverModeNote`, `ctxTakeoverReadonlyNote`, `ctxTakeoverNoneNote`), `internal/ui/kontext.html` (Ketten und bewusste Inline-Reste) | **produktiv seit D1 (2027-01-02) partiabel**: bytegleiche Extraktion mit Render-Diff über zwölf Zustände (define- und Vollseiten-Ebene), 15 Fixtures mit Byte-Parität auf Template- und Handler-Ebene (TestKontextZustaendeFixturesErscheinenInProduktion); bewusst inline geblieben: If/Else-Ketten und Datenfluss-Logik, KB-Überschrift mit Zählern, AlreadyReferenced-Fußnote, Takeover-Knopf/-Panel (data-action-Haken) und die Schluss-Hülle „Kontext ist nicht verfügbar“ (außerhalb des D1-Scopes, kein Storybook-Gegenstück). **Storybook-Seite seit D2 (2027-01-02) umgestellt:** `empty()` → `kb-empty`, `errorState()` → `state-error`-Hülle (parametrisiert) + `error-actions`, `desktopPrototype()` → `list-heading-messages`/`exchange-footnote`/`takeover-readonly-note`, `mobilePrototype()` → `list-heading-messages` (bewusste Angleichung: mobil zeigt jetzt wie produktiv „4 EINTRÄGE“), `kbInteractive()` → `takeover-mode-note-create`; `states.stories.js`/`prototypes.stories.js`/`takeover.stories.js`/`kb.stories.js` nutzen die umgestellten Helfer unverändert weiter (Story-IDs unverändert, `stories.test.mjs`-Gate grün). **Seit D3 (2027-01-02) haben alle 15 D1-Fixtures Story-Nutzung:** die sechs D2-Umstellungen plus die neun übrigen (`state-no-role`, `explain-report`, `list-heading-blocks`, `markdown-block`, `tokens-footnote-messages`/`-markdown`, `kb-error`, `takeover-mode-note-append`, `takeover-none-note`) in der einen Matrix-Story `ZustaendeMatrix` (`states.stories.js`, Details im D3-Abschnitt). Offen bleiben die bewusst inline gebliebenen Hüllen (Details im D2-Abschnitt) |
| ADR-Liste, Detail, Editor, Graph und Historie | `internal/ui/adrs.html`, `adrs.go`, `adrgraph.go`, `markdown.go`, `chrome.html` (body-Klasse), `app.css` (Overrides ab „ADR-Liste, Detail, Editor, Graph und Historie“) | **Gestaltung migriert** (2027-01-02) nach **Muster B** (Pilot-Scope + CSS-Overrides), weil die Pin-Dichte hoch ist: Tests pinnen `class="adr-eintrag on"` (TestADRSeiteListetZeitverlaufUndVerlinktDetail), die SVG-Graph-Klassen `<svg class="adr-graph"`, `adr-graph-edge outgoing/incoming`, `adr-graph-node central/missing` (TestADRBeziehungsgraphZeigtRichtungenUndFehlendeZiele), das Maskierungsverhalten (TestADRSeiteMaskiertRohesHTML), die Filterfelder `name="q"/"status"/"topic"/"from"/"to"` mit `method="get"` (TestADRFilterNachStatusThemaVolltextUndDatum) und alle JS-Haken `createADR`/`editADR`/`replaceADR` mit den Routen `/api/adr/*` (TestADRSchreibvorgängeÜberHTTP). `adrs()` setzt `d.Pilot = true` für Liste und Detail (Muster wie problemeVoll/einstellungen); Markup, Stil-Block (define „stil“ inklusive @media) und Graph-Layout von adrs.html/adrgraph.go bleiben unverändert, die Gestaltung kommt über `body.pilot.adr`-Overrides in app.css. Einzige Markup-Ergänzung als Muster-A-Element: Pilot-Header mit Eyebrow „PROJEKT / ADR“ ({{if .Pilot}}-Guard in adrs.html), in den die bisherige h1 gewandert ist (Text bytegleich, nur der Ort neu; der Listen-Hinweis als pilot-subtitle). `markdown.go` bleibt unverändert — es rendert ausschließlich die ADR-Seite (einziger Aufrufer ist adrs.go), das Escaping-Verhalten ist gepinnt. Penpot „04 Seiten“ → **„ADR-Liste · Desktop“** (x=13500, 1440×900: Shell mit aktivem Nav-Punkt „ADR“ (§, Name aus chrome.html), Seitenkopf via `storage.mkPageHeader`, ADR-Liste mit aktivem Eintrag, Filter-Karte, Anlege-Karte, Zeitverlauf, Übersichtskarten) und **„ADR-Detail · Desktop“** (x=15000, 1440×900: Metadaten, Verknüpfungen, Beziehungsgraph mit eingehender/ausgehender Kante und zentralem Knoten, Änderungsverlauf) — Live-Pille bewusst entfernt, die ADR-Seite ist nicht live. **Scope-Entscheidung:** chrome.html vergibt der Seite die seitenspezifische body-Klasse `adr` (`<body class="pilot adr">`); alle neuen Overrides in app.css stehen unter `body.pilot.adr`, damit die übrigen Pilot-Seiten nicht unbeabsichtigt voreinander übernehmen. **Vertragsanpassung:** Die Negativprobe auf /adr/ in TestProblemeVollseiteTraegtDenPilotScope ist entfallen — /adr/ trägt jetzt gewollt den Pilot-Scope, und es gibt keine Legacy-Vollseite mehr (alle Vollseiten: /, /sprint, /board, /aufgabe, /lauf/, /probleme, /einstellungen, /adr); die Fragment-Negativprobe auf /teil/probleme bleibt als Wächter erhalten, der neue Test TestADRSeiteTraegtDenPilotScope pinnt den Scope auf /adr/ und /adr/0001. **Markup-Klassen Bestand, keine Partial-Parität, keine neuen Stories** (Katalogstand 96/93 unverändert); alle Bestands-Tests grün; Browser-/Responsive-Prüfung der Overrides **erfolgt** (2027-01-02, produktiv, sechs Breiten; Overflow-Fixe an .pilot-header und h1); der Editor (Bearbeiten-/Ersetzen-Dialoge des Details) ist in Penpot nur über die Anlege-Karte der Listen-Seite als Beispiel enthalten, eine eigene Editor-Darstellung im Detail-Board bleibt offen |
| Einstellungen und Workflow-Detail | `internal/ui/einstellungen.html`, `detail.html`, `einstellungen.go`, `chrome.html` (body-Klasse), `app.css` (Overrides ab „Einstellungen und Workflow-Detail“) | **Gestaltung migriert** (2027-01-02) nach **Muster B** (Pilot-Scope + CSS-Overrides), weil die Pin-Dichte hoch ist: Tests pinnen `class="on"`, die Inline-Farbe `border-left:3px solid {{farbe …}}` (TestFarbenSindAbgeleitetUndStabil), `id="spec"`/`id="brief"`, die `g-*`/`k-*`-Felder und `nur-*`-Zeilen des Gate-Editors (TestGateEditorHatTypischeFelder, TestGateEditorKenntJudge), alle `onclick`/`onsubmit`-Haken und JS-Funktionsnamen (neuAnlegen, eintragSpeichern, eintragWeg, briefSpeichern, gateSpeichern, spalteWeg u. a.). `einstellungen()` setzt `d.Pilot = true` für alle Unterseiten (Muster wie problemeVoll); Markup und Stil-Blöcke von einstellungen.html/detail.html bleiben bytegleich, die Gestaltung kommt über `body.pilot`-Overrides. Einzige Markup-Ergänzung als Muster-A-Element auf der Übersichtsseite: Pilot-Header mit Eyebrow „PROJEKT / EINSTELLUNGEN“ ({{if .Pilot}}-Guard in einstellungen.html). Penpot „04 Seiten“ → **„Einstellungen · Desktop“** (x=10500, 1440×900) und **„Workflow-Detail · Desktop“** (x=12000, 1440×900): Shell mit aktivem Nav-Punkt „Einrichten“ (⚙, Name aus chrome.html), Seitenkopf via `storage.mkPageHeader` mit Eyebrow „PROJEKT / EINSTELLUNGEN“ — Live-Pille bewusst entfernt, die Einstellungsseiten sind nicht live (TestEinstellungenSindNichtLive) —, links die Gruppenliste mit aktivem Eintrag und den abgeleiteten Spalten-/Gewerk-/Agenten-Farben (FNV-1a-Hash wie `farbe` in pages.go, im Board als Hex gespiegelt), rechts exemplarisch das Projekt-Detail bzw. das Spalten-Detail mit Gate-Editor (Kante doing→done, Gate „tests“ vom Typ cmd mit Kommando-Feld). **Scope-Entscheidung:** chrome.html vergibt der Seite die seitenspezifische body-Klasse `einstellungen` (`<body class="pilot einstellungen">`); alle neuen Overrides in app.css stehen unter `body.pilot.einstellungen`, damit Aufgabe, Kontext und Einstellungen nicht unbeabsichtigt voreinander übernehmen. Bewusst **geteilt** mit dem Aufgaben-Slice bleiben die generischen `body.pilot`-Regeln für `.zwei`/`.liste`/`.liste .gruppe`/`.liste a(.on)`: Sie geben der Gruppenliste dieselbe Karten-Optik wie der Aufgabenliste; die gepinnte Inline-Farbe bleibt als linke Kante erhalten. **Wechselwirkung in der Review erledigt (2027-01-02):** TestProblemeVollseiteTraegtDenPilotScope pinnte /einstellungen zunächst als „nicht im Pilot-Scope“; die Negativprobe lag danach auf /adr/ und ist mit der ADR-Migration (2027-01-02) entfallen — sämtliche Vollseiten tragen jetzt den Pilot-Scope, Wächter ist die Fragment-Negativprobe auf /teil/probleme. Der Test TestEinstellungenTraegtDenPilotScope pinnt den gewollten Scope auf /einstellungen, /einstellungen/projekt und /einstellungen/spalte/doing. **Markup-Klassen Bestand, keine Partial-Parität, keine neuen Stories** (Katalogstand 96/93 unverändert); alle Bestands-Tests grün; Browser-/Responsive-Prüfung der Overrides **erfolgt** (2027-01-02, produktiv; Overflow-Fixe an .zwei und .feld .zeile, aria-label an #spec/#brief) |
| Probleme: Sidebar, Tabelle, Empty und Error | `internal/ui/probleme.html`, `probleme.go`, `app.css` (Overrides ab „Probleme“), `chrome.html` | **Gestaltung migriert** (2027-01-02) nach **Muster B** (Pilot-Scope + CSS-Overrides), weil das Fragment „teil“ von **jeder** Seite geladen und umfangreich gepinnt ist (TestProblemeFragmentLeer, TestProblemeFragmentVerlinktDenLauf, TestProblemeSindMaskiert, TestProblemeSeiteZeigtAlle, TestProblemeSpalteLaedtLive, TestProblemeFehlerLeertDieZahl, TestModellKonfliktVerweistAufDenAgenten, TestMobileProblemzaehlerIstOOBZiel): Fragment-Markup **bytegleich**, `problemeTeil` setzt **kein** Pilot-Flag (OOB-Zähler `hx-swap-oob` und `id="mobile-probleme-zahl"` genau einmal bleiben Pflicht); nur `problemeVoll` setzt `d.Pilot = true`. Penpot „04 Seiten“ → **„Probleme · Desktop“** (x=9000, 1440×900): Shell mit aktivem Nav-Punkt „probleme“ und Zähler, Seitenkopf mit Eyebrow „PROJEKT / PROBLEME“, Aside-Beispielkarten mit Severity-Kanten, Problemtabelle als Karte mit allen sieben Problemarten als Beispielzeilen. Die Vollseite nutzt Muster-A-Elemente (Pilot-Header, `.card` + `.ds-table` mit `data-label` für die Stapelansicht); die gepinnte Zeilenklasse bleibt als Hook erhalten (`<tr class="problem">`, TestProblemeSeiteZeigtAlle). Empty über `.hint`, Error über die Shell-Fehlerbox `body.pilot .err` (Fragment-Fehlerzweig unverändert). **Neu festgelegt:** Severity-Kanten sev1..sev7 als semantische Tokens in `app.css` (danger: run_failed, gate_rejected; warning: deferred, budget_limit, tool_denied, model_mismatch/model_conflict; info: drift; sev2 bestand bereits) — im Penpot-Board gespiegelt, **Design-Review offen; Browser-Prüfung erfolgt** (2027-01-02, produktiv). Karten-Text in Textfarbe statt Akzent, Zähler gedämpft. **Markup-Klassen Bestand, keine Partial-Parität, keine neuen Stories** (Katalogstand 96/93 unverändert); neuer Scope-Test TestProblemeVollseiteTraegtDenPilotScope; alle Bestands-Tests grün; Browser-/Responsive-Prüfung der Overrides **erfolgt** (2027-01-02, produktiv) |
| Aufgaben-Detail außerhalb des Kontexts | `internal/ui/aufgaben.html`, `app.css` (Overrides ab „Aufgabenseite“) | **Gestaltung migriert** (2027-01-02): Pilot-Scope für alle Reiter (vorher nur Kontext); Penpot „04 Seiten“ → „Aufgabe · Desktop“; Kopf mit Eyebrow neu, Titel-Eingabe ohne Inline-Stil; die Bestands-Klassen (.zwei/.liste/.inhalt/.reiter/.abschnitt/.neu) bleiben als Hooks erhalten (Kontext-Ausblendung, `class="on">Verlauf`, titel/data-alt, textarea[data-section]) und werden über body.pilot-Overrides in app.css gestaltet — **Markup-Klassen Bestand, keine Partial-Parität** (bewusst, pin-dichte Seite); alle Bestands-Tests grün; Browser-/Responsive-Prüfung der Overrides **erfolgt** (2027-01-02, produktiv; Overflow-Fixe an .zwei/.reiter/.neu/.lage code) |
| Verlauf, Läufe, Filter und Transkript | `internal/ui/laeufe.html`, `verlauf.html`, `app.css` (Overrides ab „Läufe und Verlauf“) | **Gestaltung migriert** (2027-01-02): Pilot-Scope auf `/lauf/` und `/lauf/<id>`; Penpot „04 Seiten“ → „Läufe · Desktop“; Pilot-Header neu, Liste nutzt die generische `.ds-table` (aus Slice 1) in `.card` mit data-label für die Stapelansicht; Filter als Karte; Markup und Stil-Blöcke von laeufe.html/verlauf.html bleiben wegen der Pins unverändert (`.richter`/.rot`-Regeln, `class="modell mismatch"`, Chat-Blasen) und werden über body.pilot-Overrides gestaltet — **Markup Bestand, keine Partial-Parität** (bewusst); alle Bestands-Tests grün (TestLaufansicht*, TestLaufSeite*, TestRichterlaufIstGekennzeichnet u.a.); Browser-Prüfung **erfolgt** (2027-01-02, produktiv; Filter-Umbruch per flex-wrap gefixt). Achtung: CSS-Kommentare dürfen keine literalen Klammern enthalten (TestPilotStylesheetWirdEingebettet zählt sie naiv) |

Diese Bestandsbereiche werden nicht stillschweigend als „Design System“
umetikettiert. Sie werden entweder bewusst in den Penpot-Piloten aufgenommen
oder als Legacy mit eigenem Migrationsplan geführt.

## Seiten-Migration: Sprint-Liste (Penpot „04 Seiten“)

Erste Seite außerhalb des bisherigen Piloten, die den kompletten Workflow aus
ADR 0034 durchlaufen hat (2027-01-02). Penpot-Boards: **„Sprint-Liste ·
Desktop“** (1440×900) und **„Sprint-Liste · Mobil“** (390×1500, scrollende
Seite) auf der neuen Seite „04 Seiten“ der Datei „Startseite Pilot“.

| # | Baustein | Go / CSS | Storybook | Status und offene Prüfung |
|---:|---|---|---|---|
| L1 | Listen-Kopf (Eyebrow/Titel/Untertitel/Live-Pill) | Partial `sprintListeHeader` in `sprintheader.html`, `.pilot-header` | Story `ListenKopf` in `sprint-start.stories.js`, Fixture `sprint-liste-header` | **strukturell geprüft** (seit dem Header-Slice 2027-01-02): Markup bytegleich aus der Inline-Form in `sprints.html` ins Partial extrahiert, Fixture bytegleich auf Template- und Handler-Ebene (TestSprintHeaderFixturesErscheinenInProduktion); Start-Header, Leer-Zustand und Detail-Header haben seit demselben Slice eigene Stories (`sprint-start.stories.js`) |
| L2 | Tabellen-Karte mit Kopfzeile und Trennlinien | `.card`, `.ds-table` in `app.css` | `sprint-liste.stories.js` (Tabellenkontext) | **strukturell geprüft** (jsdom); Browser-/Responsive-Prüfung offen |
| L3 | Zeile laufend | `sprintListeZeile` + `Badge()` (info) | Story `Laeuft`, Fixture `sprint-liste-zeile-laeuft` | **strukturell geprüft**; Byte-Parität gegen die gerenderte Liste |
| L4 | Zeile offen (Kosten unbekannt) | `Badge()` (neutral), `.muted` | Story `Offen` | **strukturell geprüft**; Byte-Parität |
| L5 | Zeile fertig | `Badge()` (success) | Story `Fertig` | **strukturell geprüft**; Byte-Parität |
| L6 | Zeile geschlossen | `Badge()` (neutral) | Story `Geschlossen` | **strukturell geprüft**; Byte-Parität |
| L7 | Zeile kaputt (Fehlertext als title) | `Badge()` (danger, Title) | Story `Kaputt` | **strukturell geprüft**; Byte-Parität; `title` an Name und Badge neu gegenüber Legacy (dort an Name und Status-Span) |
| L8 | Anlegeformular (4 Felder + Primary-Knopf) | `.form-grid`, `.field`, `dsButton` | über Fixtures von Feld/Button abgedeckt | **abgedeckt**; eigene Formular-Story offen; Sprungziel `id="anlegen"` und JS-Verhalten unverändert gepinnt |
| L9 | Gestapelte Tabelle bei ≤640px | `.ds-table` Media Query mit `data-label` | keine eigene Story | **Drift/unklar**: nur CSS + Penpot-Board „Mobil“; Stapelansicht in der produktiven Browser-Prüfung (2027-01-02) bei 320/390/640px auf /sprint, /lauf/ und /probleme ohne Overflow verifiziert; bewusst **kein** `data-mobile`-Scope (TestMobileScopeNurStartUndBoard) |
| L10 | Generische Fehlerbox im Pilot-Scope | `body.pilot .err` | keine | **abgedeckt** (CSS), Story offen |

Nachweise: `TestSprintListeFixturesErscheinenInProduktion` (Byte-Parität aller
fünf Zeilen gegen die mit denselben Daten gerenderte Seite),
`TestSprintListeBadgeDesignSystem` (Statusreihenfolge und Töne),
`TestSprintListeZeigtKaputteDatei` und `TestSprintListeUndAnlegen`
(Bestandsverhalten), `storybook/src/sprint-liste.test.js` (jsdom-Struktur,
Badge-Töne, title-Übertragung, Story-Referenzen). Das Status-Partial `dsStatus`
wurde um ein optionales `title`-Attribut erweitert (leeres Title rendert
bytegleich wie bisher; Bestands-Fixtures unverändert).

### Board (2027-01-02)

Penpot-Boards: **„Board · Desktop“** (1440×900, Spalten mit abgeleiteter
Staatsfarbe als obere Kante, Anlege-Karte, Hinweis) und **„Board · Recovery“**
(Warnkarte für gestrandete Spalten) auf „04 Seiten“. Der mobile Scope „board“
bleibt unverändert (TestMobileScopeNurStartUndBoard); sein Markup ist seit
dem Mobil-Board-Slice (2027-01-02) bytegleich in `mobileboard.html`
extrahiert (siehe Abschnitt „Mobil Board“ unten).

| # | Baustein | Go / CSS | Storybook | Status und offene Prüfung |
|---:|---|---|---|---|
| B1 | Seiten-Kopf und Anlege-Karte | `board.html`, `.pilot-header`, `.card`, `.form-grid.zwei` | über Feld/Button-Fixtures | **abgedeckt**; `id="neu-id"`/`neu-titel`, `anlegen(event)` und NextID-Vorschlag gepinnt (TestAufgabeAnlegenUeberDasBoard) |
| B2 | Spaltenraster mit Staatsfarben | `.board-grid`, `.board-col` (border-top-color inline via `farbe`) | keine eigene Story | **abgedeckt** (CSS); die abgeleiteten HSL-Farben liegen außerhalb der Token-Sets — bewusste Ausnahme, in der Matrix sichtbar |
| B3 | Aufgabenkarte backlog (Zug + Weiter + Kontext) | Partial `boardTask` (`boardtask.html`), `boardTaskDaten` | Story `Backlog`, Fixture `board-task-backlog` | **strukturell geprüft**; Real-Seiten-Byte-Parität (TestBoardTaskFixturesErscheinenInProduktion) |
| B4 | Aufgabenkarte Endzustand (ohne Weiter) | `boardTask` mit `.End` | Story `Endzustand`, Fixture `board-task-end` | **strukturell geprüft**; Real-Seiten-Byte-Parität; TestKeinWeiterImEndzustand gepinnt |
| B5 | Aufgabenkarte mit Fanout | `boardTask` mit `.Fanout` | Story `Fanout`, Fixture `board-task-fanout` | **strukturell geprüft mit Real-Seiten-Parität** (2027-01-02): TestBoardTaskFixturesErscheinenInProduktion baut ein echtes Registry-Szenario auf /board — Übergang review→done mit `fanout` (["sec","security"]) und Quorum-Gate (`review.${role}.md`); showBoard füllt BoardView.Fanout über fanoutView, das die Artefaktdateien je Rolle im Aufgabenverzeichnis über gate.Tally zählt (sec geliefert, security offen → Have 1, Total 2, Open ["security"], Züge doing/done über Config.AllowedNext in Spaltenfolge); die gerenderte Karte ist bytegleich zum Fixture (Negativprobe: ohne Artefaktdatei schlägt der Test fehl) |
| B6 | Gestrandete Spalten (Recovery) | Partial `boardStranded` (`boardrecovery.html`), `.stranded-card` Warnkarte, `recoverState`/`removeState` unverändert | Story `Recovery`, Fixture `board-stranded` | **strukturell geprüft** (2027-01-02): Markup bytegleich aus der Inline-Form in board.html in das eigene Partial `boardStranded` nach `boardrecovery.html` extrahiert (Render-Diff über fünf Szenarien byte-identisch; in `page()` in board.go und `fixtureTemplates()` registriert, Allowlist erweitert; Stranded-Guard und Leerzeilen bleiben an der Aufrufstelle); Byte-Parität auf Template- und Handler-Ebene (TestBoardRecoveryFixtureErscheinenInProduktion, Handler-Szenario wie TestGestrandeteStehenAufDerSeite); TestGestrandeteStehenAufDerSeite (recoverState(/removeState() und mobile.css-Haken (.stranded .col/.task) unverändert grün; Story `Recovery` ausschließlich aus dem Fixture mit jsdom-Gegenprobe, im Browser-Gate (188 Checks) ohne Befund |
| B7 | Mobiles Board | `mobileboard.html` (Partiale `mobileBoardNewTask`, `mobileBoardTask`, `mobileBoardColumn`, `mobileBoard`), `board.html` (`{{if .Mobile}}`-Guard + Wrapper), `mobile.css` | `mobil-board.stories.js` (12 Stories), Fixtures `mobile-board-*` (9) | **strukturell geprüft**: Markup bytegleich aus der Inline-Form in eigene Partiale extrahiert (Render-Diff über fünf Szenarien identisch, mobile_test.go unverändert grün); Byte-Parität auf Template- und Handler-Ebene (TestMobileBoardFixturesErscheinenInProduktion); jsdom-Gegenprobe im Scope data-mobile="board". Penpot „02 Prototype“ → „08 · Mobil Board“ verifiziert (Spalten, Karten in backlog/review/done, Leerzustände); das geöffnete Anlege-Formular fehlte dort und ist als „Mobil Board · Anlegeformular“ (390×844, x=18000) auf „04 Seiten“ ergänzt. Offen: Fanout-Zeile ohne eigenes Fixture (Desktop-Real-Seiten-Parität seit dem B5-Slice (2027-01-02) belegt), Responsive-Prüfung über die zwei Gate-Viewports hinaus **erledigt** (2027-01-02, produktive Browser-Prüfung auf /board über sechs Breiten), keine LightDark-Matrix über dem ID-tragenden Formular |

Nachweise: `TestBoardTaskFixturesErscheinenInProduktion` (Real-Seiten-Byte-
Parität backlog, Endzustand und — seit dem B5-Slice (2027-01-02) — Fanout in
einem echten Registry-Szenario mit Quorum-Gate), `TestBoardRecoveryFixtureErscheinenInProduktion`
(seit dem B6-Slice (2027-01-02): Byte-Parität der Recovery-Warnkarte auf
Template- und Handler-Ebene), `storybook/src/board.test.js` (jsdom:
Verhaltens-Haken, move-Signatur, Endzustand ohne Weiter, Fanout-Zeile,
Zug-Reihenfolge, Recovery-Haken recoverState/removeState), Bestands-Tests
unverändert grün (TestBoardZeigtDasBoard, TestWeiterKnopfNenntKeinZiel,
TestGestrandeteStehenAufDerSeite, TestMobileBoardSpaltenUndAktionen u.a.);
`TestPilotLeerzustandUndScope` erwartet den Pilot-Scope jetzt auf /board.
Die Partial-Dateien `boardtask.html` und `boardrecovery.html` sind bewusst
separat, damit der Generator sie ohne das kollidierende `define "stil"` der
board.html parsen kann (html/template duldet keine mehrfachen Definitionen).

### Mobil Board (2027-01-02)

Partial-Extraktions-Slice wie mobilecards.html/boardtask.html/sprintcards.html:
Der Inhalt der mobilen Board-Sektion ist bytegleich aus der Inline-Form in
`board.html` in eigene Partiale nach `internal/ui/mobileboard.html` ausgelagert
(`mobileBoardNewTask` für die Anlege-Klappe, `mobileBoardTask` für die Karte,
`mobileBoardColumn` für die Spalte, `mobileBoard` als Komponist); `board.html`
ruft nur noch `{{template "mobileBoard" .}}` auf, Wrapper
(`<div class="mobile-board">`, `<div class="legacy-board">`) und der
`{{if .Mobile}}`-Guard bleiben, sodass `mobileTeil` und alle Pins weiter
greifen. Karten und Spalten teilen die Datenhelfer mit dem Desktop
(`boardTaskDaten`/`boardTaskData` für beide Karten-Partiale,
`mobileBoardColumnData` für die Spalte). Der Whitespace-Vertrag der Defines
(jeder define beginnt direkt mit seinem ersten Tag und endet direkt nach dem
letzten; Trim-Marker an den define-Anfängen und kein Zeilenende nach dem
letzten Define verhindern Root-Text-Lecks) hält die gerenderte Seite
byte-identisch — bewiesen per Render-Diff über fünf Szenarien gegen den Stand
vor der Extraktion (Handler-Szenario aus TestMobileBoardSpaltenUndAktionen,
leeres Board, Gestrandete/Recovery, Template-Ebene mit Fanout und Leerzustand,
Guard-Negativfall ohne Mobile): alle fünf Ausgaben byte-identisch. `mobile.css`
und die Board-CSS bleiben unangetastet, keine neuen data-mobile-Scopes, keine
CSS-Kommentare mit literalen Klammern.

9 Fixtures aus geteilten Beispieldaten (`mobileBoardBeispielDaten` spiegelt
TestMobileBoardSpaltenUndAktionen: Aufgaben 109/107/108/104/105 mit Zügen über
ready/design/doing/review/done, Züge je Aufgabe über `Config.AllowedNext` wie
im Handler, NextID-Vorschlag 110 über den produktiven Helfer `nextID`) mit
Byte-Parität auf Template- und Handler-Ebene
(`TestMobileBoardFixturesErscheinenInProduktion`); Stories
`mobil-board.stories.js` (12 Stories: Playground, Gesamtes Board,
Anlegeformular, drei Karten-, vier Spalten-Zustände, Matrix, LightDark) mit
jsdom-Gegenprobe `mobil-board.test.js` im Scope data-mobile="board",
ausschließlich aus generierten Fixtures. Bewusst keine kombinierende
LightDark-Matrix über dem ID-tragenden Anlegeformular (doppelte IDs
`mobile-neu-id`/`mobile-neu-titel`, offener Punkt aus dem Sprint-Detail-Slice);
die ID-freien Karten-/Spalten-Fixtures tragen Matrix und LightDark-Story.
Penpot: „02 Prototype“ → **„08 · Mobil Board“** (390×844, x=10500) verifiziert
— Spalten mit Zählern, Karten in backlog/review/done inklusive
Aktionsreihenfolge (Züge vor ▸ weiter vor Kontext, im Endzustand nur Kontext)
und Leerzustände sind designt, deckungsgleich mit dem Test-Szenario; das
geöffnete Anlege-Formular (Kennung mit NextID-Wert 110, Titel mit Platzhalter,
secondary Submit „Anlegen“) fehlte dort und ist als **„Mobil Board ·
Anlegeformular“** (390×844, x=18000 auf „04 Seiten“, idempotent über
`storage.mkMobilBoardAnlegeformular` mit findShapes→remove) ergänzt.
**Offen:** die Fanout-Zeile der mobilen Karte hat kein eigenes Fixture
(Desktop-Real-Seiten-Parität für Fanout seit dem B5-Slice (2027-01-02) über
TestBoardTaskFixturesErscheinenInProduktion belegt); Responsive-Prüfung über
die zwei Gate-Viewports hinaus. Die Stories sind seit dem Gate-Ausbau im
Browser-Gate (Story-Gate `stories.test.mjs`, jetzt 94 IDs/188 Checks) grün.

### Sprint-Detail-Hüllen (2027-01-02)

Partial-Extraktions-Slice wie mobilecards.html/boardtask.html/kontextshell.html:
Die Inline-Sektionen der Sprint-Detailseite (Lauf-Karte, Budget-Karte mit
budget-alert, Planungs-Karte inkl. value-cards und der gemeinsame
Metrik-Block) sind bytegleich in eigene Partiale nach
`internal/ui/sprintcards.html` ausgelagert; `sprints.html` ruft sie nur noch
auf. Die Aufgabenzeilen-Partiale `sprintTask`/`runningTasks` bleiben in
`sprints.html` und werden von den Hüllen eingebunden, nicht dupliziert. Die
CSS-Sektion in `app.css` (body.pilot .planning-card/.running-card/.metric-card/
.budget-alert usw.) bleibt unangetastet; keine neuen data-mobile-Scopes.
Penpot-Designquelle: „02 Prototype“ → „02 · Geplant“, „03 · Laeuft“,
„04 · Kostenlimit“ (vorhanden, kein Ergänzungs-Board auf „04 Seiten“ nötig;
nächstes freies x dort wäre 18000).

| # | Baustein | Go / CSS | Storybook | Status und offene Prüfung |
|---:|---|---|---|---|
| S1 | Lauf-Karte (Fortschritt, Badge, Metriken, Aktionen, Aufgabenliste) | Partial `sprintRunningCard` (`sprintcards.html`), `app.css` | Story `Laufkarte`, Fixture `sprint-running-card` | **strukturell geprüft**: Byte-Parität auf Template- und Handler-Ebene (TestSprintKartenFixturesErscheinenInProduktion); Bestands-Pins in ui_test.go unverändert grün |
| S2 | Budget-Karte mit budget-alert (Kostenlimit) | Partial `sprintBudgetCard`, `.budget-alert` | Story `BudgetkarteKostenlimit`, Fixture `sprint-budget-card` | **strukturell geprüft**: Byte-Parität Template + Handler (sprint_finished mit Grund kostenlimit); `role="alert"`, Budget-anpassen-Link gepinnt |
| S3 | Planungs-Karte inkl. value-cards und Aufgaben-hinzufügen | Partial `sprintPlanningCard`, `.value-cards` | Story `Planungskarte`, Fixture `sprint-planning-card` | **strukturell geprüft**: Byte-Parität Template + Handler (Planungs-Setup der Bestands-Tests); `aktion('start')`/`aktion('close')`/`aktion('remove')`, `id="hinzu-3"`, `werte(event)`/`hinzufügen(event)` gepinnt |
| S4 | Metrik-Block (Kosten/Fortschritt/Läufe), bekannt und unbekannt | Partial `sprintMetrics` (gemeinsam für Lauf- und Budget-Karte) | Stories `MetrikenKostenBekannt`, `MetrikenKostenUnbekannt`, `MetrikenLightDark`; Fixtures `sprint-metriken-kosten-bekannt`/`-unbekannt` | **strukturell geprüft**: bekannt bytegleich auf der Handler-Laufseite; unbekannt als ausdrücklich benannter Beispielstate „fehlende Preistabelle“ bytegleich auf einer echten Seite ohne pricing.json; einzige LightDark-Story, weil die Hüllen produktive IDs tragen |
| S5 | Header/Live-Leiste, Leer-Zustand, Legacy-Detailansicht | Partiale `sprintStartHeader`/`sprintStartEmpty`/`sprintListeHeader`/`sprintRunningHeader`/`sprintBudgetHeader`/`sprintPlanningHeader` in `sprintheader.html` (Header und Leer-Zustand); Legacy-Zweig bleibt inline in `sprints.html`; `.pilot-header`, `.live-status` | Stories `sprint-start.stories.js` (8): StartHeader, LeerZustand, ListenKopf, RunningHeader, BudgetHeader, PlanningHeader, HeaderLightDark, Playground | **strukturell geprüft** (Header-Slice 2027-01-02): Header und Leer-Zustand bytegleich in `sprintheader.html` extrahiert (Render-Diff über acht Szenarien byte-identisch), 6 Fixtures mit Byte-Parität auf Template- und Handler-Ebene (TestSprintHeaderFixturesErscheinenInProduktion); das SSE-Grundskript bleibt bewusster chrome-Bestand in `chrome.html` (TestStromHaengtAmUmschlag); die Legacy-Detailansicht ist produktiv weiter erreichbar (`/` mit Sprint-Detail, `/sprint/<name>` bei geschlossenem Sprint) und bleibt bewusst ohne Stories; die ID-freien Header haben seit Paket E (2027-01-02) die LightDark-Story `HeaderLightDark` (Live-Pillen-Kontrast behoben, siehe „Produktive Browser-Prüfung“) |

Nachweise: `TestSprintKartenFixturesErscheinenInProduktion` (Byte-Parität
aller fünf Hüllen-Fixtures auf Template-Ebene über `sprintsTmpl` und auf den
echten Handler-Seiten dreier nachgebauter Szenarien), unverändert grüne
Sprint-Bestands-Tests (`TestPilotStylesheetWirdEingebettet` inkl. der
gepinnten app.css-Strings, Planung-/Lauf-/Budget-Seitentests in ui_test.go,
`TestSprintTaskPartialModusvertrag`, mobile_test.go), `TestGenerierteFixturesSindAktuell`
und `storybook/src/sprint-detail.test.js` (jsdom-Struktur, eindeutige IDs je
Fixture, Story-Referenzen). Einzige bewusste Pin-Anpassung: `components.test.js`
prüft das Feld-Partial jetzt in `sprintcards.html` statt in `sprints.html`
(dorthin ist der `dsField`-Aufruf mit der Planungs-Karte gewandert; Intent
„produktive Templates nutzen die geteilten Partials“ unverändert).

### App-Shell (2027-01-02)

Letzter inhaltlicher Block der Pilot-Migration: das Legacy-Inline-CSS der
App-Shell aus `internal/ui/chrome.html` (`{{define "kopf"}}`, bisher ein
großer `<style>`-Block mit Body-Grid `3rem minmax(0,1fr) 16rem`,
`nav.leiste`, `main#inhalt`, `aside#probleme`, `#probleme-zahl`, `.p-kopf`,
`a.karte`, `h1/h3`, `.feld`, `.punkt`, `.gate`, `.kante`, `.platz`, `.ziel`,
`.tag`, `details>summary`, `.warnung`, `button`, `input/select`, `.err`,
`.hint`, `pre`, `table/td/th`, `code`, `#out`, `#live`) ist verlagert und die
generischen Element-Stile sind unter `body.pilot` mit Design-Tokens
nachgezogen.

**Stand vorher/nachher:** Vorher trug jede Seite den kompletten Shell-CSS
inline im `<style>` von `chrome.html` (Kaskade: inline-Shell vor `app.css`
vor `mobile.css`). Nachher steht die Shell-Basis **wörtlich** am Anfang von
`internal/ui/static/app.css` (vor dem `:root`-Tokenblock, damit die
Reihenfolge Shell vor Pilot-Regeln erhalten bleibt; `mobile.css` lädt
unverändert danach). `chrome.html` behält nur ein minimales `<style>` mit
`{{block "stil" .}}{{end}}` — die seitenspezifischen Stil-Blöcke
(`define "stil"` in sprints/board/aufgaben/laeufe/einstellungen/adrs und die
zwei Inline-`<style>`-Blöcke in verlauf.html) bleiben inline, ihre gepinnten
Regeln (`.richter {`, `.rot {` in TestLaufListeHatIhreStile) sind unverändert.
Die Shell-Regel `:root { color-scheme: light dark; }` ist beim Umzug
entfallen, weil `color-scheme: light dark` bereits im `:root`-Block von
app.css stand (tokens.test.js parst den ersten `:root`-Block und erwartet
dort genau die 49 Token-Variablen — ein zusätzlicher `:root`-Block hätte den
Test gebrochen).

**Pin-Befund (Grep-Runde vor dem Umbau):** Kein Go-Test und kein
Storybook-Test pinnt Text des Inline-Shell-CSS — geprüft über ~50 Substrings
(`grid-template-columns`, `nav.leiste`, `display: contents`, `a.karte`,
`#8883`, `system-ui`, `#probleme-zahl {`, `.p-kopf`, `.gate`, `.kante`,
`.platz`, `.ziel`, `.tag`, `details>summary`, `#out`, `#live`, `Canvas`,
`ui-monospace` u. v. a.) in allen `internal/**/*_test.go` und
`storybook/src/*.test.js`. Die gepinnten app.css-Strings aus
TestPilotStylesheetWirdEingebettet (inkl. Klammer-Balance über die ganze
Datei) sind unverändert erfüllt; die Storybook-Gates sind durch die
Platzierung eingehalten (tokens.test.js: erster `:root`-Block mit 49
Variablen und erster Dark-Media-Block unverändert; context.test.js: alles
nach dem Marker „Message-/KB-Kontext“ bleibt hex-frei — die Shell-Basis mit
ihren Legacy-Hexwerten steht vor dem Marker, alle neuen Regeln nutzen
ausschließlich `var()`-Tokens; components.test.js: keine exakt gepinnten
Selektoren getroffen). Keine Vertragsanpassung nötig, kein Test still grün
gemacht.

**Kaskaden-Änderung (ehrlich benannt):** Der Seiten-`stil` steht jetzt
**vor** der Shell-Basis (vorher danach). Bei gleicher Spezifität kippt damit
der Gewinner; inventarisiert wurde genau ein Konflikt: `.fehlt textarea`
(aufgaben.html) gegen `.feld textarea` (Shell) um `border-style`. Auf
Pilot-Seiten federt `body.pilot .abschnitt.fehlt textarea` (höhere
Spezifität) beide ab, und `/aufgabe` setzt den Pilot-Scope bedingungslos —
das Risiko betrifft nur ein nicht mehr gerendertes Nicht-Pilot-Markup. Alle
übrigen Seiten-Stil-Selektoren haben höhere Spezifität als ihre
Shell-Gegenstücke und sind reihenfolgeunabhängig. Die Legacy-Sprint-Detailansicht
(`/sprint` ohne Pilot-Scope, sprints.go) wird weiterhin von der
(unveränderten) Shell-Basis gestaltet wie bisher.

**Token-Nachzüge (neu in app.css):**
- Generische Sektion nach der App-Schale: `body.pilot code` (Mono-Token),
  `body.pilot pre` (Fläche/Radius/Abstände/Größe als Tokens),
  `body.pilot details > summary` (Muted/XS, trifft u. a. das Kontext-Details
  in verlauf.html), `body.pilot input[type="checkbox"]/[type="radio"]`
  (accent-color Akzent-Token), `body.pilot #out` (Basis: am Pilot-Raster
  80px/340px ausgerichtet, Oberflächen-/Text-/Rahmen-Tokens, Mono; die
  bestehenden Media-Regeln für 900/640px bleiben, für 901–1200px ist eine
  eigene Regel 72px/300px ergänzt), `body.pilot .punkt`/`.punkt.klein`
  (Größe und Radius im 4px-Raster: 8px/4px statt bisher 9,6px/7,2px —
  bewusste Rasterangleichung, in der produktiven Browser-Prüfung (2027-01-02) ohne Overflow-Befund; die Farbe kommt
  weiterhin inline aus `farbe`).
- Kontext: `body.pilot .ctx-controls button` für den Noscript-Abschickknopf
  (einziger wirklich nackter Button auf Pilot-Seiten).
- Einstellungen/Workflow-Detail: `body.pilot.einstellungen .kante .kopf`
  (Gap-Token), `.platz` (Faint/Mono/XS), `.ziel` (Semibold-Token),
  `label.an` und `.gate label` (Muted/XS), `.g-name` (Semibold-Token);
  `body.pilot.einstellungen .feld textarea` um `font-family`
  (Mono-Token) ergänzt. Breiten (`9rem`/`20rem`/`3.5rem`) bleiben bewusst
  bei der Shell-Basis.
- ADR: `body.pilot.adr section > h3` für die Sektionsüberschriften
  (Verweise, Graph, Historie, Zeit); der Markdown-Rumpf
  (`article.adr-body`) bleibt unangetastet.

**Inventar-Ergebnis — bewusst nicht nachgezogen:** Globale
`body.pilot button`/`input`/`select`-Regeln wären spezifischer als
Seitengestaltung wie `.edit` auf dem Board und würden sie überschreiben;
alle nackten Vorkommen sind über spezifische Regeln abgedeckt
(`.zeile`/`.neu`/`.weg`/`.filter`/`.liste form`/`.ctx-controls`) oder sind
Checkboxen (jetzt mit accent-color). Nackte Tabellen kommen auf Pilot-Seiten
nicht vor (alle drei Tabellen tragen `.ds-table`); `h1` steht durchweg im
Pilot-Header (bzw. ctx-Header/mobil); `.tag` (inkl. `.zurueck`) ist auf den
beiden vorkommenden Seiten (Einstellungen, ADR) bereits migriert,
`.tag.mensch` und `.root` werden nirgends verwendet; `.warnung`, `.hint`,
`.err`, `.feld textarea` waren bereits über bestehende Overrides abgedeckt.

**Verifikation:** `go build ./...`, `go test -count=1 ./internal/ui/
./internal/registry/`, `env -u LD_LIBRARY_PATH go test -count=1 ./...`,
`cd storybook && env -u LD_LIBRARY_PATH npm test` (137/137) und
`npm run build` — nach beiden Schritten grün. Render-Vergleich über 15
Seiten-Szenarien (leeres Projekt und Verlaufs-Projekt; temporärer Go-Test,
nach der Prüfung wieder entfernt): HTML ohne `<style>`-Blöcke vor/nach der
Verlagerung und nach dem Token-Nachzug **strukturgleich** (null Differenzen
nach Normalisierung von Tempdir-Pfaden und Zeitstempeln); `mobile.css`
unverändert. Penpot „04 Seiten“ verifiziert (nur lesend): Die Shell
(Navigation, Navigationstrenner, Problemefläche, Problemetrenner, Marke,
Navigationssymbole, Problemezahl) ist auf allen Seiten-Boards designt;
„Workflow-Detail · Desktop“ enthält die nachgezogenen Detail-Elemente (Kante
Order/Ziel, Mensch-Checkbox/Label, Assign-Select, Gate-Trenner/Name/Typ/
Kommando, Spalten-Punkt) — keine Lücke, keine neuen Boards nötig.

**Offene Punkte:** Browser-/Responsive-Prüfung der neuen Overrides und der
`.punkt`-Größenangleichung (dafür gibt es wie bei allen Override-Slices
keine automatischen Baselines; `npm run test:visual` ist kein CI-Gate);
Feinjusterung von `#out` im Zwischenfenster 901–1200px; die drei
Test-Shapes („Testtext“/„Testrect“) auf der Penpot-Page „04 Seiten“ sind
Überreste aus früheren Sessions und keine Designquelle. Katalogstand
unverändert (124 Stories / 113 Fixtures): Der Overrides-Ansatz erzeugt keine
neuen Partial-Fixtures oder Stories. Das Migrations-Playbook (§2) führt den
App-Shell-Punkt noch als offen und ist beim nächsten Stand fortzuschreiben.

## Festgestellte Markup- und Interaktionsdrift

Stand nach den Drift-Korrekturen (Branch `vibe/drift-korrekturen-mobile-navigation`):

1. **Message (erledigt):** Storybook und Go setzen `ctx-mobile` und
   `ctx-mobile-compact` jetzt gleich: Basis immer `ctx-message ctx-<ton>
   ctx-mobile`, compact ergänzt `ctx-compact ctx-mobile-compact`; die
   unabhängige `mobileCompact`-Klassenwahrheit ist entfernt, `mobile` steuert
   nur den Scope `data-mobile`. Markup aus dem Partial `ctxMessage`.
2. **KB und Takeover (erledigt):** `data-yaml` ist der kanonische
   Übernahmeswert; der Storybook-Binder liest `dataset.yaml` statt aus
   `data-path` zu serialisieren und berücksichtigt nur `.ctx-kb-input`
   (Already-Karten scheitern nicht). Produktiver Leerstart (ungecheckt,
   Button disabled, Panel hidden, Code leer) ist von Beispielstates
   (`…Beispiel`) getrennt; Interaktion mit genau einem Modus, Vergleich nur
   als `TakeoverModeMatrix`.
3. **Summary, Loading, Error (erledigt, mit offenen Restpunkten):** Summary
   rendert in Storybook wie in Go immer `ctx-mobile` und Footer (Partial
   `ctxSummary`); Loading ist ein echter Reload-/Navigationsindikator
   (Partial `ctxLoading`, Browser-Test mit verzögerter Antwort bestanden);
   Error nutzt den produktiven Retry-Link (Partial `ctxErrorActions`).
   Offen bleiben: die Penpot-Frage zum Desktop-Footer der Summary und der
   SSR-Cold-Start beim Loading.
4. **Desktop-/Mobile-Hüllen (teilweise):** Mobile Kopf und Navigation kommen
   aus den geteilten Chrome-Partials mit produktiven Linktexten/-zielen und
   `aria-current="page"` am aktiven Link. Header, Controls und Tabs der
   Kontext-Shell kommen seit dem Shell-Slice aus den geteilten Partialen in
   `kontextshell.html` (Fixtures `kontext-shell-*`); die Sprint-Detail-Hüllen
   (Lauf-/Budget-/Planungs-Karte, Metrik-Block) seit dem Hüllen-Slice aus
   `sprintcards.html` (Fixtures `sprint-*-card`, `sprint-metriken-*`). Titelzeile und
   Device-Rahmen der Prototyp-Stories bleiben dokumentierte
   Übergangsrenderer.
5. **Button, Feld und Status (größtenteils erledigt):** Die Übergangsrenderer
   in `storybook/src/components.js` sind durch generierte Fixtures aus den
   geteilten Go-Partials ersetzt (siehe Abschnitt „Generierte Fixtures“).
   Offen bleiben produktive Knöpfe mit `onclick`/`data-action` und Link-Formen
   außerhalb der Partial-Parität.
6. **Verbleibende Übergangsrenderer (ehrlich benannt):** `empty()` in
   `storybook/src/context.js` (KB-Leerzustand, wie vereinbart ohne
   produktive Designänderung, strukturelle Gegenprobe in
   `context.test.js`), die Fehlerhülle in `errorState()` (Überschrift und
   Meldungstext; Aktionen aus dem Fixture), die Prototyp-Hüllen
   `desktopPrototype()`/`mobilePrototype()` (mobile Titelzeile,
   Device-Rahmen; Header/Controls/Tabs der Desktop-Hülle kommen aus den
   Shell-Fixtures) sowie `bindKbInteractive` als storybook-seitige
   Interaktionsspiegelung des produktiven Skripts (verhaltenstestet gegen
   Fixtures in `kb-interaktion.test.js`).
7. **Sprintzeile (erledigt, mit offener Designfrage):** Die zwei
   produktiven Markup-Formen sind in einem gemeinsamen Partial `sprintTask`
   (sprints.html) mit explizitem `Mode=planning|running` zusammengeführt;
   fachlicher Kanon ist `registry.SprintTaskView`. Klassen und responsive
   Grids beider Varianten bleiben bestehen, der Render-Diff gegen 05e9edb
   ist byte-identisch. „Entfernen“ nur in der Planung (Registry lehnt
   während Lauf ab), „Erneut versuchen“ in beiden Modi nur bei
   zurückgestellt. **Offen (Penpot-Review):** das Kostenformat bleibt eine
   bewusste Modusvariante (Planung `%.4f` und „Kosten unbekannt“,
   Lauf/Budget `%.2f` und „—“); ohne Designreview ist keine der beiden
   Formen neue visuelle Wahrheit. `bereit` ist nur Fallback für eine
   unveränderte Aufgabe — es gibt keinen globalen produktiven
   Sprint-Initialstate; die übrigen Stories sind Registry-basierte visuelle
   States. Budget nutzt dasselbe Running-Partial (Integrationstest statt
   eigener Budget-Zeilenstory).
8. **Review-Fixes zur Basis PR #16 (erledigt):** (a) Die zunächst zu breite
   Axe-Allowlist wurde zuerst node-genau beschränkt und im folgenden
   A11y-Nachzug nach den CSS-Korrekturen **vollständig entfernt**; der
   Browser-Test wertet jetzt jeden Verstoß ohne Ausnahme als Befund.
   (b) `desktopPrototype()` zeigt die KB-Karten wieder im produktiven
   Initialzustand (ungecheckte Fixtures, disabled „Vorschau vorbereiten
   (0)“); Selected bleibt allein `SelectedBeispiel` vorbehalten. (c)
   Takeover-`LightDark` ist in `CreateLightDark`/`AppendLightDark` je genau
   einem Modus aufgeteilt; Doppelmodus nur in `TakeoverModeMatrix`. (d) Der
   Retry-Ladeindikator zeigt nur bei unbelegtem Primärklick ohne Modifier
   (`defaultPrevented`, `button`, meta/ctrl/shift/alt), damit
   hidden/aria-busy bei neuem Tab/Fenster nicht auf der alten Seite hängen
   bleiben; jsdom- und Browser-Test decken die Fälle ab.

## Token- und Variantenstand

- Penpot-Revision 307 enthält zwei Sets mit je 49 Tokens. Die versionierte
  `docs/design-tokens/gewerk.tokens.json` wurde aus dieser Revision neu
  exportiert und bildet beide Sets sowie die Themes ab. Die Tokenwerte waren
  gegenüber Revision 286 unverändert; `tokens.test.js` vergleicht sie mit
  Light/Dark-CSS und den 49 Katalognamen. Produktive Font-Fallbacks werden
  separat geprüft.
- Die neun Variant-Gruppen sind **Status** (`Zustand`), **Button Primary**
  (`Zustand`), **Feld** (`Zustand`), **Sprintzeile** (`Status`), **Mobil /
  Navigation** (`Aktiv`), **Kontext / Mobile Message** (`Rolle`), **Kontext /
  KB Vorschlag** (`Auswahl`), **Kontext / State** (`Zustand`) und **Kontext /
  Takeover** (`Modus`). Inhaltlich verschiedene Message-Typen sowie
  Einzelkomponenten ohne State-Alternative bleiben bewusst separat.
- **Statusfarben synchronisiert:** Alle sechs Status-Texte verwenden
  `color.text.default`; Punkte und Flächen behalten ihre semantischen Tokens.
  „Laeuft“ verwendet jetzt wie die Produktion `color.semantic.infoSurface`
  und `color.semantic.info` statt der bisherigen Accent-Tokens. Alle sechs
  Varianten wurden nach dem Schreiben frisch gelesen und exakt geprüft.
- **A11y-Nachzug synchronisiert:** Alle fünf Sprintzeilen-Texte verwenden
  `color.text.default`; ihre Punkte behalten die semantischen Tokens und
  „Laeuft“ nutzt `color.semantic.info`. Auch `Summary Stable` verwendet
  `color.text.default`. Die produktive CSS folgt demselben Muster bei
  `running-status` und der Cache-Präfix-Metrik. Die bisherigen Axe-Ausnahmen
  für diese Befunde sind entfernt.
- **Light/Dark verifiziert:** Beide Themes der Gruppe `color-scheme` wurden
  tatsächlich umgeschaltet und an einer Statusfläche gemessen. Light nutzt
  `gewerk`, Dark nutzt `dark`; final ist Light aktiv und Dark als Theme
  verfügbar. Repository-Builds verändern weiterhin keine Penpot-Datei.
- Wiederherstellbare Versionen: **„Design System: Sicherung vor Status-,
  Varianten- und Theme-Sync“** (286), **„Design System: Status, Varianten und
  Light/Dark synchronisiert“** (301), **„Design System: Sicherung vor A11y-Sync
  Sprintzeile und Summary“** (301) und **„Design System: A11y-Sync Sprintzeile
  und Summary“** (307).
- Fehlt ein produktiver State, wird er in Storybook als **offen** markiert und
  nicht durch eine erfundene zweite Designwahrheit versteckt.

### Erster Penpot-Sync verifiziert am 2027-01-02 (historisch)

- Fresh Read nach den Änderungen: Revision 301, 18 Library-Einträge davon
  9 Variant-Gruppen; alle sechs Status-Tokentripel exakt wie oben.
- Prototype-Erhalt: **7 Flows, 37 Interaktionen, 37 `navigate-to`-Aktionen
  und 0 fehlende Ziele** (02 Prototype: 5/32; 03 Kontext: 2/5).
- Theme-Umschaltung mit Messwerten: Light Fertig `#ecfdf3` / Text `#262626`;
  Dark Fertig `#143024` / Text `#f3f4f6`; abschließend erneut Light aktiv.

### A11y-Sync verifiziert am 2027-01-02 (historisch)

- Fresh Read auf Revision **307**: Alle fünf Sprintzeilen besitzen exakt das
  erwartete Punkt-/Text-Tokenpaar; `Summary Stable` ist ebenfalls auf
  `color.text.default`. Die Sprintzeilen-Änderungen wurden auf der aktiven
  Seite `01 Components` gespeichert und erst danach als synchronisiert gezählt.
- Dark gemessen: Fertig-Text `#f3f4f6`, Fertig-Punkt `#4ade80`, Laeuft-Punkt
  `#60a5fa`, Summary-Stable `#f3f4f6`. Light danach erneut gemessen: `#262626`,
  `#16a34a`, `#2563eb` und `#262626`; final ist Light aktiv.
- Prototype-Erhalt erneut bestätigt: **7 Flows, 37 Interaktionen, 37
  `navigate-to`-Aktionen und 0 fehlende Ziele**.

## Verifikation am 2027-01-02 (historische Einzelstände)

Die folgenden Abschnitte sind datierte historische Einzelstände. Verbindlich
für den aktuellen Stand ist der Abschnitt „Visuelle Regression und
Review-Nachzug“ weiter unten.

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

### Fixture-Generator (nachgereicht am 2027-01-02, historisch)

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

### Kontext-/Mobile-Drift-Korrekturen (2027-01-02, historisch)

- `go test ./...`: vollständig bestanden, einschließlich der neuen Tests
  `TestMobileNavigationGenauEinAktiverLink` (genau ein aktiver mobiler Link
  mit `aria-current` auf Start, Board, Sprint-Liste und Kontext; im Kontext
  „Aufgaben“ statt Board), `TestKontextErrorActionsSindDerProduktiveRetryLink`,
  `TestKontextLoadingIndicatorBindetVorNavigation` (Normal- und Fehlerseite,
  Bindung vor dem frühen Takeover-Return) und
  `TestKontextFixturesErscheinenInProduktion` (Byte-Parität der neuen
  Fixtures auf produktiven Seiten).
- `npm test`: 60 Tests bestanden (Host, Node 26); `npm run build`: erfolgreich.
  Neu dabei: jsdom-Integrationstests `kb-interaktion.test.js`
  (Attribut→Auswahl→Code mit Leerzeichen, `#`, Doppelpunkt, Anführungszeichen
  und Already-Karte; Create und Append) und `loading-interaktion.test.js`
  (produktive Skripte wörtlich aus `kontext.html` extrahiert; Formular,
  select-change, Retry-Link, pageshow; auch Fehlerseite ohne Takeover-Panel).
- Browser (headless Chromium 159 + chromedriver, `npm run test:browser`):
  verzögerter Loading-Test bestanden — bei 2 s verzögerter lokaler Antwort
  wird der Indikator sichtbar (hidden aufgehoben, `aria-busy="true"`,
  tatsächlich gerendert), die Navigation kommt an, `pageshow` stellt den
  Ausgangszustand wieder her. Story-Pass über 33 geänderte/neue Stories in
  Desktop (1440×1000) und Mobil (390×844): 66 Checks ohne Overflow, doppelte
  IDs, schwere Konsolenfehler oder neue axe-Verstöße (wcag2a/wcag2aa/wcag21aa).
- **Historischer Kontrastbefund:** Am Cache-Präfix-Wert der Summary wurde
  im Light-Theme 3,15:1 statt 4,5:1 gemessen und zunächst mit einer engen
  Allowlist geführt. Der folgende A11y-Nachzug hat die produktive CSS und
  Penpot korrigiert und die Allowlist vollständig entfernt; der aktuelle
  Nachweis steht im nächsten Abschnitt.
- Render-Diff gegen `4b13bcf` über 15 Szenarien (Start, Board, Sprint-Liste,
  Kontext messages/markdown/explain/desktop/fehler/append, Aufgabe
  Verlauf/Text, Einstellungen, Probleme, ADR, Läufe): Nicht-Kontext-Seiten
  unterscheiden sich nur um das beabsichtigte `aria-current="page"` am
  aktiven mobilen Link; Kontext-Seiten zusätzlich um den beabsichtigten
  Ladeindikator samt Binding-Skript. Die Partial-Extraktionen (Summary,
  KB-Karten, Error-Actions, Chrome) sind byte-identisch. Einzige
  Whitespace-Abweichung: die Einrückung innen am KB-Fehler-Aktionsblock
  (zweite Aufrufstelle des Partial `ctxErrorActions`), kompaktiert identisch.
- Grenzen dieses Standes: Summary-Footer-Frage (Penpot) und Loading-Cold-Start
  bleiben offen; verbleibende Übergangsrenderer sind in der Drift-Liste
  benannt; Sprintzeile (#17–21) ist weiterhin eigene Session.

### Sprintzeilen-Parität und Review-Fixes (historischer Zwischenstand)

Die 69-Test- und Allowlist-Angaben dieses Abschnitts dokumentieren PR #17.
Verbindlich für den aktuellen Stand ist der folgende A11y-Nachzug, der die
Kontrastbefunde behoben und die Allowlist entfernt hat.

- `env -u LD_LIBRARY_PATH /usr/bin/go test ./...`: vollständig bestanden,
  einschließlich der neuen Tests `TestSprintTaskKostenTextModusvarianten`,
  `TestSprintTaskPartialModusvertrag` (Modusvertrag des Partials direkt:
  gemeinsamer fachlicher Kern, modusabhängige Klassen/Aktionen/Kostenformat,
  ungültiger Modus rendert leer) und
  `TestSprintTaskFixturesErscheinenInProduktion` (Byte-Parität der
  Sprintzeilen-Fixtures auf Planungs-, Lauf- und Budgetseite; Budget nutzt
  nachweislich dasselbe Running-Partial; Legacy-Ansicht unverändert).
- Render-Diff gegen 05e9edb über sieben Szenarien (Planung, Lauf, Budget,
  Start laufend, Legacy geschlossen, Sprint-Liste, Kontext messages): die
  sechs Sprint-Szenarien sind nach Normalisierung der Tempdir-Pfade
  **byte-identisch** — die Partial-Extraktion ändert kein gerendertes Byte.
  Die Kontext-Seite unterscheidet sich ausschließlich um den beabsichtigten
  Review-Fix am Retry-Ladeindikator (Modifier-Guard).
- `npm test`: 69 Tests bestanden (Host, Node 26); `npm run build`:
  erfolgreich. Neu dabei: `sprintzeile.test.js` (jsdom-Strukturprobe der 24
  Sprintzeilen-Fixtures gegen den Modusvertrag, eindeutige IDs, Retry-/
  Entfernen-Sichtbarkeit, Kostenformate), Modifier-Fälle der Loading-Bindung
  und die Prototyp-Initialzustands-Prüfung.
- Browser (headless Chromium 159 + chromedriver, `npm run test:browser`):
  Ladeindikator-Test bestanden inklusive der neuen Modifier-Fälle
  (Ctrl-Klick/Mittelklick zeigen den Indikator nicht). Story-Pass über 43
  Stories der geänderten/neuen Titel in Desktop (1440×1000) und Mobil
  (390×844): 86 Checks ohne Overflow, doppelte IDs, schwere Konsolenfehler
  oder **neue** axe-Verstöße. Die Axe-Allowlist filterte in diesem Zwischenstand node-genau und
  exakt an Story-ID/Theme/Viewport/Target gebunden; allowlistet waren
  ausschließlich vorbeständige Befunde in gegenüber 05e9edb unverändertem
  produktivem CSS/Token (`git diff internal/ui/static` leer): der
  Summary-Cache-Präfix-Kontrast in Light (drei Stories × zwei Viewports,
  davon `kontext-prototypen--mobile-light` zuvor von der alten
  story-übergreifenden Allowlist verdeckt) und drei
  `running-status`-Kontraste (success/warning in Light) der neuen
  Sprintzeilen-LightDark-Story — letzterer ein **neuer Messpunkt** an
  unverändertem produktivem CSS, keine CSS-Änderung in diesem Branch.
  Fail-closed-Negativprobe ausgeführt: Ein dehabilitierter Allowlist-Eintrag
  lässt genau seinen Node wieder als neuen Befund erscheinen, die übrigen
  Nodes bleiben allowlistet. Alle Kontrastfragen waren in diesem Zwischenstand offene
  Designfragen fürs Penpot-Review und werden nicht als gelöst behauptet.
- Frischer Node-22-Container (v22.24.0, ohne Go) über den
  `run-dev`-vfs-Fallback (`--storage-driver=vfs --root
  /tmp/gewerk-podman-storage`, Repo-Root gemountet): `npm ci`, `npm test`
  (69/69) und `npm run build` erfolgreich. Der separate Image-Bau ist
  hostseitig am Buildah-Overlay blockiert und wird nicht als erfolgreich
  ausgegeben.

### A11y-Nachzug und Dependency-Audit (historischer Stand PR #18)

- `internal/ui/static/app.css`: `running-status` verwendet jetzt
  `color-text-default` für den Text und semantische Tokens nur am Punkt;
  die Cache-Präfix-Metrik erbte damals `var(--ctx-text, var(--color-text-default))`
  über eine Spezialregel. **Nachzug:** Diese Spezialregel
  (`.ctx-metric.ctx-success dd`) wurde im folgenden Review-Nachzug als
  deklarativ redundant zur generischen `.ctx-metric dd`-Regel entfernt
  (visuell neutral, per `npm run test:visual` bewiesen); siehe nächster
  Abschnitt. Zwei strukturelle Regressionstests sicherten beide Regeln.
- `storybook/src/browser/stories.test.mjs` enthält **keine Axe-Allowlist
  mehr**. Nach `npm ci` und dem Update auf exakt `jsdom@31.3.0` wurden
  `npm test` (**71/71**), `npm run build` und `npm run test:browser`
  (**2/2**) erfolgreich ausgeführt.
- Browser-Nachweis: **44 Stories × Desktop/Mobil = 88 Checks** ohne Overflow,
  doppelte IDs, schwere Konsolenfehler oder axe-Verstöße; alle 88 axe-Felder
  waren leer. Der verzögerte Loading-Test einschließlich Modifier-Fällen
  blieb grün.
- `env -u LD_LIBRARY_PATH /usr/bin/go test ./...`: vollständig bestanden.
  `npm audit --audit-level=high`: **0 Vulnerabilities** nach dem jsdom-Update
  (zuvor zwei hohe Befunde über `jsdom@26`/`parse5`).
- Frischer Node-22-Container ohne Go über `run-dev`/vfs: `npm ci`, **71/71
  Tests** und `npm run build` erfolgreich; der Container wurde danach gestoppt.
  Der separate Image-Bau bleibt hostseitig blockiert.
- Penpot Revision **307** und Token-JSON sind synchronisiert; die 49 Tokenwerte
  je Set blieben unverändert. Dark/Light sowie 7 Flows mit 37 Navigationen
  wurden nach dem Abgleich erneut gemessen.

### Visuelle Regression und Review-Nachzug (historischer Stand PR #19)

- **Visuelle Regression:** `storybook/visual/cases.json` definiert eine
  manuell reviewte Allowlist von **22 Cases** (Foundations Farben Light/Dark;
  Button-Matrix Light/Dark auf Desktop und Mobil; Button-/Feld-Focus und
  Feld-Readonly Light/Dark; Feld-/Status-/Sprintzeilen-Matrix Light/Dark;
  Kontext-States und Takeover-Create Light/Dark). Feste Bedingungen:
  1440×1000 und 390×844, DPR 1, explizite Themes; keine Playgrounds, kein
  Docs-/Manager-Chrome, keine animierten Zustände als Baseline.
- **Technik:** `npm run test:visual` gegen den statischen Build über die
  vorhandene WebDriver-Strecke (`src/browser/webdriver.mjs`, Chromium +
  chromedriver, kein Selenium/Playwright); PNG-Vergleich mit exakt gepinntem
  `pngjs@8.0.0`/`pixelmatch@8.0.0`; `axe-core@4.14.1` ist jetzt direkte
  Dev-Dependency (der Browser-Test importiert es bereits). Aufnahme wartet
  auf Render, Fonts und zwei Frames, deaktiviert Animationen/Transitions.
  Baselines unter `storybook/visual/baselines/` mit `manifest.json`
  (Case-ID, Story-ID, Args/Theme, Viewport, Selektor, SHA-256,
  Chromium-/ChromeDriver-Version, OS/Referenzumgebung, DPR, Diff-Schwelle);
  Actual/Diff/JSON-/HTML-Report unter `storybook/.visual-output/` (ignored).
  Updates nur über ausdrückliches `npm run update:visual` — niemals implizit.
- **Referenzumgebung** (im Manifest vollständig benannt): Manjaro Linux
  x86_64, Chromium 159.0.8154.112, ChromeDriver 159.0.8154.112, DPR 1. Nur
  auf dieser Umgebung ist ein Pixel-Diff ein Gate; abweichende Hosts erzeugen
  nur Diagnose-Reports, Baseline-Updates sind der Referenzumgebung
  vorbehalten (`--allow-env-change` für einen bewussten Wechsel). Bewusst
  **kein CI-Pixel-Gate**.
- **Nachweise:** `npm run test:visual` **22/22** ohne Pixel-Diff; zwei
  unabhängige Baseline-Erzeugungen mit **22/22 identischen SHA-256**
  (deterministische Aufnahme); Negativprobe end-to-end ausgeführt
  (manipulierte Baseline mit angepasstem Manifest-Hash → Exit 1, 1495
  Diff-Pixel = 0,58 % über der 0,1-%-Schwelle, Diff-PNG und Report
  geschrieben, committete Baselines unverändert); browserfreie Unit-Tests
  inkl. Negativproben in `src/visual.test.js` (Teil von `npm test`).
- **Review-Nachzug zu PR #18:** (a) Story-Gate: `stories.test.mjs` erzwingt
  per `assert.deepEqual` die feste Liste der **44 Story-IDs** und
  `befunde.length === 88`. (b) Running-Status: optionale Deklarationsabfrage
  plus Negativprobe je Ton, dass am Elternselektor kein `color` mehr steht.
  (c) Node-Engine: `package.json#engines` auf `^22.22.2 || ^24.15.0 || >=26.0.0`
  (jsdom 31.3.0); `Makefile`/`Dockerfile` auf `node:22.24.0-bookworm-slim`
  gepinnt. (d) Summary-Redundanz: Spezialregel `.ctx-metric.ctx-success dd`
  entfernt (deklarativ redundant), Test durch Generisch-Regel-Prüfung plus
  Negativprobe ersetzt; `npm run test:visual` danach weiter 22/22 grün
  (visuell neutral bewiesen). (e) Konsolendiagnose: schwere Meldungen werden
  vollständig geloggt und in die Assertion-Meldung aufgenommen. (f)
  Katalog/Doku: Story-Zahlen auf **75** (30 Foundations/Button/Feld/Status,
  34 Kontext/Mobil, 10 Sprintzeilen, 1 Workflow) korrigiert und historische
  Stände eindeutig getrennt.
- **Mutationsproben:** Beide neuen Negativproben (Running-Status-Elternregel,
  Summary-Spezialselektor) schlagen fehl, wenn die alten Regeln lokal wieder
  eingefügt werden; die Probe wurde zurückgenommen.
- **Verifikation dieses Standes:** `env -u LD_LIBRARY_PATH /usr/bin/go test
  ./...` bestanden; `npm test` **81/81**, `npm run build`,
  `npm run test:browser` **2/2** (44 IDs/88 Checks erzwungen),
  `npm run test:visual` **22/22**; `npm audit --audit-level=high`
  **0 Vulnerabilities**; frischer Node-22-Container ohne Go (gepinntes
  `node:22.24.0-bookworm-slim`) über den `run-dev`-vfs-Fallback: `npm ci`,
  **81/81 Tests** und `npm run build` erfolgreich, danach gestoppt. Der
  separate Image-Bau bleibt hostseitig blockiert und wird nicht als
  erfolgreich ausgegeben.
- **Grenze:** Grün bei der visuellen Regression beweist nur die
  Übereinstimmung mit der Storybook-Baseline, nicht Penpot- oder Go-Parität.
  Penpot Revision **307** und die bisherigen Nachweise bleiben unverändert.

### Review-Nachzug zur visuellen Regression (aktueller Stand)

Follow-up auf Basis-Merge `6d650b3` (PR #19, Branch `vibe/design-system-a11y`);
behebt die Review-Befunde an der visuellen Regression. Penpot Revision
**307** bleibt unverändert.

- **Schwellen fail-closed:** `validateManifest` prüft `diffSchwelle` und
  `pixelmatchSchwelle` je Case exakt gegen `cases.json` (endliche Werte im
  Intervall (0,1)); der Runner vergleicht ausschließlich mit den
  validierten Werten aus `casesDoc`, niemals mit Manifestwerten.
  Mutationsproben: `diffSchwelle: 1`, `pixelmatchSchwelle: 1` sowie
  abweichende, NaN-, Infinity-, String- und fehlende Werte werden
  abgelehnt.
- **Umgebungswechsel:** `--allow-env-change` zusammen mit `--only` wird
  abgelehnt (Exit 2); ein Umgebungswechsel ist nur bei vollständiger
  Neuaufnahme erlaubt. Jede per-Case-`umgebung` wird gegen die globale
  `referenzumgebung` validiert (OS, Arch, Chromium, ChromeDriver, DPR) —
  kein Mischmanifest.
- **Transaktionale Updates:** Aufnahmen gehen zunächst in einen
  Staging-Bereich (`visual/.staging/`, gitignored). Bei irgendeinem
  Case-Fehler bleibt der gesamte bisherige Baseline-Bestand unverändert;
  Manifest, PNGs und Kontaktbogen werden erst bei null Fehlern per
  Verzeichnis-Tausch übernommen (Kontaktbogen vor der Übernahme, Rollback
  beim Tausch). Manuell nachgewiesen: Nach einem absichtlich
  fehlgeschlagenen Update waren Manifest-Hash und alle 22 PNGs
  byteidentisch, der Staging-Bereich wurde restlos aufgeräumt. Die
  Erfolgsmeldung zählt nur tatsächlich geschriebene Cases.
- **Verwaiste Cases/PNGs:** Ein vollständiges Update baut die
  Manifest-Cases aus der aktuellen Allowlist neu auf und entfernt nach
  erfolgreicher Übernahme verwaiste PNGs; `--only` behandelt nur aktuelle
  Case-IDs und setzt einen konsistenten Bestand voraus. `pngProbleme`
  prüft den PNG-Dateibestand mengengleich gegen die Manifest-Referenzen
  (fehlende und zusätzliche PNGs sind Fehler); Negativtest mit
  zusätzlichem PNG im Unit-Test (Temp-Verzeichnis) und im Runner-Lauf
  (Exit 2).
- **Echte Mobil-Emulation:** `run.mjs` setzt
  `mobile: fall.viewport === "mobil"` in
  `Emulation.setDeviceMetricsOverride`. Die beiden Mobil-Baselines wurden
  auf der vorhandenen Referenzumgebung neu erzeugt (Aufnahme 351×583 →
  366×583; neue SHA-256 im Manifest: `button-matrix-mobil-light`
  `bcecadce11721c2a486c0f3a9ce267e69956d0a981b19fe404a92e4754431f3a`,
  `button-matrix-mobil-dark`
  `8f95c72b82dc62d8097ba05e1e65af52ab4d0e7083a5a676148eb4a8daf3e840`);
  alle anderen 20 Baselines blieben byteidentisch. Sichtprüfung der neuen
  PNGs ohne Artefakte; `npm run test:visual` danach 22/22 grün.
- **Fail-closed-Gate:** Die Ergebnis-/Exit-Entscheidung ist in
  browserfreie Funktionen ausgelagert (`fallStatus`/`exitEntscheidung` in
  `visual/lib.mjs`) und getestet: manipulierte Schwellen/ungültige
  Manifeste werden abgelehnt; Pixel-Diff auf dem Referenzhost ergibt
  Fehler/Exit 1; Pixel-Diff auf einem Diagnosehost ist nur Diagnose;
  ein technischer Fehler auf dem Diagnosehost bleibt Fehler; kein
  implizites Update durch `npm test` oder Build (Skript-Prüfung in
  `package.json`).
- **Font-Fehler:** Die Rückgabe von `fontsScript` wird ausgewertet;
  `!== true` behandelt den Case als Fehler und erfasst ihn nicht.
- **CSS-Selektorlisten:** `components.test.js` parst Regel-/Selektorlisten
  über einen kleinen CSS-Parser vollständig (gruppierte Selektoren an
  jeder Position, verschachtelte Media-Regeln); optionale Negativproben
  prüfen alle passenden Regeln, nicht nur die erste. Positive
  Mutationsproben für direkte und gruppierte alte Regeln bei
  `running-status` und Summary sowie ein direkter Blockparse-Grenztest
  (aufeinanderfolgende Regeln, Media-Verschachtelung) sichern das
  Verhalten; bestehende positive Deklarationstests bleiben grün.
- **Verifikation dieses Standes:** `env -u LD_LIBRARY_PATH /usr/bin/go test
  ./...` bestanden (28 Packages); in `storybook`: `npm ci`, `npm test`
  **90/90** (9 neue Tests), `npm run build`, `npm run test:browser`
  **2/2** (44 IDs/88 Checks erzwungen), `npm run test:visual` **22/22**,
  `npm audit --audit-level=high` **0 Vulnerabilities**. Frischer Container
  mit gepinntem `node:22.24.0-bookworm-slim` (Node v22.24.0) über
  `run-dev`/vfs aus `storybook/` mit frischem npm-Volume: `npm ci`
  erfolgreich, `npm test` vor dem Build 89 bestanden/1 übersprungen
  (Story-Existenz-Test ohne Build), `npm run build` erfolgreich,
  `npm test` danach **90/90**; Container danach gestoppt. Der separate
  Image-Bau ist hostseitig blockiert und wird nicht als erfolgreich
  ausgegeben.

### Story-Gate-Befunde (2027-01-02, aktueller Stand)

Der erweiterte Browser-Story-Pass (`npm run test:browser`; Story-Gate in
`storybook/src/browser/stories.test.mjs` auf 93 Story-IDs/186 Checks erweitert)
meldete sechs Befunde in drei neuen Stories. Alle sind behoben; der Pass ist
grün (186/186 Checks ohne Overflow, doppelte IDs, schwere Konsolenfehler oder
axe-Verstöße).

**Befunde und Ursachen:**

1. `kontext-shell--alle-zustaende` und `kontext-shell--light-dark` (je
   Desktop/Mobil): doppelte IDs `ctx-role`/`ctx-format`/`ctx-explain`.
   Ursache: Die Zustandsmatrix renderte alle sechs Shell-Fixtures; Header mit
   Roles und die drei Controls-Varianten tragen dieselben produktiven IDs,
   und die LightDark-Story rendert die Matrix zusätzlich in beiden
   Theme-Zellen.
2. `components-mobile-startkarte--light-dark` (je Desktop/Mobil): doppelte ID
   `mobile-hinzu-3` (die LightDark-Story rendert die Kartenmatrix in beiden
   Theme-Zellen; die Add-Karte trägt die produktive Checkbox-ID) und ein
   axe-`color-contrast`-Verstoß (wcag2aa) am Text-Span von
   `.mobile-problems-link` im Light-Theme.

**Fixes:**

- Story-Ebene (`storybook/src/kontext-shell.stories.js`,
  `storybook/src/mobil-startkarte.stories.js`): Die ID-tragenden Fixtures
  sind über `matrixNamen()` aus den kombinierenden Matrizen herausgefiltert
  (Muster wie Mobil Board und Sprint-Detail-Slice: bewusst keine Matrix- oder
  LightDark-Story über ID-tragenden Hüllen). Sie bleiben über ihre
  Einzelstories im Katalog (ShellHeader, ControlsPrompt/-Explain/-Desktop,
  AufgabenHinzufuegen). Produktiv-Markup und Fixtures bleiben bytegleich,
  keine produktiven IDs wurden „eindeutig gemacht". Es wurde keine Story
  entfernt oder umbenannt — Gate-Liste (93 IDs) und Check-Zahl (186) blieben
  unverändert; nur der veraltete Kommentar im Gate (88 Checks/44 Stories)
  wurde auf 186/93 nachgezogen.
- Produktiv-CSS (`internal/ui/static/mobile.css`): Die Regel
  `body[data-mobile] .mobile-problems-link` setzt die Textfarbe jetzt auf
  `var(--color-text-default)` statt `var(--color-semantic-warning)`. Vorher
  `#d97706` auf `#fffbeb` = 3,07:1 (wcag2aa-Verstoß bei 14px-Text); nachher
  `#262626` auf `#fffbeb` = 14,59:1 (Light) bzw. `#f3f4f6` auf `#3a2a12` =
  12,56:1 (Dark; vorher 8,28:1, bereits konform — Dark-Theme und beide
  Themes der Story mitgeprüft). Das folgt dem gepinnten Muster der
  Status-Badges („Statustext ist kontraststark und der Punkt behält die
  semantische Farbe", `components.test.js`): Text auf getönten Flächen über
  den Default-Token, die semantische Farbe trägt Punkt/Fläche — die
  Warn-Semantik des Links trägt weiter die warning-surface-Fläche.
  Gepinnte CSS-Strings unangetastet (`TestMobileStylesheetWirdEingebettet`,
  `TestPilotStylesheetWirdEingebettet` grün), kein Hex-Wert in mobile.css
  (Hex-Scan in `context.test.js` grün), keine literalen Klammern im neuen
  Kommentar.
- Produktiv-CSS Nachzug (`internal/ui/static/app.css`, zweiter Pass am
  selben Tag): Die drei im ersten Pass benannten offenen Kontrastpunkte
  sind auf denselben Token umgestellt (`var(--color-text-default)` statt
  der semantischen Textfarbe): `.stranded-title` (vorher 3,07:1 in Light,
  jetzt 14,59:1; Dark 12,56:1), `.ds-table td.ok` (vorher 3,30:1, jetzt
  14,50:1 auf der Kartenfläche; Dark 15,54:1) und `.richter` (vorher
  3,19:1, jetzt 14,50:1; Dark 16,78:1). Die semantischen Farbtöne
  entfallen als Textfarbe; die Bedeutung tragen weiter die Form
  (✓ gegen ✗), Kartenfläche und Kante (gestrandet) sowie Größe und
  Gewicht (Richter-Hinweis). Gepinnte Strings unverändert
  (`TestLaufListeHatIhreStile` pinnt die Inline-Regeln in den Templates,
  nicht die app.css-Overrides), keine Hex-Werte nach dem Kontext-Marker,
  keine literalen Klammern in den neuen Kommentaren.

**Verifikation (alle grün):** `go build ./...`;
`go test -count=1 ./internal/ui/ ./internal/registry/`; in `storybook`:
`env -u LD_LIBRARY_PATH npm test` (139/139), `npm run build`,
`npm run test:browser` (2/2, 186 Checks, 0 Befunde), `npm run test:visual`
(22/22, keine Baseline gekippt). Katalogstand nachgezählt und unverändert:
**124 Stories / 113 Fixtures** (`grep -c "^export const"
storybook/src/*.stories.js` = 124, `ls storybook/src/generated/*.html | wc -l`
= 113); die Kopfzeile dieses Dokuments bleibt korrekt.

**Offene Punkte (ehrlich benannt):**

- Die ID-tragenden Hüllen (Kontext-Shell Header/Controls, mobile Add-Karte,
  Sprint-Detail-Hüllen, mobiles Anlegeformular/Gesamtboard) haben bewusst
  keine Light-Darstellung im Story-Gate; ihr axe-Kontrast ist damit nur im
  Default-Theme (dark) automatisch belegt. Eine Light-Prüfung dieser Hüllen
  (eigene Einzelstories mit `theme=light`) bleibt offen.
- Beim Nachzug neu gefundene, noch offene Kontrastpunkte derselben Klasse
  in `app.css` (jeweils Light-Theme; Dark ist konform, und ohne Stories
  sieht sie das Gate nicht): `.live-status.success` (3,12:1 auf
  Success-Surface), `.live-status.danger` und `.budget-alert` (je 4,41:1
  auf Danger-Surface, knapp unter 4,5:1) sowie `.abschnitt.fehlt h3 .wer`
  (3,19:1 auf Weiß bzw. 3,05:1 auf Kartenfläche). **Erledigt mit Paket E
  (2027-01-02):** alle behoben nach dem etablierten Muster (Text über
  `var(--color-text-default)`, semantische Farbe trägt Fläche/Form/Punkt);
  Vorher/Nachher-Verhältnisse siehe Abschnitt „Produktive Browser-Prüfung“.

### Visual-Gate und Shell-Leak (2027-01-02)

**Befund:** Nach der Seiten-Migration schlug `npm run test:visual` mit 16/22
fehl — alle Cases mit Selektor `.story-matrix > .story-matrix-cell` um
exakt 5px höher, die `.story-scope`-Cases grün. Ein Worktree-Bisect bewies
die Ursache im Migrations-Commit (d5a4939: 22/22 grün, 6952486: 16/22 rot,
reproduzierbar, gleiche Referenzumgebung Manjaro/Chromium 159).

**Ursache:** `storybook/.storybook/preview.js` importiert die produktive
`internal/ui/static/app.css` global. Die App-Shell-Verlagerung hatte die
Legacy-Globalregeln (body-Grid, `nav.leiste`, `h1`/`h3`, `button`,
`input/select`, `pre`, `table`, `code` …) in diese Datei gebracht — vorher
standen sie inline in `chrome.html` und erreichten Storybook nie. Sie
sickerten in jede Story und verschoben die Textmetriken.

**Fix:** Die verlagerte Shell-Basis ist in `app.css` mit den Markern
`/* storybook-shell-start */` / `/* storybook-shell-ende */` umschlossen;
`transformStorybookCss` in `storybook/.storybook/main.js` schneidet den
markierten Block vor allen weiteren Transformationen heraus (`cutMarked`,
bricht ohne Marker fail-closed ab wie `unwrapMedia`). Zwei neue Tests in
`main.test.js` sichern das Verhalten (Shell-Regeln raus, body.pilot-Nachzüge
als Story-Scopes erhalten, Marker-Pflicht). Ergebnis: `npm run test:visual`
wieder 22/22 grün — ohne eine einzige Baseline anzufassen.

**Story-Gate erweitert:** `storybook/src/browser/stories.test.mjs` prüft
statt 44 jetzt 93 Story-IDs (186 Checks, Desktop 1440×1000 + Mobil 390×844)
— neu die Titel Components / Board, Mobil Board, Mobile Startkarte,
Sprint-Detail, Sprint-Liste und Kontext / Shell. Der Pass ist grün
(186/186 ohne Overflow, doppelte IDs, schwere Konsolenfehler, axe); die
dabei gefundenen Befunde sind im Abschnitt „Story-Gate-Befunde" dokumentiert.

**Visuelle Cases für die neuen Seiten:** Sechs neue Cases in
`storybook/visual/cases.json` (sprint-liste-light, sprint-liste-mobil-light
mit gestapelter Tabelle auf 390px, board-light, mobil-board-mobil-light,
sprint-detail-metriken-light, kontext-shell-light); `maxCases` in
`visual/lib.mjs` dafür bewusst von 22 auf 28 erhöht. Aufgenommen mit
`npm run update:visual -- --only …`: Die 22 Bestands-Baselines blieben
bytegleich unangetastet (per git status verifiziert), das Manifest wurde um
sechs Einträge erweitert. Alle sechs neuen PNGs sind sichtgeprüft
(Tabellen-Karte mit Badges, gestapelte Mobil-Tabelle mit data-label,
Board-Karten inkl. Fanout-Zeile, mobile Spalten, Metrik-Karten,
Shell-Header/Tabs). `npm run test:visual` danach 28/28 grün.

**Verifikation (alle grün):** `go build ./...`;
`go test -count=1 ./internal/ui/ ./internal/registry/`; in `storybook`:
`env -u LD_LIBRARY_PATH npm test` (139/139), `npm run build`,
`npm run test:browser` (2/2, 186 Checks), `npm run test:visual` (28/28).
Betriebsnotiz: Ein zwischenzeitlich roter Browser-Lauf war umgebungsbedingt
(verklemmter chromedriver/chrom-Baum auf Port 9516 nach einem
abgebrochenen Lauf); nach Prozess-Cleanup wieder 2/2 grün — Browser-Gates
sequenziell ausführen.

### B5-Fanout-Parität und B6-Recovery-Story (2027-01-02)

Beide offenen Board-Punkte sind geschlossen.

**B5 — Fanout-Real-Seiten-Parität:** Der Fanout entsteht in der Registry so:
Ein Übergang mit `fanout` (Rollenliste) und Quorum-Gate macht seine
Ausgangsspalte zur Perspektiven-Spalte (§4.9). `showBoard`
(registry/registry.go) füllt `BoardView.Fanout` je Aufgabe über `fanoutView`
(registry/next.go), das die Artefaktdateien je Rolle im Aufgabenverzeichnis
(`.gewerk/tasks/<id>/review.<rolle>.md`) über `gate.Tally` zählt: Datei
vorhanden und nicht leer heißt geliefert (`Have`), fehlende Rollen landen in
`Open` (`Total` = Rollenzahl). `TestBoardTaskFixturesErscheinenInProduktion`
(fixtures_test.go) baut genau dieses Szenario auf der echten Handler-Seite
/board auf: eigene Config (states backlog/doing/review/done, Übergang
review→done mit `fanout: ["sec","security"]` und Quorum-Gate
`review.${role}.md`), Aufgabe 3 „Dritte“ nach review bewegt, eine
Artefaktdatei `review.sec.md` geschrieben — die Registry meldet Have 1,
Total 2, Open ["security"], die Züge doing/done kommen über
`Config.AllowedNext` in Spaltenfolge. Die gerenderte Karte ist bytegleich
zum Fixture `board-task-fanout`; die Negativprobe (Artefaktdatei umbenannt)
lässt den Test fehlschlagen. Damit ist B5 von „offen“ auf „strukturell
geprüft mit Real-Seiten-Parität“ gesetzt — ohne abgeleiteten Beispielstate,
das Fixture bleibt unverändert.

**B6 — Recovery-Story:** Das Stranded-Markup lag inline in board.html
(außerhalb .legacy-board). Es ist bytegleich in das eigene Partial
`boardStranded` nach `internal/ui/boardrecovery.html` extrahiert (eigene
Datei wie boardtask.html/mobileboard.html; in `page()` in board.go und
`fixtureTemplates()` in fixtures.go registriert, Allowlist in
TestFixtureNamenSindEindeutig erweitert). Der `{{if .Stranded}}`-Guard und
die umgebenden Leerzeilen bleiben an der Aufrufstelle in board.html;
Whitespace-Vertrag wie mobileboard.html (Trim-Marker, kein Zeilenende nach
dem letzten Define) verhindert Root-Text-Lecks. Byte-Identität bewiesen per
Render-Diff des Templates vor der Extraktion (board.html aus HEAD) gegen
das neue boardTmpl über fünf Szenarien (Recovery mit/ohne Stranded, mobiles
Board, Desktop mit Fanout, leeres Board): alle Ausgaben byte-identisch
(temporärer Go-Test, nach der Prüfung entfernt). Neues Fixture
`board-stranded` aus geteilten Beispieldaten (`boardRecoveryBeispielDaten`,
spiegelt TestGestrandeteStehenAufDerSeite: Aufgabe 1 „Test“ in der
entfernten Spalte doing) mit Byte-Parität auf Template- und Handler-Ebene
(`TestBoardRecoveryFixtureErscheinenInProduktion`, inkl. Guard-Negativfall).
Neue Story `Recovery` in `board.stories.js` ausschließlich aus dem Fixture,
plus jsdom-Gegenprobe in `board.test.js` (Warnkarte, Spalte doing (1),
recoverState('doing')/removeState-Haken, Aufgabe #1). Die Karten-Matrix
(AlleZustaende/LightDark) filtert die Warnkarte bewusst heraus — sie ist
keine Aufgabenkarte und hat die eigene Story; so bleiben die bestehende
LightDark-Story und ihre visuelle Baseline `board-light` unverändert.
Gepinnte Haken unangetastet: TestGestrandeteStehenAufDerSeite
(recoverState(/removeState() und die mobile.css-Klassen .stranded .col/.task
bleiben grün.

**Gate-Nachpflege:** `storybook/src/browser/stories.test.mjs` um
`components-board--recovery` erweitert (sortiert eingefügt), Check-Zahl von
186 auf 188 (94 Stories × Desktop/Mobil) angehoben, Kommentar nachgezogen;
Titel „Components / Board“ war schon in der Titelauswahl.

**Verifikation (alle grün, sequenziell):** `go build ./...`;
`go test -count=1 ./internal/ui/ ./internal/registry/`; in `storybook`:
`env -u LD_LIBRARY_PATH npm test` (140/140), `npm run build`,
`npm run test:browser` (2/2, 188 Checks, 0 Befunde — die neue Recovery-Story
inklusive axe ohne Verstoß), `npm run test:visual` (28/28, keine Baseline
gekippt). Katalogstand nachgezählt und gesetzt: **125 Stories / 114
Fixtures** (`grep -c "^export const" storybook/src/*.stories.js` = 125,
`ls storybook/src/generated/*.html | wc -l` = 114; Board 6 → 7 Stories).

**Offen (ehrlich benannt):** die Fanout-Zeile der mobilen Karte hat weiter
kein eigenes Fixture (Desktop-Parität ist jetzt belegt); Responsive-Prüfung
über die zwei Gate-Viewports (1440×1000/390×844) hinaus; für die neue
Recovery-Story gibt es wie für alle neuen Stories keine visuelle Baseline
(`npm run test:visual` ist kein CI-Gate und kennt nur die 28 Cases).

### Produktive Browser-Prüfung (2027-01-02, aktueller Stand)

Erster Browser-Lauf über die **produktiven** Go-Seiten (`internal/ui.Server`)
mit ihrer echten CSS-Kaskade (app.css + mobile.css + Inline-Stilblöcke) —
bisher wurden die migrierten Seiten nur über Storybook-Stories und Go-Tests
geprüft. Die Storybook-Gates (Story-Gate, visuelle Baselines) bleiben davon
unberührt und sind in den Seiten-Zeilen weiter gesondert geführt.

**Werkzeug (nur Dev/Test, kein produktiver Command- oder Schreibpfad):**
- `internal/ui/demo_server_test.go` — `TestDemoServe`: Bei gesetztem
  `GEWERK_DEMO_SERVE` (Listen-Adresse, z. B. `127.0.0.1:0`) baut der Test ein
  Demo-Projekt und serviert es über einen echten `http.Server` mit eigenem
  Listener; er blockiert bis SIGINT/SIGTERM oder bis die stdin-Pipe des
  Elternprozesses schließt (Dead-man's switch, nur bei Pipe). Ohne die
  Env-Variable skippt der Test im normalen `go test ./internal/ui/`.
  Bewusst als Go-Test statt als Kommando: Die Demo-Inhalte entstehen über
  dieselben Helfer und Registry-Aufrufe wie die Bestands-Tests
  (`server`/`post`/`appendUISprintRun`/`ExecuteRun`, Muster verlaufProjekt,
  mobileBudgetServer, TestProblemeFragmentVerlinktDenLauf, kontextFixtureServer,
  writeADRPageFixture) — ein produktives Kommando wäre ein neuer
  Auslieferungspfad nur für die Prüfung.
- `storybook/src/browser/produktions-seiten.test.mjs` — startet das
  kompilierte Testbinary als Kindprozess und fährt die Seiten mit WebDriver ab
  (eigener chromedriver-Port 9517, damit die parallelen Browser-Dateien sich
  nicht stören). Direkt das Binary statt `go test`: `go test` reicht seine
  Standardeingabe nicht an das Testbinary durch (dort liegt /dev/null), der
  Dead-man's switch braucht aber eine Pipe; direkt gestartet endet der Server
  mit dem Elternprozess statt als Waise weiterzulaufen. Die URL liest das
  Skript aus der Marker-Zeile `GEWERK_DEMO_URL=…` auf stdout; Prozess und
  Binary räumt es in `t.after` ab. Läuft automatisch in `npm run test:browser`.

**Demo-Projekt:** laufender Sprint `s1` (Aufgaben in doing/review/ready, ein
Sprint-Lauf mit LLM-Kosten), Budget-Sprint `s2` am Kostenlimit (5 von 5 EUR,
Reason `kostenlimit`), fünf Aufgaben über sechs Spalten (backlog bis done),
Aufgabe 1 mit Verlaufs-Lauf `c0ffee` (Modell-Abweichung m-benutzt gegen
m-vorgesehen), Text- und Kontext-Reiter (Rolle `dev` mit
workflow/kb/taskSections-Ebenen), fehlgeschlagener Lauf `f1`, vier Probleme
(run_failed, budget_limit, gate_rejected, model_mismatch), zwei ADR-Dateien
(0001/0002 mit Folgt-aus-Verweis), Einstellungen mit Projekt- und
Spalten-Detail.

**Abgefahren:** 17 Seiten × 6 Breiten (320/390/640/900/1280/1440px) = 102
Checks: `/`, `/sprint`, `/sprint/s1` (laufend), `/sprint/s2` (Kostenlimit),
`/board`, `/aufgabe/`, `/aufgabe/1` (Reiter verlauf), `/aufgabe/1?tab=text`,
`/aufgabe/1?tab=kontext`, `/lauf/`, `/lauf/c0ffee`, `/probleme`,
`/einstellungen` (303 auf /einstellungen/projekt), `/einstellungen/projekt`,
`/einstellungen/spalte/doing`, `/adr/`, `/adr/0001`. Je Check: kein
horizontaler Dokument-Overflow (scrollWidth ≤ clientWidth + 1), keine
doppelten IDs, keine SEVERE-Konsolenfehler, der erwartete Scope am body
(`class="pilot"` bzw. `data-mobile="start"`/`"board"`/`"context"` und die
Seitenklassen `kontext`/`einstellungen`/`adr`; `/` trägt bei laufendem Sprint
bewusst nur `data-mobile="start"` und kein Pilot, weil `sprintDetail` den
Pilot-Scope auf direkt geöffnete Detailseiten begrenzt), kein
Shell-Fehlerhinweis (`#inhalt > .err`) und inhaltlich gerenderte Seite.
axe-core (wcag2a/wcag2aa/wcag21aa, Quelle node_modules/axe-core/axe.min.js)
zusätzlich auf `/`, `/sprint/s1`, `/board`, `/aufgabe/1?tab=kontext`,
`/probleme`, `/einstellungen/projekt` je in Desktop (1440) und Mobil (390).

**Befunde und Fixes** (alle mit eindeutiger CSS-/Markup-Ursache; keine Pins
gebrochen, `go test ./internal/ui/` danach grün):
1. axe `html-has-lang` auf allen Seiten → `<html lang="de">` in `chrome.html`
   (das Dokument verließ sich bisher auf das implizite html-Element).
2. SEVERE-Konsole „favicon.ico 404“ → `<link rel="icon" href="data:,">` in
   `chrome.html` (verhindert den Request; TestKeinCDN unberührt).
3. axe `label` (critical) an `#spec` auf /einstellungen/projekt → `aria-label`
   an den Textareas in `detail.html` (#spec „Agent-Spec (JSON)“ bzw.
   „Board-Spec (JSON)“, #brief „Prompt-Beitrag“); die gepinnten
   `id="spec"`/`id="brief"` bleiben bytegleich.
4. Horizontaler Overflow auf /aufgabe/1 und ?tab=text (320/390px, 377px) sowie
   /einstellungen/spalte/doing (320px): `.zwei` wird bei ≤900px zur Spalte,
   aber das Legacy-`align-items: flex-start` ließ `.inhalt` auf
   Max-Content-Breite schrumpfen statt zu stretched → `align-items: stretch`
   in der bestehenden Media-Regel (app.css).
5. Overflow /lauf/ (320/390px, 570px): Filterzeile ohne Umbruch →
   `flex-wrap: wrap` an `body.pilot .filter`.
6. Overflow /adr/ (320px, 335px): `.pilot-header` in der ≤640px-Spalte mit
   `align-items: flex-start` plus das 26-Zeichen-Kompositum
   „Architekturentscheidungen“ (24px) → `align-items: stretch` in der
   Media-Regel + `overflow-wrap: break-word` an
   `body.pilot .pilot-header h1`.
7. Rest-Overflow /einstellungen/spalte/doing (320px): `.feld .zeile` ohne
   Umbruch → `flex-wrap: wrap` in der Shell-Basis von app.css (Muster wie das
   bestehende `.gate .zeile { flex-wrap: wrap; }` direkt darunter).
8. Overflow durch lange Aufgabenpfade in `.lage code` →
   `overflow-wrap: break-word` an `body.pilot .lage code`.
9. Overflow der Reiterzeile auf /aufgabe/1 (320px) → `flex-wrap: wrap` an
   `body.pilot .reiter`.
10. Overflow der Anlegezeile auf ?tab=text (320px) → `flex-wrap: wrap` an
    `body.pilot .neu`.
Keine doppelten IDs auf allen 102 Checks; keine SEVERE-Konsolenfehler nach
den Fixes.

**Kontrastpunkte (Paket E, 2027-01-02 — alle sieben behoben):**
Nach Nutzer-Approval nach dem etablierten Muster („Text über den
Default-Token `var(--color-text-default)`, die semantische Farbe trägt
Fläche/Form/Punkt" — Präzedenz: `.mobile-problems-link`, `.stranded-title`,
`.ds-table td.ok`, `.richter`). Vorher/Nachher-Verhältnisse im Light-Theme
(WCAG-Formel, Relative Luminance):

1. `body.pilot .live-status.success` (app.css): vorher
   `--color-semantic-success` #16a34a auf `--color-semantic-success-surface`
   #ecfdf3 = **3,12:1** → nachher `--color-text-default` #262626 auf
   #ecfdf3 = **14,35:1**; der Statuspunkt (`::before`) trägt weiter die
   Success-Farbe über einen eigenen Override.
2. `body.pilot .live-status.danger` (app.css): vorher
   `--color-semantic-danger` #dc2626 auf `--color-semantic-danger-surface`
   #fef2f2 = **4,41:1** → nachher `--color-text-default` auf #fef2f2 =
   **13,83:1**; Statuspunkt-Override trägt die Danger-Farbe.
3. `body.pilot .budget-alert` (app.css): vorher #dc2626 auf #fef2f2 =
   **4,41:1** → nachher `--color-text-default` auf #fef2f2 = **13,83:1**;
   die linke Kante (`.budget-alert-bar`) trägt weiter die Danger-Farbe
   (vorher `currentColor`, jetzt eigener Token-Override).
4. `body.pilot .abschnitt.fehlt h3 .wer` (app.css): vorher
   `--color-semantic-warning` #d97706 auf Weiß = **3,19:1** bzw. auf
   Kartenfläche #fafafa = **3,05:1** → nachher `--color-text-default` auf
   Weiß = **15,13:1** bzw. auf #fafafa = **14,50:1**; die Warn-Semantik
   tragen die gestrichelte Textarea-Kante und das Schriftgewicht
   (Muster wie `.richter`).
5. `body.pilot .live-status.neutral` (app.css): vorher
   `--color-text-muted` #737373 auf `--color-surface-sunken` #f0f0f0 =
   **4,16:1** → nachher `--color-text-default` auf #f0f0f0 = **13,28:1**.
   Damit ist der frühere Blocker für LightDark-Stories der Sprint-Header
   behoben (siehe Header-Slice unten).
6. `body.pilot .liste .leer` (app.css): vorher `--color-text-faint` #a3a3a3
   auf #fafafa = **2,41:1** → nachher `--color-text-default` auf #fafafa =
   **14,50:1**; die Gedämpftheit trägt die Schriftgröße.
7. Legacy-`#777`-Texte auf der Startseite `/` (ohne Pilot-Scope): vorher
   #777777 auf #fff = **4,47:1** → nachher `var(--color-text-default)` =
   **15,13:1**. Betroffene Selektoren: `nav.leiste .projekt`, `.hint`,
   `.sprint-aufgabe .state/.runs/.cost`. Die neuen Regeln stehen nach der
   Shell-Basis in app.css (kein Eingriff in den Legacy-Shell-Block); die
   `body.pilot`-Overrides mit höherer Spezifität bleiben unverändert.

Die Ausnahmeliste `offeneDesignPunkte` in produktions-seiten.test.mjs ist
damit **leer**; der Test bleibt fail-closed (neue Verstöße lassen ihn
fehlschlagen). Im Dark-Theme waren alle Paare bereits kontraststark; die
Korrektur betrifft das Light-Theme.

**#out-Feinjusterung 901–1200px (Paket E, 2027-01-02 — vermessen, kein Fix
nötig):** Die Ausrichtung von `#out` gegen das Pilot-Raster wurde mit dem
produktiven Tooling (TestDemoServe + WebDriver, temporäres Messskript nach
dem Muster von produktions-seiten.test.mjs) bei den Breiten 640, 641, 900,
901, 1000, 1100, 1200, 1201 und 1440 px auf `/sprint/s1`, `/board`,
`/probleme` und `/` (Legacy) vermessen. Ergebnis: An allen Breiten liegen
die `#out`-Kanten **pixelgenau** auf den Rasterkanten (Differenz 0,00 px zu
`nav.leiste`-Rechtskante links und `aside#probleme`-Linkskante rechts).
Das gilt auch bei sichtbarer Scrollbar (15 px): `position: fixed` referenziert
die Layout-Viewpoint-Kante ohne Scrollbar, genau wie das Grid des `body`.
Beispiele (Pilot, `/sprint/s1`): 901px → Grid `72px|514px|300px`,
`#out` left=72/right=586 = Leiste-Ende/Inhalte-Ende; 1200px → Grid
`72px|813px|300px`, `#out` left=72/right=885; 1201px → Grid
`80px|766px|340px`, `#out` left=80/right=846; 1440px → Grid
`80px|1005px|340px`, `#out` left=80/right=1085. Legacy `/`: 901px → Grid
`48px|597px|256px`, `#out` left=48/right=645. Der offene Punkt aus dem
App-Shell-Slice ist damit vermessen und geschlossen — die bestehende
CSS-Regelkaskade (Basis 80/340, ≤1200: 72/300, ≤900: 64/0, ≤640: inset)
ist korrekt.

**SSE/Live-Verhalten (ehrlich dokumentiert):** Jede Seite verbindet `/events`
über die htmx-sse-Erweiterung. Der Strom antwortet nachweislich korrekt
(200 `text/event-stream`, Greeting „: verbunden“, Catch-up-`log`-Event bei
`seit=0`). Über alle 102 Seitenladevorgänge trat kein SEVERE-Konsolenfehler
auf — Netzwerkfehler werden nachweislich ins Browser-Log gespült (der
favicon-404 wurde vor seinem Fix als SEVERE erfasst), ein scheiternder
EventSource wäre also sichtbar gewesen. Die Live-Selbstaktualisierung
(`hx-get` auf `sse:log`) wurde während des Laufs nicht ausgelöst, weil das
Demo-Log beim Browsen idle ist; dieses Verhalten bleibt durch `live_test.go`
gedeckt, nicht durch diesen Browser-Pass.

**Verifikation (2027-01-02, Paket E):** `go build ./... && go test -count=1
./internal/ui/ ./internal/registry/` grün (TestDemoServe skippt ohne
Env-Variable); `cd storybook && env -u LD_LIBRARY_PATH npm test` (150/150
grün), `npm run build` grün, `npm run test:browser` grün (drei Dateien,
204 Story-Checks + 102 Produktions-Checks, 0 Befunde, leere
Ausnahmeliste), `npm run test:visual` grün (28/28 Cases, keine Baseline
gekippt durch die Farbänderungen). Ein Lauf von stories.test.mjs
scheiterte unter paralleler Last mit „Axe is already running“ (Timing-Rennen
zwischen dem Auto-Lauf des a11y-Addons und dem manuellen axe.run im Test —
bekanntes Muster, keine verklemmten Prozesse); nach Prozess-Cleanup und
Rerun grün. Die neue Datei läuft als dritte Browser-Datei parallel und
erhöht die Last etwas; bei roten Browser-Läufen zuerst auf verklemmte
chromedriver/chrom-Prozesse prüfen und nach Cleanup erneut laufen lassen.

### Sprint-Header und Leer-Zustand (Header-Slice, 2027-01-02)

Die letzten Story-losen Sprint-Bereiche sind nachgeholt: Start-Header,
Leer-Zustand (empty-card), Listen-Kopf und die drei Detail-Header
(running/budget/planung) lagen inline in `sprints.html` und hatten keine
Stories. Sie sind bytegleich in eigene Partiale nach
`internal/ui/sprintheader.html` extrahiert (`sprintStartHeader`,
`sprintStartEmpty`, `sprintListeHeader`, `sprintRunningHeader`,
`sprintBudgetHeader`, `sprintPlanningHeader`; eigene Datei wie
`sprintcards.html`/`mobilecards.html`/`boardrecovery.html`; in `page()` in
sprints.go und `fixtureTemplates()` in fixtures.go registriert, Allowlist in
`TestFixtureNamenSindEindeutig` erweitert). Render-Diff über acht Szenarien
(Start leer, Sprint-Liste, Board, Planung, Lauf, Budget, Legacy geschlossen,
Start mit laufendem Sprint) gegen den Stand vor der Extraktion: alle Ausgaben
byte-identisch (nach Normalisierung der Tempdir-Pfade); alle Sprint-
Bestands-Tests unverändert grün (`TestPilotLeerzustandUndScope`,
`TestStromHaengtAmUmschlag`, Planung-/Lauf-/Budget-Seitentests).

**SSE-Skript-Entscheidung:** Das SSE-Grundskript (createEventSource,
visibilitychange, htmx:sseMessage, lastEventId, .close(), htmx.process,
/events?seit=) liegt im `fuss`-Define von `chrome.html` und ist durch
`TestStromHaengtAmUmschlag` auf allen Chrome-Seiten gepinnt. Eine Auslagerung
würde das Skript aus seinem Kontext (darfAktualisieren, syncMobileScope, post,
done) reißen oder duplizieren; es bleibt daher bewusster chrome-Bestand und
ist in `sprintheader.html` als solcher dokumentiert. Das sprint-spezifische
Live-Status-Skript (htmx:sseOpen/sseError/sseClose-Binding an
#sprint-live-status) bleibt ebenfalls inline in `sprints.html` (detail-Define).

**Fixtures und Parität:** 6 Fixtures aus geteilten Beispieldaten
(`sprintStartBeispielDaten` spiegelt TestPilotLeerzustandUndScope: leeres
Projekt, Hinweis „Noch kein Sprint angelegt.“; die Detail-Header speisen
dieselben Beispieldaten wie die Karten) mit Byte-Parität auf Template- und
Handler-Ebene (`TestSprintHeaderFixturesErscheinenInProduktion`): Leer-Zustand
und Start-Header auf `/`, Listen-Kopf auf `/sprint/`, Running-/Budget-/
Planning-Header auf den echten Handler-Seiten dreier nachgebauter Szenarien.

**Stories:** `sprint-start.stories.js` (Titel „Components / Sprint-Start“,
8 Stories: Playground, StartHeader, LeerZustand, ListenKopf, RunningHeader,
BudgetHeader, PlanningHeader, **HeaderLightDark** — letztere seit Paket E)
ausschließlich aus generierten Fixtures, plus jsdom-Gegenprobe
`sprint-start.test.js`. ID-Disziplin: Der Leer-Zustand trägt
`id="empty-title"`, die Lauf-/Budget-Header `id="sprint-live-status"` — für
sie gibt es bewusst keine Matrix-/LightDark-Story (doppelte IDs, Präzedenz
mobile Navigation). Die ID-freien Header (StartHeader, ListenKopf,
PlanningHeader) haben seit Paket E die gemeinsame LightDark-Story
`HeaderLightDark`: Der frühere Blocker — die Live-Pille
(`.live-status.neutral`) mit 4,16:1 im Light-Theme — ist mit der
Kontrast-Korrektur behoben (Text über `var(--color-text-default)`, Fläche
und Punkt tragen die Semantik; Details siehe „Produktive Browser-Prüfung“).
Das Story-Gate kennt keine Allowlist; die Korrektur erfolgte nach
Nutzer-Approval nach dem etablierten Muster.

**Legacy-Detailansicht (Befund):** Die Nicht-Pilot-Detailansicht ist
produktiv weiter erreichbar und damit relevant: (1) auf der Startseite `/`,
wenn ein Sprint-Detail gezeigt wird (`direct = r.URL.Path != "/"` in
sprintDetail → Pilot=false), und (2) auf `/sprint/<name>` bei einem
geschlossenen Sprint (weder offen noch laufend noch Kostenlimit). Sie bleibt
bewusst ohne Stories — Bestands-Markup, gepinnt durch die Legacy-Tests
(`TestSprintTaskFixturesErscheinenInProduktion`-Legacy-Zweig,
`TestPilotBleibtBeiNieGestartetemSprintAus`).

**Gate-Nachpflege:** `storybook/src/browser/stories.test.mjs` um den Titel
„Components / Sprint-Start“ und zunächst 7 Story-IDs erweitert (sortiert
eingefügt), Check-Zahl von 188 auf 202 (101 Stories × Desktop/Mobil)
angehoben, Kommentar nachgezogen. **Paket E (2027-01-02):** um die achte
Story-ID `components-sprint-start--header-light-dark` erweitert, Check-Zahl
von 202 auf 204 (102 Stories × Desktop/Mobil) angehoben; die jsdom-Gegenprobe
`sprint-start.test.js` erwartet jetzt genau `HeaderLightDark` als
Matrix-/LightDark-Story (vorher: keine).

**Verifikation (alle grün, sequenziell, Paket E 2027-01-02):** `go build ./...`;
`go test -count=1 ./internal/ui/ ./internal/registry/`; in `storybook`:
`env -u LD_LIBRARY_PATH npm test` (150/150), `npm run build`,
`npm run test:browser` (3/3, 204 Checks, 0 Befunde), `npm run test:visual`
(28/28, keine Baseline gekippt). Katalogstand nachgezählt und gesetzt:
**133 Stories / 120 Fixtures** (`grep -c "^export const"
storybook/src/*.stories.js` = 133, `ls storybook/src/generated/*.html | wc -l`
= 120).

**Offen (ehrlich benannt):** für die neuen Header-Stories gibt es wie für alle
neuen Stories keine visuelle Baseline (`npm run test:visual` ist kein
CI-Gate und kennt nur die 28 Cases); die Legacy-Detailansicht hat weiter
keine Stories (bewusst, siehe Befund oben). Erledigt mit Paket E: der
Light-Theme-Kontrast der Live-Pille (`.live-status.neutral`) — behoben, die
ID-freien Header haben jetzt die LightDark-Story `HeaderLightDark`.

### Kontext-Zustände produktiv partiabel (D1, 2027-01-02)

Die letzten inline stehenden Zustands- und Inhaltsblöcke des Kontext-Renderers
lagen im define „kontext“ von `internal/ui/kontext.html` und hatten produktiv
keine Partiale. Sie sind bytegleich in eine eigene Datei
`internal/ui/kontextstates.html` extrahiert (eigene Datei wie
`kontextshell.html`/`boardrecovery.html`; bewusste Kohäsions-Entscheidung:
Shell-Chrome (Header/Controls/Tabs in `kontextshell.html`) und Inhalts-Zustände
sind verschiedene Blöcke; in `page()` in aufgaben.go und `fixtureTemplates()`
in fixtures.go registriert, Allowlist in `TestFixtureNamenSindEindeutig`
erweitert). Define-Namen: `ctxStateNoRole` und `ctxStateError` (Zustands-Hüllen
„Keine Rolle definiert“ bzw. „Kontext konnte nicht geladen werden“ mit
`ctxErrorActions`), `ctxExplainReport` (Explain-Block mit Überschrift, Bericht
und Fußnote), `ctxListHeading` (Message-/Block-Listen-Köpfe mit Zählern; Daten
über `ctxListHeadingDaten` und die Methoden `CtxMessageListHeading`/
`CtxBlockListHeading` am aufgabenData, Muster `CtxSummary`), `ctxMarkdownBlock`
(pre.ctx-markdown), `ctxTokensFootnote` und `ctxExchangeFootnote` (Fußnoten),
`ctxKbError` und `ctxKbEmpty` (KB-Fehler- bzw. Leerzustand) sowie
`ctxTakeoverModeNote`, `ctxTakeoverReadonlyNote` und `ctxTakeoverNoneNote`
(Takeover-Fußnoten inkl. `role="alert"`). Whitespace-Vertrag wie
mobileboard.html/boardrecovery.html: Trim-Marker am define-Anfang,
Kommentar-Shield am Dateianfang, kein Zeilenumbruch nach dem letzten define
(kein Root-Text-Leck); die Einrückung in den Defines entspricht der bisherigen
Inline-Position.

**Render-Diff-Nachweis:** ein temporärer Test (danach entfernt) verglich die
Ausgabe des alten Inline-Templates (Kopie von HEAD) mit der neuen Partial-Form
über zwölf Zustände (messages, markdown, explain, ohne Rollen, Fehler, ohne
View, KB-Fehler, KB-leer, Takeover create/append/ohne Modus, Desktop,
AlreadyReferenced) — auf define- und Vollseiten-Ebene byte-identisch, Root-Text
unverändert. Alle Kontext-Bestands-Tests (kontext_test.go komplett, Kontext-
Pins in ui_test.go und mobile_test.go) unverändert grün; keine der 120
Bestands-Fixtures verändert (fixtures.json-Diff: nur Hinweis-String plus 15
neue Einträge).

**Fixtures und Parität:** 15 Fixtures aus geteilten Beispieldaten
(`kontextStatesBeispielDaten` spiegelt das Kontext-Testprojekt 104/dev/backlog;
Markdown-Serialisierung, Explain-Bericht und Rollen-Fehlermeldung stehen als
Konstanten aus der echten Registry-Ausgabe daneben, bewusst ohne absolute
Pfade) mit Byte-Parität auf Template- und Handler-Ebene
(`TestKontextZustaendeFixturesErscheinenInProduktion`): Listen-Köpfe,
Markdown-Block, Explain-Bericht, Token-/Austausch-Fußnoten und Takeover-
Fußnoten auf den echten Seiten `/aufgabe/104?tab=kontext&role=dev` (messages,
markdown, explain=1), Fehler-Hülle auf der echten Fehlerseite (Rolle
gibtsnicht), KB-Leerzustand auf der echten Aufgabe 105, Append-Modus auf dem
Bestandsprojekt mit vorhandenem KB-Block, No-Role-Hülle auf einem Projekt ohne
Rollen in der Config. Ausdrücklich benannte Beispielstates, die die Produktion
im Testprojekt nicht ohne Weiteres erzeugt (Template-Ebene nachgewiesen):
`kb-error` (KB-Fehler) und `takeover-none-note` (fehlender Registry-Modus).

**Bewusst inline geblieben (mit Begründung):** die If/Else-Ketten und die
Datenfluss-Logik (Ranges, Zähler, Guards) bleiben an den Aufrufstellen in
`kontext.html`; dazu die KB-Vorschläge-Überschrift mit ihren Zählern, die
AlreadyReferenced-Fußnote (Range über Pfade), der Takeover-Knopf mit
Interaktions-Panel (data-action-Haken für das Takeover-Skript) und die
Schluss-Hülle „Kontext ist nicht verfügbar“ — letztere außerhalb des
D1-Scopes (die enumerierten Zeilenbereiche enden vor ihr; sie hat kein
Storybook-Gegenstück und kein D2-Rewiring-Ziel).

**Verifikation (sequenziell, D1 2027-01-02):** `go build ./...` grün;
`go test -count=1 ./internal/ui/ ./internal/registry/` grün; in `storybook`:
`env -u LD_LIBRARY_PATH npm run build` grün, `npm run test:browser` 3/3 grün
(inkl. produktions-seiten.test.mjs mit echtem Kontext-Tab; nach chrom-Cleanup
und Rerun), `npm run test:visual` 28/28 grün. **`npm test` 148/150 — zwei rote
Proben in `storybook/src/context.test.js`, offen für D2** (storybook/src blieb
in D1 nach Scope-Entscheidung unangetastet): „Empty-Übergangsrenderer und
Already-Karte bleiben strukturell deckungsgleich“ (liest die KB-Leerzustands-
Texte aus `kontext.html`, die jetzt in `kontextstates.html` stehen) und
„Produktive Templates verwenden die geteilten Kontext-/Chrome-Partials“
(erwartet den `ctxErrorActions`-Aufruf in `kontext.html`, der jetzt in den
Defines `ctxStateError`/`ctxKbError` steht). Beide Proben pinnen exakt das
Markup, das D2 mit dem Rewiring von `empty()`/`errorState()` auf die neuen
Fixtures umstellt; bei HEAD waren sie nachweislich grün (20/20 in
context.test.js). Katalogstand nachgezählt und gesetzt: **133 Stories /
135 Fixtures** (Stories unverändert; die 15 neuen Fixtures haben noch keine
Stories — die dazu gehören zu D2).

**Offen für D2 (Storybook-Seite) — erledigt mit D2 (2027-01-02), Ergebnis im
Abschnitt „Storybook-Rewiring auf die D1-Fixtures (D2, 2027-01-02)“ unten:**
Auftragsliste war: `context.js` `empty()` → Fixture `kb-empty`; `errorState()`
→ Fixture `state-error` (Hülle) mit bestehendem `error-actions`; die
Listen-Kopf-/Fußnoten-Reste in `desktopPrototype()`, `mobilePrototype()` und
`kbInteractive()` → Fixtures `list-heading-messages`/`list-heading-blocks`,
`exchange-footnote`, `takeover-readonly-note`, `takeover-mode-note-create`;
`takeoverModeMatrix()` und die Stories `states.stories.js`,
`prototypes.stories.js`, `takeover.stories.js` auf die neuen Fixtures
umstellen; die zwei oben genannten Proben in `context.test.js` dabei anpassen.

### Storybook-Rewiring auf die D1-Fixtures (D2, 2027-01-02)

Paket D2 stellt die Storybook-Handspiegel in `storybook/src/context.js` auf die
mit D1 generierten Fixtures um; produktives Markup (`internal/ui/`) blieb
unverändert, ebenso alle Bestands-Fixtures und die Story-IDs.

**Rewiring (alt → neu):**
- `empty()`: handgeschriebenes KB-Leerzustands-HTML → `fixtureHtml("kb-empty")`
  (Partial `ctxKbEmpty`). Ausgabe nur in der Einrückung (Whitespace zwischen
  Tags) geändert, sichtbare Texte bytegleich.
- `errorState(message)`: handgeschriebene Fehlerhülle + `error-actions` →
  Hülle aus `fixtureHtml("state-error")` (Partial `ctxStateError`),
  parametrisiert. **Entscheidung:** Das Fixture trägt eine feste Beispiel-
  Meldung inkl. Retry-URL (Rolle „gibtsnicht“). Statt den Beispielstate in
  der Story ausdrücklich zu benennen, wird die Hülle für variable Meldungen
  parametrisiert: die Beispiel-Meldung wird per Platzhalter-Ersatz durch die
  übergebene (HTML-escapte) Meldung ersetzt, der Beispiel-Aktionsblock durch
  das bestehende `error-actions`-Fixture (Retry-Link Rolle dev, wie bisher);
  die Ersetzung wirft, wenn die Platzhalter im Fixture fehlen. Aufrufer
  (`states.stories.js` Error/LightDark) bleiben unverändert bedient; Ausgabe
  nur in Einrückungs-Whitespace geändert, Meldung und Retry-URL wie bisher.
- `desktopPrototype()`: inline Listen-Kopf → `list-heading-messages`, inline
  „Dieselbe Blockliste…“-Fußnote → `exchange-footnote`, inline „Nur lesen…“-
  Fußnote → `takeover-readonly-note`. Ausgabe **byte-identisch** zur
  bisherigen Story (Render-Diff alt/neu nachgewiesen).
- `mobilePrototype()`: inline Message-Kopf → `list-heading-messages`.
  **Entscheidung (EINTRÄGE):** mobil stand bisher ohne „EINTRÄGE“ (nur die
  Zahl), produktiv (`ctxListHeading`) mit. Bewusst **an die Produktion
  angeglichen** — kein Test-Pin und keine visuelle Baseline betrafen die
  Abweichung (Prototyp-Stories haben keine Visual-Cases); einziger sichtbarer
  Unterschied der Story: „4“ → „4 EINTRÄGE“.
- `kbInteractive()`: inline „Modus laut Registry: create…“-Fußnote →
  `takeover-mode-note-create` (byte-identisch); `bindKbInteractive` bleibt als
  Verhaltens-Bindung (kein Markup) bestehen — der mittelfristige Punkt
  (geteiltes Skript) bleibt dokumentiert.
- `takeoverModeMatrix()`: **Entscheidung:** die abschließende Fußnote bleibt
  bewusst inline — sie erklärt den Storybook-only-Modusvergleich und hat
  keinen 1:1-Produktionsblock (kein Fixture vorhanden).
- Stories: `states.stories.js` (Empty/Error/LightDark), `prototypes.stories.js`,
  `takeover.stories.js`, `kb.stories.js` nutzen die umgestellten Helfer mit
  unveränderten Signaturen weiter; nur Kommentare nachgezogen. **Story-IDs
  unverändert** (`stories.test.mjs`-Gate grün: 102 IDs, 204 Checks).

**Probe-Anpassungen in `context.test.js`** (beide weiterhin strukturelle
Deckungsgleichheits-Proben zur Produktion, nicht verwässert):
- (a) „Empty-Fixture und Already-Karte bleiben strukturell deckungsgleich“
  (vorher „Empty-Übergangsrenderer und Already-Karte …“): die drei Texte
  werden gegen `ctxKbEmpty` in `kontextstates.html` und gegen das
  `kb-empty`-Fixture geprüft statt gegen `kontext.html`/`context.js`; neu
  gepinnt: `empty()` === `fixtureHtml("kb-empty")` (Byte-Gleichheit) und
  keine Markup-Kopie des Leerzustands mehr in `context.js`.
- (b) „Produktive Templates verwenden die geteilten Kontext-/Chrome-Partials“:
  Define-Prüfung jetzt über beide Dateien (`kontext.html` + `kontextstates.html`,
  inkl. der zwölf D1-Defines); Aufrufe in `kontext.html` um die D1-Partiale
  erweitert; der `ctxErrorActions`-Aufruf wird jetzt in `ctxStateError`/
  `ctxKbError` in `kontextstates.html` erwartet (genau zwei Aufrufe, keiner
  mehr in `kontext.html`); die Zählproben („eine Markup-Wahrheit“) laufen über
  beide Dateien zusammen und pinnen zusätzlich die drei Zustands-Überschriften
  (je genau einmal über beide Dateien). Chrome-Teil unverändert.
- Zusätzlich gepinnt im bestehenden Test „Error-Fixture ist der produktive
  Retry-Link mit View-State“: die `errorState()`-Parametrisierung (Hülle aus
  `state-error`, variable Meldung, `error-actions` eingebettet, keine
  gibtsnicht-Reste, HTML-Escaping). Testzahl bleibt 150.

**Bewusst inline geblieben (kein Fixture vorhanden, dokumentiert):** KB-
Überschrift mit Zählern (Desktop-Prototyp), mobile KB-Überschrift und
Titelzeile, Device-Rahmen, Takeover-Knopf/-Panel (data-action-Haken),
AlreadyReferenced-Fußnote (kein Storybook-Gegenstück), Schluss-Hülle
„Kontext ist nicht verfügbar“ (kein Storybook-Gegenstück),
TakeoverModeMatrix-Fußnote.

**Verifikation (sequenziell, D2 2027-01-02):** `go build ./...` grün;
`go test -count=1 ./internal/ui/ ./internal/registry/` grün; in `storybook`:
`env -u LD_LIBRARY_PATH npm test` **150/150 grün** (vorher 148/150 — die zwei
angepassten Proben jetzt grün); `env -u LD_LIBRARY_PATH npm run build` grün;
`env -u LD_LIBRARY_PATH npm run test:browser` 3/3 grün (204 Checks,
Story-Gate unverändert); `env -u LD_LIBRARY_PATH npm run test:visual`
**28/28 grün, kein Baseline-Diff** — `kontext-states-light`/`-dark` bleiben
grün, weil `empty()`/`errorState()` nur Einrückungs-Whitespace zwischen Tags
ändern (sichtbare Texte bytegleich, Render-Diff alt/neu nachgewiesen) und
`desktopPrototype()`/`kbInteractive()` byte-identisch rendern; die
mobile-EINTRÄGE-Angleichung betrifft keinen Visual-Case (Prototyp-Stories
haben keine Baselines). Kein Baseline-Update nötig, kein offener Pixel-Diff.

**Offen nach D2 (2027-01-02):** neun der 15 D1-Fixtures hatten weiterhin keine Story-Nutzung
(`state-no-role`, `explain-report`, `list-heading-blocks`, `markdown-block`,
`tokens-footnote-messages`/`-markdown`, `kb-error`, `takeover-mode-note-append`,
`takeover-none-note`) — neue Stories nur mit `stories.test.mjs`-Nachpflege
(`erwarteteStoryIds` + Check-Zahl); `bindKbInteractive` mittelfristig durch
ein geteiltes Skript ersetzen; die oben benannten inline gebliebenen Hüllen.
Katalogstand unverändert nachgezählt: **133 Stories / 135 Fixtures**.
**Erledigt mit D3 (2027-01-02):** der Punkt „neun Fixtures ohne Story-Nutzung“
ist mit der Matrix-Story `ZustaendeMatrix` abgearbeitet (Details im D3-Abschnitt
unten); offen bleiben `bindKbInteractive` und die inline gebliebenen Hüllen.

### Story-Matrix für die übrigen D1-Fixtures (D3, 2027-01-02)

Paket D3 deckt die neun seit D1 ohne Story-Nutzung gebliebenen D1-Fixtures mit
genau einer neuen Matrix-Story ab; produktives Markup (`internal/ui/`) blieb
unverändert, ebenso alle Bestands-Fixtures, Story-IDs und visuellen Baselines.

**ID-Prüfung je Fixture (Voraussetzung der Matrix):** alle neun sind ID-frei —
verifiziert per grep im generierten HTML (`storybook/src/generated/*.html`, kein
`id="…"`) und in den Defines von `internal/ui/kontextstates.html` (kein
`id=`-Attribut, auch keine template-generierten IDs): `state-no-role`,
`explain-report`, `list-heading-blocks`, `markdown-block`,
`tokens-footnote-messages`, `tokens-footnote-markdown`, `kb-error`,
`takeover-mode-note-append`, `takeover-none-note`. Die jsdom-Probe pinnt die
ID-Freiheit zusätzlich gegen die Kontextstates-Quelle und die neun Fixtures
(Regression, falls je ein Define eine ID bekäme, müsste die Matrix geteilt oder
die Story entfernt werden).

**Matrix-Design:** eine Story `ZustaendeMatrix` in `states.stories.js` (Titel
„Kontext / States“, Story-ID `kontext-states--zustaende-matrix`) rendert die
neun Fixtures je genau einmal als benannte Zustandsmatrix — Muster wie
`sprint-liste.stories.js`/`mobil-startkarte.stories.js`:
`<section class="ds-catalog-state ds-catalog-zustandsmatrix"><h3>{name}</h3>{fixtureHtml(name)}</section>`,
gefasst in einer einzigen Dark-Matrix über `scope()` (Default-Theme dark). Die
Namen stehen ausdrücklich als Liste, weil die Fixtures über die Komponenten
`kontext-state`/`kontext-inhalt`/`kb`/`takeover` verstreut sind (kein
gemeinsamer `fixtureNames()`-Aufruf). **Entscheidung gegen ein LightDark:**
alle neun sind ID-frei, ein LightDark wäre technisch zulässig — aber die
Theme-Darstellung dieser Blocktypen deckt die bestehende `LightDark`-Story
desselben Titels mit ihren visuellen Baselines (`kontext-states-light`/`-dark`)
bereits ab; die Matrix dient dem Katalog-Nachweis der neun Fixtures, nicht
neuer Theme-Prüfung. Eine Story statt zwei hält das Gate bei 2 statt 4
zusätzlichen Checks.

**Overflow-Befund und Fix (Story-Gate):** der erste Browser-Lauf meldete
`kontext-states--zustaende-matrix [mobil] overflow=true` (390px): die
Zustands-Hüllen `.ctx-state` tragen produktiv `width: 720px; max-width: 100%` —
als Grid-Item in der auto-Spalte von `.ds-catalog-state` ist die Prozentangabe
zyklisch, die Spalte wuchs auf 720px (gemessen: Sektion 343px breit,
scrollWidth 720px; nur `state-no-role` und `kb-error` betroffen). Fix nach dem
vorhandenen `.ds-catalog-sprintzeile`-Muster: neue Modifier-Klasse
`.ds-catalog-zustandsmatrix` in `catalog.css` mit
`grid-template-columns: minmax(0, 1fr)` pinnt die Spalte auf die Sektionsbreite,
damit `max-width: 100%` wieder greift (Nachmessung: alle neun Sektionen
343/343, kein Overflow). Kein produktives CSS angefasst.

**jsdom-Gegenprobe:** neuer Test „ZustaendeMatrix bündelt die neun ID-freien
D1-Fixtures bytegleich aus dem Generator“ in `context.test.js` rendert die Story
im jsdom-Scope und pinnt: genau eine Sektion je Fixture, die neun Namen als
Überschriften in Listenreihenfolge und das Sektions-Markup je Fixture bytegleich
aus `fixtureHtml` (kein Hand-Markup); zusätzlich ist die ID-Freiheit gegen
`kontextstates.html` und die neun Fixtures gepinnt. Die Story-Liste im Test
„Story-Module laden und referenzieren nur vorhandene Fixtures“ erwartet
`ZustaendeMatrix` jetzt mit. Testzahl 150 → 151.

**Gate:** `stories.test.mjs` — `kontext-states--zustaende-matrix` sortiert in
`erwarteteStoryIds` aufgenommen (nach `kontext-states--summary-mobile`),
Kommentar und Assert von 204 auf 206 Checks (102 → 103 Stories) angehoben;
Titel „Kontext / States“ war bereits in `titles`.

**Verifikation (sequenziell, D3 2027-01-02):** `go build ./...` grün;
`go test -count=1 ./internal/ui/ ./internal/registry/` grün; in `storybook`:
`env -u LD_LIBRARY_PATH npm test` **151/151 grün**;
`env -u LD_LIBRARY_PATH npm run build` grün;
`env -u LD_LIBRARY_PATH npm run test:browser` **3/3 grün (206 Checks,
103 IDs)** — nach dem oben beschriebenen Overflow-Fix; der erste Lauf war nur
für die neue Story mobil rot (Overflow, kein Dupe/axe/Konsole);
`env -u LD_LIBRARY_PATH npm run test:visual` **28/28 grün, kein Baseline-Diff**
(neue Stories haben keine Baselines; die 28 Bestands-Cases unverändert).
Katalogstand nachgezählt und gesetzt: **134 Stories / 135 Fixtures**
(`grep -c "^export const" storybook/src/*.stories.js`,
`ls storybook/src/generated/*.html | wc -l`).

**Offen nach D3:** keine der 15 D1-Fixtures mehr ohne Story-Nutzung; es bleiben
`bindKbInteractive` (mittelfristig geteiltes Skript) und die im D2-Abschnitt
benannten inline gebliebenen Hüllen (KB-Überschrift mit Zählern, mobile
Titelzeile, Device-Rahmen, Takeover-Knopf/-Panel, TakeoverModeMatrix-Fußnote,
AlreadyReferenced-Fußnote, Schluss-Hülle „Kontext ist nicht verfügbar“).

## Nächste Iteration

1. **Offene Designfragen klären (Penpot-Review):** Kostenformat der
   Sprintzeile (Planung `%.4f`/„Kosten unbekannt“ gegen Lauf/Budget
   `%.2f`/„—“ — derzeit bewusste Modusvariante, keine neue visuelle
   Wahrheit). **Erledigt mit Paket E (2027-01-02):** der Light-Theme-Kontrast
   der Live-Pille (`.live-status.neutral`) ist behoben (Text über
   `var(--color-text-default)`); die Severity-Zuordnung der Problemkarten ist
   vom Nutzer bestätigt (danger: run_failed/gate_rejected; warning:
   deferred/budget_limit/tool_denied/model_mismatch/model_conflict; info:
   drift); der Summary-Footer-Punkt ist geklärt (Penpot „03 Kontext“ zeigt
   „Summary Fuss“/„Cache-Präfix zusammenhängend“ auch in der Desktop-Instanz
   „Proto / Kontext / Desktop“ sichtbar — produktives Verhalten entspricht
   dem Design). Die früheren Kontrastbefunde sind mit Revision 307 behoben.
2. **Design-first-States:** Für Button Loading/Danger sowie Feld Error/Disabled
   die tatsächlichen produktiven Anwendungsfälle bestimmen und erst dann als
   implementiert markieren.
3. **Loading-Cold-Start** nach SSR/htmx-Entscheidung.
4. **Erledigt mit Paket D2 (2027-01-02):** die Übergangsrenderer `empty()`/
   Fehlerhülle/Listen-Köpfe/Fußnoten sind auf die D1-Fixtures umgestellt
   (Details im D2-Abschnitt „Storybook-Rewiring auf die D1-Fixtures“), die
   zwei seit D1 roten strukturellen Proben in `context.test.js` sind
   angepasst und grün (`npm test` 150/150), `test:visual` 28/28 ohne
   Baseline-Diff. **Erledigt mit Paket D3 (2027-01-02):** die neun übrigen
   D1-Fixtures ohne Story-Nutzung rendern jetzt in der Matrix-Story
   `ZustaendeMatrix` (`states.stories.js`, Details im D3-Abschnitt); Gate auf
   103 IDs/206 Checks gehoben, `npm test` 151/151, `test:browser` 3/3,
   `test:visual` 28/28 ohne Baseline-Diff. **Offen geblieben:**
   `bindKbInteractive` mittelfristig durch ein geteiltes Skript ersetzen.
5. **Penpot-Nachpflege:** Nach weiteren externen Designänderungen die neue
   Revision und die Token-JSON aktualisieren; Repository-Builds verändern
   weiterhin keine Penpot-Themes oder Komponenten.
