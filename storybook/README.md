# Storybook Design-Workbench

Dieser Bereich ist **ausschließlich Entwicklungswerkzeug**. Er ist kein zweites
Produktions-Frontend und wird nicht in das Go-Binary eingebettet. Die
ausgelieferte Anwendung bleibt Go-only mit den vorhandenen eingebetteten
Templates und Statics.

## Verbindlicher UI-Ablauf

Verbindlich sind [ADR 0034](../docs/adr/0034-design-system-workflow.md),
[ADR 0037](../docs/adr/0037-lokale-design-werkbank.md) und die
[Design-System-Coverage](../docs/design-system/coverage.md). Start und
Cloud-Migration der lokalen Werkbank stehen in
[`penpot/README.md`](../penpot/README.md):

1. **Penpot:** Board, Komponenten, Varianten, Interaktionen und Tokens gestalten.
2. **Coverage:** Baustein, States, produktive Gegenstellen und offene Drift in
   der Matrix festhalten.
3. **Storybook:** fachliche und visuelle States sowie Light/Dark und
   mobil/Desktop abbilden, soweit zutreffend; Verwendung und Grenzen
   dokumentieren.
4. **Go-UI:** Templates, CSS und Registry-Anbindung mit Tests umsetzen.
5. **Gegenprobe:** Markup-, Token-, Interaktions-, Responsive- und
   Browser-Checks ausführen und erst danach den Paritätsstatus in der Matrix
   ändern.

Die Stories verwenden Vanilla HTML/JavaScript statt React. `preview.js` lädt
die vorhandenen Styles aus `internal/ui/static`; es gibt keine zweite
produktive CSS-Wahrheit.

## Generierte Fixtures statt JavaScript-Renderer

Button, Feld und Status sind seit dem Fixture-Generator keine
Übergangsrenderer mehr: Das Markup steht genau einmal in den geteilten
Partials `dsButton`, `dsField` und `dsStatus` in
`internal/ui/components.html`. Seit den Kontext-/Mobile-Drift-Korrekturen
gilt dasselbe für die Chrome- und Kontext-Partials: `mobileKopf` und
`mobileNavigation` in `internal/ui/chrome.html` sowie `ctxMessage`,
`ctxTakeover`, `ctxTakeoverControls`, `ctxErrorActions`, `ctxSummary`,
`ctxKBSuggestion`, `ctxKBAlready`, `ctxLoading`, `ctxEmpty` und `ctxError` in
`internal/ui/kontext.html` (die beiden letzteren mit typisierten Daten aus
`kontext.go`; `ctxTakeoverControls` mit `ctxTakeoverControlsDaten` für Modus
und Takeover-Vorschau — der vollständige Takeover-Bedienblock mit Button,
Panel, Zurück-Knopf, Modus-Hinweis und Fußzeile) sowie `ctxShellHeader`,
`ctxControls` (GET-Formular mit Rollen-/Format-/Sichtwechsel) und `ctxTabs`
(Aufgabenbereiche-Navigation) in `internal/ui/kontextshell.html` — der
einzigen Definitionsdatei für diese drei Partials — mit den produktiven
Datenbuildern `CtxControlsDaten()`/`CtxTabsDaten()` und
`.DesktopURL`/`.KontextURL` aus `kontext.go`; `kontext.html` ruft
`ctxShellHeader` und `ctxTabs .CtxTabsDaten` auf. Seit der
Sprintzeilen-Parität kommt die Sprintzeile aus dem Partial `sprintTask` in
`internal/ui/sprints.html` hinzu (fachlicher Kanon `registry.SprintTaskView`,
expliziter `Mode=planning|running`). Dieselben Partials rendern

- die **Produktion** (jede Seite über `page()` in `internal/ui/pages.go`;
  `sprints.html`, `board.html`, `chrome.html` und `kontext.html` rufen die
  Partials auf, die Shell-Partials stehen in `kontextshell.html`) und
- der **Generator** `cmd/fixtures`, der die elf Template-Dateien aus
  `fixtureTemplates()` (`internal/ui/fixtures.go`: `components.html`,
  `chrome.html`, `kontext.html`, `kontextshell.html`, `sprints.html`,
  `boardtask.html`, `boardrecovery.html`, `mobilecards.html`,
  `sprintcards.html`, `sprintheader.html`, `mobileboard.html`) parst und sie
  mit deterministischen Daten zu `storybook/src/generated/` rendert (je
  Fixture eine HTML-Datei plus `fixtures.json`).

Die generierten Dateien sind committed, damit der Node-Container ohne Go
baut. `src/fixtures.js` liest sie; die Controls der Stories wählen Fixtures
aus, statt Markup in JavaScript zusammenzubauen. `components.js` (die
Übergangsrenderer) ist entfernt; die Kontext-Stories rendern ebenfalls
Fixtures statt eigener Komponenten-Templates.

Die Go-Tests sichern die Verbindung: `TestGenerierteFixturesSindAktuell`
meldet veraltete oder verwaiste Dateien unter `storybook/src/generated`,
`TestFixtureMarkupErscheintInProduktion`,
`TestKontextFixturesErscheinenInProduktion`,
`TestKontextShellFixturesErscheinenInProduktion` (acht `kontext-shell-*`-Fixtures),
`TestKontextControlsTabsFixturesErscheinenInProduktion` (Main-Parität
`kontext-controls`/`kontext-tabs`),
`TestSprintTaskFixturesErscheinenInProduktion`,
`TestStateFixturesErscheinenInProduktion` und
`TestTakeoverControlsFixturesErscheinenInProduktion` prüfen, dass Fixture-Markup
bei gleichen Daten bytegleich in produktiven Seiten erscheint (Anlegen-Knopf
des Boards, Readonly-Feld und Statuszeile der Sprint-Planung, Kostenlimit der
mobilen Startkarte sowie Message-Karten, Summary, KB-Karten, Takeover-
Initialstate, mobiler Kopf und Navigation auf den Kontext-/Board-/Sprint-
Seiten, die Kontext-Shell mit den acht `kontext-shell-*`-Fixtures auf den
Messages-/Explain-/Desktop-Seiten, die Sprintzeilen auf Planungs-, Lauf- und
Budgetseite sowie KB-Leerzustand `kb-leer` und Kontext-Fehlerhülle `error-kontext`; die
KB-Fehlerhülle `error-kb` zusätzlich bytegleich auf der produktiven
Stand-Mismatch-Seite in `TestKontextStandMismatchSperrtKBUndTakeover`; die
vollständigen Takeover-Bedienelemente `takeover-controls-create-initial`/
`takeover-controls-append-initial` bytegleich auf den produktiven
Create-/Append-Seiten). Die
Parität gilt dabei nur für die tatsächlich renderierten Varianten; Browser-,
Responsive- und A11y-Grenzen bleiben in der Coverage-Matrix sichtbar.

Nach Änderungen an einem der elf Template-Dateien (`internal/ui/components.html`,
`chrome.html`, `kontext.html`, `kontextshell.html`, `sprints.html`,
`boardtask.html`, `boardrecovery.html`, `mobilecards.html`, `sprintcards.html`,
`sprintheader.html`, `mobileboard.html`), den Fixture-Daten in
`internal/ui/fixtures.go` oder den produktiven Aufrufstellen neu erzeugen und
committen:

```sh
go run ./cmd/fixtures   # im Repo-Root; Ziel: storybook/src/generated
```

## Katalogstand: Foundations und Basiskomponenten

Der Katalog umfasst aktuell **132 Stories** bei **129 generierten Fixtures**
(Storybook-Index nach Build bzw. `go run ./cmd/fixtures`; historische Stände
sind in den datierten Abschnitten als solche gekennzeichnet): 30
Foundations/Button/Feld/Status, 10 Sprintzeilen, 44 Kontext/Mobil/Workflow
(davon 9 Kontext-Shell und 1 Workflow-Smoke-Test), 8 Sprint-Liste,
7 Sprint-Start, 7 Board, 7 Mobile Startkarte, 7 Sprint-Detail und
12 Mobil Board.

- **7 Foundations:** Farben in Light/Dark, Font-Familien, -Größen und -Gewichte,
  Spacing sowie Radien und Rahmenbreiten. Alle Werte werden zur Laufzeit mit
  `getComputedStyle` aus den produktiven CSS-Variablen gelesen.
- **8 Button-Stories:** Spielwiese mit Controls, Primary, Secondary, Danger,
  Focus, Disabled, Loading und Light/Dark. Loading und Danger sind seit der
  User-Entscheidung 2027-01-02 ausdrücklich **Designreserve** (design-first/
  kataloggeprüft ohne Produktivfall zum Auditdatum; das Danger-Fixture-Label
  „Sprint schließen“ ist ein Katalogbeispiel, kein belegter Produktivfall —
  produktive Close-Aktionen nutzen `.running-close`/`.button.secondary`).
  Alle rendern generierte Fixtures aus dem Partial `dsButton`.
- **7 Feld-Stories:** Spielwiese, Default, Focus, Error, Disabled, Readonly und
  Light/Dark. Error und Disabled sind seit 2027-01-02 **Designreserve** (kein
  produktiver Anwendungsfall zum Auditdatum); Readonly ist der reale
  produktive Sonderfall. Readonly und Disabled werden nicht vermischt. Alle
  rendern generierte Fixtures aus dem Partial `dsField`; Playground- und
  Matrix-Fixtures tragen eigene HTML-IDs für die Docs-Seite.
- **8 Status-Stories:** Spielwiese, sechs fachliche States und Light/Dark
  (die Matrix zeigt sieben inklusive `wartet auf Mensch`). Alle rendern
  generierte Fixtures aus dem Partial `dsStatus` mit produktivem Statustext.
- **10 Sprintzeilen-Stories** (Titel `Components / Sprintzeile`, Details im
  nächsten Abschnitt).
- **43 Kontext-/Mobil-Stories** (34 Message/KB/States/Takeover/Prototypen/
  Mobil plus 9 Kontext-Shell; siehe nächster Abschnitt) plus ein
  Container-Smoke-Test (`Design Workflow`).

Die **48 Seiten-Migrations-Stories** (Slices 2027-01-02) verteilen sich auf
`sprint-liste.stories.js` (8), `sprint-start.stories.js` (7), `board.stories.js`
(7), `mobil-startkarte.stories.js` (7), `sprint-detail.stories.js` (7) und
`mobil-board.stories.js` (12); die 9 Kontext-Shell-Stories stehen in
`kontext-shell.stories.js`. Details in der
[Coverage](../docs/design-system/coverage.md).

`@storybook/addon-docs` liefert die Doku-Seiten, `@storybook/addon-a11y` prüft
die Stories mit axe-core; Controls ist in Storybook 11 Core. Telemetrie ist in
der Storybook-Konfiguration deaktiviert. Die versionierte
`docs/design-tokens/gewerk.tokens.json` enthält beide Penpot-Sets mit je 49
Tokens und nennt mit `source.instance`/`source.revision` eindeutig die
Designquelle (derzeit Penpot Cloud, Token-Exportrevision 307 — die
Penpot-Datei selbst steht auf Designrevision 317, siehe Coverage-Kopfzeile);
`tokens.test.js` vergleicht sie mit CSS und Katalog.

## Bestand: Message-/KB-Kontext

Die Penpot-Datei **Startseite Pilot**, Seite **03 Kontext**, enthält 15 neue
Hauptkomponenten sowie Desktop-, Mobile- und Takeover-Prototypen mit fünf
Navigationsinteraktionen und zwei Flows. Die Storybook-Seite bildet diesen Stand
mit **44 ProduktStories** (34 Kontext/Mobil plus 10 Sprintzeilen) plus dem
Container-Smoke-Test ab — **historischer Stand** nach den Kontext-/Mobile-
Drift-Korrekturen, der Sprintzeilen-Parität und dem A11y-Nachzug (aktueller
Katalogstand siehe oben):

- **Mobil / Kopf** (3): MobileKopfKontext, MobileKopfBoard, Light/Dark — aus dem
  Partial `mobileKopf` (produktive Marke als Startlink, Menü ADR/Einrichten).
- **Mobil / Navigation** (3): NavigationSprintAktiv, NavigationBoardAktiv,
  NavigationAufgabenAktivKontext — aus dem Partial `mobileNavigation`; genau
  ein aktiver Link mit `aria-current="page"`, im Kontext „Aufgaben“ aktiv.
  Bewusst keine Light/Dark-Matrix (statische ID `mobile-probleme-zahl`).
- **Message** (6): SystemStable, UserFluechtig, RolleAuftrag, MobileVarianten,
  MobileKompakt, Light/Dark — Fixtures aus `ctxMessage`; Basis immer
  `ctx-mobile`, compact ergänzt beide Compact-Klassen, Mobil nur über den
  Scope `data-mobile`.
- **KB** (5): VorschlagInitial, SelectedBeispiel (ausdrücklicher
  Nach-Interaktionsstate), AlreadyInContext, InteraktionCreate (genau ein
  Modus, produktiver Leerstart; Bindung aus dem gemeinsamen Modul
  `internal/ui/static/kb-interactive.mjs`; der vollständige Bedienblock aus
  dem Controls-Fixture `takeover-controls-create-initial` des Partials
  `ctxTakeoverControls` — inklusive der produktiven Fußzeile „Nur lesen …“,
  die die Story vorher nicht zeigte), Light/Dark — Fixtures aus
  `ctxKBSuggestion`/`ctxKBAlready`; `data-yaml` ist der kanonische
  Übernahmeswert.
- **States** (6): Loading (Reload-/Navigationsindikator aus `ctxLoading`,
  produktiv versteckt), Empty (Fixture `kb-leer` aus dem Partial `ctxEmpty`
  mit den produktiven Texten aus `kontext.go`), Error (Fixture
  `error-kontext` aus dem Partial `ctxError`: produktiver Titel und
  Retry-Link aus `ctxErrorActions`, deterministische Beispiel-Meldung),
  Summary und SummaryMobile (gleiches Fixture, nur Scope `data-mobile`
  verschieden), Light/Dark.
- **Takeover** (7): CreateInitial/AppendInitial (produktiv leer),
  CreateBeispiel/AppendBeispiel (ausdrückliche Beispielstates mit den
  Registry-Suggestions), TakeoverModeMatrix (einziger Modusvergleich),
  CreateLightDark/AppendLightDark (je genau ein Modus) — Fixtures aus
  `ctxTakeover`.
- **Prototypen** (4): Desktop, DesktopLight, Mobile, MobileLight — Hüllen, die
  generierte Fixtures kombinieren; Header, Controls und Tabs der Desktop-Hülle
  kommen aus den Shell-Fixtures der Partials in `internal/ui/kontextshell.html`
  (`desktopPrototype()` nutzt `kontext-shell-header-desktop` inkl. Controls-
  Formular über den Roles-Guard und `kontext-shell-tabs-desktop`), der
  Takeover-Bedienblock aus dem Controls-Fixture von `ctxTakeoverControls`;
  Titelzeile und Device-Rahmen der Mobil-Hülle bleiben dokumentierte
  Übergangsrenderer. Die KB-Karten starten wie produktiv
  ungecheckt (Initial-Fixtures), Selected bleibt `SelectedBeispiel` vorbehalten.
- **Sprintzeile** (10, Titel `Components / Sprintzeile`): Playground, Bereit,
  Laeuft, Fertig, Wartet, WartetAufMensch (separater produktiver Status),
  ZurueckgestelltPlanung/ZurueckgestelltLauf (Retry je Modus, Entfernen nur
  Planung), ModusMatrix (alle sechs States × beide Modi statt
  Story-Vervielfachung) und LightDark — Fixtures aus `sprintTask`;
  Kostenformat als bewusste Modusvariante und offene Penpot-Frage
  dokumentiert (Coverage #17–21a).

Die Go-UI setzt denselben Stand in `internal/ui/kontext.html` und `kontext.go`
um: Markdown bleibt der Default, `format=messages` ist die explizite Kartenansicht,
und `kb.suggest` wird on demand über dieselbe Registry geladen. Die produktive
KB-Auswahl startet leer und disabled; nur der tatsächliche Create- oder
Append-Modus wird als unverbindliche Vorschau angeboten. Es gibt keine
Apply-Aktion und keinen Frontmatter-Schreibpfad.

Kontext und KB-Vorschläge werden nacheinander lesend geladen. Erkennen sie
unterschiedliche Task-, Rollen- oder Spaltenstände, verwirft die UI KB und
Takeover mit einem Reload-Hinweis. Ein atomarer Snapshot über gleichzeitige
Dokument- oder Config-Änderungen wird nicht behauptet; bei parallelen Änderungen
ist vor der manuellen Übernahme neu zu laden.

`src/context.js` enthält Scope-Helfer und die dokumentierten
Übergangsrenderer/Hüllen; das Komponentenkmarkup kommt aus den generierten
Fixtures. Die KB-Takeover-Interaktion ist **nicht** mehr hier gespiegelt:
`bindKbInteractive` steht genau einmal im gemeinsamen ES-Modul
`internal/ui/static/kb-interactive.mjs` (siehe nächster Abschnitt).
`src/context.css` enthält nur noch Storybook-Matrix, Story-Scopes und die
Rahmen der Prototypen und Mobil-Stories
(`.story-mobile-frame`). Die Komponentenregeln selbst liegen in
`internal/ui/static/app.css` und `mobile.css`; sämtliche Farben, Fonts, Radien
und Abstands-Tokens kommen aus den produktiven CSS-Variablen.

## Gemeinsames Interaktions-Skript: eine Quelle für Produktion und Storybook

Die KB-Takeover-Interaktion liegt genau einmal als browserfähiges ES-Modul
unter `internal/ui/static/kb-interactive.mjs` (`export function
bindKbInteractive(root)`):

- **Produktion (Go-only):** `internal/ui/static.go` bettet das Modul über
  `static/*.mjs` ein und liefert es unter `/static/kb-interactive.mjs` mit
  `text/javascript; charset=utf-8` aus. `internal/ui/kontext.html` enthält
  statt der früheren Inline-IIFE nur noch einen kleinen Modul-Bootstrap
  (`import { bindKbInteractive } from "/static/kb-interactive.mjs"`,
  Root-Lookup, Aufruf). Das separate Loading-Skript bleibt ein
  eigenständiges klassisches Inline-Skript vor dem Bootstrap.
- **Storybook importiert exakt diese Datei** — `src/kb.stories.js` und
  `src/kb-interaktion.test.js` nutzen
  `../../internal/ui/static/kb-interactive.mjs`; die frühere Spiegelung in
  `src/context.js` ist entfernt. Es gibt keine zweite Kopie des Skripts
  unter Storybook, und npm/Vite gelangen nicht in das Go-Binary oder
  produktive Schreibpfade.
- **Paketgrenze:** Die Endung `.mjs` ist bewusst gewählt — die Datei liegt
  außerhalb des `storybook`-Package-Scopes (kein Root-`package.json`), wo
  Node eine `.js`-Datei als CommonJS behandeln würde. `.mjs` ist für Node
  (jsdom-Tests), Vite und Browser gleichermaßen eindeutiges ESM.
- **Vite/Dev-Server:** `viteFinal` in `.storybook/main.js` setzt bereits
  `server.fs.allow = [".."]` (Repo-Root); der Import außerhalb des
  Storybook-Roots funktioniert im Build und im Dev-Server (der Dev-Server
  schreibt ihn auf `/@fs/…` um und liefert das Modul mit HTTP 200/
  `text/javascript` aus — im Host und im Container nachweislich geprüft).
  Nach Änderungen an `.storybook/main.js` den Dev-Container neu starten.

Verhalten und Tests: Die jsdom-Integrationstests in
`kb-interaktion.test.js` laufen unverändert fachlich gegen das gemeinsame
Modul (plus gezielte Fälle für fehlende Bindungsziele);
`loading-interaktion.test.js` prüft die neue Template-Struktur
(Loading-Skript vor dem Modul-Bootstrap) und bildet den Bootstrap mit der
importierten Funktion nach, weil jsdom keine Modul-Skripte ausführt. Der
echte Modul-Ladepfad ist über die Browser-Tests abgedeckt:
`src/browser/kb-interaktion.test.mjs` führt die Interaktion in Chromium
gegen den gebauten Storybook aus, `src/browser/loading.test.mjs` lädt den
Modul-Bootstrap auf einer Fehlerseite mit (Testserver liefert dasselbe
Modul unter `/static/` aus).

Seit dem Sprint-Aktionen-Cleanup (Stack auf PR #30) gilt dasselbe Prinzip
für die Sprint-Knopf-Aktionen: Sie liegen genau einmal als browserfähiges
ES-Modul unter `internal/ui/static/sprint-actions.mjs` (`sprintAktion`,
`bindSprintActions`, `installSprintAktionCompat`).

- **Modulquelle/Import-Richtung Produktion:** `internal/ui/static.go`
  bettet das Modul über `static/*.mjs` ein und liefert es unter
  `/static/sprint-actions.mjs` mit `text/javascript; charset=utf-8` aus;
  der Modul-Bootstrap in `internal/ui/sprints.html` importiert von dort
  (`import { bindSprintActions, installSprintAktionCompat } from
  "/static/sprint-actions.mjs"`) und bindet die `data-sprint-action`-Knöpfe
  der Pilot-/Mobile-Pfade per Event-Delegation am `document`
  (WeakSet-idempotent gegen htmx/SSE-Swaps). `installSprintAktionCompat`
  stellt das globale `aktion` für die unangetasteten Legacy-Inline-
  Handler über dasselbe Modul bereit — keine zweite Aktionslogik.
- **Modulquelle/Import-Richtung Storybook:** `src/sprint-actions.test.js`
  (jsdom) und `src/browser/sprint-actions.test.mjs` (WebDriver)
  importieren exakt `../../internal/ui/static/sprint-actions.mjs`; der
  Browser-Test lädt zusätzlich den produktiven Bootstrap wörtlich aus
  `sprints.html` und lässt den Testserver dasselbe Modul unter `/static/`
  ausliefern. Es gibt keine Storybook-Kopie; `.mjs` hält die
  Node-Paketgrenze, `server.fs.allow = [".."]` den Vite-Outside-Root-Pfad
  (im Container real über `/@fs/…` geprüft).
- **Scope:** Nur die Pilot-/Design-System-Mobile-Handler sind migriert
  (10 von 15 `onclick`-Vorkommen in `sprints.html`); die 5
  Legacy-Inline-Handler, die 26 Handler in `aufgaben.html`/`board.html`/
  `detail.html` und die onsubmit-Formularhandler bleiben bewusst
  unverändert (Details und Scope-Tabelle in der
  [Coverage](../docs/design-system/coverage.md), Abschnitt „Gemeinsame
  Sprint-Aktionen“).

## CSS-Scopes ohne zweite CSS-Wahrheit

`.storybook/main.js` transformiert die vorhandenen CSS-Dateien **nur im
Storybook-Build**:

- `body.pilot` wird zu `.story-scope.pilot`.
- `body[data-mobile]` wird zu `.story-scope[data-mobile]`.
- Die Dark-Mediaquery wird zu `[data-storybook-theme="dark"]`; Light erhält ein
  eigenes Attribut. Die Token-Werte bleiben dabei genau die vorhandenen.
- Die 640-px-Mobile-Regeln werden für den expliziten Story-Container entpackt;
  die 360-px-Regel bleibt eine echte Mediaquery.

So lassen sich Light/Dark und mobile Container unabhängig vom Betriebssystem
prüfen, ohne Tokens oder Komponentenregeln zu kopieren. `main.test.js` prüft
Selektoren, Token-Erhalt und Klammerbilanz gegen die echten produktiven Dateien.
`context.test.js` prüft zusätzlich die Kontrastregeln und dass die dev-seitige
Datei keine zweiten Komponentenregeln mehr enthält. `components.test.js`
prüft die CSS-Token-Bindungen, die Struktur der generierten Fixtures, dass
die produktiven Templates die geteilten Partials aufrufen (und kein Markup
wieder inline pflegen) sowie die Story-Controls gegen die Fixture-Liste.
`foundations.test.js` und `tokens.test.js` sichern Katalognamen, Live-Quellen
sowie die Übereinstimmung der versionierten Token-Sets mit Light/Dark-CSS.

**Wichtig:** Nach Änderungen an `.storybook/main.js` den Dev-Container neu
starten. HMR allein lädt die `viteFinal`-Konfiguration nicht zuverlässig neu:

```sh
make PODMAN_FLAGS="..." stop
make PODMAN_FLAGS="..." run-dev
```

## Gemeinsame lokale Design-Werkbank

Im **Repo-Root** starten, prüfen und stoppen die Targets beide Werkzeuge:

```sh
make design-up
make design-status
make design-down
```

- Penpot 2.19.6: http://127.0.0.1:9001
- Storybook: http://127.0.0.1:6006
- Mailpit nur lokal: http://127.0.0.1:8025

`design-up` erkennt ein bereits erreichbares Storybook und einen vorhandenen
Container anhand seines Status; auch während `npm ci` wird nicht doppelt
gestartet. Ein gestoppter projekteigener Container wird wieder gestartet.
Für einen neuen Container nutzt es denselben `run-dev`-Mount und dasselbe
npm-Volume wie die vorhandenen Storybook-Targets, jedoch im Hintergrund.
`design-down` löscht keine Penpot-Volumes und beendet keinen manuell
gestarteten Storybook-Prozess. Penpot nutzt bei Podman `podman-compose`
direkt, ohne dass ein Docker-Socket laufen muss.

Für diesen Btrfs-Host nutzt die gemeinsame Werkbank den nativen btrfs-Treiber:

```sh
make design-up PODMAN_FLAGS="--storage-driver=btrfs --root ${HOME}/.local/share/gewerk-podman-storage"
make design-down PODMAN_FLAGS="--storage-driver=btrfs --root ${HOME}/.local/share/gewerk-podman-storage"
```

Der Storage liegt bewusst nicht im flüchtigen `/tmp`, damit die Penpot-Volumes
einen Neustart überdauern. Dieselben `PODMAN_FLAGS` bei Start, Stopp und Logs
verwenden. Die Penpot-Images werden mit `--parallel 1` nacheinander geladen.

Der erste Penpot-Start erzeugt `penpot/.env` mit Berechtigung `600` und einem
zufälligen Secret; die Datei ist gitignored und wird nicht überschrieben.
Die Story `Design Workflow/Verbindlicher Ablauf` verlinkt auf Penpot und
nennt die URL für den Rücklink per Penpot-Interaktion **Open URL**. Zwei
Tests in `src/design-workbench.test.js` sichern lokale Ports, Story-Pfad,
Penpot-Link und Rücklink-Ziel ohne iframe-Einbettung.

Die Cloud-Datei **Startseite Pilot** ist noch **nicht** als migriert verbucht:
Bis zum `.penpot`-Import und zur Sichtprüfung bleibt die Cloud-Datei mit
Designrevision 317 führend und die Token-JSON auf Token-Exportrevision 307
Referenz; die lokale Instanz ist vorbereitet, aber nicht führend. Die Schrittfolge und die anschließende Umstellung von
`source.instance`/`source.revision` stehen in
[`penpot/README.md`](../penpot/README.md).

## Container starten

Vorausgesetzt werden Podman oder ein kompatibler Docker-Ersatz und Netzwerkzugriff
für Basis-Image und npm-Pakete.

```sh
make build
make run
# http://127.0.0.1:6006
```

Das Repo-Root ist dabei Buildkontext und Mount, damit Storybook direkt dieselben
Dateien aus `internal/ui/static` wie die Go-UI lädt. Das Dockerfile kopiert für
den eigenständigen Image-Betrieb gezielt die Storybook-Konfiguration, Stories,
npm-Manifeste, produktiven Statics, Go-Templates und die Token-JSON; letztere
beiden werden für die Paritätstests benötigt. `node_modules` liegt in einem
eigenen Volume und wird beim Start mit `npm ci` reproduzierbar befüllt.

`PODMAN_FLAGS` erlaubt host-spezifische Speicheroptionen, ohne sie ins Repo zu
schreiben. Auf dem aktuellen Btrfs-Host ist der Standard-`overlay`-Treiber nicht
verfügbar; der projektbezogene Test verwendet deshalb:

```sh
make PODMAN_FLAGS="--storage-driver=vfs --root /tmp/gewerk-podman-storage" run-dev
```

`run-dev` braucht keinen Image-Build: Es mountet das Repo-Root in das offizielle
Node-Image und führt dort `npm ci && npm run dev` aus. Das Basis-Image ist in
`Makefile` (`BASE_IMAGE`) und `Dockerfile` (`FROM`) auf
**`node:22.24.0-bookworm-slim`** gepinnt — `jsdom@31.3.0` verlangt Node
`^22.22.2 || ^24.15.0 || >=26.0.0`, ein floating `node:22`-Tag wäre dazu zu
breit. Der Fallback umgeht damit
sowohl den nicht verfügbaren Overlay-Treiber als auch Buildahs Kontext-Mount.
`--network=host` umgeht das auf diesem Host fehlende `/dev/net/tun`; Storybook
bindet ausdrücklich nur an `127.0.0.1:6006`.

`make stop` beendet den Dev-Container. `make clean` entfernt außerdem das
npm-Volume; das ist nur für einen bewussten Neuaufbau nötig.

## Prüfen

Mit installierten npm-Abhängigkeiten (Node `^22.22.2 || ^24.15.0 || >=26.0.0`,
wie von `jsdom@31.3.0` verlangt und in `package.json#engines` hinterlegt; das
Container-Image ist auf `node:22.24.0-bookworm-slim` gepinnt):

```sh
npm test          # 165/165 Tests nach Build bestanden, inklusive Werkbank-, jsdom-Integrations- und visueller Unit-Tests
npm run build
```

Optionale Browser-Tests auf einem Host mit Chromium + chromedriver
(nicht Teil von `npm test`, damit der Node-Container ohne Browser weiter
grün bleibt; zuvor `npm run build` ausführen):

```sh
npm run test:browser     # src/browser/: 5 Testdateien — KB-Interaktion im Build, verzögerter Loading-Test (mit Modul-Bootstrap), Sprint-Aktionen (produktiver Modul-Bootstrap aus sprints.html), produktive Go-Seiten und Story-Pass (feste Story-ID-Liste in Desktop/Mobil erzwungen)
npm run test:visual      # read-only Gate: Pixelvergleich der 28 Cases gegen die committeten Baselines
npm run candidate:visual # Aufnahmen + Kandidat-Manifest + Kontaktbogen nur unter .visual-output/candidates/
```

`npm run test:visual` und `npm run candidate:visual` sind Host-Commands mit
Chromium/ChromeDriver; Details steht im Abschnitt „Visuelle Regression“.

Im laufenden projektbezogenen Container entsprechen die ausgeführten Checks:

```sh
podman --storage-driver=vfs --root /tmp/gewerk-podman-storage \
  exec -w /workspace/storybook gewerk-storybook \
  sh -c 'npm test && npm run build'
```

### Browser-Nachweis

Für den früheren Kontextstand wurden alle 26 Stories sowie 36 Responsive-Checks
über 320/390/640/701/900/1440 px im Browser geprüft: keine Dokument-Overflows,
doppelten IDs, Error-Überlappungen oder Browser-Exceptions. Light/Dark, die
mobile Titelzeile, die KB-Interaktion einschließlich Disabled, Takeover und
Zurück sowie 72 gemessene Text-/Hintergrund-Kontraste waren grün. Die
produktive Go-UI wurde separat in Chromium über
320/390/640/701/900/1280/1440/1600 px, Markdown, Explain sowie Create- und
Append-Interaktion ohne Schreibrequests geprüft.

Für die 30 neuen Foundations-/Basis-Stories wurden am 2027-01-02 jeweils
1440×1000 und 390×844 px mit Chromium/ChromeDriver geprüft: keine Overflows,
doppelten IDs, fehlenden Label-/ARIA-Referenzen oder Renderfehler. axe-core
meldet für alle 30 Stories keine Verstöße gegen `wcag2a`, `wcag2aa` und
`wcag21aa`. Docs, Controls und Accessibility wurden im Manager einschließlich
Preview-Iframe geprüft; die Konsole blieb ohne schwere Fehler. Screenshots
wurden zusätzlich visuell gegengeprüft.

Für die Kontext-/Mobile-Drift-Korrekturen (2027-01-02, headless Chromium 159
mit chromedriver, `npm run test:browser`):

- **Verzögerter Loading-Test bestanden:** Bei 2 s verzögerter lokaler Antwort
  auf das Retry-Ziel wird der Indikator aus dem Partial `ctxLoading` sichtbar
  (`hidden` aufgehoben, `aria-busy="true"` am Kontext-Root, tatsächlich
  gerendert mit messbarer Größe); die Navigation kommt an, und `pageshow`
  stellt den Ausgangszustand wieder her (auch deterministisch per
  Event-Dispatch gegengeprüft). Die Testseite besteht aus generierten
  Fixtures und den wörtlich aus `kontext.html` extrahierten produktiven
  Skripten; beobachtet wird über ein gleichursprüngliches iframe, weil
  WebDriver-`execute` während einer Navigation blockiert.
- **Story-Pass:** 33 geänderte/neue Stories in Desktop (1440×1000) und Mobil
  (390×844) — 66 Checks ohne Dokument-Overflow, doppelte IDs, schwere
  Konsolenfehler oder neue axe-Verstöße (`wcag2a`/`wcag2aa`/`wcag21aa`).
- **Historischer Kontrastbefund:** Der Cache-Präfix-Wert der Summary wurde
  zunächst mit 3,15:1 statt 4,5:1 gemessen und allowlistet. Der folgende
  A11y-Nachzug hat produktive CSS und Penpot korrigiert; die Allowlist ist
  vollständig entfernt.

Für die Sprintzeilen-Parität, Review-Fixes und den A11y-Nachzug (2027-01-02,
gleiche Infrastruktur): Loading-Test bestanden inklusive Modifier-Fällen
(Ctrl-Klick/Mittelklick am Retry-Link zeigen den Indikator nicht); Story-Pass
über **44 Stories** der geänderten/neuen Titel in Desktop und Mobil — **88
Checks** ohne Overflow, doppelte IDs, schwere Konsolenfehler oder axe-
Verstöße. Der Browser-Test enthält jetzt **keine Axe-Allowlist mehr**; alle
88 axe-Felder waren leer.

Für die visuelle Regression und den Review-Nachzug (2027-01-02, gleiche
Infrastruktur, Details im nächsten Abschnitt): `npm run test:visual` verglich
**22 Cases** gegen die committeten Baselines — **22/22 ohne Pixel-Diff**;
zwei unabhängige Baseline-Erzeugungen lieferten **22/22 identische
SHA-256** (deterministische Aufnahme). Die Negativprobe wurde end-to-end
ausgeführt: Eine manipulierte Baseline (mit angepasstem Manifest-Hash)
ließ den Command mit Exit 1 und 1495 Diff-Pixeln (0,58 % über der 0,1-%-
Schwelle) fehlschlagen; Diff-PNG und Report wurden geschrieben, die
committeten Baselines blieben unverändert. Der Story-Pass erzwingt jetzt
per `assert.deepEqual` die feste Liste der **44 Story-IDs** und
`befunde.length === 88`; schwere Konsolenmeldungen werden vollständig
statt nur als Anzahl geloggt und in die Assertion-Meldung aufgenommen.
Review-Fixes: Negativproben gegen die alten `running-status`-Elternregeln
und die entfernte redundante Summary-Spezialregel (Mutationsprobe:
beide Tests schlagen bei wieder eingefügter Alt-Regel fehl); die
Spezialregel `.ctx-metric.ctx-success dd` wurde als deklarativ redundant
entfernt — `npm run test:visual` blieb danach 22/22 grün (visuell neutral
bewiesen). Node-Image auf `node:22.24.0-bookworm-slim` gepinnt.

Für den Review-Nachzug zur visuellen Regression (2027-01-02, gleiche
Infrastruktur) waren die Befunde aus dem Review von PR #19 zunächst im
In-place-Update-Ansatz behoben worden (exakte Schwellvalidierung,
Mischmanifest-Schutz, transaktionales Update über Staging mit
Verzeichnis-Tausch). Ein zweites Review fand weitere konkrete Probleme
genau in diesem Mechanismus (Rescue-Bestand durch parallele Läufe,
Setup/Cleanup außerhalb try, Kontaktbogen nicht transaktional, zu späte
Manifestvalidierung, unscharfe Manifestzuordnung, unbekannte Args,
CSS-Parser-Escapes/Kommentare, flache PNG-Erkennung, Status-Randfälle).
Nach zwei Review-Runden mit demselben Ansatz wurde das Konzept deshalb
**gewechselt statt weiter gepatcht** (Details im nächsten Abschnitt):
Der automatische In-place-Update-Mechanismus ist vollständig entfernt;
`npm run test:visual` ist ein reines read-only Gate, und
`npm run candidate:visual` erzeugt Kandidaten ausschließlich im
ignorierten Output zur manuellen Übernahme per Git. `npm run test:visual`
danach **22/22 grün**, `npm run test:browser` weiterhin **88 Checks**
ohne Befund.

**Historischer Stand (PR #19/#20):** Die npm-Suite umfasste damals **94 Tests** (davon jsdom-Integrationstests für die
KB-Interaktion gegen das gemeinsame Modul inklusive gezielter Fälle für
fehlende Bindungsziele, ein Regressionstest für die `fs.allow`-Freigabe
des Outside-Root-Imports, die produktive Loading-Bindung inklusive
Modifier-Fällen, die strukturelle Sprintzeilen-Gegenprobe, die
Partial-/Fixture-Prüfungen der
Empty-/Error-Hüllen und die browserfreien Unit-Tests
der visuellen Regression inklusive Mutationsproben für Schwellen,
Manifeste, Umgebungen, strikte Argumente, den flachen PNG-Bestand und die
Fail-closed-Gate-Entscheidung). `jsdom` ist exakt auf **31.3.0** gepinnt,
`axe-core` auf **4.14.1** (direkte Dev-Dependency, der Browser-Test
importiert es), `pngjs` auf **8.0.0**, `pixelmatch` auf **8.0.0** und
`postcss` auf **8.5.35** (direkte Dev-Dependency für die CSS-Prüfungen in
`components.test.js`, Version aus dem vorhandenen Lockfile);
`npm audit --audit-level=high` meldet **0 Vulnerabilities**. Ein frischer
Node-22-Container ohne Go nach dem `run-dev`-Fallback (gepinntes Image
`node:22.24.0-bookworm-slim`, Node v22.24.0, frisches npm-Volume) hat
`npm ci`, `npm run build` und **94/94 Tests** erfolgreich ausgeführt und
wurde danach gestoppt. Der separate `podman build`
scheitert auf diesem Host weiterhin am dokumentierten Buildah-Overlay-
Problem; ein erfolgreicher Image-Bau wird daher nicht behauptet. Penpot
und der Token-Export standen damals auf **Revision 307** (heute: Designrevision 317 / Token-Exportrevision 307, siehe Coverage-Kopfzeile).

Für die Migration auf das gemeinsame KB-Skript (Branch
`vibe/design-system-shared-kb-script`, Basis `238ea72`/PR #23): `npm test`
**94/94**, `npm run build` erfolgreich (Modul-Code nachweislich im
kb.stories-Chunk), `npm run test:browser` **3/3** — Story-Pass unverändert
**44 IDs/88 Checks** ohne Befund, Loading-Test jetzt mit aus `/static/`
geladenem Modul-Bootstrap auf der Fehlerseite und neu der
Chromium-Interaktionstest `src/browser/kb-interaktion.test.mjs` gegen den
gebauten Storybook (Initialzustand, Auswahl → Button/Code/selected, Panel
öffnen, Zurück mit Fokus, Abwahl → Leerzustand). Der Dev-Server liefert das
gemeinsame Modul außerhalb des Storybook-Roots über `/@fs/…` mit HTTP 200/
`text/javascript` aus (Host und Container geprüft; Browser-Gegenprobe am
Dev-Server: Auswahl ändert Button und Code). `npm run test:visual`
**22/22** ohne Pixel-Diff, `npm run candidate:visual -- --only
button-matrix-light` Exit 0, alle **23 Baseline-Dateien** (22 PNGs +
`manifest.json`) vorher/nachher SHA-256-identisch. Im frischen Container
(Node v22.24.0, frisches npm-Volume) liefen `npm ci`, `npm run build` und
**94/94 Tests**; die Import-Richtung außerhalb des Roots ist dort real
abgedeckt (Dev-Server im Container liefert `/@fs/workspace/internal/ui/
static/kb-interactive.mjs` mit HTTP 200). Container danach gestoppt und
entfernt (`podman ps -a` leer). Der produktive Render-Diff gegen `238ea72`
über sieben Kontext-Szenarien zeigt ausschließlich den beabsichtigten
Skript-Ersatz (Inline-IIFE → Modul-Bootstrap), der Rest ist byte-identisch
— Details und Grenzen in der
[Coverage](../docs/design-system/coverage.md).

Für den Sprint-Aktionen-Cleanup (Branch
`vibe/cleanup-pilot-sprint-actions`, Stack auf PR #30 Head `4c51721` /
`main` `4afd7fa`): `npm test` **105 Tests, 104 bestanden, 0 fehlgeschlagen,
1 ohne Build übersprungen** (Referenz PR #30: 97/97; +8 jsdom-Tests in
`src/sprint-actions.test.js`), `npm run build` erfolgreich,
`npm run test:browser` **4/4** (Referenz 3/3) — Story-Pass unverändert
**44 IDs/88 Checks** ohne Befund, Loading- und KB-Interaktion unverändert,
neu `src/browser/sprint-actions.test.mjs` mit echten Chromium-Klicks gegen
den produktiven Modul-Bootstrap (start/stop/close, remove/retry mit task,
Sprintname nach simuliertem SSE-Swap, Fehlerfall, keine Doppelbindung,
Legacy-Inline-Handler über die Kompatibilität; post/done gemockt).
`npm run test:visual` **22/22** ohne Pixel-Diff, `npm run
candidate:visual -- --only button-matrix-light` Exit 0, `npm audit
--audit-level=high` **0 Vulnerabilities**, alle **23 Baseline-Dateien**
(22 PNGs + `manifest.json`) vorher/nachher SHA-256-identisch. Im frischen
Container (`node:22.24.0-bookworm-slim`, Node v22.24.0, frisches
npm-Volume, vfs-Fallback) liefen `npm ci`, `npm run build` und **105/105
Tests**; die Import-Richtung außerhalb des Roots ist dort real abgedeckt
(Dev-Server liefert `/@fs/workspace/internal/ui/static/sprint-actions.mjs`
mit HTTP 200/`text/javascript`, Modul-Kern byte-identisch). Container
danach gestoppt und entfernt (`podman ps -a` leer); Port 6007 statt 6006,
weil 6006 von einem fremden Container belegt war. Der produktive
Render-Diff gegen `4c51721` über acht Sprint-Szenarien zeigt ausschließlich
die beabsichtigten Handler-/Skriptänderungen (nicht byte-identisch) —
Details, Scope-Tabelle und Grenzen in der
[Coverage](../docs/design-system/coverage.md), Abschnitt „Gemeinsame
Sprint-Aktionen“.

## Visuelle Regression

Die visuelle Regression ist eine **pragmatische, manuell reviewte
Allowlist** gegen den statischen Storybook-Build — kein Test-Runner-Framework.
Sie nutzt die vorhandene WebDriver-Strecke (`src/browser/webdriver.mjs`,
lokaler Chromium + chromedriver, kein Selenium/Playwright) und vergleicht
PNGs mit `pngjs`/`pixelmatch` (beide exakt gepinnt).

**Commands** (Host mit Chromium/ChromeDriver, zuvor `npm run build`):

```sh
npm run test:visual                # read-only Gate gegen die committeten Baselines
npm run candidate:visual           # Aufnahmen als Kandidaten unter .visual-output/candidates/
npm run candidate:visual -- --only button-matrix-light   # nur dieser Case
```

`npm run test:visual` ist ein **read-only Gate**: Es vergleicht gegen
`visual/baselines/` und schreibt ausschließlich Reports nach dem
ignorierten `storybook/.visual-output/`. Es verändert **niemals** Baselines
oder deren Manifest.

`npm run candidate:visual` erzeugt Aufnahmen, ein Kandidat-Manifest und
einen Kontaktbogen **ausschließlich** unter
`storybook/.visual-output/candidates/` (ignored; der Bereich wird je Lauf
neu erzeugt, damit Manifest und PNGs zusammenpassen). Ein Mensch prüft
diese Kandidaten am Kontaktbogen und übernimmt sie **bewusst manuell per
Git** nach `visual/baselines/`. Es gibt **keinen automatischen
Schreibzugriff** auf `visual/baselines/`: Der frühere In-place-Update-
Mechanismus (`update:visual`, `--allow-env-change`, Staging,
Verzeichnis-Tausch, Rollback) ist nach zwei Review-Runden vollständig
entfernt statt weiter gepatcht; es gibt keine atomaren oder
transaktionalen Versprechen mehr.

**Argumente (beide Commands, streng):** Erlaubt sind nur `--only <id>` und
`--only=<id>` (wiederholbar, IDs aus `cases.json`). Jedes unbekannte Token
— einschließlich der entfallenen Update-/Env-Change-Flags —, fehlende Werte
und ungültige IDs werden **vor dem Browserstart mit Exit 2** abgelehnt.
Validierungsfehler (cases.json, fehlender Build, Manifest- oder
Baseline-Inkonsistenzen) enden ebenfalls mit Exit 2, operative Fehler mit
Exit 1. Ressourcen (statischer Server, ChromeDriver, Session) werden über
optionale Variablen in `try/finally` aufgebaut und zuverlässig geschlossen;
Cleanup-Fehler werden ehrlich gemeldet und lassen den Lauf fail-closed mit
Exit 1 enden.

**Cases:** `visual/cases.json` definiert **28 Cases** als kleine Allowlist
(bewusst keine Story-Permutation, keine Playgrounds, kein Docs-/Manager-
Chrome, keine animierten Zustände als eigene Baseline):

- Foundations Farben Light/Dark (Desktop)
- Button-Matrix Light/Dark (Desktop und Mobil 390×844)
- Button-Focus Light/Dark, Feld-Focus Light/Dark (echter Fokus via
  Play-Funktion, Desktop)
- Feld-Matrix Light/Dark, Feld-Readonly Light/Dark (Desktop)
- Status-Matrix Light/Dark, Sprintzeilen-Matrix Light/Dark (Desktop)
- Kontext-States Light/Dark, Takeover-Create Light/Dark (Desktop)
- Seit den Seiten-Migrations-Slices (2027-01-02) sechs weitere Cases:
  Sprint-Liste Light (Desktop und Mobil mit gestapelter Tabelle), Board
  Light, Mobil-Board Light (mobil), Sprint-Detail-Metriken Light und
  Kontext-Shell Light (je Desktop)

Feste Bedingungen: Viewports **1440×1000** (Desktop) und **390×844**
(Mobil), **DPR 1**, explizite Themes (Matrix-Zelle oder `args=theme:…`).
Die Aufnahme wartet auf Render (bei Fokus-Cases auf den echten Fokus),
`document.fonts.ready` (die Skript-Rückgabe wird ausgewertet; `!== true`
ist ein Case-Fehler) und zwei Frames; Animationen/Transitions werden per
injiziertem CSS deaktiviert. Mobil-Cases laufen mit echter Mobil-Emulation
(`Emulation.setDeviceMetricsOverride` mit `mobile: true`); die beiden
Mobil-Baselines wurden dafür auf der Referenzumgebung neu erzeugt. Erfasst
wird der Selektorbereich per CDP-Clip (`Page.captureScreenshot`).

**Baselines:** `visual/baselines/` mit `manifest.json`. Das Manifest hält je
Case: Case-ID, Story-ID, Args/Theme, Viewport (Name und Abmessungen),
Selektor, Dateiname (exakt `<case-id>.png`), SHA-256,
Chromium-/ChromeDriver-Version, OS-/Referenzumgebung, DPR und Diff-Schwelle
(pixelmatch-Farbschwelle 0,1; erlaubte Diff-Rate 0,1 % der Pixel).
Die Schwellen werden bei jeder Prüfung **exakt gegen `cases.json`
validiert** (endliche Werte im Intervall (0,1); manipulierte Manifestwerte
wie `diffSchwelle: 1` werden abgelehnt), der Runner vergleicht
ausschließlich mit den validierten Werten aus `cases.json`, `viewport.name`
muss dem Case-Viewport aus `cases.json` entsprechen, die Dateinamen sind
exakt an die Case-ID gebunden und über alle Cases eindeutig, und jede
per-Case-`umgebung` muss exakt der globalen `referenzumgebung`
entsprechen (OS, Arch, Chromium, ChromeDriver, DPR — kein Mischmanifest).
Vorhandene Manifeste werden **vor dem Test** vollständig validiert
(Exit 2). Das Baseline-Verzeichnis wird **strikt flach und mengengleich**
geprüft: Erlaubt sind nur `manifest.json` plus genau die referenzierten
kleingeschriebenen `.png`-Dateien, jede mit passendem SHA-256; jeder
andere Verzeichniseintrag, Unterordner, `extra.PNG` oder
`nested/extra.png` ist ein Fehler (Exit 2).

**Referenzumgebung** (im Manifest vollständig benannt): Manjaro Linux
x86_64, Chromium 159.0.8154.112, ChromeDriver 159.0.8154.112, DPR 1. Nur
auf dieser Umgebung ist ein Pixel-Diff ein harter Fehler (Gate). **Abweichende Hosts
erzeugen nur Diagnose-Reports** (Status „diagnose", Exit 0 bei reinen
Pixel-Abweichungen; technische Fehler wie fehlende Baselines oder
fehlgeschlagene Aufnahmen schlagen weiterhin fehl) — es gibt bewusst
**kein CI-Pixel-Gate** mit unausgesprochener Browserumgebung.
Neue Baselines entstehen ausschließlich über `npm run candidate:visual`
und bewusste manuelle Übernahme per Git; ein Umgebungswechsel bedeutet
dabei: auf der neuen Umgebung kandidieren, Sichtprüfung, bewusst
übernehmen. Die Ergebnis-/Exit-Entscheidung liegt in
browserfrei testbaren Funktionen (`fallStatus`/`exitEntscheidung` in
`visual/lib.mjs`): Pixel-Diff auf der Referenzumgebung → Fehler/Exit 1,
auf Diagnose-Hosts nur Diagnose; technische Fehler (jeder Wert außer
null/undefined, auch leere Strings) bleiben auf jedem Host Fehler, und
jeder Status außer `ok`/`diagnose` zählt fail-closed als Fehler.

**Berichte:** `storybook/.visual-output/` (gitignored) enthält je Case
`*.actual.png`, bei Abweichungen `*.diff.png`, sowie `report.json` und
`report.html`; `candidate:visual` schreibt PNGs, `manifest.json` und
`kontaktbogen.html` nach `storybook/.visual-output/candidates/` (ebenfalls
ignored).

**Unit-Tests ohne Browser:** `src/visual.test.js` (Teil von `npm test`,
läuft auch im Node-Container ohne Chromium/Go/Penpot) prüft Case-/Manifest-
Konsistenz, eindeutige IDs, vorhandene PNGs mit passendem SHA-256 und den
strikt flachen, mengengleichen Dateibestand (Negativtests im Temp-
Verzeichnis: fehlende, zusätzliche, hash-abweichende PNGs, `extra.PNG`,
Unterordner, Verzeichnis statt Datei), die Schwelllogik und Negativproben
(synthetische PNGs sowie eine im Speicher veränderte echte Baseline).
Mutationsproben sichern die Fail-closed-Validierung: manipulierte Schwellen
(`diffSchwelle: 1`, `pixelmatchSchwelle: 1`, abweichende, NaN-, Infinity-,
String- und fehlende Werte), ungültige Manifeste (inklusive der Review-
Mutationen falscher `viewport.name` und vertauschter Datei/Hashes),
Mischmanifeste (abweichende per-Case-Umgebung) und doppelte Dateinamen
werden abgelehnt; die strikte Argumentprüfung (nur `--only <id>` und
`--only=<id>`, unbekannte Token/fehlende Werte/ungültige IDs), die
Fail-closed-Gate-Entscheidung (Referenzhost/Diagnosehost/technischer
Fehler inklusive leerer Fehlerwerte, unbekannte Status fail-closed) und
das Verbot impliziter Schreibzugriffe durch `npm test`/Build sind
ebenfalls browserfrei getestet. Die Story-ID-Existenz gegen den Build wird
geprüft, sobald `storybook-static/index.json` vorliegt.
`src/components.test.js` prüft die CSS-Deklarationen über **postcss**
(exakt gepinnte DevDependency; `postcss.parse`, `root.walkRules`,
`rule.selectors` und Deklarationen) — ohne eigenen CSS-Parser. Positive
Mutationsproben weisen nach, dass die Negativproben wieder eingefügte
direkte und gruppierte Alt-Regeln an `running-status` und Summary
zuverlässig finden, einschließlich der exakten Review-Fälle: Komma
innerhalb eines Kommentars **zwischen** den Selektoren einer Liste
(`body.pilot .status-badge, /* kommentar, */ body.pilot .running-status.info`)
und escaped Anführungszeichen vor `}` in einem CSS-String einer
**vorangehenden** eigenen Regel (`.a { content: "a\"}b"; }` gefolgt von der
Zielregel) — postcss entfernt Kommentare aus `rule.selector` vollständig,
es ist keine eigene Normalisierung oder Parser-Logik nötig.

**Grenzen:** Ein grüner Pixelvergleich beweist nur die Übereinstimmung mit
der freigegebenen Storybook-Baseline, **nicht** Penpot- oder Go-Parität.
Chromium-only, statische States, DPR 1: keine Cross-Browser-, Animations-,
Tastatur- oder Screenreader-Prüfung. Storybook-CSS-Transformation ersetzt
keine produktiven Go-Breakpoint-Tests.

## Grenzen

- Keine Storybook-, npm- oder Vite-Dateien werden von `go:embed` aufgenommen.
- Keine produktive Route und kein produktives Asset wird aus diesem Verzeichnis
  erzeugt.
- ProduktStories referenzieren einen Penpot-Entwurf oder einen ausdrücklich
  markierten produktiven Sonderfall. Design-first-States ohne Go-Gegenpart
  bleiben in der Coverage-Matrix sichtbar. Der `Design Workflow`-Eintrag ist
  nur ein Container-Smoke-Test.
- Die Go-Implementierung verwendet dieselben produktiven Styles und
  Registry-Kommandos; Storybook bleibt davon getrennt und ist kein Apply- oder
  Produktionspfad.
- **Verbleibende Übergangsrenderer (ehrlich benannt, differenziert):**
  `empty()` und `errorState()` in `src/context.js` sind entfernt —
  KB-Leerzustand und Fehlerhüllen rendern aus den Partialen
  `ctxEmpty`/`ctxError` beziehungsweise ihren generierten Fixtures.
  `bindKbInteractive` ist **keine storybook-seitige Spiegelung mehr**: Die
  Interaktion steht genau einmal im gemeinsamen Modul
  `internal/ui/static/kb-interactive.mjs` (Produktion liefert es unter
  `/static/` aus, Storybook importiert dieselbe Datei; verhaltenstestet in
  `kb-interaktion.test.js` und im echten Browser gegen den Build). Verbleiben
  die Prototyp-Hüllen `desktopPrototype()` und `mobilePrototype()`: Header,
  Controls und Tabs der Desktop-Hülle bilden die produktiven Gegenstellen
  über die Partials `ctxShellHeader`/`ctxControls`/`ctxTabs` in
  `internal/ui/kontextshell.html` (einzige Definitionsdatei) und deren acht
  `kontext-shell-*`-Fixtures nach — `desktopPrototype()` nutzt
  `kontext-shell-header-desktop`/`kontext-shell-tabs-desktop`, die alten
  `kontext-controls`/`kontext-tabs`-Fixtures bleiben für die
  Main-Paritätstests bestehen —, der Takeover-Bedienblock kommt aus dem
  Controls-Fixture; `story-device`, `story-mobile-content`
  und `story-mobile-title-row` sind reine Storybook-Device-Hüllen und
  damit ausdrücklich storybook-seitige Kataloginfrastruktur ohne
  produktive Gegenstelle (Präfix `story-*`, bewusst keine ungenutzten
  Go-Partials dafür). Der
  Takeover-Bedienblock ist seit der Controls-Migration **in der
  Partial-Parität** (`ctxTakeoverControls` mit generierten Fixtures;
  `kbInteractive()` und die Interaktions-Testhüllen kombinieren nur noch
  Root/Karten mit dem Fixture). Knöpfe mit `onclick`/`data-action` bleiben
  ansonsten wie in der Produktion außerhalb der Partial-Parität — etwa die
  übrigen `onclick`-Formen.
- **SSR-Cold-Start (entschieden 2027-01-02, bewusste Grenze):** Das
  Browser-eigene Ladeverhalten beim kalten Start wird akzeptiert; der
  implementierte Indikator deckt Reload/Navigation ab, ein eigener
  Cold-Start-Indikator ist ausdrücklich nicht vorgesehen (Details in der
  [Coverage](../docs/design-system/coverage.md), Abschnitt
  „SSR-Cold-Start 2027-01-02“). Entschieden im Designreview am 2027-01-02 und in Penpot umgesetzt
  (Revision 317): der Summary-Footer `Cache-Präfix zusammenhängend` bleibt
  auf Desktop und Mobil überall (Penpot Desktop nachgezogen) und das
  Sprintzeilen-Kostenformat bleibt die bestätigte Modusvariante; `wartet auf
  Mensch` hat eine eigene Penpot-Variante. Die früheren
  Kontrastbefunde an Summary und `running-status` sind mit Revision 307
  behoben und ohne Allowlist browser-geprüft.
- Doppel-IDs auf der Docs-Seite sind weiterhin möglich, wenn mehrere Stories
  dasselbe Fixture mit fester HTML-ID rendern (wie bereits zuvor bei den
  Button-Playground-Fixtures); Matrix-Fixtures tragen deshalb eigene IDs.
- Die visuelle Regression (28 Cases) pinnt nur den Storybook-Stand gegen die
  committeten Baselines der benannten Referenzumgebung; sie ersetzt keine
  Penpot-/Go-Paritätsprüfung, keine Cross-Browser- oder Interaktionsprüfung
  und ist bewusst kein CI-Gate (Details im Abschnitt „Visuelle Regression“).
