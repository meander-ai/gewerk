# Design-System-Coverage

- Stand: 2027-01-02
- Designquelle: Penpot-Datei **Startseite Pilot** in `https://design.penpot.app`, live gelesen und synchronisiert; **Designrevision 317** (Token-Sets unverändert seit 307; dazwischen lag ein nicht attribuierbarer externer Zwischenstand 308, siehe „Review-Entscheidungen 2027-01-02“). Davon getrennt steht die versionierte Token-JSON `docs/design-tokens/gewerk.tokens.json` auf **Token-Exportrevision 307** (`source.instance`/`source.revision`)
- Lokale Zielinstanz: http://127.0.0.1:9001 (Penpot 2.19.6) — die Migration zur lokalen Instanz ist **vorbereitet**, aber noch nicht als erfolgt verbucht; führend bleiben die Cloud-Datei (Designrevision 317) und die Token-JSON (Token-Exportrevision 307), eine lokale Revision wird nicht behauptet (Schrittfolge: [`penpot/README.md`](../../penpot/README.md))
- Codequelle: Integration von `origin/main` `971dd5a` und `origin/feature/standalone-app` `29e6f21` auf Base `f81fad4` (Merge nach `release/v0.28.0`); die Code-Integration ist erfolgt, Go-UI und volle Go-Suite sind grün
- Katalogstand: 133 Stories (7 Foundations, 33 Button/Feld/Status/Sprintzeile, 44 Kontext/Mobil/Workflow, 8 Sprint-Liste, 8 Sprint-Start, 7 Board, 7 Mobile Startkarte, 7 Sprint-Detail, 12 Mobil Board); 129 generierte Fixtures
- Integrationsnachweis (dieser Merge-Stand): `go run ./cmd/fixtures` erzeugte 129 Fixtures, Storybook-Index nach Build 132 Stories, `npm test` nach Build 165/165 bestanden, `visual/cases.json` 28 Cases; serieller Browser-Gesamtlauf Exit 0 (5/5 Testdateien, davon produktive Go-UI in sechs Breiten und Story-Gate in Desktop/Mobil — eine aggregierte Story-Check-Zahl wurde nicht gesondert ausgezählt) und read-only Visual-Gate Exit 0 (28/28 Cases, 0 fehlgeschlagen, 0 Diagnose, keine Baseline geändert)
- Verbindlicher Workflow: [ADR 0034](../adr/0034-design-system-workflow.md) und [ADR 0037](../adr/0037-lokale-design-werkbank.md); lokale Startanleitung: [`penpot/README.md`](../../penpot/README.md)

**Einordnung der Verifikationsabschnitte:** Die datierten Abschnitte weiter
unten dokumentieren die historischen Einzelstände der beiden Ausgangsbranches
(`main` und `feature/standalone-app`) einschließlich ihrer damaligen Test-,
Story-Gate- und Katalogzahlen. Verbindlich für den aktuellen Stand ist allein
der Integrationsnachweis oben.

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

## Penpot: 40 logische States in 18 Library-Einträgen

Die 40 Matrixzeilen bezeichnen die fachlichen Design-States; seit Revision 317
sind alle 40 auch in Penpot abgebildet. Organisiert sind sie in **18
Library-Einträgen**: **9 Standardkomponenten und 9 echte Variant-Gruppen**
(31 Varianten in den Gruppen plus 9 Standardkomponenten). Die
Zeilenbezeichnungen benennen also logische States, nicht mehr ausschließlich
separate Komponenten. Gegenüber Revision 307 (39 States) kam mit den
Review-Entscheidungen vom 2027-01-02 genau ein State hinzu: `WartetAufMensch`
als siebte Variante der Status-Variant-Gruppe.

| # | Penpot-Komponente | Go / CSS | Storybook | Status und offene Prüfung |
|---:|---|---|---|---|
| 1 | Button / Primary / Default | `sprints.html`, `board.html`, `kontext.html`; `.button.primary` | `button.stories.js` | **kataloggeprüft**; Markup aus geteiltem Partial `dsButton` (Fixtures); produktive Primary-Knöpfe mit `onclick` (Board, Legacy) bleiben außerhalb der Fixture-Parität; die Pilot-/Mobile-Sprint-Knöpfe tragen seit dem Sprint-Aktionen-Cleanup `data-sprint-action` statt `onclick` (Abschnitt „Gemeinsame Sprint-Aktionen“) |
| 2 | Button / Primary / Focus | allgemeines `:focus-visible` plus Primary-Regel | `button.stories.js` mit echtem Fokus | **kataloggeprüft**; Penpot-Tokens plus bewusstem Outline, Go-Focus-Parität offen |
| 3 | Button / Primary / Disabled | native Disabled-Nutzung in `kontext.html`; generische CSS | `button.stories.js` | **kataloggeprüft**; Disabled-Fixture aus `dsButton`; der produktive Takeover-Button (data-action, disabled) steht seit der Controls-Migration im geteilten Partial `ctxTakeoverControls` (Fixture bytegleich go-getestet), bleibt aber wie andere `data-action`-Formen außerhalb der `dsButton`-Parität; weitere Einsatzorte offen |
| 4 | Button / Primary / Loading | kein produktiver Button mit `aria-busy`; produktiv existiert der separate Seitenindikator `data-ctx-loading` (`ctxLoading`) in `kontext.html` | `button.stories.js` mit `aria-busy` | **kataloggeprüft**, **Designreserve 2027-01-02** (Audit 2027-01-02 auf Basis `02bf993`): kein produktiver Button mit `aria-busy`; Fixture aus `dsButton` (`aria-busy`), keine Go-Paritätsbehauptung, nicht als produktiv implementiert markiert |
| 5 | Button / Secondary / Default | `.button.secondary`; produktive Submit-Knöpfe in `board.html`, `sprints.html` über Partial `dsButton` | `button.stories.js` | Katalog **browser-/axe-geprüft**; Bytegleichheit Fixture ↔ Board-Anlegen-Knopf go-getestet; Knöpfe mit `onclick` (Board/Legacy) außerhalb, Pilot-/Mobile-Sprint-Knöpfe seit dem Sprint-Aktionen-Cleanup mit `data-sprint-action` |
| 6 | Button / Danger / Default | CSS-Klasse `.button.danger` vorhanden, aber kein produktiver `.button.danger` in den top-level UI-Templates; produktive Close-Aktionen in `sprints.html` nutzen `.running-close` oder `.button.secondary` | `button.stories.js` | **kataloggeprüft**, **Designreserve 2027-01-02** (Audit 2027-01-02 auf Basis `02bf993`): das Fixture-Label „Sprint schließen“ in `internal/ui/fixtures.go` ist nur ein Katalogbeispiel, kein belegter Produktivfall; Fixture aus `dsButton`, nicht als produktiv implementiert markiert |
| 7 | Feld / Default | generische `.field`-CSS statt Planungsscope | `field.stories.js` | Tokens strukturell geprüft; **kataloggeprüft**; Markup aus `dsField`-Fixtures; produktive Default-Anwendung weiter offen |
| 8 | Feld / Focus | `.field input:focus-visible` | `field.stories.js` mit echtem Fokus | **kataloggeprüft**; Go-Focus-Parität offen |
| 9 | Feld / Error | `.field.error`, `aria-invalid`, beschriebene Hilfe; kein produktives `.field.error` oder `aria-invalid` außerhalb `components.html`/Fixtures | `field.stories.js` | **kataloggeprüft**, **Designreserve 2027-01-02** (Audit 2027-01-02 auf Basis `02bf993`): kein produktiver Anwendungsfall; Error-Fixture aus `dsField` (`aria-invalid`) vorhanden, nicht als produktiv implementiert markiert |
| 10 | Feld / Disabled | native Disabled-CSS; kein produktiv disabled Textfeld; Readonly separat in `sprints.html` | `field.stories.js` für beide States | **kataloggeprüft**; Disabled **Designreserve 2027-01-02** (Audit 2027-01-02 auf Basis `02bf993`: kein produktiv disabled Textfeld); das readonly Sprintnamen-Feld ist dagegen real, rendert produktiv über `dsField`, Bytegleichheit go-getestet |
| 11 | Status / Bereit | `statusTone`, `.status-badge.neutral` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus`; Fixture-Bytegleichheit in Planungszeilen go-getestet; **kataloggeprüft**; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 12 | Status / Laeuft | `statusTone`, `.status-badge.info` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus` (Fixture mit produktivem Text `läuft`); **kataloggeprüft**; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 13 | Status / Fertig | `statusTone`, `.status-badge.success` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus` (Fixture `fertig`); **kataloggeprüft**; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 14 | Status / Wartet | `statusTone`, `.status-badge.warning` | `status.stories.js` | Go-Mapping aus `dsStatus`-Fixtures (Fixture `status-wartet`, Text `wartet`); **kataloggeprüft**; eigene Penpot-Variante `Wartet` mit Text exakt `wartet` seit Revision 317 (Designreview 2027-01-02); Penpot-Statusfarben synchronisiert |
| 15 | Status / Zurueckgestellt | `statusTone`, `.status-badge.danger` | `status.stories.js` | Go-Mapping und Markup aus `dsStatus` (Fixture `zurückgestellt`); **kataloggeprüft**; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 16 | Status / Kostenlimit | `sprints.html`, `.budget-status` | `status.stories.js` | Fixture ableitet über `mobileSprintStatus` (wie mobile Startkarte), Bytegleichheit go-getestet; Budgetansicht nutzt `dsStatus` mit Klasse `budget-status`; **kataloggeprüft**; weiter außerhalb von `statusTone`; Penpot-Statusfarben mit Revision 307 synchronisiert |
| 17 | Sprintzeile / Bereit | `sprints.html` (Partial `sprintTask`, Mode `planning`); `.planning-task` | `sprintzeile.stories.js` `Bereit` | **strukturell geprüft + kataloggeprüft**: gemeinsames Partial mit Lauf/Budget, Fixture bytegleich auf der produktiven Planungsseite (Go-Test); `bereit` ist nur Fallback für eine unveränderte Aufgabe, kein globaler Initialstate |
| 18 | Sprintzeile / Laeuft | wie #17, Mode `running`; `.running-task` | `Laeuft` (Laufvariante) | **strukturell geprüft + kataloggeprüft**: Registry-basierter visueller State; Fixture bytegleich auf Lauf- und Budgetseite |
| 19 | Sprintzeile / Fertig | wie #17 | `Fertig` | **strukturell geprüft + kataloggeprüft**: wie #17/#18 |
| 20 | Sprintzeile / Zurueckgestellt | wie #17 plus Retry je Modus | `ZurueckgestelltPlanung`, `ZurueckgestelltLauf` | **strukturell geprüft + kataloggeprüft**: „Erneut versuchen“ in beiden Modi nur bei zurückgestellt; „Entfernen“ nur in der Planung (Registry lehnt während Lauf ab, `sprintRemove`/CodeSprintRunning, registry-seitig getestet); Byte-Parität beider Varianten go-getestet |
| 21 | Sprintzeile / Wartet | wie #17 | `Wartet` | **strukturell geprüft + kataloggeprüft**: Fixture mit unbekannten Kosten zeigt die Planungsform „Kosten unbekannt“ der vom Designreview 2027-01-02 bestätigten Kosten-Modusvariante |
| 21a | Sprintzeile / WartetAufMensch (produktiv) | wie #17; Status aus `taskStatus`/`onlyHumanAhead` (`sprintstart.go`) | `WartetAufMensch` | **in Penpot seit Revision 317 abgebildet** (Designreview 2027-01-02): eigene Variante `WartetAufMensch` in der Status-Variant-Gruppe (Property `Zustand`), Text exakt `wartet auf Mensch`, Warning-Semantik wie `Wartet` (`color.semantic.warning` am Punkt, `color.text.default` am Text, `color.semantic.warningSurface` auf der Fläche); die beiden Penpot-Prototyp-Instanzen `Status #107` (02 Prototype, Screens „05 · Mobil“ und „06 · Mobil Kostenlimit“) sind fachlich bestätigt auf diese Variante umgestellt; die Sprintzeilen-Variant-Gruppe selbst hat weiterhin keinen separaten WartetAufMensch-Zeilenstate; Penpot-Zählung jetzt 40 States |
| 22 | Mobil / Kopf | `chrome.html` (Partial `mobileKopf`); `mobile.css` | `mobil-kopf.stories.js` | **strukturell geprüft**: Fixture bytegleich auf produktiven Seiten (Go-Test); Marke als Startlink, Menü ADR/Einrichten wie produktiv; kataloggeprüft (Browser/axe) |
| 23 | Mobil / Navigation / Sprint | `chrome.html` (Partial `mobileNavigation`); `mobile.css` | `mobil-navigation.stories.js` `NavigationSprintAktiv` | **strukturell geprüft**: genau ein aktiver Link mit `aria-current="page"` (Go- und Storybook-Test); Fixture bytegleich auf `/sprint`; kataloggeprüft |
| 24 | Mobil / Navigation / Board | wie #23 | `NavigationBoardAktiv`, `NavigationAufgabenAktivKontext` | **strukturell geprüft**: Im Kontext ist produktiv „Aufgaben“ aktiv, nie Board; aktiver Link mit `aria-current`; Fixture bytegleich auf der Kontextseite; kataloggeprüft |
| 25 | Kontext / Message / System Stable | `kontext.html` (Partial `ctxMessage`), `kontext.go`; `.ctx-message` | `message.stories.js` `SystemStable` | **strukturell geprüft**: Markup aus geteiltem Partial, Fixture bytegleich auf der Produktivseite; Klassenmodell go- und storybook-getestet (Basis immer `ctx-mobile`) |
| 26 | Kontext / Message / User Fluechtig | wie #25 | `message.stories.js` `UserFluechtig` | wie #25 |
| 27 | Kontext / Message / Rolle | wie #25 | Kombistory `RolleAuftrag` | wie #25; compact ergänzt `ctx-compact ctx-mobile-compact` |
| 28 | Kontext / Message / Auftrag | wie #25 | Kombistory `RolleAuftrag` | wie #27 |
| 29 | Kontext / Mobile Message / System | `kontext.html`, `mobile.css` | `message.stories.js` `MobileVarianten` | **strukturell geprüft**: dieselben Fixtures wie Desktop, Mobil nur über Scope `data-mobile`; kataloggeprüft |
| 30 | Kontext / Mobile Message / User | wie #29 | `MobileVarianten`, `MobileKompakt` | wie #29 |
| 31 | Kontext / KB Vorschlag / Default | `kontext.html` (Partial `ctxKBSuggestion`); `.ctx-kb` | `kb.stories.js` `VorschlagInitial` | **strukturell geprüft**: `data-yaml` kanonischer Übernahmeswert (Fixture bytegleich auf Produktivseite); Initial ungecheckt; jsdom-Integrationstest Attribut→Auswahl→Code gegen das gemeinsame Modul `static/kb-interactive.mjs` |
| 32 | Kontext / KB Vorschlag / Selected | Checkbox und JS in `internal/ui/static/kb-interactive.mjs` (Bootstrap in `kontext.html`) | `kb.stories.js` `SelectedBeispiel` | **strukturell geprüft**: Selected nur als ausdrücklicher Nach-Interaktions-/Beispielstate; produktiver Initialzustand leer/disabled (Integrationstest); Interaktion steht seit der Skript-Migration genau einmal im gemeinsamen Modul, Produktion und Storybook nutzen dieselbe Datei |
| 33 | Kontext / KB Already | `kontext.html` (Partial `ctxKBAlready`); `.ctx-already` | `kb.stories.js` `AlreadyInContext` | abgedeckt; byte-identische Partial-Extraktion ohne Designänderung; Already-Karten ohne Eingabefeld stören die Bindung nicht (Integrationstest); strukturelle Gegenprobe |
| 34 | Kontext / Summary | `kontext.html` (Partial `ctxSummary`); `.ctx-summary` | `states.stories.js` `Summary`/`SummaryMobile` | **strukturell geprüft**: Storybook wie Go immer `ctx-mobile` und Footer, Desktop/Mobil nur über Scope `data-mobile`; Fixture bytegleich. **Entschieden (Designreview 2027-01-02):** `Cache-Präfix zusammenhängend` bleibt auf Desktop und Mobil überall; Penpot Desktop ist angeglichen — Main `Kontext / Summary` und seine Desktop-Instanz tragen seit Revision 317 den Footer `Summary Fuss` (1:1 aus der mobilen Footer-Variante übernommen, `color.text.muted`, `font.size.xs`) |
| 35 | Kontext / State / Loading | `kontext.html` (Partial `ctxLoading`); `.ctx-loading`, `.ctx-skeleton` | `states.stories.js` `Loading` | **strukturell geprüft + browser-belegt**: Reload-/Navigationsindikator an GET-Formularen und Retry-Links mit `aria-busy`, `pageshow` stellt wieder her; Browser-Test mit verzögerter lokaler Antwort bestanden. **SSR-Cold-Start entschieden 2027-01-02:** bewusst akzeptierte Grenze (Browser-eigenes Ladeverhalten, kein eigener Indikator; siehe Abschnitt „SSR-Cold-Start 2027-01-02“) |
| 36 | Kontext / State / Empty | `kontext.html` (Partial `ctxEmpty`), Texte typisiert in `kontext.go` | `states.stories.js` `Empty` (Fixture `kb-leer`) | **strukturell geprüft**: Markup aus geteiltem Partial, Fixture bytegleich auf der produktiven Leerzustands-Seite (Go-Test); `empty()` als JS-Renderer entfernt; wie vereinbart keine produktive Designänderung |
| 37 | Kontext / State / Error | `kontext.html` (Partial `ctxError` an beiden Fehlerstellen, nutzt `ctxErrorActions`), Daten typisiert in `kontext.go` | `states.stories.js` `Error` (Fixture `error-kontext`) | **strukturell geprüft**: vollständige Hülle aus geteiltem Partial an beiden Fehlerstellen; `error-kontext` (Beispiel-Meldung der Story) und `error-kb` (produktiver Stand-Mismatch) bytegleich go-getestet; `errorState()` als JS-Renderer entfernt; Render-Diff: Kontextfehlerseite byte-identisch, KB-Fehlerseite nur Einrückungs-Whitespace (kompaktiert identisch, siehe Verifikation) |
| 38 | Kontext / Takeover / Create | `kontext.html` (Partial `ctxTakeover`, Bedienblock seit der Controls-Migration aus Partial `ctxTakeoverControls`), `kontext.go` | `takeover.stories.js` `CreateInitial`/`CreateBeispiel`; Interaktion `kb.stories.js` `InteraktionCreate` | **strukturell geprüft**: produktiver Initialstate leer (`kb: []`), Beispielstate ausdrücklich benannt; Fixture bytegleich; Beispielpfade aus tatsächlichen Registry-Suggestions; der vollständige Bedienblock (Button, Panel, Zurück, Modus-Hinweis, Fußzeile) kommt aus `ctxTakeoverControls` mit typisierten Daten (`ctxTakeoverControlsDaten`), Controls-Fixture bytegleich auf der produktiven Create-Seite go-getestet |
| 39 | Kontext / Takeover / Append | wie #38 | `takeover.stories.js` `AppendInitial`/`AppendBeispiel` | wie #38; Modusvergleich nur als ausdrücklich benannte `TakeoverModeMatrix`; Interaktion mit genau einem Modus; Append-Controls-Fixture bytegleich auf der produktiven Append-Seite go-getestet |

**Ergebnis:** Die Basis-States #1–16 haben eigene Stories, die seit dem
Fixture-Generator ausschließlich Markup aus den geteilten Partials in
`internal/ui/components.html` rendern. #4, #6, #9 und #10 sind seit der
User-Entscheidung vom 2027-01-02 **Designreserve** (design-first/kataloggeprüft
ohne Produktivfall zum Auditdatum; Details und Audit-Nachweis im Abschnitt
„Designreserve 2027-01-02“; ihre Fixtures entstehen aus denselben
Partials). #17–21
(Sprintzeile) haben seit der Sprintzeilen-Parität eigene Stories und ein
gemeinsames Partial `sprintTask` mit explizitem `Mode=planning|running`;
#21a hat seit den Review-Entscheidungen vom 2027-01-02 eine eigene
Penpot-Variante `WartetAufMensch` in der Status-Variant-Gruppe (Penpot-Zählung
jetzt 40 States). #22–24 (Mobil/Kopf und Navigation) haben seit den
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
`ctxTakeover`, `ctxTakeoverControls`, `ctxErrorActions`, `ctxSummary`,
`ctxKBSuggestion`, `ctxKBAlready`, `ctxLoading`, `ctxEmpty` und `ctxError` in
`internal/ui/kontext.html` (die beiden letzteren mit typisierten Daten aus
`kontext.go`: `ctxEmptyDaten`, `ctxErrorDaten`; `ctxTakeoverControls` mit
`ctxTakeoverControlsDaten` für Modus und Takeover-Vorschau) sowie
`ctxShellHeader`, `ctxControls` (GET-Formular mit Rollen-/Format-/
Sichtwechsel) und `ctxTabs` (Aufgabenbereiche-Navigation) in
`internal/ui/kontextshell.html` — der einzigen Definitionsdatei für diese
drei Partials — mit den produktiven Datenbuildern `CtxControlsDaten()` und
`CtxTabsDaten()` sowie `.DesktopURL`/`.KontextURL` aus `kontext.go`;
`kontext.html` ruft `ctxShellHeader` und `ctxTabs .CtxTabsDaten` auf. Seit der
Sprintzeilen-Parität kommt die Sprintzeile aus dem Partial `sprintTask` in
`internal/ui/sprints.html` hinzu (fachlicher Kanon `registry.SprintTaskView`,
expliziter `Mode=planning|running`), seit den Mobile-Karten-Slices die
mobilen Startkarten aus den Partialen `mobileSprintCard`, `mobileAddCard`,
`mobileValuesCard` und `mobileProblemsLink` in `internal/ui/mobilecards.html`
sowie die Board-Aufgabenkarte aus `boardTask` in
`internal/ui/boardtask.html`, seit dem Hüllen-Slice (2027-01-02) die
Sprint-Detail-Hüllen aus den Partialen `sprintRunningCard`,
`sprintBudgetCard`, `sprintPlanningCard` und `sprintMetrics` in
`internal/ui/sprintcards.html`, seit dem Header-Slice (2027-01-02) die
Sprint-Header und der Leer-Zustand aus den Partialen `sprintStartHeader`,
`sprintStartEmpty`, `sprintListeHeader`, `sprintRunningHeader`,
`sprintBudgetHeader` und `sprintPlanningHeader` in
`internal/ui/sprintheader.html`, seit dem Mobil-Board-Slice (2027-01-02) das
mobile Board aus den Partialen `mobileBoardNewTask`, `mobileBoardTask`,
`mobileBoardColumn` und `mobileBoard` in `internal/ui/mobileboard.html` und
seit dem B6-Slice (2027-01-02) die Recovery-Warnkarte aus dem Partial
`boardStranded` in `internal/ui/boardrecovery.html`. Der Generator
`cmd/fixtures` parst die elf Template-Dateien aus `fixtureTemplates()` in
`internal/ui/fixtures.go` (`components.html`, `chrome.html`, `kontext.html`,
`kontextshell.html`, `sprints.html`, `boardtask.html`, `boardrecovery.html`,
`mobilecards.html`, `sprintcards.html`, `sprintheader.html` und
`mobileboard.html`) und erzeugt deterministische Fixtures unter
`storybook/src/generated/` (committed; der Node-Container braucht kein Go).
`TestGenerierteFixturesSindAktuell` meldet veraltete oder verwaiste Dateien;
`TestFixtureMarkupErscheintInProduktion`,
`TestKontextFixturesErscheinenInProduktion`,
`TestKontextShellFixturesErscheinenInProduktion`,
`TestKontextControlsTabsFixturesErscheinenInProduktion`,
`TestSprintTaskFixturesErscheinenInProduktion`,
`TestStateFixturesErscheinenInProduktion`,
`TestTakeoverControlsFixturesErscheinenInProduktion`,
`TestSprintListeFixturesErscheinenInProduktion`,
`TestSprintKartenFixturesErscheinenInProduktion`,
`TestSprintHeaderFixturesErscheinenInProduktion`,
`TestBoardTaskFixturesErscheinenInProduktion`,
`TestBoardRecoveryFixtureErscheintInProduktion`,
`TestMobileKartenFixturesErscheinenInProduktion` und
`TestMobileBoardFixturesErscheinenInProduktion` prüfen Bytegleichheit von
Fixture-Markup in produktiven Seiten (Board-Anlegen-Knopf, Readonly-Feld und
Statuszeile der Sprint-Planung, Kostenlimit der mobilen Startkarte sowie
Message-Karten, Summary, KB-Karten, Takeover-Initialstate, mobiler Kopf und
Navigation auf den Kontext-/Board-/Sprint-Seiten, die Kontext-Shell mit
den acht `kontext-shell-*`-Fixtures aus `kontextshell.html` auf den
Messages-/Explain-/Desktop-Seiten, die Sprintzeilen auf Planungs-, Lauf- und
Budgetseite, die Sprint-Detail-Hüllen auf Planungs-, Lauf- und Budgetseite
inklusive des Beispielstates ohne Preistabelle, seit dem Header-Slice die
Sprint-Header und den Leer-Zustand auf Start-, Listen-, Planungs-, Lauf- und
Budgetseite, die mobilen Startkarten, das mobile Board auf /board auf
Template- und Handler-Ebene, die Board-Karten (backlog, Endzustand und seit
dem B5-Slice (2027-01-02) Fanout in einem echten Registry-Szenario mit
Quorum-Gate) sowie seit dem B6-Slice (2027-01-02) die Recovery-Warnkarte auf
/board auf Template- und Handler-Ebene; dazu KB-Leerzustand `kb-leer` und
Kontext-Fehlerhülle `error-kontext`, die KB-Fehlerhülle `error-kb`
zusätzlich bytegleich auf der produktiven Stand-Mismatch-Seite in
`TestKontextStandMismatchSperrtKBUndTakeover`, die vollständigen
Takeover-Bedienelemente `takeover-controls-create-initial` und
`takeover-controls-append-initial` bytegleich auf den produktiven
Create-/Append-Seiten in `TestTakeoverControlsFixturesErscheinenInProduktion`
(deren Partial-Einzelquelle zusätzlich in
`TestKontextTakeoverControlsPartialIstEinzigeMarkupQuelle` quelltextseitig
gesichert ist) und die Main-Paritäts-Fixtures `kontext-controls`/
`kontext-tabs` bytegleich auf der produktiven Desktop-Kontextseite in
`TestKontextControlsTabsFixturesErscheinenInProduktion` (Formular und
Navigation genau einmal als Partial definiert und aufgerufen:
`TestKontextControlsTabsPartialSindEinzigeMarkupQuelle`). Randnotiz zum
naiven Hex-Farben-Scan in `components.test.js`: Gerendertes Fixture-HTML
enthält Aufgaben-Referenzen wie `#104` (produktives Markup `#{{.ID}}`), die
zufällig nur aus Hex-Ziffern bestehen; der Scan von
`generated/fixtures.json` nimmt dezimale Task-Referenzen vor dem Vergleich
heraus (Inhalt, keine Farbquelle, mit Negativproben abgesichert) — die CSS-
und Story-Dateien bleiben unverändert scharf geprüft.

Grenzen: Die Parität gilt nur für die gerenderten Varianten und Daten. Knöpfe
mit `onclick`/`data-action` und Link-Buttons bleiben außerhalb der
Partial-Parität — mit einer seit der Controls-Migration benannten Ausnahme:
der vollständige Takeover-Bedienblock (Button mit `data-action="takeover"`,
Panel, Zurück-Knopf, Modus-Hinweis, Fußzeile) steht jetzt selbst im geteilten
Partial `ctxTakeoverControls` und ist damit in der Partial-Parität; andere
`onclick`-/`data-action`-Formen (z. B. die Sprintzeilen-Aktionen, die das
Partial `sprintTask` selbst bytegleich rendert und die seit dem
Sprint-Aktionen-Cleanup `data-sprint-action` statt inline `onclick` tragen,
sowie der statische Prototyp-Button in `desktopPrototype()`) bleiben außerhalb. Browser-,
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
| App-Shell: Desktop-Leiste, Probleme-Aside, generische Elemente (Tabellen, Tags, Formularfelder, #out) | `internal/ui/chrome.html` (inline nur noch `{{block "stil"}}`), `internal/ui/static/app.css` (Shell-Basis am Dateianfang, body.pilot-Nachzug) | **migriert** (2027-01-02): Das Legacy-Inline-CSS aus `chrome.html` ist wörtlich an den Anfang von `app.css` verlagert (Kaskade erhalten: Shell-Basis vor den Pilot-Regeln, `mobile.css` lädt danach); `chrome.html` behält nur das minimale `<style>` mit dem seitenspezifischen `{{block "stil"}}` (gepinnte Regeln wie `.richter {`/`.rot {` bleiben inline). Generische Elemente, die auf Pilot-Seiten nur über die Legacy-Regeln gestaltet waren, sind unter `body.pilot` mit Design-Tokens nachgezogen — Details, Pin-Befund und offene Punkte im Abschnitt **„App-Shell“** unter Seiten-Migration. Penpot „04 Seiten“ verifiziert: Die Shell (Navigation, Trenner, Problemefläche, Problemezahl) ist auf allen Seiten-Boards designt, keine neuen Boards nötig. Browser-/Responsive-Prüfung der Nachzüge **erfolgt** (2027-01-02, produktive Prüfung über sechs Breiten, siehe Abschnitt „Produktive Browser-Prüfung“); die Storybook-Gates bleiben davon unberührt |
| Sprint-Desktop: Leer, Header/Live, Planung, Werte, Lauf, Metriken, Budget | `internal/ui/sprints.html`, `internal/ui/sprintcards.html` (Partiale `sprintRunningCard`, `sprintBudgetCard`, `sprintPlanningCard`, `sprintMetrics`), `internal/ui/sprintheader.html` (Partiale `sprintStartHeader`, `sprintStartEmpty`, `sprintListeHeader`, `sprintRunningHeader`, `sprintBudgetHeader`, `sprintPlanningHeader`), `app.css:212-838` | **Hüllen/Metriken/Header nachgeholt** (2027-01-02): Lauf-Karte, Budget-Karte mit `budget-alert`, Planungs-Karte (inkl. `value-cards`) und der gemeinsame Metrik-Block sind bytegleich aus der Inline-Form in `sprints.html` in eigene Partiale nach `sprintcards.html` extrahiert (eigene Datei wie `mobilecards.html`/`boardtask.html`/`kontextshell.html`; in `page()` in sprints.go und `fixtureTemplates()` registriert) — alle Sprint-Bestands-Tests unverändert grün, die Aufgabenzeilen-Partiale `sprintTask`/`runningTasks` bleiben in `sprints.html` und werden nur eingebunden. 5 Fixtures aus Beispieldaten, die echte Handler-Szenarien spiegeln (Planung/Lauf/Budget wie die Bestands-Tests; „Kosten unbekannt“ als ausdrücklich benannter Beispielstate fehlende Preistabelle), mit Byte-Parität auf Template- und Handler-Ebene (TestSprintKartenFixturesErscheinenInProduktion); Stories `sprint-detail.stories.js` (7 Stories) mit jsdom-Gegenprobe `sprint-detail.test.js`. **Header-Slice (2027-01-02):** Start-Header, Leer-Zustand (empty-card), Listen-Kopf und die drei Detail-Header (running/budget/planung) sind bytegleich in eigene Partiale nach `sprintheader.html` extrahiert (Render-Diff über acht Szenarien byte-identisch; in `page()` in sprints.go und `fixtureTemplates()` registriert, Allowlist erweitert); 6 Fixtures mit Byte-Parität auf Template- und Handler-Ebene (TestSprintHeaderFixturesErscheinenInProduktion); Stories `sprint-start.stories.js` (7 Stories: Playground, StartHeader, LeerZustand, ListenKopf, RunningHeader, BudgetHeader, PlanningHeader) mit jsdom-Gegenprobe `sprint-start.test.js`. Penpot „02 Prototype“ → **„02 · Geplant“** (Planungskarte mit Name-Feld, Wert-Karten Versuche/Budget/Parallel, Start-Knopf, Aufgabenliste), **„03 · Laeuft“** (Laufkarte mit Status-Badge, drei Metrik-Karten Kosten/Fortschritt/Läufe, Anhalten-Knopf, Aufgabenliste) und **„04 · Kostenlimit“** (Fehlerbanner „Kostenlimit erreicht“ = budget-alert, Metrik-Karten, Budget-anpassen-Knopf) — running-card/budget-card/planning-card/metric-card sind dort designt, kein Ergänzungs-Board nötig. **Bewusst ohne Stories (ehrlich benannt):** das SSE-Grundskript (createEventSource, visibilitychange, htmx.process) bleibt chrome-Bestand in `chrome.html` (gepinnt durch TestStromHaengtAmUmschlag; eine Auslagerung würde die Pins brechen oder das Skript duplizieren); die Legacy-Detailansicht (Nicht-Pilot-Zweig in `detail`) ist produktiv weiter erreichbar — auf `/` mit Sprint-Detail (`direct=false` in sprintDetail) und auf `/sprint/<name>` bei geschlossenem Sprint — und bleibt bewusst ohne Stories (Bestands-Markup, gepinnt durch die Legacy-Tests in ui_test.go/fixtures_test.go); keine kombinierende Matrix- oder LightDark-Story der ID-tragenden Hüllen (doppelte IDs `aufgabe-*`/`sprint-budget`/`hinzu-*`/`empty-title`/`sprint-live-status`, Vorfall wie bei der mobilen Navigation — nur die ID-freien Metriken haben eine LightDark-Story); auch die ID-freien Header haben keine LightDark-Story, weil die Live-Pille (`.live-status.neutral`) im Light-Theme einen dokumentierten offenen Kontrastpunkt hat (4,16:1, siehe „Produktive Browser-Prüfung“ — das Story-Gate kennt keine Allowlist, die Korrektur bedarf eines Design-Reviews); Browser-/Responsive-/A11y-Prüfung der neuen Stories erfolgt über das Story-Gate (Integrationsnachweis siehe Kopfzeile), visuelle Baselines kennen sie noch nicht. **Beobachteter Drift:** Die Penpot-Boards zeigen deutsche €-Beträge (z. B. „2,84 €“), die Desktop-Metriken das technische Format („1.25 USD“) — wie die dokumentierte Kostenformat-Frage #17–21, kein still vereinheitlichter Stand |
| Mobile Sprint-Startkarte und Formulare | `internal/ui/mobilecards.html` (Partiale `mobileSprintCard`, `mobileAddCard`, `mobileValuesCard`, `mobileProblemsLink`), `sprints.html`, `mobile.css` | **nachgeholt** (2027-01-02): Markup unverändert aus der Inline-Form in eigene Partiale extrahiert (mobile_test.go bleibt grün); 4 Fixtures aus geteilten Beispieldaten (mobileBeispielDaten, abgeleitet über mobileSprintStatus wie Produktion) mit Byte-Parität gegen die gerenderte Detailseite (TestMobileKartenFixturesErscheinenInProduktion); Stories `mobil-startkarte.stories.js` im Scope data-mobile="start" mit jsdom-Gegenprobe; Penpot „07 · Mobil Startseite“ vorhanden. Real-Seiten-Byte-Parität der Handler-Daten bleibt über die mobilen Bestands-Tests gepinnt |
| Sprint-Liste und Anlegeformular | `internal/ui/sprints.html` (`liste`, `sprintListeZeile`), `app.css` (`.card`, `.ds-table`, `.form-grid`) | **migriert** (2027-01-02): Penpot „04 Seiten“ → „Sprint-Liste · Desktop/Mobil“; Pilot-Scope auf `/sprint/`; Zeilen-Partial `sprintListeZeile` mit 5 Fixtures und Byte-Parität (TestSprintListeFixturesErscheinenInProduktion), Badge-Abbildung gepinnt (TestSprintListeBadgeDesignSystem), Stories `sprint-liste.stories.js` mit jsdom-Gegenprobe; mobiler Scope bewusst weiter aus (TestMobileScopeNurStartUndBoard), schmale Ansicht über responsive Pilot-Regeln mit gestapelter Tabelle (data-label) |
| Mobile Board und Legacy-Board einschließlich Recovery | `internal/ui/board.html`, `boardtask.html`, `mobileboard.html`, `mobile.css` | **Desktop migriert** (2027-01-02): Penpot „04 Seiten“ → „Board · Desktop“/„Board · Recovery“; Pilot-Scope auf `/board`; Karten-Partial `boardTask` mit 3 Fixtures und Real-Seiten-Byte-Parität (TestBoardTaskFixturesErscheinenInProduktion), Stories `board.stories.js` mit jsdom-Gegenprobe; **mobiles Board nachgeholt** (2027-01-02): Markup bytegleich aus der Inline-Form in `mobileboard.html` extrahiert (Partiale `mobileBoardNewTask`/`mobileBoardTask`/`mobileBoardColumn`/`mobileBoard`; in `page()` in board.go und `fixtureTemplates()` registriert; Wrapper und `{{if .Mobile}}`-Guard in board.html bleiben, mobileTeil greift weiter), Render-Diff über fünf Szenarien byte-identisch, alle mobilen Bestands-Tests unverändert grün; 9 Fixtures aus geteilten Beispieldaten (mobileBoardBeispielDaten spiegelt TestMobileBoardSpaltenUndAktionen) mit Byte-Parität auf Template- und Handler-Ebene (TestMobileBoardFixturesErscheinenInProduktion), Stories `mobil-board.stories.js` (12) mit jsdom-Gegenprobe `mobil-board.test.js` im Scope data-mobile="board"; Penpot „08 · Mobil Board“ verifiziert, fehlendes geöffnetes Anlege-Formular als „Mobil Board · Anlegeformular“ (x=18000, „04 Seiten“) ergänzt; Recovery als Warnkarte umgebaut, mobile.css-Haken (.stranded .col/.task) erhalten; seit dem B6-Slice (2027-01-02) liegt das Recovery-Markup bytegleich im Partial `boardStranded` (`boardrecovery.html`) mit Fixture `board-stranded` und Story `Recovery`. **Erledigt (2027-01-02):** B5-Fanout-Real-Seiten-Parität (echtes Registry-Szenario in TestBoardTaskFixturesErscheinenInProduktion) und B6-eigene Recovery-Story; die Board-Stories sind seit dem Gate-Ausbau im Browser-Gate grün (Integrationsnachweis siehe Kopfzeile). **Offen:** Fanout-Zeile der mobilen Karte ohne eigenes Fixture (wie B5, Desktop-Parität jetzt belegt), Responsive-Prüfung über die zwei Gate-Viewports hinaus **erledigt** (2027-01-02: produktive Browser-Prüfung auf /board über sechs Breiten 320–1440px; das Storybook-Gate bleibt bei zwei Viewports) |
| Kontext-Shell, Controls, Tabs, Markdown und Explain | `internal/ui/kontextshell.html` (Partiale `ctxShellHeader`, `ctxControls`, `ctxTabs` — einzige Definitionsdatei für diese drei), `internal/ui/kontext.html` (ruft `ctxShellHeader` und `ctxTabs .CtxTabsDaten` auf), Datenbuilder `CtxControlsDaten()`/`CtxTabsDaten()` mit `.DesktopURL`/`.KontextURL` aus `kontext.go` | **Shell nachgeholt** (2027-01-02): Header mit Eyebrow/Titel/Subtitle, das Controls-GET-Formular (Rollen-/Format-/Sicht-Selects mit onchange-Submit, Desktop-Link, noscript-Knopf, Roles-Guard) und die Tabs-Navigation sind aus der Inline-Form in `kontext.html` in eigene Partiale nach `kontextshell.html` extrahiert (eigene Datei wie `mobilecards.html`/`boardtask.html`; in `page()` in aufgaben.go und `fixtureTemplates()` registriert). Markup bytegleich: alle Kontext-Bestands-Tests unverändert grün, zusätzlich Byte-Vergleich alt gegen neu über sieben Shell-Zustände (messages mit KB, ohne Rollen, Fehler, Explain, Desktop/Markdown, ohne View, KB-Fehler). Acht `kontext-shell-*`-Fixtures aus geteilten Beispieldaten (`kontextShellBeispielDaten`, spiegelt das Kontext-Testprojekt 104/dev/backlog; Controls/Tabs über die produktiven Builder `CtxControlsDaten()`/`CtxTabsDaten()`, URLs über `.DesktopURL`/`.KontextURL` wie die Produktion): `kontext-shell-header`, `-header-ohne-rollen`, `-header-desktop`, `-controls`, `-controls-explain`, `-controls-desktop`, `-tabs`, `-tabs-desktop` — mit Byte-Parität auf Template- und Handler-Ebene (TestKontextShellFixturesErscheinenInProduktion); Stories `kontext-shell.stories.js` (9 Stories) mit jsdom-Gegenprobe `kontext-shell.test.js`. Die Storybook-Hüllen spiegeln die Shell nicht mehr von Hand: `desktopPrototype()` nutzt die Desktop-Fixtures `kontext-shell-header-desktop` und `kontext-shell-tabs-desktop`, der Loading-Interaktionstest kombiniert die Shell-Fixtures; die alten `kontext-controls`/`kontext-tabs`-Fixtures bleiben für die Main-Paritätstests bestehen (TestKontextControlsTabsFixturesErscheinenInProduktion). Penpot „04 Seiten“ → **„Kontext · Shell“** (x=16500, 1440×900: App-Shell mit aktivem Nav-Punkt „Aufgaben“ — produktiv ist im Kontext Aufgaben aktiv —, ctx-Header mit Eyebrow „AUFGABE / KONTEXT“, Controls-Zeile Rolle/Format/Sicht mit Desktop-Link, Tabs mit aktivem „Kontext“); der Prototyp „Proto / Kontext / Desktop“ auf „03 Kontext“ zeigt Header/Controls/Tabs bereits als Komponentenprototyp (ohne Sicht-Select und ohne App-Shell), das neue Board ist deshalb kein Duplikat. **Weiterhin dokumentierte Übergangsrenderer (#34–#39):** Markdown-/Explain-Darstellung (Block-Liste, Explain-Bericht) und die Takeover-Interaktions-Hülle; KB-Leerzustand und beide Fehlerhüllen sind seit der Empty-/Error-Migration dagegen migriert (Partials `ctxEmpty`/`ctxError`, Matrix #36/#37) |
| Weitere Kontext-Zustände (Keine Rolle definiert, Kontext nicht verfügbar) | `internal/ui/kontext.html` | eigene States fehlen weiter; KB-Leerzustand und beide Fehlerhüllen (Kontext und KB) sind seit der Empty-/Error-Migration **migriert**: Markup aus den geteilten Partialen `ctxEmpty`/`ctxError` mit typisierten Daten aus `kontext.go`, Fixtures `kb-leer`, `error-kontext` und `error-kb` bytegleich go-getestet (Matrix #36/#37) |
| ADR-Liste, Detail, Editor, Graph und Historie | `internal/ui/adrs.html`, `adrs.go`, `adrgraph.go`, `markdown.go`, `chrome.html` (body-Klasse), `app.css` (Overrides ab „ADR-Liste, Detail, Editor, Graph und Historie“) | **Gestaltung migriert** (2027-01-02) nach **Muster B** (Pilot-Scope + CSS-Overrides), weil die Pin-Dichte hoch ist: Tests pinnen `class="adr-eintrag on"` (TestADRSeiteListetZeitverlaufUndVerlinktDetail), die SVG-Graph-Klassen `<svg class="adr-graph"`, `adr-graph-edge outgoing/incoming`, `adr-graph-node central/missing` (TestADRBeziehungsgraphZeigtRichtungenUndFehlendeZiele), das Maskierungsverhalten (TestADRSeiteMaskiertRohesHTML), die Filterfelder `name="q"/"status"/"topic"/"from"/"to"` mit `method="get"` (TestADRFilterNachStatusThemaVolltextUndDatum) und alle JS-Haken `createADR`/`editADR`/`replaceADR` mit den Routen `/api/adr/*` (TestADRSchreibvorgängeÜberHTTP). `adrs()` setzt `d.Pilot = true` für Liste und Detail (Muster wie problemeVoll/einstellungen); Markup, Stil-Block (define „stil“ inklusive @media) und Graph-Layout von adrs.html/adrgraph.go bleiben unverändert, die Gestaltung kommt über `body.pilot.adr`-Overrides in app.css. Einzige Markup-Ergänzung als Muster-A-Element: Pilot-Header mit Eyebrow „PROJEKT / ADR“ ({{if .Pilot}}-Guard in adrs.html), in den die bisherige h1 gewandert ist (Text bytegleich, nur der Ort neu; der Listen-Hinweis als pilot-subtitle). `markdown.go` bleibt unverändert — es rendert ausschließlich die ADR-Seite (einziger Aufrufer ist adrs.go), das Escaping-Verhalten ist gepinnt. Penpot „04 Seiten“ → **„ADR-Liste · Desktop“** (x=13500, 1440×900: Shell mit aktivem Nav-Punkt „ADR“ (§, Name aus chrome.html), Seitenkopf via `storage.mkPageHeader`, ADR-Liste mit aktivem Eintrag, Filter-Karte, Anlege-Karte, Zeitverlauf, Übersichtskarten) und **„ADR-Detail · Desktop“** (x=15000, 1440×900: Metadaten, Verknüpfungen, Beziehungsgraph mit eingehender/ausgehender Kante und zentralem Knoten, Änderungsverlauf) — Live-Pille bewusst entfernt, die ADR-Seite ist nicht live. **Scope-Entscheidung:** chrome.html vergibt der Seite die seitenspezifische body-Klasse `adr` (`<body class="pilot adr">`); alle neuen Overrides in app.css stehen unter `body.pilot.adr`, damit die übrigen Pilot-Seiten nicht unbeabsichtigt voreinander übernehmen. **Vertragsanpassung:** Die Negativprobe auf /adr/ in TestProblemeVollseiteTraegtDenPilotScope ist entfallen — /adr/ trägt jetzt gewollt den Pilot-Scope, und es gibt keine Legacy-Vollseite mehr (alle Vollseiten: /, /sprint, /board, /aufgabe, /lauf/, /probleme, /einstellungen, /adr); die Fragment-Negativprobe auf /teil/probleme bleibt als Wächter erhalten, der neue Test TestADRSeiteTraegtDenPilotScope pinnt den Scope auf /adr/ und /adr/0001. **Markup-Klassen Bestand, keine Partial-Parität, keine neuen Stories** (damaliger Katalogstand 96/93, historisch); alle Bestands-Tests grün; Browser-/Responsive-Prüfung der Overrides **erfolgt** (2027-01-02, produktiv, sechs Breiten; Overflow-Fixe an .pilot-header und h1); der Editor (Bearbeiten-/Ersetzen-Dialoge des Details) ist in Penpot nur über die Anlege-Karte der Listen-Seite als Beispiel enthalten, eine eigene Editor-Darstellung im Detail-Board bleibt offen |
| Einstellungen und Workflow-Detail | `internal/ui/einstellungen.html`, `detail.html`, `einstellungen.go`, `chrome.html` (body-Klasse), `app.css` (Overrides ab „Einstellungen und Workflow-Detail“) | **Gestaltung migriert** (2027-01-02) nach **Muster B** (Pilot-Scope + CSS-Overrides), weil die Pin-Dichte hoch ist: Tests pinnen `class="on"`, die Inline-Farbe `border-left:3px solid {{farbe …}}` (TestFarbenSindAbgeleitetUndStabil), `id="spec"`/`id="brief"`, die `g-*`/`k-*`-Felder und `nur-*`-Zeilen des Gate-Editors (TestGateEditorHatTypischeFelder, TestGateEditorKenntJudge), alle `onclick`/`onsubmit`-Haken und JS-Funktionsnamen (neuAnlegen, eintragSpeichern, eintragWeg, briefSpeichern, gateSpeichern, spalteWeg u. a.). `einstellungen()` setzt `d.Pilot = true` für alle Unterseiten (Muster wie problemeVoll); Markup und Stil-Blöcke von einstellungen.html/detail.html bleiben bytegleich, die Gestaltung kommt über `body.pilot`-Overrides. Einzige Markup-Ergänzung als Muster-A-Element auf der Übersichtsseite: Pilot-Header mit Eyebrow „PROJEKT / EINSTELLUNGEN“ ({{if .Pilot}}-Guard in einstellungen.html). Penpot „04 Seiten“ → **„Einstellungen · Desktop“** (x=10500, 1440×900) und **„Workflow-Detail · Desktop“** (x=12000, 1440×900): Shell mit aktivem Nav-Punkt „Einrichten“ (⚙, Name aus chrome.html), Seitenkopf via `storage.mkPageHeader` mit Eyebrow „PROJEKT / EINSTELLUNGEN“ — Live-Pille bewusst entfernt, die Einstellungsseiten sind nicht live (TestEinstellungenSindNichtLive) —, links die Gruppenliste mit aktivem Eintrag und den abgeleiteten Spalten-/Gewerk-/Agenten-Farben (FNV-1a-Hash wie `farbe` in pages.go, im Board als Hex gespiegelt), rechts exemplarisch das Projekt-Detail bzw. das Spalten-Detail mit Gate-Editor (Kante doing→done, Gate „tests“ vom Typ cmd mit Kommando-Feld). **Scope-Entscheidung:** chrome.html vergibt der Seite die seitenspezifische body-Klasse `einstellungen` (`<body class="pilot einstellungen">`); alle neuen Overrides in app.css stehen unter `body.pilot.einstellungen`, damit Aufgabe, Kontext und Einstellungen nicht unbeabsichtigt voreinander übernehmen. Bewusst **geteilt** mit dem Aufgaben-Slice bleiben die generischen `body.pilot`-Regeln für `.zwei`/`.liste`/`.liste .gruppe`/`.liste a(.on)`: Sie geben der Gruppenliste dieselbe Karten-Optik wie der Aufgabenliste; die gepinnte Inline-Farbe bleibt als linke Kante erhalten. **Wechselwirkung in der Review erledigt (2027-01-02):** TestProblemeVollseiteTraegtDenPilotScope pinnte /einstellungen zunächst als „nicht im Pilot-Scope“; die Negativprobe lag danach auf /adr/ und ist mit der ADR-Migration (2027-01-02) entfallen — sämtliche Vollseiten tragen jetzt den Pilot-Scope, Wächter ist die Fragment-Negativprobe auf /teil/probleme. Der Test TestEinstellungenTraegtDenPilotScope pinnt den gewollten Scope auf /einstellungen, /einstellungen/projekt und /einstellungen/spalte/doing. **Markup-Klassen Bestand, keine Partial-Parität, keine neuen Stories** (damaliger Katalogstand 96/93, historisch); alle Bestands-Tests grün; Browser-/Responsive-Prüfung der Overrides **erfolgt** (2027-01-02, produktiv; Overflow-Fixe an .zwei und .feld .zeile, aria-label an #spec/#brief) |
| Probleme: Sidebar, Tabelle, Empty und Error | `internal/ui/probleme.html`, `probleme.go`, `app.css` (Overrides ab „Probleme“), `chrome.html` | **Gestaltung migriert** (2027-01-02) nach **Muster B** (Pilot-Scope + CSS-Overrides), weil das Fragment „teil“ von **jeder** Seite geladen und umfangreich gepinnt ist (TestProblemeFragmentLeer, TestProblemeFragmentVerlinktDenLauf, TestProblemeSindMaskiert, TestProblemeSeiteZeigtAlle, TestProblemeSpalteLaedtLive, TestProblemeFehlerLeertDieZahl, TestModellKonfliktVerweistAufDenAgenten, TestMobileProblemzaehlerIstOOBZiel): Fragment-Markup **bytegleich**, `problemeTeil` setzt **kein** Pilot-Flag (OOB-Zähler `hx-swap-oob` und `id="mobile-probleme-zahl"` genau einmal bleiben Pflicht); nur `problemeVoll` setzt `d.Pilot = true`. Penpot „04 Seiten“ → **„Probleme · Desktop“** (x=9000, 1440×900): Shell mit aktivem Nav-Punkt „probleme“ und Zähler, Seitenkopf mit Eyebrow „PROJEKT / PROBLEME“, Aside-Beispielkarten mit Severity-Kanten, Problemtabelle als Karte mit allen sieben Problemarten als Beispielzeilen. Die Vollseite nutzt Muster-A-Elemente (Pilot-Header, `.card` + `.ds-table` mit `data-label` für die Stapelansicht); die gepinnte Zeilenklasse bleibt als Hook erhalten (`<tr class="problem">`, TestProblemeSeiteZeigtAlle). Empty über `.hint`, Error über die Shell-Fehlerbox `body.pilot .err` (Fragment-Fehlerzweig unverändert). **Neu festgelegt:** Severity-Kanten sev1..sev7 als semantische Tokens in `app.css` (danger: run_failed, gate_rejected; warning: deferred, budget_limit, tool_denied, model_mismatch/model_conflict; info: drift; sev2 bestand bereits) — im Penpot-Board gespiegelt, **Design-Review offen; Browser-Prüfung erfolgt** (2027-01-02, produktiv). Karten-Text in Textfarbe statt Akzent, Zähler gedämpft. **Markup-Klassen Bestand, keine Partial-Parität, keine neuen Stories** (damaliger Katalogstand 96/93, historisch); neuer Scope-Test TestProblemeVollseiteTraegtDenPilotScope; alle Bestands-Tests grün; Browser-/Responsive-Prüfung der Overrides **erfolgt** (2027-01-02, produktiv) |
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
| B6 | Gestrandete Spalten (Recovery) | Partial `boardStranded` (`boardrecovery.html`), `.stranded-card` Warnkarte, `recoverState`/`removeState` unverändert | Story `Recovery`, Fixture `board-stranded` | **strukturell geprüft** (2027-01-02): Markup bytegleich aus der Inline-Form in board.html in das eigene Partial `boardStranded` nach `boardrecovery.html` extrahiert (Render-Diff über fünf Szenarien byte-identisch; in `page()` in board.go und `fixtureTemplates()` registriert, Allowlist erweitert; Stranded-Guard und Leerzeilen bleiben an der Aufrufstelle); Byte-Parität auf Template- und Handler-Ebene (TestBoardRecoveryFixtureErscheintInProduktion, Handler-Szenario wie TestGestrandeteStehenAufDerSeite); TestGestrandeteStehenAufDerSeite (recoverState(/removeState() und mobile.css-Haken (.stranded .col/.task) unverändert grün; Story `Recovery` ausschließlich aus dem Fixture mit jsdom-Gegenprobe, im Browser-Gate (188 Checks) ohne Befund |
| B7 | Mobiles Board | `mobileboard.html` (Partiale `mobileBoardNewTask`, `mobileBoardTask`, `mobileBoardColumn`, `mobileBoard`), `board.html` (`{{if .Mobile}}`-Guard + Wrapper), `mobile.css` | `mobil-board.stories.js` (12 Stories), Fixtures `mobile-board-*` (9) | **strukturell geprüft**: Markup bytegleich aus der Inline-Form in eigene Partiale extrahiert (Render-Diff über fünf Szenarien identisch, mobile_test.go unverändert grün); Byte-Parität auf Template- und Handler-Ebene (TestMobileBoardFixturesErscheinenInProduktion); jsdom-Gegenprobe im Scope data-mobile="board". Penpot „02 Prototype“ → „08 · Mobil Board“ verifiziert (Spalten, Karten in backlog/review/done, Leerzustände); das geöffnete Anlege-Formular fehlte dort und ist als „Mobil Board · Anlegeformular“ (390×844, x=18000) auf „04 Seiten“ ergänzt. Offen: Fanout-Zeile ohne eigenes Fixture (Desktop-Real-Seiten-Parität seit dem B5-Slice (2027-01-02) belegt), Responsive-Prüfung über die zwei Gate-Viewports hinaus **erledigt** (2027-01-02, produktive Browser-Prüfung auf /board über sechs Breiten), keine LightDark-Matrix über dem ID-tragenden Formular |

Nachweise: `TestBoardTaskFixturesErscheinenInProduktion` (Real-Seiten-Byte-
Parität backlog, Endzustand und — seit dem B5-Slice (2027-01-02) — Fanout in
einem echten Registry-Szenario mit Quorum-Gate), `TestBoardRecoveryFixtureErscheintInProduktion`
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
Browser-Gate (Story-Gate `stories.test.mjs`) grün.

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
| S3 | Planungs-Karte inkl. value-cards und Aufgaben-hinzufügen | Partial `sprintPlanningCard`, `.value-cards` | Story `Planungskarte`, Fixture `sprint-planning-card` | **strukturell geprüft**: Byte-Parität Template + Handler (Planungs-Setup der Bestands-Tests); `data-sprint-action="start"`/`"close"`/`"remove"`, `id="hinzu-3"`, `werte(event)`/`hinzufügen(event)` gepinnt |
| S4 | Metrik-Block (Kosten/Fortschritt/Läufe), bekannt und unbekannt | Partial `sprintMetrics` (gemeinsam für Lauf- und Budget-Karte) | Stories `MetrikenKostenBekannt`, `MetrikenKostenUnbekannt`, `MetrikenLightDark`; Fixtures `sprint-metriken-kosten-bekannt`/`-unbekannt` | **strukturell geprüft**: bekannt bytegleich auf der Handler-Laufseite; unbekannt als ausdrücklich benannter Beispielstate „fehlende Preistabelle“ bytegleich auf einer echten Seite ohne pricing.json; einzige LightDark-Story, weil die Hüllen produktive IDs tragen |
| S5 | Header/Live-Leiste, Leer-Zustand, Legacy-Detailansicht | Partiale `sprintStartHeader`/`sprintStartEmpty`/`sprintListeHeader`/`sprintRunningHeader`/`sprintBudgetHeader`/`sprintPlanningHeader` in `sprintheader.html` (Header und Leer-Zustand); Legacy-Zweig bleibt inline in `sprints.html`; `.pilot-header`, `.live-status` | Stories `sprint-start.stories.js` (7): StartHeader, LeerZustand, ListenKopf, RunningHeader, BudgetHeader, PlanningHeader, Playground | **strukturell geprüft** (Header-Slice 2027-01-02): Header und Leer-Zustand bytegleich in `sprintheader.html` extrahiert (Render-Diff über acht Szenarien byte-identisch), 6 Fixtures mit Byte-Parität auf Template- und Handler-Ebene (TestSprintHeaderFixturesErscheinenInProduktion); das SSE-Grundskript bleibt bewusster chrome-Bestand in `chrome.html` (TestStromHaengtAmUmschlag); die Legacy-Detailansicht ist produktiv weiter erreichbar (`/` mit Sprint-Detail, `/sprint/<name>` bei geschlossenem Sprint) und bleibt bewusst ohne Stories; keine LightDark-Story auch für ID-freie Header (Live-Pille mit dokumentiertem offenem Light-Kontrastpunkt, siehe „Produktive Browser-Prüfung“) |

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
durch diesen Slice unverändert (damals 124 Stories / 113 Fixtures,
historisch): Der Overrides-Ansatz erzeugt keine neuen Partial-Fixtures oder
Stories. Das Migrations-Playbook (§2) führt den
App-Shell-Punkt noch als offen und ist beim nächsten Stand fortzuschreiben.

## Festgestellte Markup- und Interaktionsdrift

Stand nach den Drift-Korrekturen (Branch `vibe/drift-korrekturen-mobile-navigation`):

1. **Message (erledigt):** Storybook und Go setzen `ctx-mobile` und
   `ctx-mobile-compact` jetzt gleich: Basis immer `ctx-message ctx-<ton>
   ctx-mobile`, compact ergänzt `ctx-compact ctx-mobile-compact`; die
   unabhängige `mobileCompact`-Klassenwahrheit ist entfernt, `mobile` steuert
   nur den Scope `data-mobile`. Markup aus dem Partial `ctxMessage`.
2. **KB und Takeover (erledigt):** `data-yaml` ist der kanonische
   Übernahmeswert; der Binder liest `dataset.yaml` statt aus
   `data-path` zu serialisieren und berücksichtigt nur `.ctx-kb-input`
   (Already-Karten scheitern nicht). Produktiver Leerstart (ungecheckt,
   Button disabled, Panel hidden, Code leer) ist von Beispielstates
   (`…Beispiel`) getrennt; Interaktion mit genau einem Modus, Vergleich nur
   als `TakeoverModeMatrix`. Seit der Skript-Migration (PR nach #23) steht
   die Interaktion genau einmal im gemeinsamen ES-Modul
   `internal/ui/static/kb-interactive.mjs`: Die Produktion lädt es unter
   `/static/` und ruft `bindKbInteractive` über den Modul-Bootstrap in
   `kontext.html` auf, Storybook importiert dieselbe Datei — die frühere
   storybook-seitige Spiegelung in `context.js` ist entfernt. Seit der
   Controls-Migration (Branch
   `vibe/design-system-takeover-controls-fixtures`, Basis `3c60f82`/PR #24)
   steht auch der vollständige produktive Bedienblock genau einmal im
   geteilten Partial `ctxTakeoverControls` (kontext.html) mit typisierten
   Daten aus `kontext.go`; Produktion, Fixture-Generator, `kbInteractive()`
   und die Interaktions-Testhüllen verwenden dieselbe Quelle.
3. **Summary, Loading, Error (erledigt, mit offenem Restpunkt):** Summary
   rendert in Storybook wie in Go immer `ctx-mobile` und Footer (Partial
   `ctxSummary`); Loading ist ein echter Reload-/Navigationsindikator
   (Partial `ctxLoading`, Browser-Test mit verzögerter Antwort bestanden);
   Error nutzt seit der Empty-/Error-Migration die vollständige Hülle aus
   dem Partial `ctxError` an beiden Fehlerstellen (Retry-Link weiterhin aus
   `ctxErrorActions`, Titel/Meldung/Retry-URL typisiert aus `kontext.go`).
   Der SSR-Cold-Start beim Loading ist mit der User-Entscheidung vom
   2027-01-02 als bewusste Grenze entschieden (Abschnitt
   „SSR-Cold-Start 2027-01-02“). Die frühere Penpot-Frage
   zum Desktop-Footer der Summary ist mit den Review-Entscheidungen vom
   2027-01-02 entschieden und in Penpot umgesetzt: `Cache-Präfix
   zusammenhängend` bleibt auf Desktop und Mobil überall, Penpot Desktop
   trägt den Footer seit Revision 317 (siehe Matrix #34).
4. **Desktop-/Mobile-Hüllen (teilweise):** Mobile Kopf und Navigation kommen
   aus den geteilten Chrome-Partials mit produktiven Linktexten/-zielen und
   `aria-current="page"` am aktiven Link. Header, Controls und Tabs der
   Kontext-Shell kommen aus den geteilten Partialen in
   `internal/ui/kontextshell.html` (einzige Definitionsdatei; acht
   `kontext-shell-*`-Fixtures, Daten über `CtxControlsDaten()`/
   `CtxTabsDaten()` mit `.DesktopURL`/`.KontextURL`); `desktopPrototype()`
   nutzt die Desktop-Fixtures `kontext-shell-header-desktop` und
   `kontext-shell-tabs-desktop`, die alten `kontext-controls`/`kontext-tabs`-
   Fixtures bleiben für die Main-Paritätstests bestehen. Die Sprint-Detail-
   Hüllen (Lauf-/Budget-/Planungs-Karte, Metrik-Block) kommen seit dem
   Hüllen-Slice aus `sprintcards.html` (Fixtures `sprint-*-card`,
   `sprint-metriken-*`). Titelzeile und Device-Rahmen der Prototyp-Stories
   bleiben dokumentierte
   Übergangsrenderer.
5. **Button, Feld und Status (größtenteils erledigt):** Die Übergangsrenderer
   in `storybook/src/components.js` sind durch generierte Fixtures aus den
   geteilten Go-Partials ersetzt (siehe Abschnitt „Generierte Fixtures“).
   Die Pilot- und Design-System-Mobile-Sprint-Knöpfe sind seit dem
   Sprint-Aktionen-Cleanup konsolidiert: `data-sprint-action` statt inline
   `onclick`, gebunden über das gemeinsame Modul
   `internal/ui/static/sprint-actions.mjs` (Abschnitt „Gemeinsame
   Sprint-Aktionen“); Legacy-`onclick` bleibt nur im Legacy-Zweig. Offen
   bleiben produktive Knöpfe mit `onclick`/`data-action` und Link-Formen
   außerhalb der Partial-Parität in den bewusst out-of-scope Bereichen
   (Aufgaben/Board/Detail und Nicht-Pilot-Legacy, siehe dort). Die States
   #4/#6/#9/#10 sind dabei kein Drift und keine unentschiedene offene Frage
   mehr, sondern seit der User-Entscheidung vom 2027-01-02 entschiedene
   **Designreserve** (siehe Abschnitt „Designreserve 2027-01-02“).
6. **Verbleibende Übergangsrenderer (ehrlich benannt, differenziert):** `empty()` und
   `errorState()` in `storybook/src/context.js` sind seit der
   Empty-/Error-Migration entfernt — KB-Leerzustand und beide Fehlerhüllen
   rendern aus den Partialen `ctxEmpty`/`ctxError` beziehungsweise ihren
   generierten Fixtures. `bindKbInteractive` ist seit der Skript-Migration
   keine doppelte Storybook-Logik mehr, sondern steht genau einmal im
   gemeinsamen Modul `internal/ui/static/kb-interactive.mjs` (verhaltenstestet
   gegen Fixtures in `kb-interaktion.test.js` und im echten Browser gegen den
   Storybook-Build). Verbleiben die Prototyp-Hüllen
   `desktopPrototype()`/`mobilePrototype()`: Deren **Header, Controls und
   Tabs** bilden die produktiven Gegenstellen über die geteilten Partials
   `ctxShellHeader`/`ctxControls`/`ctxTabs` in `internal/ui/kontextshell.html`
   (einzige Definitionsdatei) und deren acht `kontext-shell-*`-Fixtures nach —
   `desktopPrototype()` nutzt `kontext-shell-header-desktop`/
   `kontext-shell-tabs-desktop`, die alten `kontext-controls`/`kontext-tabs`-
   Fixtures bleiben für die Main-Paritätstests bestehen —, der statische
   Prototyp-Button kommt aus dem Controls-Fixture des Partials
   `ctxTakeoverControls`. Dokumentiert außerhalb der Partial-Parität bleiben
   die übrigen `onclick`-/`data-action`-Markup-Formen: die 26 Handler in
   `aufgaben.html`/`board.html`/`detail.html`, die 5 Legacy-Inline-Handler
   im Nicht-Pilot-Zweig von `sprints.html` und die onsubmit-Formularhandler
   — bewusste Grenze dieses Projekts (Abschnitt „Gemeinsame
   Sprint-Aktionen“); die Pilot-/Mobile-Sprint-Knöpfe sind dagegen seit dem
   Sprint-Aktionen-Cleanup konsolidiert.
   **Reine Storybook-Device-Hüllen ohne produktive Gegenstelle** heißen seit
   dem Device-Hüllen-Cleanup `story-device`, `story-mobile-content` und
   `story-mobile-title-row` (Präfix `story-*`, nur in Storybook vorhanden;
   es gibt bewusst keine produktiv ungenutzten Go-Partials dafür). Sie sind
   damit keine offene Drift mehr, sondern ausdrücklich storybook-seitige
   Kataloginfrastruktur ohne produktive Gegenstelle.
   `kbInteractive()` und die Testhüllen in
   `kb-interaktion.test.js`/`loading-interaktion.test.js` pflegen seit der
   Controls-Migration **keine zweite Markup-Wahrheit mehr** für den
   Takeover-Bedienblock: Sie kombinieren nur noch die Storybook-seitige
   Root-/Karten-Komposition mit dem generierten Controls-Fixture des
   Partials `ctxTakeoverControls`.
7. **Sprintzeile (erledigt, Designfrage entschieden):** Die zwei
   produktiven Markup-Formen sind in einem gemeinsamen Partial `sprintTask`
   (sprints.html) mit explizitem `Mode=planning|running` zusammengeführt;
   fachlicher Kanon ist `registry.SprintTaskView`. Klassen und responsive
   Grids beider Varianten bleiben bestehen, der Render-Diff gegen 05e9edb
   ist byte-identisch. „Entfernen“ nur in der Planung (Registry lehnt
   während Lauf ab), „Erneut versuchen“ in beiden Modi nur bei
   zurückgestellt. **Entschieden (Designreview 2027-01-02):** das
   Kostenformat bleibt die bestätigte Modusvariante (Planung `%.4f` und
   „Kosten unbekannt“, Lauf/Budget `%.2f` und „—“); beide Formen bleiben je
   Modus visuelle Wahrheit und werden nicht still vereinheitlicht.
   `bereit` ist nur Fallback für eine
   unveränderte Aufgabe — es gibt keinen globalen produktiven
   Sprint-Initialstate; die übrigen Stories sind Registry-basierte visuelle
   States. Budget nutzt dasselbe Running-Partial (Integrationstest statt
   eigener Budget-Zeilenstory). Die Aktionsknöpfe des Partials tragen seit
   dem Sprint-Aktionen-Cleanup `data-sprint-action` statt inline `onclick`
   und hängen am gemeinsamen Modul `internal/ui/static/sprint-actions.mjs`
   (Abschnitt „Gemeinsame Sprint-Aktionen“); Markup-Parität und
   Kosten-Modusvariante bleiben unverändert.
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

- Penpot-Revision 317 enthält unverändert zwei Sets mit je 49 Tokens
  (gegenüber 307 keine Tokenänderung, frisch verifiziert am 2027-01-02; die
  Token-JSON bleibt daher unverändert). Die versionierte
  `docs/design-tokens/gewerk.tokens.json` wurde aus Revision 307 neu
  exportiert und bildet beide Sets sowie die Themes ab. Die Tokenwerte waren
  gegenüber Revision 286 unverändert; `tokens.test.js` vergleicht sie mit
  Light/Dark-CSS und den 49 Katalognamen. Produktive Font-Fallbacks werden
  separat geprüft.
- Die neun Variant-Gruppen sind **Status** (`Zustand`, seit Revision 317 mit
  sieben States inklusive `WartetAufMensch`), **Button Primary**
  (`Zustand`), **Feld** (`Zustand`), **Sprintzeile** (`Status`), **Mobil /
  Navigation** (`Aktiv`), **Kontext / Mobile Message** (`Rolle`), **Kontext /
  KB Vorschlag** (`Auswahl`), **Kontext / State** (`Zustand`) und **Kontext /
  Takeover** (`Modus`). Inhaltlich verschiedene Message-Typen sowie
  Einzelkomponenten ohne State-Alternative bleiben bewusst separat.
- **Statusfarben synchronisiert:** Alle sieben Status-Texte verwenden
  `color.text.default` (sechs seit Revision 307, `WartetAufMensch` seit
  Revision 317); Punkte und Flächen behalten ihre semantischen Tokens.
  „Laeuft“ verwendet jetzt wie die Produktion `color.semantic.infoSurface`
  und `color.semantic.info` statt der bisherigen Accent-Tokens. Alle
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
  Sprintzeile und Summary“** (301), **„Design System: A11y-Sync Sprintzeile
  und Summary“** (307), **„Design System: Sicherung vor Review-Entscheidungen
  2027-01-02 (Footer Desktop, WartetAufMensch)“** (Sicherung des externen
  Zwischenstands 308 vor den Review-Änderungen) und **„Design System:
  Review-Entscheidungen 2027-01-02 (Summary-Footer Desktop,
  WartetAufMensch-Variante)“** (317).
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

Die folgenden Abschnitte sind datierte historische Einzelstände. Sie
dokumentieren frühere Stände **einschließlich des später verworfenen
automatischen In-place-Update-Mechanismus** (Staging, Verzeichnis-Tausch,
Rollback, `--allow-env-change`); verbindlich für den aktuellen Stand ist
allein der Integrationsnachweis in der Kopfzeile dieses Dokuments.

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

### Vereinfachung der visuellen Regression (aktueller Stand)

Follow-up auf Basis-Merge `f81fad4` (PR #20, Branch `vibe/design-system-a11y`).
Nach zwei Review-Runden mit demselben In-place-Update-Ansatz wurde das
Konzept **gewechselt statt weiter gepatcht**: Der automatische
Update-Mechanismus ist vollständig entfernt. Penpot Revision **307** bleibt
unverändert, die 22 Baselines inklusive der Mobil-Bilder aus PR #20 bleiben
byte-identisch erhalten.

- **Read-only Gate:** `npm run test:visual` (`visual/run.mjs` →
  `visual/runner.mjs`) vergleicht ausschließlich gegen
  `visual/baselines/` und schreibt nur Reports nach dem ignorierten
  `storybook/.visual-output/`. Baselines und Manifest werden niemals
  verändert (nachgewiesen: SHA-256 aller 22 PNGs und des Manifests vor und
  nach Test- und Kandidatenläufen identisch).
- **Kandidatenworkflow:** `npm run candidate:visual`
  (`visual/candidate.mjs`) erzeugt Aufnahmen, Kandidat-Manifest und
  Kontaktbogen **ausschließlich** unter
  `storybook/.visual-output/candidates/` (ignored, je Lauf neu erzeugt).
  Ein Mensch prüft die Kandidaten und übernimmt sie bewusst manuell per
  Git. `update:visual`, `--allow-env-change`, Staging, Verzeichnis-Tausch
  und Rollback sind entfernt; es gibt keine atomaren/transaktionalen
  Versprechen mehr. Nachweis: Kandidaten liegen nur im ignorierten Output
  (`git check-ignore`), `visual/baselines/` bleibt unverändert; ein
  Voll-Kandidatenlauf lieferte 22/22 byte-identische PNGs zur committed
  Baseline (deterministische Aufnahme).
- **Strikte Argumente:** Nur `--only <id>` und `--only=<id>` (wiederholbar).
  Jedes unbekannte Token (inklusive der entfallenen Flags), fehlende Werte
  und ungültige IDs werden vor Browserstart mit Exit 2 abgelehnt;
  Validierungsfehler (cases.json, Build, Manifest, Baseline-Bestand)
  ebenfalls Exit 2, operative Fehler Exit 1. Vorhandene Manifeste werden
  vor dem Test vollständig validiert. Runner-Ebene nachgewiesen:
  `--update`, `--allow-env-change`, `--bogus`, `--only` ohne Wert,
  `--only=` und unbekannte IDs → jeweils Exit 2.
- **Ressourcen:** Statischer Server, ChromeDriver und Session werden über
  optionale Variablen in `try/finally` aufgebaut und zuverlässig
  geschlossen; Cleanup-Fehler werden ehrlich gemeldet und lassen den Lauf
  fail-closed mit Exit 1 enden.
- **Manifestprüfung verschärft:** `viewport.name === fall.viewport`,
  `datei === \`${fall.id}.png\``, Dateinamen über alle Cases eindeutig;
  Schwellen-/Umgebungsprüfungen unverändert. Review-Mutationen als Tests:
  falscher Viewport-Name (bei korrekten Abmessungen) und vertauschte
  Datei/Hashes — beide auf Runner-Ebene mit Exit 2 nachgewiesen.
- **Baseline-Verzeichnis strikt flach und mengengleich:** Erlaubt sind nur
  `manifest.json` plus genau die referenzierten kleingeschriebenen
  `.png`-Dateien mit passendem SHA-256. Mutationstests (Unit und
  Runner-Ebene, jeweils Exit 2): zusätzliches PNG, `extra.PNG`,
  `nested/extra.png`-Unterordner, andere Dateien, fehlendes PNG,
  Hash-Mismatch, Verzeichnis statt Datei.
- **Fail-closed Status:** `fallStatus` erkennt technische Fehler bei
  jedem Wert außer null/undefined (auch leere Strings/0);
  `exitEntscheidung` behandelt jeden Status außer `ok`/`diagnose`
  (unbekannt, leer, fehlend) als Fehler. Unit-Tests für leere
  Fehlerwerte und unbekannte Status.
- **Eigener CSS-Parser entfernt:** `components.test.js` nutzt jetzt
  `postcss` als direkte exakt gepinnte DevDependency (**8.5.35**, Version
  aus dem vorhandenen Lockfile) mit `postcss.parse`, `root.walkRules`,
  `rule.selectors` und Deklarationen. Alle bisherigen positiven/negativen
  CSS-Tests gelten weiter. Die exakten Review-Fälle sind als positive
  Mutationsproben ausgeführt (zusätzlich zu den bestehenden Proben):
  (1) `body.pilot .status-badge, /* kommentar, */ body.pilot .running-status.info { color: var(--color-semantic-info); }`
  — Komma innerhalb eines Kommentars zwischen Selektoren; postcss
  entfernt Kommentare aus `rule.selector` vollständig, `rule.selectors`
  bleibt kommentarfrei, keine eigene Normalisierung nötig.
  (2) `.a { content: "a\"}b"; }` gefolgt von
  `body.pilot .running-status.info { color: var(--color-semantic-info); }`
  — escaped Anführungszeichen vor `}` in einer vorangehenden eigenen
  Regel; die folgende color-Deklaration wird gefunden. Gegenprobe: Der
  entfernte eigene Parser lieferte für beide exakten Fälle `null`
  (hätte die Mutationen übersehen).
- **Verifikation dieses Standes:** `env -u LD_LIBRARY_PATH /usr/bin/go test
  ./...` bestanden (28 Pakete); in `storybook`: `npm ci`, `npm test`
  **90/90**, `npm run build`, `npm run test:browser` **2/2** (44 IDs/88
  Checks erzwungen), `npm run test:visual` **22/22** (Referenzumgebung),
  `npm run candidate:visual -- --only button-matrix-light` Exit 0
  (Kandidat byte-identisch zur Baseline), `npm audit --audit-level=high`
  **0 Vulnerabilities**. Frischer Container mit gepinntem
  `node:22.24.0-bookworm-slim` (Node v22.24.0) über den
  `run-dev`/vfs-Fallback mit frischem npm-Volume: `npm ci`,
  `npm run build`, `npm test` **90/90**, Exit 0; Container danach
  gestoppt und entfernt. Der separate Image-Bau bleibt hostseitig
  blockiert und wird nicht als erfolgreich ausgegeben.

### Empty-/Error-Fixtures (aktueller Stand)

Follow-up auf Basis-Merge `d305a5b` (PR #22), Branch
`vibe/design-system-empty-error-fixtures`. KB-Leerzustand und beide
Fehlerhüllen (Kontextfehler, KB-Fehler) sind aus den Inline-Blöcken in die
gemeinsamen Partials `ctxEmpty` und `ctxError` (`kontext.html`) extrahiert;
Titel/Meldung/Retry-URL kommen typisiert aus `kontext.go` (`ctxEmptyDaten`,
`ctxErrorDaten`, Builder `kbLeerDaten`, `KontextErrorDaten`,
`KBErrorDaten`), `ctxError` verwendet `ctxErrorActions` weiter.
`empty()` und `errorState()` in `storybook/src/context.js` sind entfernt;
`Empty`, `Error` und `LightDark` rendern nur noch generierte Fixtures
(`kb-leer`, `error-kontext`), die Fehlerhülle in
`loading-interaktion.test.js` ebenfalls. Neue Fixtures: `kb-leer`
(produktive Texte), `error-kontext` (produktiver Titel und Retry-URL,
deterministische Beispiel-Meldung der Story — damit keine sichtbare
Änderung), `error-kb` (produktiver Stand-Mismatch). `escapeHtml` bleibt,
weil der Foundations-Katalog es weiter nutzt.

- **Render-Diff gegen `d305a5b`** über neun Szenarien (Kontext
  messages/markdown/desktop/append, Kontextfehler real und synthetisch,
  KB-Leerzustand, KB-Fehler real über Stand-Mismatch und synthetisch):
  sieben Szenarien **byte-identisch**. Die beiden KB-Fehlerseiten
  unterscheiden sich ausschließlich in der Einrückung innen am Fehlerblock
  (h3/p/Aktions-div 12→6 Leerzeichen, `</section>` 10→4) — Whitespace-only,
  kompaktiert identisch, Texte/URLs/Escaping/Rollen/Klassen unverändert.
  Grund: Die beiden bisherigen Inline-Blöcke hatten unterschiedliche
  Einrückung; ein gemeinsames Partial hat eine feste Form (die der
  Kontextfehler-Stelle). Wie im `ctxErrorActions`-Präzedenzfall (PR #16)
  ehrlich als Whitespace-Abweichung dokumentiert, nicht als Byte-Parität
  bezeichnet. Temporäre Dump-Tests wurden danach entfernt.
- `env -u LD_LIBRARY_PATH /usr/bin/go test ./...`: vollständig bestanden,
  einschließlich der neuen Tests `TestStateFixturesErscheinenInProduktion`
  (`kb-leer` bytegleich auf der produktiven Leerzustands-Seite,
  `error-kontext` auf synthetischer Fehlerseite, reale Fehlerseite auf
  Hüllenstruktur mit maskierter Registry-Meldung),
  `TestKontextStateDatenSindTypisiert` und der `error-kb`-Byte-Parität in
  `TestKontextStandMismatchSperrtKBUndTakeover` (produktive
  Mismatch-Seite).
- In `storybook/`: `npm ci`, `npm test` **92/92** (zuvor 90/90; +2 durch
  die ersetzten Empty-/Error-Gegenproben), `npm run build`,
  `npm run test:browser` **2/2** (44 IDs/88 Checks erzwungen),
  `npm run test:visual` **22/22** ohne Pixel-Diff auf der Referenzumgebung
  (`kontext-states-light/dark` unverändert — die Migration ist visuell
  neutral), `npm run candidate:visual -- --only button-matrix-light`
  Exit 0 (Kandidat byte-identisch zur Baseline, nur im ignorierten
  `.visual-output/`), `npm audit --audit-level=high` **0 Vulnerabilities**.
  SHA-256-Nachweis: alle 23 Baseline-Dateien (22 PNGs + `manifest.json`)
  vor und nach den Läufen identisch.
- Frischer Container mit gepinntem `node:22.24.0-bookworm-slim` (Node
  v22.24.0) über den `run-dev`/vfs-Fallback mit frischem npm-Volume:
  `npm ci`, `npm run build`, `npm test` **92/92**, Exit 0; Container danach
  über `make stop` beendet und entfernt (`podman ps -a` leer). Der
  separate Image-Bau bleibt hostseitig blockiert und wird nicht als
  erfolgreich ausgegeben.
- **Grenzen:** Die Story-Meldung in `error-kontext` ist weiterhin ein
  deterministisches Beispiel (wie zuvor als JS-String in `context.js`),
  keine produktive Registry-Meldung; die Hüllen-Parität gilt für die
  gerenderten Varianten. Controls-/Tabs-/Prototyp-Hüllen,
  `bindKbInteractive`, `onclick`-/`data-action`-Knöpfe außerhalb der
  Partial-Parität und der SSR-Cold-Start bleiben offen (Drift-Liste und
  „Nächste Iteration“). *Historischer Stand PR #23: `bindKbInteractive` ist
  seit dem folgenden Abschnitt nicht mehr offen.*

### Gemeinsames KB-Takeover-Skript (aktueller Stand)

Follow-up auf Basis-Merge `238ea72` (PR #23), Branch
`vibe/design-system-shared-kb-script`. Die KB-Takeover-Interaktion stand
bisher doppelt: als Inline-IIFE in `kontext.html` und als gespiegeltes
`bindKbInteractive` in `storybook/src/context.js`. Jetzt genau einmal als
browserfähiges ES-Modul `internal/ui/static/kb-interactive.mjs` mit
`export function bindKbInteractive(root)`:

- **Produktion:** `static.go` bettet das Modul ein (`static/*.mjs`) und
  liefert es unter `/static/kb-interactive.mjs` mit
  `text/javascript; charset=utf-8` aus; `kontext.html` ersetzt die IIFE durch
  einen kleinen Modul-Bootstrap (`import { bindKbInteractive } from
  "/static/kb-interactive.mjs"` + Root-Lookup + Aufruf). Das separate
  Loading-Skript bleibt ein eigenständiges klassisches Inline-Skript **vor**
  dem Bootstrap — es bindet auch dann, wenn die Takeover-Bindung im Modul
  wegen fehlendem Button/Panel früh zurückkehrt (Fehlerseiten).
- **Storybook:** `kb.stories.js` und `kb-interaktion.test.js` importieren
  exakt diese Datei (`../../internal/ui/static/kb-interactive.mjs`); der
  Spiegel in `context.js` ist entfernt. Es gibt keine zweite Kopie.
- **Paketgrenze:** `.mjs` statt `.js`, weil die Datei außerhalb des
  `storybook`-Package-Scopes liegt (kein Root-`package.json`) und Node eine
  `.js`-Datei dort als CommonJS behandeln würde; `.mjs` ist für Node, Vite
  und Browser eindeutiges ESM. `viteFinal` setzt bereits
  `server.fs.allow = [".."]` — keine Konfigurationsänderung nötig.
- **Verhalten exakt bewahrt:** Initial leer/disabled/hidden, Create-/Append-
  Texte, `data-yaml` als kanonischer Wert (YAML-Sonderzeichen), Already-
  Karten ohne Input, Öffnen mit `scrollIntoView`, Zurück mit Fokus,
  fehlende Roots/Button/Panel ohne Fehler. Modul-Skripte sind deferred und
  laufen nach dem Parsen; da alle Bindungsziele vor dem Bootstrap stehen,
  ist das Verhalten gleich.

**Nachweise dieses Standes:**

- **Render-Diff gegen `238ea72`** über sieben Szenarien (Kontext
  messages/markdown/explain/desktop, Fehler-, Leer- und Append-Seite;
  Tempdir-Pfade normalisiert): In allen sieben ist **ausschließlich der
  Takeover-Skriptblock ersetzt** (Inline-IIFE → Modul-Bootstrap samt
  Kommentar), der Rest ist **byte-identisch**. Produktives Markup und
  Sichtbarkeit ändern sich nicht; der Skript-Diff ist beabsichtigt und wird
  ehrlich als solcher dokumentiert, nicht als Byte-Identität ausgegeben.
- `env -u LD_LIBRARY_PATH /usr/bin/go test ./...`: vollständig bestanden,
  einschließlich der umgestellten
  `TestKontextLoadingIndicatorBindetVorNavigation` (Loading vor dem
  Modul-Bootstrap, Bootstrap-Marker, alte IIFE entfernt, eingebettetes Modul
  trägt die Bindungs-Marker) und der um `/static/kb-interactive.mjs`
  erweiterten `TestStatischeDateienSindEingebettet` (MIME-Type,
  Cache-Control). `go run ./cmd/fixtures` erzeugt keine Fixture-Änderungen
  (die Skripte liegen nicht in den gerenderten Partialen).
- In `storybook/`: `npm ci`, `npm test` **94/94** (zuvor 92/92; +2:
  gezielter Test für fehlende Bindungsziele — kein Button/Panel, Button
  ohne Panel, Panel ohne Button, keine Karten, fail-closed ohne Wurf —
  und ein Regressionstest, der die `fs.allow`-Freigabe des Repo-Roots für
  den Outside-Root-Import des gemeinsamen Moduls absichert), `npm run build`
  (Modul-Code nachweislich im kb.stories-Chunk), `npm run test:browser`
  **3/3** (zuvor 2/2): Story-Pass unverändert **44 IDs/88 Checks** ohne
  Befund, Loading-Test jetzt **mit aus /static/ geladenem Modul-Bootstrap**
  auf der Fehlerseite (Modul-Probe per dynamischem Import, keine SEVERE-
  Konsolenfehler) und **neu** ein echter Chromium-Interaktionstest gegen den
  gebauten Storybook (`kontext-kb--interaktion-create`: Initialzustand,
  Auswahl → Button/Code/selected-Klasse, Panel öffnen, Zurück mit Fokus,
  Abwahl → Leerzustand) — das gebaute Storybook führt das gemeinsame Modul
  nachweislich aus, nicht nur jsdom.
- **Dev-Server-Abruf des gemeinsamen Moduls** (Host und Container):
  `/src/kb.stories.js` wird mit Import auf
  `/@fs/…/internal/ui/static/kb-interactive.mjs` umgeschrieben; der Abruf
  liefert **HTTP 200, `text/javascript`** mit dem Modul-Inhalt —
  `fs.allow` scheitert nicht. Browser-Gegenprobe am Host-Dev-Server:
  Karten-Auswahl ändert den Button zu „Vorschau vorbereiten (1)“ und den
  Code zu `kb:\n  - docs/glossary/refresh-token.md`, keine SEVERE-Logs.
- `npm run test:visual` **22/22** ohne Pixel-Diff (Referenzumgebung),
  `npm run candidate:visual -- --only button-matrix-light` Exit 0 (Kandidat
  nur im ignorierten `.visual-output/`), `npm audit --audit-level=high`
  **0 Vulnerabilities**. SHA-256-Nachweis: alle **23 Baseline-Dateien**
  (22 PNGs + `manifest.json`) vor und nach den Läufen identisch.
- Frischer Container mit gepinntem `node:22.24.0-bookworm-slim` (Node
  v22.24.0, frisches npm-Volume) über den `run-dev`/vfs-Fallback
  (`--storage-driver=vfs --root /tmp/gewerk-podman-storage`, Repo-Root
  gemountet): `npm ci`, `npm run build`, `npm test` **94/94**, Exit 0.
  Die **Import-Richtung außerhalb des Storybook-Roots ist im Container real
  abgedeckt**: Der Container-Dev-Server schreibt den Import auf
  `/@fs/workspace/internal/ui/static/kb-interactive.mjs` um und liefert das
  Modul mit HTTP 200/`text/javascript` aus. Container danach gestoppt und
  entfernt (`podman ps -a` leer; der Stopp erforderte nach 10 s SIGTERM
  SIGKILL — Dev-Server-Shutdown, kein Testbefund). Der separate
  `podman build` bleibt hostseitig am Buildah-Overlay blockiert und wird
  nicht als erfolgreich ausgegeben.
- **Grenzen:** jsdom führt Modul-Skripte nicht aus — die jsdom-Tests bilden
  den Bootstrap mit der direkt importierten Funktion nach; der echte
  Modul-Ladepfad ist durch die Browser-Tests (Build + Dev-Server) abgedeckt.
  Die visuelle Regression beweist weiterhin nur die Storybook-Baseline, nicht
  Penpot- oder Go-Parität. `ctx-device`, `ctx-mobile-content` und
  `ctx-mobile-title-row` bleiben reine Storybook-Device-Hüllen ohne
  produktive Gegenstelle; Controls-/Tabs- und `onclick`-/`data-action`-
  Markup außerhalb der Partial-Parität sowie der SSR-Cold-Start bleiben
  offen (Drift-Liste und „Nächste Iteration“).

### Gemeinsame Sprint-Aktionen (aktueller Stand)

Stack auf PR #30: Basis ist `main` `4afd7fa` plus PR #30 Head `4c51721`
(Branch `vibe/cleanup-storybook-shells`, offen, Base `main` — PR #30 ist
noch nicht in `main` gemergt); dieser PR (Branch
`vibe/cleanup-pilot-sprint-actions`) baut genau auf `4c51721` auf. Der
Cleanup konsolidiert ausschließlich die Pilot-/Design-System-Sprint-Handler
verhaltensgleich; eine anwendungsweite Migration ist nicht beauftragt.

**Scope-Tabelle** — alle 15 `onclick`-Vorkommen auf 14 Zeilen in
`internal/ui/sprints.html` (Zeile 70 trägt zwei), klassifiziert vor der
Änderung:

| # | Stelle | Bedingung | Aktion | Scope |
|---|---|---|---|---|
| 1 | Mobile-Startkarte (Z. 70) | `.Mobile` + Running | stop | **in** (Design-System-Mobile) |
| 2 | Mobile-Startkarte (Z. 70) | `.Mobile` + Open, nicht Running | start | **in** (Design-System-Mobile) |
| 3 | Pilot Lauf (Z. 134) | `.Pilot` + Running | close | **in** (Pilot) |
| 4 | Pilot Lauf (Z. 135) | `.Pilot` + Running | stop | **in** (Pilot) |
| 5 | Pilot Budget (Z. 180) | `.Pilot` + Kostenlimit | close | **in** (Pilot) |
| 6 | Pilot Planung (Z. 219) | `.Pilot` | close | **in** (Pilot) |
| 7 | Pilot Planung (Z. 220) | `.Pilot` + Open | start | **in** (Pilot) |
| 8 | Legacy-Zweig (Z. 262) | nicht Pilot | start | **out** (Legacy) |
| 9 | Legacy-Zweig (Z. 263) | nicht Pilot | stop | **out** (Legacy) |
| 10 | Legacy-Zweig (Z. 264) | nicht Pilot | close | **out** (Legacy) |
| 11 | Legacy-Zeile (Z. 279) | nicht Pilot, Open | remove (task) | **out** (Legacy) |
| 12 | Legacy-Zeile (Z. 282) | nicht Pilot, zurückgestellt | retry (task) | **out** (Legacy) |
| 13 | Partial `sprintTask` planning (Z. 403) | zurückgestellt | retry (task) | **in** (Pilot) |
| 14 | Partial `sprintTask` planning (Z. 404) | Planung | remove (task) | **in** (Pilot) |
| 15 | Partial `sprintTask` running (Z. 416) | zurückgestellt | retry (task) | **in** (Pilot) |

Summe: 10 in-scope (Pilot/Mobile), 5 out-of-scope (Legacy). Das Partial
`sprintTask` rendert nur mit `Mode=planning|running`, die nur im
Pilot-Scope gesetzt werden (sprints.go); der Legacy-Zweig nutzt eigene
`.sprint-aufgabe`-Zeilen, nicht das Partial. Die Vermischung in
`detail`/`legacy-start` ist bewusst geprüft: Auf der Startseite `/`
rendern Mobile-Karte (in scope) und Legacy-Zweig in `div.legacy-start`
(out of scope) nebeneinander — der Scope-Wächter
`TestSprintAktionsScopeWaechter` sichert beide Seiten getrennt ab.

**Architektur** — genau ein gemeinsames browserfähiges ES-Modul
`internal/ui/static/sprint-actions.mjs` (analog `kb-interactive.mjs`):

- **Produktion:** `static.go` bettet es über `static/*.mjs` ein und liefert
  es unter `/static/sprint-actions.mjs` mit `text/javascript; charset=utf-8`
  aus; der Modul-Bootstrap in `sprints.html` importiert
  `bindSprintActions`/`installSprintAktionCompat` und ruft
  `bindSprintActions(document)` + `installSprintAktionCompat()` auf.
- **Storybook:** `src/sprint-actions.test.js` (jsdom) und
  `src/browser/sprint-actions.test.mjs` (WebDriver) importieren exakt
  diese Datei (`../../internal/ui/static/sprint-actions.mjs`); es gibt
  keine Kopie. `.mjs` hält die Node-Paketgrenze außerhalb des
  storybook-Package-Scopes; `viteFinal` setzt unverändert
  `server.fs.allow = [".."]`.
- **Verhalten exakt bewahrt:** `POST /api/sprint/<verb>` mit JSON,
  Sprintname pro Aktion aktuell aus `#sprint-seite[data-name]` (nicht beim
  Modulladen gecacht, weil htmx/SSE `main#inhalt` per outerHTML tauscht),
  `task` für remove/retry aus `closest('[data-task]').dataset.task` der
  gleichen Zeile, anschließend die unveränderten `post`/`done`-Semantiken
  aus `chrome.html` (Response-JSON, bei ok Reload, sonst Fehlertext mit
  code/message/allowed_next/hint).
- **Keine Doppelbindung:** Event-Delegation am `document` (überlebt den
  Swap) plus modulweiter `WeakSet`-Wächter; htmx 2.0.4 führt Skripte im
  getauschten Inhalt bei jedem Swap erneut aus (Attribute inklusive
  `type="module"` werden kopiert) — der Wächter macht das erneute
  Ausführen des Bootstraps idempotent.
- **Legacy-Kompatibilität:** `installSprintAktionCompat` stellt das
  globale `aktion(verb, extra)` für die unangetasteten Legacy-Inline-
  Handler über dasselbe Modul bereit (marker-idempotent); es gibt keine
  zweite Aktionslogik. Die onsubmit-Formularhandler (`anlegen`,
  `hinzufügen`, `werte`) sind nicht Teil des Cleanup und bleiben inline
  mit `var NAME` unverändert.

**Nachweise dieses Standes:**

- **Render-Diff gegen `4c51721`** über acht Szenarien (Pilot Planung/Lauf/
  Budget, Startseite offen/laufend/kostenlimit mit Mobile- und
  Legacy-Zweig, Legacy-Detail geschlossen, Sprint-Liste; Tempdir-Pfade
  normalisiert, fixe Uhr): ausschließlich die beabsichtigten Handler-/
  Skriptänderungen — `onclick` → `data-sprint-action` an den zehn
  in-scope Stellen, entferntes Inline-`aktion`, neuer Modul-Bootstrap,
  erweiterter Skript-Kommentar (html/template rendert JS-Kommentare als
  Leerzeilen). Die Legacy-Inline-Handler zeigen keine Diff-Hunks; die
  Sprint-Liste ist byte-identisch. Nicht als Byte-Identität ausgegeben;
  temporäre Dump-Tests wurden entfernt.
- `env -u LD_LIBRARY_PATH /usr/bin/go test ./...`: vollständig bestanden,
  einschließlich der intentional auf `data-sprint-action` umgestellten
  Pins (sprints_test.go, mobile_test.go, ui_test.go), des um
  `/static/sprint-actions.mjs` erweiterten
  `TestStatischeDateienSindEingebettet` (MIME-Type, Cache-Control) und des
  neuen Scope-Wächters `TestSprintAktionsScopeWaechter` (kein inline
  onclick in Pilot-/Mobile-Pfaden; Legacy-Inline-Handler weiterhin
  vorhanden und unmigriert; Bootstrap-Marker auf allen Zweigen).
  `go run ./cmd/fixtures` erzeugte genau die 14 Sprintzeilen-Fixtures plus
  `fixtures.json` neu (nur Handler-Attribute geändert) und ist committed.
- In `storybook/`: `npm ci`, `npm test` **105 Tests, 104 bestanden,
  0 fehlgeschlagen, 1 übersprungen** (Referenz PR #30: 97/97; +8 neue
  jsdom-Tests in `sprint-actions.test.js`: start/stop/close mit
  Sprintname, remove/retry mit task aus der Zeile, Sprintname nach
  simuliertem SSE-Swap, Fehlerantwort unverändert an done, keine
  Doppelbindung, Klick ohne Attribut wirkungslos, Legacy-Kompatibilität,
  fehlendes `#sprint-seite`), `npm run build` erfolgreich,
  `npm run test:browser` **4/4** (Referenz 3/3): Story-Pass unverändert
  **44 IDs/88 Checks** ohne Befund, Loading- und KB-Interaktionstest
  unverändert, **neu** `sprint-actions.test.mjs` mit echten
  Chromium-Klicks gegen eine Testseite, die den produktiven
  Modul-Bootstrap wörtlich aus `sprints.html` lädt und dasselbe Modul
  unter `/static/` ausliefert (post/done gemockt, keine echten
  Schreibaktionen): start/stop/close, remove/retry mit task="3" aus der
  Fixture-Zeile, Legacy-Inline-`onclick="aktion('stop')"` über die
  Kompatibilität, Fehlerfall an done, Sprintname s1→s2 nach simuliertem
  Swap mit erneutem Bootstrap und genau einer Aktion pro Klick, keine
  SEVERE-Konsolenfehler.
- `npm run test:visual` **22/22** ohne Pixel-Diff (Referenzumgebung
  Chromium 159.0.8154.112 wie im Manifest), `npm run candidate:visual --
  --only button-matrix-light` Exit 0 (Kandidat nur im ignorierten
  `.visual-output/`), `npm audit --audit-level=high` **0
  Vulnerabilities**. SHA-256-Nachweis: alle **23 Baseline-Dateien**
  (22 PNGs + `manifest.json`) vor und nach den Läufen identisch.
- **Frischer Container** `node:22.24.0-bookworm-slim` (Node v22.24.0)
  über den run-dev/vfs-Fallback (`--storage-driver=vfs --root
  /tmp/gewerk-podman-storage`, Repo-Root gemountet, frisches
  npm-Volume): `npm ci`, `npm run build` erfolgreich, `npm test`
  **105/105**. Der **Outside-Root-Import ist im Container real
  abgedeckt**: Der Dev-Server liefert
  `/@fs/workspace/internal/ui/static/sprint-actions.mjs` mit HTTP 200/
  `text/javascript` und byte-identischem Modul-Kern (Vite hängt eine
  inline SourceMap an); `kb-interactive.mjs` bleibt ebenso abrufbar.
  Einzige Abweichung vom run-dev-Kommando: Port 6007 statt 6006, weil
  6006 von einem fremden Container (Haupt-Checkout) belegt war — dieser
  wurde nicht angefasst. Start zunächst an `LD_LIBRARY_PATH` (crun/
  libstdc++) gescheitert, mit `env -u LD_LIBRARY_PATH` erfolgreich.
  Container danach gestoppt (SIGTERM→SIGKILL nach 10 s, Dev-Server-
  Shutdown) und durch `--rm` entfernt, Volume gelöscht,
  `podman ... ps -a` leer. Ein separater `podman build` wurde nicht
  ausgeführt und nicht als Erfolg ausgegeben.
- **Grenzen (bewusst, dokumentiert):** Out of scope und unverändert
  bleiben die **26 Handler** in `aufgaben.html` (3), `board.html` (6) und
  `detail.html` (17), die **5 Legacy-Inline-Handler** im Nicht-Pilot-Zweig
  von `sprints.html` sowie sämtliche onsubmit-Formularhandler; ihre
  Markup-Form ist nicht migriert und bleibt außerhalb der
  Partial-Parität. `kontext.html` (2 `data-action`-Stellen) ist seit
  PR #24/#25 konsolidiert und nicht Teil dieses PR. jsdom führt
  Modul-Skripte nicht aus — der echte Modul-Ladepfad ist durch die
  Browser-Tests (Testseite mit produktivem Bootstrap + Dev-Server-
  `/@fs/`-Abruf) abgedeckt. Die visuelle Regression beweist weiterhin
  nur die Storybook-Baseline, nicht Penpot- oder Go-Parität.

### Takeover-Bedienelemente als Partial und Fixtures (aktueller Stand)

Follow-up auf Basis `origin/main` = `3c60f826a5af8e99474c25e5f71c745091119c8a`
(Merge PR #24, gemeinsames KB-Skript), Branch
`vibe/design-system-takeover-controls-fixtures`. Der produktive
Takeover-Bedienblock stand bisher inline in `kontext.html` und wurde in
Storybook dreifach als JS-String nachgebaut (`kbInteractive()` sowie die
Hüllen in `kb-interaktion.test.js` und `loading-interaktion.test.js`). Jetzt
gibt es genau eine Markup-Quelle:

- **Partial:** `ctxTakeoverControls` in `internal/ui/kontext.html` enthält
  den vollständigen Block — disabled Button mit `data-action="takeover"`,
  verstecktes Panel mit Zurück-Knopf, `ctxTakeover` im Grid (weiterhin aus
  dem Partial `ctxTakeover`), Modus-Hinweis und die Fußzeile „Nur lesen ·
  Auswahl und Übernahme bewusst vorbereiten“. Die Daten kommen typisiert aus
  `kontext.go` (`ctxTakeoverControlsDaten` mit `TakeoverMode` und
  `kontextTakeover`, Methode `CtxTakeoverControlsDaten()` auf
  `aufgabenData`). Der Fall „Registry-Modus fehlt oder unbekannt“ bleibt
  separat und unverändert als eigene Alert-Zeile außerhalb des Partials.
- **Fixtures:** `takeover-controls-create-initial` und
  `takeover-controls-append-initial` rendern das Partial über denselben
  produktiven Pfad (`kontextTakeoverView`) und sind committed unter
  `storybook/src/generated/`.
- **Storybook:** `kbInteractive()` kombiniert nur noch die
  Storybook-seitige Root-/Karten-Komposition mit dem Controls-Fixture; die
  Testhüllen in `kb-interaktion.test.js` (inkl. der Negativfälle, die ihre
  Ziele jetzt aus dem Fixture durch Entfernen ableiten) und
  `loading-interaktion.test.js` sind auf die Fixtures migriert. Kein
  Button-/Panel-Markup mehr als JS-String; Storybook-Tests sichern das
  quelltextseitig ab.
- **Unverändert:** `internal/ui/static/kb-interactive.mjs` und sein
  Verhalten (kein Fehler gefunden, keine Änderung).

**Story-Fußzeilenkorrektur (ausdrücklich benannt, kein neues Design):** Die
Story `InteraktionCreate` ließ die produktive Fußzeile „Nur lesen · Auswahl
und Übernahme bewusst vorbereiten“ bisher weg. Durch das vollständige
Controls-Fixture erscheint sie jetzt in der Story — eine
Markup-Paritätskorrektur auf den produktiven Stand. Browser-seitig in
echtem Chromium gegen den gebauten Storybook nachgewiesen: Die Fußzeile ist
vorhanden und gerendert sichtbar (`getBoundingClientRect` > 0), Assertion in
`src/browser/kb-interaktion.test.mjs`. Keine der 22 visuellen Baselines
erfasst diese Story; es gab keinen Pixel-Diff.

**Nachweise dieses Standes (auf dem finalen HEAD real ausgeführt):**

- **Render-Diff gegen `3c60f82`** über neun produktive Szenarien (Create:
  messages/markdown/Default/Explain/Desktop, Kontext-Fehlerseite,
  KB-Leerzustand; Append: messages/markdown; Tempdir-Pfade normalisiert wie
  in PR #24): **alle byte-identisch**, keine Whitespace-Abweichungen. Der
  temporäre Dump-Test wurde danach entfernt.
- `env -u LD_LIBRARY_PATH /usr/bin/go test ./...`: vollständig bestanden,
  einschließlich der neuen `TestTakeoverControlsFixturesErscheinenInProduktion`
  (Controls-Fixtures bytegleich auf echten Create-/Append-Seiten),
  `TestKontextTakeoverControlsPartialIstEinzigeMarkupQuelle` (Partial genau
  einmal definiert/aufgerufen, Block-Markup nur im Define, Unknown-Modus-
  Zeile separat) und der Erweiterung von `TestKontextStateDatenSindTypisiert`.
- In `storybook/`: `npm ci`, `npm test` **96/96** (zuvor 94/94; +2:
  Controls-Fixture-Struktur und `kbInteractive()`-Fixture-Kombination ohne
  Inline-Duplikate), `npm run build`, `npm run test:browser` **3/3**
  (Story-Pass unverändert **44 IDs/88 Checks** ohne Befund, Loading-Test und
  echter Chromium-KB-Interaktionstest inkl. Fußzeilen-Sichtbarkeit),
  `npm run test:visual` **22/22** ohne Pixel-Diff,
  `npm run candidate:visual -- --only button-matrix-light` Exit 0 (Kandidat
  nur im ignorierten `.visual-output/`), `npm audit --audit-level=high`
  **0 Vulnerabilities**. SHA-256-Nachweis: alle **23 Baseline-Dateien**
  (22 PNGs + `manifest.json`) vor und nach den Läufen identisch.
- Frischer Container `node:22.24.0-bookworm-slim` (Node v22.24.0, frisches
  npm-Volume) über den `run-dev`/vfs-Fallback
  (`PODMAN_FLAGS="--storage-driver=vfs --root /tmp/gewerk-podman-storage"`,
  Repo-Root gemountet): `npm ci`, `npm run build`, `npm test` **96/96**,
  Exit 0. Der **Outside-Root-Import** des gemeinsamen `.mjs` ist im Container
  real abgedeckt: Der Dev-Server schreibt den Import auf
  `/@fs/workspace/internal/ui/static/kb-interactive.mjs` um und liefert das
  Modul mit **HTTP 200/`text/javascript`** aus. Container danach gestoppt
  und entfernt (`podman ps -a` leer; der Stopp erforderte nach 10 s SIGTERM
  SIGKILL — Dev-Server-Shutdown, kein Testbefund). Ein separater
  `podman build` wurde nicht als Erfolg ausgegeben.
- `git diff --check origin/main...HEAD`: ohne Befund.
- **Grenzen:** Die Parität gilt für den gerenderten Block in den
  belegten Varianten (Create-/Append-Initial). Der statische Prototyp-Button
  in `desktopPrototype()` (ohne Panel), Controls-/Tabs-Hüllen, reine
  Storybook-Device-Hüllen, andere `onclick`-/`data-action`-Formen und der
  SSR-Cold-Start bleiben korrekt offen (Drift-Liste und „Nächste
  Iteration“). jsdom führt Modul-Skripte nicht aus — der echte Modul-
  Ladepfad bleibt durch die Browser-Tests abgedeckt.

### Review-Entscheidungen 2027-01-02 (aktueller Stand)

Follow-up auf Basis `origin/main` = `957c267f1f525289386907250086c8ed489fa3e3`
(Merge PR #25, Takeover-Bedienelemente), Branch
`vibe/design-system-review-entscheidungen`. Drei am 2027-01-02 im Designreview
bestätigte User-Entscheidungen werden in Code-Doku und Penpot umgesetzt; der
Produktivcode (Go-/Storybook-Darstellung) bleibt unverändert.

**Entscheidung 1 — Sprintkosten (bestätigte Modusvariante):** Planung bekannte
Kosten `%.4f` + Währung, unbekannt „Kosten unbekannt“; Lauf/Budget bekannte
Kosten `%.2f` + Währung, unbekannt „—“. Keine Änderung an `KostenText()`-Logik,
Zahlenformat oder visueller Ausgabe; nur Kommentare/Doku, die das Format noch
als offenen Drift bzw. offene Designfrage bezeichneten, sind auf „vom
Designreview am 2027-01-02 bestätigte Modusvariante“ umgestellt
(`internal/ui/sprints.go`, `internal/ui/sprints_test.go`,
`storybook/src/sprintzeile.stories.js`).

**Entscheidung 2 — Summary-Footer:** `Cache-Präfix zusammenhängend` bleibt auf
Desktop und Mobil überall. Go/Storybook rendern ihn bereits immer (Partial
`ctxSummary`); in Penpot fehlte er auf Desktop. Auf der mit `openPage`
aktivierten Seite `03 Kontext` wurde der vorhandene mobile Footer
`Mobil Summary Fuss` 1:1 geklont (Text, `color.text.muted`, `font.family.sans`,
`font.size.xs`, `font.weight.regular`) als `Summary Fuss` in die Hauptkomponente
`Kontext / Summary` eingefügt (parentX 20, parentY 112, 680×18) und die
Komponente von 720×128 auf 720×144 vergrößert (Go-CSS: Padding 14/20,
Footer margin-top 8, line-height 18). Die Desktop-Instanz `Summary Instanz`
erbte Kind und Höhe automatisch; Fresh Read und Vorher/Nachher-Exporte
bestätigten Inhalt, Token-Bindungen, Sichtbarkeit und Containment
(Instanz-Unterkante 1914 < Messages-Titel 1926; KB-Spalte ab x 840 hinter
Instanz-Rechtskante 800).

**Entscheidung 3 — WartetAufMensch:** Der produktive Status `wartet auf Mensch`
erhielt eine eigene Penpot-Variante. Frisch gelesen stand die Datei auf
**Revision 308** (Doku kannte 307) — ein **nicht attribuierbarer externer
Zwischenstand**: Die bestehende `Wartet`-Variante trug bereits den Text
„wartet auf Mensch“, obwohl Go zwei getrennte Status führt (`status-wartet`
„wartet“, `status-wartet-auf-mensch` „wartet auf Mensch“; `statusTone` mappt
beide auf warning). Vor allen Änderungen wurde die Sicherungsversion
„Design System: Sicherung vor Review-Entscheidungen 2027-01-02 (Footer
Desktop, WartetAufMensch)“ gespeichert. Auf der aktivierten Seite
`01 Components` wurde die `Wartet`-Variante geklont; der Klon landete als
neuer Main in der bestehenden Status-Variant-Gruppe und wurde per
`setVariantProperty` auf `Zustand = WartetAufMensch` gesetzt (Position
640/1016, freier Slot der zweiten Reihe). Text exakt „wartet auf Mensch“,
Warning-Tokens 1:1 vom Template: Punkt `color.semantic.warning` (+ `radius.pill`),
Text `color.text.default` (+ Font-Tokens), Fläche `color.semantic.warningSurface`.
Danach wurde der Text der ursprünglichen `Wartet`-Variante auf exakt „wartet“
zurückgestellt (zuvor geprüft: keine weiteren Wartet-Instanzen im File). Die
zwei Prototype-Instanzen `Status #107` (02 Prototype, Screens „05 · Mobil“ und
„06 · Mobil Kostenlimit“) wurden **vor** dem Wartet-Reset per `switchVariant`
auf die neue Variante umgestellt — ihr fachlicher Kontext bestätigt den Text
(#107 „Mail-Templates“ in Spalte review, „review · 1 Lauf · 0,80 €“; Go:
`waiting` + `onlyHumanAhead` → „wartet auf Mensch“, `sprintstart.go` /
`sprintloop.go`); sichtbarer Text, Tokens, Position und Größe blieben per
Fresh Read und Export unverändert. Abschlussversion: „Design System:
Review-Entscheidungen 2027-01-02 (Summary-Footer Desktop,
WartetAufMensch-Variante)“, finale **Revision 317**.

**Penpot-Zählungen vorher (308) → nachher (317), alles per Fresh Read:**
18 → 18 Library-Einträge (9 Standardkomponenten + 9 Variant-Gruppen),
9 → 9 Variant-Gruppen, 30 → 31 Varianten (39 → 40 logische States; Statusgruppe
6 → 7 States), Token-Sets `gewerk`/`dark` je 49 → 49 (unverändert, Token-JSON
daher nicht angefasst), 7 → 7 Flows, 37 → 37 Interaktionen, 37 → 37
`navigate-to`-Aktionen, 0 → 0 fehlende Ziele.

**Nachweise dieses Standes (real ausgeführt):**

- `env -u LD_LIBRARY_PATH /usr/bin/go test ./...`: vollständig bestanden.
- In `storybook/`: `npm ci`, `npm test` **96/96** (vor `npm run build` war ein
  build-abhängiger Test übersprungen „kein Build vorhanden“, danach 96/96),
  `npm run build`, `npm run test:browser` **3/3** (Story-Pass mit erzwungener
  Liste von 44 Story-IDs/88 Checks, Loading-Test, Chromium-KB-Interaktionstest),
  `npm run test:visual` **22/22** ohne Pixel-Diff,
  `npm run candidate:visual -- --only button-matrix-light` Exit 0 (Kandidat
  byte-identisch zur Baseline, nur im ignorierten `.visual-output/`),
  `npm audit --audit-level=high` **0 Vulnerabilities**. SHA-256-Nachweis: alle
  **23 Baseline-Dateien** (22 PNGs + `manifest.json`) vor und nach den Läufen
  identisch.
- Frischer Container `node:22.24.0-bookworm-slim` (Node v22.24.0) über den
  `run-dev`/vfs-Fallback (`PODMAN_FLAGS="--storage-driver=vfs --root
  /tmp/gewerk-podman-storage"`, Worktree gemountet, frisch angelegtes
  npm-Volume): `npm ci`, `npm run build` und `npm test` **96/96**, Exit 0.
  Der Dev-Server lief auf **Port 6007** statt 6006, weil 6006 zu dem Zeitpunkt
  von einem fremden Container des Haupt-Checkouts belegt war (dieser wurde
  nicht angefasst); alle Podman-Aufrufe mit `env -u LD_LIBRARY_PATH`. Container
  danach gestoppt (nach 10 s SIGTERM SIGKILL — Dev-Server-Shutdown, kein
  Testbefund) und entfernt, Volume entfernt; `podman ps -a` im vfs-Storage
  leer. Ein separater `podman build` wurde nicht als Erfolg ausgegeben.
- `git diff --check origin/main...HEAD`: ohne Befund.
- **Grenzen:** Die Penpot-Änderungen betreffen nur die benannten Stellen
  (Summary-Footer Desktop, Status-Variant-Gruppe, zwei Prototype-Instanzen).
  Der externe Zwischenstand 308 (u. a. Wartet-Text „wartet auf Mensch“) wird
  offen als nicht attribuierbar benannt; die Sicherungsversion ermöglicht die
  Wiederherstellung. Design-first-States, SSR-Cold-Start, Controls-/Tabs-/
  Prototyp-Hüllen, reine Storybook-Device-Hüllen und andere
  `onclick`-/`data-action`-Formen bleiben offen (Drift-Liste und „Nächste
  Iteration“). Repository-Builds verändern weiterhin keine Penpot-Datei.

## Designreserve 2027-01-02

**User-Entscheidung 2027-01-02:** Button Loading (#4), Button Danger (#6),
Feld Error (#9) und Feld Disabled (#10) bleiben als **Designreserve** in
Penpot und Storybook sichtbar — ausdrücklich design-first/kataloggeprüft ohne
Produktivfall zum Auditdatum. Sie dürfen nicht als produktiv implementiert
markiert werden; es werden keine neuen Produktivfunktionen erfunden. Bei
konkretem künftigem Produktbedarf kann eine Reserve wieder
Implementierungsaufgabe werden. Die States bleiben in Penpot unverändert
(Revision 317); dieser Abschnitt ersetzt für diese vier States die frühere
Führung als offene Design-first-Frage (Matrix, Drift-Liste und „Nächste
Iteration“ sind entsprechend umgestellt; datierte historische Abschnitte
bleiben unverändert).

**Audit-Nachweis (2027-01-02, Basis `origin/main` = `02bf993`, Merge PR #26):**

- **Button Loading (#4):** kein produktiver Button mit `aria-busy`;
  produktiv existiert der separate Seitenindikator `data-ctx-loading`
  (Partial `ctxLoading`) in `internal/ui/kontext.html`.
- **Button Danger (#6):** kein produktiver `.button.danger` in den
  top-level UI-Templates (die CSS-Klasse existiert in `app.css`). Das
  Fixture-Label „Sprint schließen“ in `internal/ui/fixtures.go` ist nur ein
  Katalogbeispiel. Produktive Close-Aktionen in `internal/ui/sprints.html`
  nutzen `.running-close` oder `.button.secondary`.
- **Feld Error (#9):** kein produktives `.field.error` oder `aria-invalid`
  außerhalb `components.html`/Fixtures.
- **Feld Disabled (#10):** kein produktiv disabled Textfeld. Das readonly
  Sprintnamen-Feld ist dagegen real und bereits byte-paritätstestet.

## SSR-Cold-Start 2027-01-02

**User-Entscheidung 2027-01-02:** Der SSR-Cold-Start beim Loading wird
**bewusst akzeptiert und als dokumentierte Grenze geführt** — es gibt
**keinen eigenen Cold-Start-Indikator**. Beim kalten Start gilt das
Browser-eigene Ladeverhalten; der implementierte Indikator (Partial
`ctxLoading`) deckt weiterhin Reload und Navigation ab (Matrix #35).

**Begründung:** Ein eigener Indikator für die Wartezeit auf den allerersten
Server-Response müsste entweder mit der Antwort selbst ankommen (dann wäre
er für genau diese Wartezeit wirkungslos) oder einen neuen Mechanismus
erfordern — eine Streaming-Shell mit nachgestreamtem Inhalt oder htmx als
neue Dependency. Beide Richtungen wurden geprüft und verworfen; stattdessen
wird die Grenze ehrlich dokumentiert statt mit einem Scheinindikator
verkleidet. Die Entscheidung ersetzt die frühere Führung als offener Punkt
„Loading-Cold-Start nach SSR/htmx-Entscheidung“ (Matrix #35, Drift-Liste
und „Nächste Iteration“ sind entsprechend umgestellt; datierte historische
Abschnitte bleiben unverändert). Bei einer künftigen Architektur-Entscheidung
(z. B. Streaming oder htmx) kann der Punkt wieder aufgegriffen werden.

## Prototyp-Hüllen 2027-01-02

Follow-up auf Basis `5c36317` (SSR-Cold-Start-Doku, PR #28), Branch
`vibe/prototyp-hu-llen-partials`. Die dokumentierten Übergangsrenderer
Controls, Tabs und statischer Prototyp-Button der Desktop-Prototyp-Hülle
`desktopPrototype()` sind auf die produktiven Gegenstellen umgestellt — nach
demselben Muster wie die Controls-Migration (PR #25): geteilte Partials mit
typisierten Daten, generierte Fixtures, Byte-Parität go-getestet.

- **Partial `ctxControls`** (kontext.html) enthält das produktive
  GET-Formular mit Rollen-, Format- und Sichtwechsel, Hidden-Inputs,
  Desktop-Link und noscript-Fallback. Die Daten kommen typisiert aus
  `kontext.go` (`ctxControlsDaten` mit `CtxControlsDaten()` auf
  `aufgabenData`; die Desktop-URL wird über denselben produktiven Pfad
  `kontextURL(d, true)` berechnet wie bisher). Die Rollen-Guard
  `{{if .Roles}}` bleibt an der Aufrufstelle.
- **Partial `ctxTabs`** (kontext.html) enthält die
  Aufgabenbereiche-Navigation (Verlauf, Beschreibung, Kontext mit
  `aria-current="page"`); Daten aus `ctxTabsDaten` mit `CtxTabsDaten()`
  (Kontext-URL über `kontextURL(d, false)`).
- **Fixtures:** `kontext-controls` und `kontext-tabs` spiegeln die
  Desktop-Seite des Kontext-Testprojekts (Aufgabe 104, Rolle dev, Format
  messages, desktop=1) und sind committed unter `storybook/src/generated/`.
- **Storybook:** `desktopPrototype()` kombiniert die Fixtures
  `kontext-controls`, `kontext-tabs` und `takeover-controls-create-initial`
  statt Inline-Attrappen; der bisherige Inline-Button mit Fußzeile ist
  ersetzt, `nextId` entfällt. Die Mobil-Hülle `mobilePrototype()` bleibt
  unverändert (Titelzeile/Device-Rahmen ohne produktive Gegenstelle).

**Nachweise dieses Standes (real ausgeführt):**

- **Render-Diff gegen `5c36317`** über acht produktive Szenarien
  (Kontext messages/markdown/explain je ohne und mit desktop=1,
  Append-Variante, Seite ohne Rollen; Tempdir-Pfade normalisiert): **alle
  byte-identisch** — die Partial-Extraktion ändert kein gerendertes Byte,
  inklusive des Rollen-Guard-Falsch-Pfads. Der temporäre Dump-Test wurde
  danach entfernt.
- `env -u LD_LIBRARY_PATH /usr/bin/go test ./...`: vollständig bestanden,
  einschließlich der neuen `TestKontextControlsTabsFixturesErscheinenInProduktion`
  (Controls- und Tabs-Fixtures bytegleich auf der produktiven
  Desktop-Kontextseite) und `TestKontextControlsTabsPartialSindEinzigeMarkupQuelle`.
- In `storybook/`: `npm ci`, `npm test` **96/96**, `npm run build`,
  `npm run test:browser` **3/3** (Story-Pass unverändert **44 IDs/88
  Checks** ohne Befund — die Prototyp-Stories mit dem produktiven
  Formular-Markup bestehen Overflow-, ID-, Konsolen- und axe-Prüfung auf
  beiden Viewports; ein erster Lauf scheiterte an einem axe-Concurrency-
  Fehler des Test-Harness vor dem ersten Story-Check, der Wiederholungslauf
  bestand 3/3), `npm run test:visual` **22/22** ohne Pixel-Diff,
  `npm run candidate:visual -- --only button-matrix-light` Exit 0,
  `npm audit --audit-level=high` **0 Vulnerabilities**. SHA-256-Nachweis:
  alle **23 Baseline-Dateien** (22 PNGs + `manifest.json`) vor und nach den
  Läufen identisch.
- **Grenzen:** Die Parität gilt für die gespiegelte Desktop-Variante
  (desktop=1); die Mobil-Hülle und ihre Titelzeile/Device-Rahmen
  (`ctx-device`, `ctx-mobile-content`, `ctx-mobile-title-row`) bleiben
  bewusste dokumentierte Grenzen ohne produktive Gegenstelle, ebenso die
  übrigen `onclick`-/`data-action`-Formen. Repository-Builds verändern
  weiterhin keine Penpot-Datei (Revision 317 unverändert).

**Merge-Update (release/v0.28.0):** Seit der Integration von `main` (`971dd5a`)
und `feature/standalone-app` (`29e6f21`) gilt für die Kontext-Shell dieser
Kanon: `ctxShellHeader`, `ctxControls` und `ctxTabs` sind ausschließlich in
`internal/ui/kontextshell.html` definiert (die in diesem Abschnitt genannte
Ablage in `kontext.html` ist der historische Main-Stand); `kontext.html` ruft
`ctxShellHeader` und `ctxTabs .CtxTabsDaten` auf, die Daten kommen über
`CtxControlsDaten()`/`CtxTabsDaten()` mit `.DesktopURL`/`.KontextURL`. Es gibt
acht `kontext-shell-*`-Fixtures einschließlich `kontext-shell-header-desktop`
und `kontext-shell-tabs-desktop`; `desktopPrototype()` nutzt diese
Desktop-Fixtures. Die alten `kontext-controls`/`kontext-tabs`-Fixtures bleiben
für die Main-Paritätstests (`TestKontextControlsTabsFixturesErscheinenInProduktion`)
bestehen. Die Device-Hüllen heißen seit dem Device-Hüllen-Cleanup
`story-device`/`story-mobile-content`/`story-mobile-title-row`.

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
= 113, damaliger Slice-Stand); die Kopfzeile nennt den aktuellen Merge-Stand (Integrationsnachweis).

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
  (3,19:1 auf Weiß bzw. 3,05:1 auf Kartenfläche). Diese Regeln wurden
  nicht still mitgeändert — eine Korrektur (gleiche Token-Logik oder ein
  dunklerer Semantik-Ton) bedarf eines Design-Reviews, zumal
  `.live-status` im Pilot-Header jeder Pilot-Seite erscheint.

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
(`TestBoardRecoveryFixtureErscheintInProduktion`, inkl. Guard-Negativfall).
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

**Offene Design-Punkte (Kontrast — bewusst nicht eigenmächtig umdesignt):**
Im Test als benannte Ausnahmen (`offeneDesignPunkte` in
produktions-seiten.test.mjs) geführt und bei jedem Lauf mitausgegeben; neue
Verstöße außerhalb dieser Liste lassen den Test weiterhin fehlschlagen.
1. `/` (1440px): Legacy-`#777` auf `#fff` = 4,47:1 (`.projekt`,
   `#aufgabe-N > .state/.runs/.cost`, `.hint`). Die Startseite rendert bei
   laufendem Sprint bewusst ohne Pilot-Scope (`sprintDetail`: Pilot nur bei
   direkt geöffneter Detailseite) und damit in Legacy-Farben. Design-Frage:
   Legacy-Kontrast anheben oder den Pilot-Scope auf die Startseite ausdehnen.
2. `.live-status` auf /sprint/s1, /board, /probleme:
   `--color-text-muted` #737373 auf `--color-surface-sunken` #f0f0f0 =
   4,16:1. Token-Paar des Pilot-Designs; eine Änderung (Token oder Pille)
   ist eine Design-Entscheidung, ggf. mit Penpot-Revision.
3. `.leer` auf /einstellungen/projekt: `--color-text-faint` #a3a3a3 auf
   #fafafa = 2,41:1. Das Faint-Token ist für gedämpften Text gedacht; ob
   Leer-Platzhalter lesbarer sein müssen, ist eine Design-Frage.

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

**Verifikation (2027-01-02):** `go build ./... && go test -count=1
./internal/ui/ ./internal/registry/` grün (TestDemoServe skippt ohne
Env-Variable); `cd storybook && env -u LD_LIBRARY_PATH npm test` (140 grün),
`npm run build` grün, `npm run test:browser` grün (drei Dateien inkl. der
neuen), `npm run test:visual` grün (28 Cases). Ein Lauf von stories.test.mjs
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
7 Stories: Playground, StartHeader, LeerZustand, ListenKopf, RunningHeader,
BudgetHeader, PlanningHeader) ausschließlich aus generierten Fixtures, plus
jsdom-Gegenprobe `sprint-start.test.js`. ID-Disziplin: Der Leer-Zustand trägt
`id="empty-title"`, die Lauf-/Budget-Header `id="sprint-live-status"` — für
sie gibt es bewusst keine Matrix-/LightDark-Story (doppelte IDs, Präzedenz
mobile Navigation). Auch die ID-freien Header haben keine LightDark-Story:
Die Live-Pille (`.live-status.neutral`) hat im Light-Theme einen
dokumentierten offenen Kontrastpunkt (4,16:1, siehe „Produktive
Browser-Prüfung“); das Story-Gate kennt keine Allowlist, eine LightDark-Story
würde diesen seit langem bekannten Befund als neuen melden. Die Korrektur
bedarf eines Design-Reviews und wird nicht still mitgeändert.

**Legacy-Detailansicht (Befund):** Die Nicht-Pilot-Detailansicht ist
produktiv weiter erreichbar und damit relevant: (1) auf der Startseite `/`,
wenn ein Sprint-Detail gezeigt wird (`direct = r.URL.Path != "/"` in
sprintDetail → Pilot=false), und (2) auf `/sprint/<name>` bei einem
geschlossenen Sprint (weder offen noch laufend noch Kostenlimit). Sie bleibt
bewusst ohne Stories — Bestands-Markup, gepinnt durch die Legacy-Tests
(`TestSprintTaskFixturesErscheinenInProduktion`-Legacy-Zweig,
`TestPilotBleibtBeiNieGestartetemSprintAus`).

**Gate-Nachpflege:** `storybook/src/browser/stories.test.mjs` um den Titel
„Components / Sprint-Start“ und 7 Story-IDs erweitert (sortiert eingefügt),
Check-Zahl von 188 auf 202 (101 Stories × Desktop/Mobil) angehoben, Kommentar
nachgezogen.

**Verifikation (alle grün, sequenziell):** `go build ./...`;
`go test -count=1 ./internal/ui/ ./internal/registry/`; in `storybook`:
`env -u LD_LIBRARY_PATH npm test` (150/150), `npm run build`,
`npm run test:browser` (3/3, 202 Checks, 0 Befunde), `npm run test:visual`
(28/28, keine Baseline gekippt). Katalogstand nachgezählt und gesetzt:
**132 Stories / 120 Fixtures** (`grep -c "^export const"
storybook/src/*.stories.js` = 132, `ls storybook/src/generated/*.html | wc -l`
= 120).

**Offen (ehrlich benannt):** für die neuen Header-Stories gibt es wie für alle
neuen Stories keine visuelle Baseline (`npm run test:visual` ist kein
CI-Gate und kennt nur die 28 Cases); der Light-Theme-Kontrast der Live-Pille
(`.live-status.neutral`, 4,16:1) bleibt ein offener Design-Punkt, der ein
Design-Review erwartet; die Legacy-Detailansicht hat weiter keine Stories
(bewusst, siehe Befund oben).

### Paket E: Kontrastfixes, #out-Vermessung und LightDark-Nachzug (2027-01-02, auf main portiert)

Herkunft: Paket E der Seiten-Migration (Branch `feature/standalone-app`,
Commit `445bcaf`). Nach Nutzerentscheidung vom 2027-01-02 wurde nur dieses
Paket auf main portiert; die weiteren offenen Commits (D1+D2 `ae90d8d`,
D3 `92d79fa`) entfielen zugunsten der Morgen-Implementierung auf main
(Abschnitte „Empty-/Error-Fixtures“, „Gemeinsames KB-Takeover-Skript“,
„Takeover-Bedienelemente als Partial und Fixtures“) — deren Partial- und
Fixture-Namen (`ctxEmpty`/`ctxError`, `kb-leer`/`error-kontext`) sind
damit führend, die D1/D2-Namen (`kontextstates.html`, `kb-empty`,
`state-error`) existieren auf main nicht.

1. **#out-Vermessung 901–1200px (offener Punkt aus dem App-Shell-Slice):**
   Mit dem produktiven Browser-Tooling (`TestDemoServe` + WebDriver) bei
   640/641/900/901/1000/1100/1200/1201/1440px auf `/sprint/s1`, `/board`,
   `/probleme` und `/` (Legacy) gemessen: **pixelgenaue Rasterausrichtung
   (Differenz 0,00px) an allen Breiten**, auch bei 15px Scrollbar
   (`position: fixed` referenziert die Layout-Viewpoint-Kante wie das
   body-Grid). Beispiele: 901px → Grid `72|514|300`, #out left=72/right=586;
   1200px → `72|813|300`, left=72/right=885; 1201px → `80|766|340`,
   left=80/right=846; Legacy `/` 901px → `48|597|256`, left=48/right=645.
   **Kein Fix nötig** — der Punkt ist vermessen und geschlossen.

2. **Sieben wcag2aa-Kontrastpunkte behoben** (Nutzer-Approval 2027-01-02
   „alle sieben nach dem gleichen Muster“: Text über
   `var(--color-text-default)`, die Semantik trägt Fläche/Punkt/Kante):

   | Regel | Vorher (Light) | Nachher | Semantik trägt |
   |---|---|---|---|
   | `.live-status.neutral` | 4,16:1 | 13,28:1 | Sunken-Fläche |
   | `.live-status.success` | 3,12:1 | 14,35:1 | Fläche + Punkt (`::before`-Override) |
   | `.live-status.danger` | 4,41:1 | 13,83:1 | Fläche + Punkt (`::before`-Override) |
   | `.budget-alert` | 4,41:1 | 13,83:1 | Fläche + linke Kante (`.budget-alert-bar`-Override) |
   | `.abschnitt.fehlt h3 .wer` | 3,19:1 / 3,05:1 | 15,13:1 / 14,50:1 | Gestrichelte Textarea-Kante + Schriftgewicht |
   | `.liste .leer` | 2,41:1 | 14,50:1 | Schriftgröße |
   | Legacy `#777` (`.projekt`, `.hint`, `.sprint-aufgabe .state/.runs/.cost`) | 4,47:1 | 15,13:1 | neue Regeln am Ende der Shell-Basis |

   Die Legacy-#777-Regeln liegen **innerhalb** der `storybook-shell`-Marker
   (Review-Fix während der Portierung: außen liegend wären sie unscoped in
   den Komponenten-Katalog gesickert — die Fehlerklasse aus „Visual-Gate und
   Shell-Leak“); `main.test.js` prüft das jetzt zusätzlich ab. Gepinnte
   CSS-Strings unverändert, kein Hex in den neuen Regeln, keine literalen
   Klammern in Kommentaren.

3. **Ausnahmeliste geleert:** `offeneDesignPunkte` in
   `storybook/src/browser/produktions-seiten.test.mjs` ist leer; die 102
   Produktions-Checks laufen mit `axe=[]`/`offen=[]`, fail-closed bleibt
   (neue Verstöße lassen den Test fehlschlagen).

4. **LightDark-Nachzug:** Neue Story `HeaderLightDark` in
   `sprint-start.stories.js` über die drei ID-freien Sprint-Start-Fixtures
   (`sprint-start-header`, `sprint-liste-header`, `sprint-planning-header`);
   ID-tragende Hüllen (`empty-title`, `sprint-live-status`) bleiben bewusst
   außen vor. Damit ist der Blocker aus „Nächste Iteration“ #5 aufgehoben.
   Story-Gate in `stories.test.mjs` entsprechend nachgeführt.

5. **Verifikation auf diesem Portierungs-Stand:** `go build ./...`,
   `go test ./...` und `go test -tags sqlite ./...` (je 32 Pakete ok),
   `npm test` 164/164, `npm run build`, `npm run test:visual` 28/28 ohne
   Baseline-Diff, `npm run test:browser` (Details im PR). Katalogstand
   danach: **133 Stories / 129 Fixtures** (Build-Index nachgezählt).

## Nächste Iteration

1. **Entschiedene Designfragen (Designreview 2027-01-02, erledigt):** Das
   Kostenformat der Sprintzeile (Planung `%.4f`/„Kosten unbekannt“ gegen
   Lauf/Budget `%.2f`/„—“) ist als Modusvariante bestätigt und bleibt
   unverändert; der Summary-Footer `Cache-Präfix zusammenhängend` bleibt auf
   Desktop und Mobil überall und ist in Penpot Desktop seit Revision 317
   nachgezogen; `wartet auf Mensch` hat seit Revision 317 eine eigene
   Penpot-Variante `WartetAufMensch` in der Status-Variant-Gruppe. Details
   und Fresh-Read-Nachweise: Abschnitt „Review-Entscheidungen 2027-01-02“.
2. **Designreserve (entschieden 2027-01-02, kein offener Punkt mehr):** Button
   Loading/Danger sowie Feld Error/Disabled bleiben als Designreserve in
   Penpot und Storybook sichtbar (design-first/kataloggeprüft ohne
   Produktivfall zum Auditdatum 2027-01-02) und werden nicht als produktiv
   implementiert markiert. Bei konkretem künftigem Produktbedarf kann eine
   Reserve wieder Implementierungsaufgabe werden. Details und Audit-Nachweis:
   Abschnitt „Designreserve 2027-01-02“.
3. **SSR-Cold-Start (entschieden 2027-01-02, kein offener Punkt mehr):** Das
   Browser-eigene Ladeverhalten beim kalten SSR-Start wird bewusst
   akzeptiert; es gibt keinen eigenen Cold-Start-Indikator. Details und
   Begründung: Abschnitt „SSR-Cold-Start 2027-01-02“.
4. **Übergangsrenderer zurückbauen (teilweise erledigt):** `empty()` und die
   Fehlerhülle sind seit der Empty-/Error-Migration auf generierte Fixtures
   aus den Partialen `ctxEmpty`/`ctxError` umgestellt;
   `bindKbInteractive` ist seit der Skript-Migration **erledigt** — die
   Interaktion steht genau einmal im gemeinsamen Modul
   `internal/ui/static/kb-interactive.mjs` (Produktion liefert aus,
   Storybook importiert dieselbe Datei). Der Takeover-Bedienblock ist seit
   der Controls-Migration **ebenfalls erledigt**: `ctxTakeoverControls`
   mit typisierten Daten, generierte Controls-Fixtures, `kbInteractive()`
   und die Interaktions-Testhüllen ohne zweite Markup-Wahrheit. Seit der
   Partial-Migration der Prototyp-Hüllen und dem Kontext-Shell-Slice sind
   auch die Header-/Controls-/Tabs-Hüllen und der statische Prototyp-Button
   **erledigt**: Sie kommen aus den Partialen in
   `internal/ui/kontextshell.html` (einzige Definitionsdatei) und den acht
   `kontext-shell-*`-Fixtures — `desktopPrototype()` nutzt
   `kontext-shell-header-desktop`/`kontext-shell-tabs-desktop`, die alten
   `kontext-controls`/`kontext-tabs`-Fixtures bleiben für die
   Main-Paritätstests bestehen (Abschnitt „Prototyp-Hüllen 2027-01-02“). Die
   reinen Storybook-Device-Hüllen sind seit dem Device-Hüllen-Cleanup
   **ebenfalls erledigt**: Sie heißen jetzt `story-device`,
   `story-mobile-content`, `story-mobile-title-row` und sind als
   storybook-seitige Kataloginfrastruktur ohne produktive Gegenstelle
   eindeutig gekennzeichnet — keine offene Drift mehr. Die
   Pilot-/Design-System-Mobile-Sprint-Handler sind seit dem
   Sprint-Aktionen-Cleanup **ebenfalls erledigt** (Abschnitt „Gemeinsame
   Sprint-Aktionen“): `data-sprint-action` statt inline `onclick`, gebunden
   über das gemeinsame Modul `internal/ui/static/sprint-actions.mjs`;
   Legacy-`onclick` bleibt nur im Legacy-Zweig. Offen bleiben nur die
   übrigen `onclick`-/`data-action`-Formen als bewusste dokumentierte
   Grenze: die 26 Handler in `aufgaben.html`/`board.html`/`detail.html`,
   die 5 Legacy-Inline-Handler im Nicht-Pilot-Zweig von `sprints.html` und
   die onsubmit-Formularhandler.
5. **Live-Pillen-Kontrast (erledigt mit Paket E, 2027-01-02):** Die sieben
   Kontrastpunkte inkl. `.live-status.neutral` (vorher 4,16:1) sind nach dem
   vom Nutzer approvedten Muster behoben (Text über
   `var(--color-text-default)`, Semantik über Fläche/Punkt/Kante; Details und
   Vorher/Nachher-Verhältnisse: Abschnitt „Paket E“). Der LightDark-Blocker
   der Sprint-Header ist damit aufgehoben — die Story `HeaderLightDark`
   existiert seit Paket E. Offen bleiben die weiteren Gate-Erweiterungen
   (Light-Theme für ID-tragende Hüllen, weitere Viewports) als eigene
   Backlog-Aufgaben.
6. **Penpot-Nachpflege:** Nach weiteren externen Designänderungen die neue
   Revision und die Token-JSON aktualisieren; Repository-Builds verändern
   weiterhin keine Penpot-Themes oder Komponenten.
