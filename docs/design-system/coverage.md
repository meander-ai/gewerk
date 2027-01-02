# Design-System-Coverage

- Stand: 2027-01-02
- Designquelle: Penpot-Datei **Startseite Pilot**, live gelesen und synchronisiert; Revision 317 (Token-Sets unverändert seit 307; dazwischen lag ein nicht attribuierbarer externer Zwischenstand 308, siehe „Review-Entscheidungen 2027-01-02“)
- Codequelle: `main` (`4afd7fa`, Merge PR #29) plus offener Stack PR #30
  (Head `4c51721`, Branch `vibe/cleanup-storybook-shells`, Base `main`,
  noch nicht in `main` gemergt) plus dieser PR (Branch
  `vibe/cleanup-pilot-sprint-actions`, Stack auf PR #30); konsolidierter
  Design-Stack bis einschließlich PR #30 Head `4c51721`
- Katalogstand: 75 Stories (7 Foundations, 33 Button/Feld/Status/Sprintzeile, 35 Kontext/Mobil/Workflow)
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
`ctxTakeoverControlsDaten` für Modus und Takeover-Vorschau). Seit der
Partial-Migration der Prototyp-Hüllen kommen `ctxControls` (GET-Formular mit
Rollen-/Format-/Sichtwechsel) und `ctxTabs` (Aufgabenbereiche-Navigation) mit
`ctxControlsDaten`/`ctxTabsDaten` hinzu (Abschnitt „Prototyp-Hüllen
2027-01-02“). Seit der
Sprintzeilen-Parität kommt die Sprintzeile aus dem Partial `sprintTask` in
`internal/ui/sprints.html` hinzu (fachlicher Kanon `registry.SprintTaskView`,
expliziter `Mode=planning|running`). Der Generator `cmd/fixtures` parst alle
vier Template-Dateien und erzeugt deterministische Fixtures unter
`storybook/src/generated/` (committed; der Node-Container braucht kein Go).
`TestGenerierteFixturesSindAktuell` meldet veraltete oder verwaiste Dateien;
`TestFixtureMarkupErscheintInProduktion`,
`TestKontextFixturesErscheinenInProduktion`,
`TestSprintTaskFixturesErscheinenInProduktion`,
`TestStateFixturesErscheinenInProduktion` und seit der Controls-Migration
`TestTakeoverControlsFixturesErscheinenInProduktion` prüfen Bytegleichheit von
Fixture-Markup in produktiven Seiten (Board-Anlegen-Knopf, Readonly-Feld und
Statuszeile der Sprint-Planung, Kostenlimit der mobilen Startkarte sowie
Message-Karten, Summary, KB-Karten, Takeover-Initialstate, mobiler Kopf und
Navigation auf den Kontext-/Board-/Sprint-Seiten und die Sprintzeilen auf
Planungs-, Lauf- und Budgetseite sowie KB-Leerzustand `kb-leer` und
Kontext-Fehlerhülle `error-kontext`; die KB-Fehlerhülle `error-kb`
zusätzlich bytegleich auf der produktiven Stand-Mismatch-Seite in
`TestKontextStandMismatchSperrtKBUndTakeover`; die vollständigen
Takeover-Bedienelemente `takeover-controls-create-initial` und
`takeover-controls-append-initial` bytegleich auf den produktiven
Create-/Append-Seiten in
`TestTakeoverControlsFixturesErscheinenInProduktion`, deren
Partial-Einzelquelle zusätzlich in
`TestKontextTakeoverControlsPartialIstEinzigeMarkupQuelle` quelltextseitig
gesichert ist). Seit der Partial-Migration der Prototyp-Hüllen prüfen
`TestKontextControlsTabsFixturesErscheinenInProduktion` (Controls- und
Tabs-Fixtures bytegleich auf der produktiven Desktop-Kontextseite) und
`TestKontextControlsTabsPartialSindEinzigeMarkupQuelle` (Formular und
Navigation genau einmal als Partial definiert und aufgerufen) die neuen
Partials `ctxControls`/`ctxTabs`.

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
| Legacy-App-Shell, Desktop-Leiste, Probleme-Aside, Tabellen und Tags | `internal/ui/chrome.html` | nur Go |
| Sprint-Desktop: Leer, Header/Live, Planung, Werte, Lauf, Metriken, Budget | `internal/ui/sprints.html`, `app.css:212-838` | Penpot-Screens vorhanden; die Aufgabenzeilen haben seit der Sprintzeilen-Parität Stories und Partial-Parität (#17–21a), Hüllen/Metriken weiterhin ohne Stories |
| Mobile Sprint-Startkarte und Formulare | `internal/ui/sprints.html:49-110`, `mobile.css` | Penpot vorhanden, Stories und Parität fehlen |
| Sprint-Liste und Anlegeformular | `internal/ui/sprints.html:1-42` | nur Go |
| Mobile Board und Legacy-Board einschließlich Recovery | `internal/ui/board.html`, `mobile.css:472-659` | teilweise Penpot, Stories und Parität fehlen |
| Kontext-Shell, Controls, Tabs, Markdown und Explain | `internal/ui/kontext.html` | Komponentenmarkup aus geteilten Partialen; Controls und Tabs der Prototyp-Stories seit der Partial-Migration aus den Fixtures der Partials `ctxControls`/`ctxTabs`, Titelzeile und Device-Rahmen bleiben dokumentierte Übergangsrenderer |
| Weitere Kontext-Zustände (Keine Rolle definiert, Kontext nicht verfügbar) | `internal/ui/kontext.html` | eigene States fehlen; KB-Leerzustand und beide Fehlerhüllen haben seit der Empty-/Error-Migration Partials und Fixtures (Matrix #36/#37) |
| ADR-Liste, Detail, Editor, Graph und Historie | `internal/ui/adrs.html` | nur Go |
| Einstellungen und Workflow-Detail | `internal/ui/einstellungen.html`, `detail.html` | nur Go |
| Probleme: Sidebar, Tabelle, Empty und Error | `internal/ui/probleme.html`, `chrome.html` | nur Go |
| Aufgaben-Detail außerhalb des Kontexts | `internal/ui/aufgaben.html` | nur Go |
| Verlauf, Läufe, Filter und Transkript | `internal/ui/verlauf.html`, `laeufe.html` | nur Go |

Diese Bestandsbereiche werden nicht stillschweigend als „Design System“
umetikettiert. Sie werden entweder bewusst in den Penpot-Piloten aufgenommen
oder als Legacy mit eigenem Migrationsplan geführt.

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
   `aria-current="page"` am aktiven Link. Controls und Tabs der
   Prototyp-Stories kommen seit der Partial-Migration aus den geteilten
   Partialen `ctxControls`/`ctxTabs` (Abschnitt „Prototyp-Hüllen
   2027-01-02“); Titelzeile und Device-Rahmen bleiben dokumentierte
   Übergangsrenderer.
5. **Button, Feld und Status (größtenteils erledigt):** Die Übergangsrenderer
   in `storybook/src/components.js` sind durch generierte Fixtures aus den
   geteilten Go-Partials ersetzt (siehe Abschnitt „Generierte Fixtures“).
   Die Pilot- und Design-System-Mobile-Sprint-Knöpfe sind seit dem
   Sprint-Aktionen-Cleanup konsolidiert: `data-sprint-action` statt inline
   `onclick`, gebunden über das gemeinsame Modul
   `internal/ui/static/sprint-actions.mjs` (Abschnitt „Gemeinsame
   Sprint-Aktionen“). Offen bleiben produktive Knöpfe mit
   `onclick`/`data-action` und Link-Formen außerhalb der Partial-Parität in
   den bewusst out-of-scope Bereichen (Aufgaben/Board/Detail und
   Nicht-Pilot-Legacy, siehe dort). Die States #4/#6/#9/#10 sind dabei kein
   Drift und keine unentschiedene offene Frage mehr, sondern seit der
   User-Entscheidung vom 2027-01-02 entschiedene **Designreserve** (siehe
   Abschnitt „Designreserve 2027-01-02“).
6. **Verbleibende Übergangsrenderer (ehrlich benannt, differenziert):** `empty()` und
   `errorState()` in `storybook/src/context.js` sind seit der
   Empty-/Error-Migration entfernt — KB-Leerzustand und beide Fehlerhüllen
   rendern aus den Partialen `ctxEmpty`/`ctxError` beziehungsweise ihren
   generierten Fixtures. `bindKbInteractive` ist seit der Skript-Migration
   keine doppelte Storybook-Logik mehr, sondern steht genau einmal im
   gemeinsamen Modul `internal/ui/static/kb-interactive.mjs` (verhaltenstestet
   gegen Fixtures in `kb-interaktion.test.js` und im echten Browser gegen den
   Storybook-Build). Verbleiben die Prototyp-Hüllen
   `desktopPrototype()`/`mobilePrototype()`: Deren **Controls und Tabs**
   bilden seit der Partial-Migration die produktiven Gegenstellen (GET-
   Formular und Tab-Navigation in `kontext.html`) über die geteilten
   Partials `ctxControls`/`ctxTabs` und deren Fixtures nach (Abschnitt
   „Prototyp-Hüllen 2027-01-02“), der statische Prototyp-Button kommt aus
   dem Controls-Fixture des Partials `ctxTakeoverControls`. Dokumentiert
   außerhalb der Partial-Parität bleiben die übrigen
   `onclick`-/`data-action`-Markup-Formen: die 26 Handler in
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
allein der Abschnitt „Vereinfachung der visuellen Regression“ weiter unten.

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
   Partial-Migration der Prototyp-Hüllen sind auch die Controls-/Tabs-Hüllen
   und der statische Prototyp-Button **erledigt** (Abschnitt „Prototyp-Hüllen
   2027-01-02“). Die reinen Storybook-Device-Hüllen sind seit dem
   Device-Hüllen-Cleanup **ebenfalls erledigt**: Sie heißen jetzt
   `story-device`, `story-mobile-content`, `story-mobile-title-row` und
   sind als storybook-seitige Kataloginfrastruktur ohne produktive
   Gegenstelle eindeutig gekennzeichnet — keine offene Drift mehr. Die
   Pilot-/Design-System-Mobile-Sprint-Handler sind seit dem
   Sprint-Aktionen-Cleanup **ebenfalls erledigt** (Abschnitt „Gemeinsame
   Sprint-Aktionen“): `data-sprint-action` statt inline `onclick`, gebunden
   über das gemeinsame Modul `internal/ui/static/sprint-actions.mjs`.
   Offen bleiben nur die übrigen `onclick`-/`data-action`-Formen als
   bewusste dokumentierte Grenze: die 26 Handler in
   `aufgaben.html`/`board.html`/`detail.html`, die 5 Legacy-Inline-Handler
   im Nicht-Pilot-Zweig von `sprints.html` und die
   onsubmit-Formularhandler.
5. **Penpot-Nachpflege:** Nach weiteren externen Designänderungen die neue
   Revision und die Token-JSON aktualisieren; Repository-Builds verändern
   weiterhin keine Penpot-Themes oder Komponenten.
