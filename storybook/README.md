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
`ctxTakeover`, `ctxErrorActions`, `ctxSummary`, `ctxKBSuggestion`,
`ctxKBAlready` und `ctxLoading` in `internal/ui/kontext.html`. Seit der
Sprintzeilen-Parität kommt die Sprintzeile aus dem Partial `sprintTask` in
`internal/ui/sprints.html` hinzu (fachlicher Kanon `registry.SprintTaskView`,
expliziter `Mode=planning|running`). Dieselben Partials rendern

- die **Produktion** (jede Seite über `page()` in `internal/ui/pages.go`;
  `sprints.html`, `board.html`, `chrome.html` und `kontext.html` rufen die
  Partials auf) und
- der **Generator** `cmd/fixtures`, der alle vier Template-Dateien parst und
  sie mit deterministischen Daten zu `storybook/src/generated/` rendert (je
  Fixture eine HTML-Datei plus `fixtures.json`).

Die generierten Dateien sind committed, damit der Node-Container ohne Go
baut. `src/fixtures.js` liest sie; die Controls der Stories wählen Fixtures
aus, statt Markup in JavaScript zusammenzubauen. `components.js` (die
Übergangsrenderer) ist entfernt; die Kontext-Stories rendern ebenfalls
Fixtures statt eigener Komponenten-Templates.

Vier Go-Tests sichern die Verbindung: `TestGenerierteFixturesSindAktuell`
meldet veraltete oder verwaiste Dateien unter `storybook/src/generated`,
`TestFixtureMarkupErscheintInProduktion`,
`TestKontextFixturesErscheinenInProduktion` und
`TestSprintTaskFixturesErscheinenInProduktion` prüfen, dass Fixture-Markup
bei gleichen Daten bytegleich in produktiven Seiten erscheint (Anlegen-Knopf
des Boards, Readonly-Feld und Statuszeile der Sprint-Planung, Kostenlimit der
mobilen Startkarte sowie Message-Karten, Summary, KB-Karten, Takeover-
Initialstate, mobiler Kopf und Navigation auf den Kontext-/Board-/Sprint-
Seiten und die Sprintzeilen auf Planungs-, Lauf- und Budgetseite). Die
Parität gilt dabei nur für die tatsächlich renderierten Varianten; Browser-,
Responsive- und A11y-Grenzen bleiben in der Coverage-Matrix sichtbar.

Nach Änderungen an `internal/ui/components.html`, `internal/ui/chrome.html`,
`internal/ui/kontext.html`, `internal/ui/sprints.html`, den Fixture-Daten in
`internal/ui/fixtures.go` oder den produktiven Aufrufstellen neu erzeugen und
committen:

```sh
go run ./cmd/fixtures   # im Repo-Root; Ziel: storybook/src/generated
```

## Katalogstand: Foundations und Basiskomponenten

Der Katalog umfasst aktuell **75 Stories**: 30 Foundations/Button/Feld/Status,
34 Kontext/Mobil, 10 Sprintzeilen und 1 Workflow-Smoke-Test.

- **7 Foundations:** Farben in Light/Dark, Font-Familien, -Größen und -Gewichte,
  Spacing sowie Radien und Rahmenbreiten. Alle Werte werden zur Laufzeit mit
  `getComputedStyle` aus den produktiven CSS-Variablen gelesen.
- **8 Button-Stories:** Spielwiese mit Controls, Primary, Secondary, Danger,
  Focus, Disabled, Loading und Light/Dark. Loading ist ausdrücklich Design-first.
  Alle rendern generierte Fixtures aus dem Partial `dsButton`.
- **7 Feld-Stories:** Spielwiese, Default, Focus, Error, Disabled, Readonly und
  Light/Dark. Readonly und Disabled werden nicht vermischt. Alle rendern
  generierte Fixtures aus dem Partial `dsField`; Playground- und
  Matrix-Fixtures tragen eigene HTML-IDs für die Docs-Seite.
- **8 Status-Stories:** Spielwiese, sechs fachliche States und Light/Dark
  (die Matrix zeigt sieben inklusive `wartet auf Mensch`). Alle rendern
  generierte Fixtures aus dem Partial `dsStatus` mit produktivem Statustext.
- **10 Sprintzeilen-Stories** (Titel `Components / Sprintzeile`, Details im
  nächsten Abschnitt).
- **34 Kontext-/Mobil-Stories** (siehe nächster Abschnitt) plus ein
  Container-Smoke-Test (`Design Workflow`).

`@storybook/addon-docs` liefert die Doku-Seiten, `@storybook/addon-a11y` prüft
die Stories mit axe-core; Controls ist in Storybook 11 Core. Telemetrie ist in
der Storybook-Konfiguration deaktiviert. Die versionierte
`docs/design-tokens/gewerk.tokens.json` enthält beide Penpot-Sets mit je 49
Tokens und nennt mit `source.instance`/`source.revision` eindeutig die
Designquelle (derzeit Penpot Cloud, Revision 307); `tokens.test.js` vergleicht
sie mit CSS und Katalog.

## Bestand: Message-/KB-Kontext

Die Penpot-Datei **Startseite Pilot**, Seite **03 Kontext**, enthält 15 neue
Hauptkomponenten sowie Desktop-, Mobile- und Takeover-Prototypen mit fünf
Navigationsinteraktionen und zwei Flows. Die Storybook-Seite bildet diesen Stand
mit **44 ProduktStories** (34 Kontext/Mobil plus 10 Sprintzeilen) plus dem
Container-Smoke-Test ab (Stand nach den Kontext-/Mobile-Drift-Korrekturen, der
Sprintzeilen-Parität und dem A11y-Nachzug):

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
  Modus, produktiver Leerstart), Light/Dark — Fixtures aus `ctxKBSuggestion`/
  `ctxKBAlready`; `data-yaml` ist der kanonische Übernahmeswert.
- **States** (6): Loading (Reload-/Navigationsindikator aus `ctxLoading`,
  produktiv versteckt), Empty (Übergangsrenderer, siehe Grenzen), Error
  (Hülle mit `ctxErrorActions`-Fixture: produktiver Retry-Link), Summary und
  SummaryMobile (gleiches Fixture, nur Scope `data-mobile` verschieden),
  Light/Dark.
- **Takeover** (7): CreateInitial/AppendInitial (produktiv leer),
  CreateBeispiel/AppendBeispiel (ausdrückliche Beispielstates mit den
  Registry-Suggestions), TakeoverModeMatrix (einziger Modusvergleich),
  CreateLightDark/AppendLightDark (je genau ein Modus) — Fixtures aus
  `ctxTakeover`.
- **Prototypen** (4): Desktop, DesktopLight, Mobile, MobileLight — Hüllen, die
  generierte Fixtures kombinieren; Controls, Tabs, Titelzeile und Device-Rahmen
  bleiben dokumentierte Übergangsrenderer. Die KB-Karten starten wie produktiv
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

`src/context.js` enthält Scope-Helfer, die Interaktions-Bindung
(`bindKbInteractive`, gespiegelt zum produktiven Skript in `kontext.html`) und
die dokumentierten Übergangsrenderer/Hüllen; das Komponentenkmarkup kommt aus
den generierten Fixtures. `src/context.css` enthält nur noch Storybook-Matrix,
Story-Scopes und die Rahmen der Prototypen und Mobil-Stories
(`.story-mobile-frame`). Die Komponentenregeln selbst liegen in
`internal/ui/static/app.css` und `mobile.css`; sämtliche Farben, Fonts, Radien
und Abstands-Tokens kommen aus den produktiven CSS-Variablen.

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
Bis zum `.penpot`-Import und zur Sichtprüfung bleibt Revision 307 die
Referenz. Die Schrittfolge und die anschließende Umstellung von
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
npm test          # 92 Tests, inklusive Werkbank-, jsdom-Integrations- und visueller Unit-Tests
npm run build
```

Optionale Browser-Tests auf einem Host mit Chromium + chromedriver
(nicht Teil von `npm test`, damit der Node-Container ohne Browser weiter
grün bleibt; zuvor `npm run build` ausführen):

```sh
npm run test:browser   # src/browser/: verzögerter Loading-Test + Story-Pass (44 IDs/88 Checks erzwungen)
npm run test:visual    # Pixelvergleich der 22 Cases gegen die committeten Baselines
```

`npm run test:visual` und `npm run update:visual` sind Host-Commands mit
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
Infrastruktur, Details im Abschnitt „Visuelle Regression“): Die Befunde aus
dem Review von PR #19 sind behoben — Schwellen werden exakt gegen
`cases.json` validiert (Mutationsproben mit `diffSchwelle: 1`,
`pixelmatchSchwelle: 1` und ungültigen Werten), `--allow-env-change` ist
nur bei vollständiger Neuaufnahme erlaubt und jede per-Case-Umgebung wird
gegen die Referenzumgebung geprüft (kein Mischmanifest), Updates laufen
transaktional über einen Staging-Bereich (bei Case-Fehlern bleibt der
gesamte Bestand unverändert, manuell nachgewiesen: Manifest-Hash und alle
22 PNGs byteidentisch nach abgebrochenem Update), der PNG-Bestand wird
mengengleich gegen das Manifest geprüft (Negativtest mit zusätzlichem PNG
→ Exit 2), die beiden Mobil-Baselines wurden mit echter Mobil-Emulation
(`mobile: true`) auf der Referenzumgebung neu erzeugt (351×583 → 366×583,
alle anderen 20 Baselines byteidentisch), die Ergebnis-/Exit-Entscheidung
ist browserfrei ausgelagert und getestet (Pixel-Diff auf Referenzhost →
Exit 1, auf Diagnosehost nur Diagnose, technischer Fehler bleibt Fehler),
der Font-Check wertet die Skript-Rückgabe aus, und die CSS-Negativproben
prüfen Selektorlisten vollständig inklusive gruppierter Selektoren und
verschachtelter Media-Regeln (positive Mutationsproben für direkte und
gruppierte Alt-Regeln). `npm run test:visual` danach **22/22 grün**,
`npm run test:browser` weiterhin **88 Checks** ohne Befund.

Die npm-Suite umfasst **90 Tests** (davon jsdom-Integrationstests für die
KB-Interaktion, die produktive Loading-Bindung inklusive Modifier-Fällen,
die strukturelle Sprintzeilen-Gegenprobe und die browserfreien Unit-Tests
der visuellen Regression inklusive Mutationsproben für Schwellen,
Manifeste, Umgebungen und die Fail-closed-Gate-Entscheidung). `jsdom` ist exakt auf **31.3.0** gepinnt,
`axe-core` auf **4.14.1** (direkte Dev-Dependency, der Browser-Test
importiert es), `pngjs` auf **8.0.0** und `pixelmatch` auf **8.0.0**;
`npm audit --audit-level=high` meldet **0 Vulnerabilities**. Ein frischer
Node-22-Container ohne Go nach dem `run-dev`-Fallback (gepinntes Image
`node:22.24.0-bookworm-slim`) hat `npm ci`, **90/90 Tests** und
`npm run build` erfolgreich ausgeführt. Der separate `podman build`
scheitert auf diesem Host weiterhin am dokumentierten Buildah-Overlay-
Problem; ein erfolgreicher Image-Bau wird daher nicht behauptet. Penpot
und der Token-Export stehen auf **Revision 307**.

## Visuelle Regression

Die visuelle Regression ist eine **pragmatische, manuell reviewte
Allowlist** gegen den statischen Storybook-Build — kein Test-Runner-Framework.
Sie nutzt die vorhandene WebDriver-Strecke (`src/browser/webdriver.mjs`,
lokaler Chromium + chromedriver, kein Selenium/Playwright) und vergleicht
PNGs mit `pngjs`/`pixelmatch` (beide exakt gepinnt).

**Commands** (Host mit Chromium/ChromeDriver, zuvor `npm run build`):

```sh
npm run test:visual    # Vergleich gegen die committeten Baselines
npm run update:visual  # Baselines + Manifest NEU schreiben (ausdrücklicher Eingriff)
```

`update:visual` ist der **einzige** Pfad, der Baselines erzeugt oder
verändert — niemals implizit bei `npm test`, `npm run build` oder einem
Diff (browserfrei getestet). Optionen: `--only <case-id>` (einzelner Case;
beim ersten Update ohne Manifest nicht erlaubt; nur aktuelle Case-IDs aus
`cases.json`) und `--allow-env-change` (bewusster Wechsel der
Referenzumgebung, wird im Manifest festgehalten — **nur zusammen mit
`--update` und nur bei vollständiger Neuaufnahme**, die Kombination mit
`--only` wird abgelehnt, damit kein Mischmanifest aus neuer globaler
Referenz und alten per-Case-Umgebungen entsteht).

**Updates sind transaktional:** Aufnahmen gehen zunächst in einen
Staging-Bereich (`visual/.staging/`, gitignored). Bei irgendeinem
Case-Fehler bleibt der gesamte bisherige Baseline-Bestand unverändert —
Manifest, PNGs und Kontaktbogen werden erst bei null Fehlern per
Verzeichnis-Tausch übernommen; ein Fehler beim Kontaktbogen hinterlässt
ebenfalls keinen übernommenen Stand. Die Erfolgsmeldung zählt nur
tatsächlich geschriebene Cases. Ein vollständiges Update baut die
Manifest-Cases aus der aktuellen Allowlist neu auf und entfernt nach der
Übernahme verwaiste PNGs; `--only` ersetzt nur die aufgenommenen Cases und
setzt einen mengengleichen, hash-konsistenten Bestand voraus. Vor dem
Committen der Baselines ist der Kontaktbogen unter
`storybook/.visual-output/` (ignored) sichtzuprüfen; auffällige
Rendering-Artefakte dürfen nicht einfach als Baseline akzeptiert werden.

**Cases:** `visual/cases.json` definiert **22 Cases** als kleine Allowlist
(bewusst keine Story-Permutation, keine Playgrounds, kein Docs-/Manager-
Chrome, keine animierten Zustände als eigene Baseline):

- Foundations Farben Light/Dark (Desktop)
- Button-Matrix Light/Dark (Desktop und Mobil 390×844)
- Button-Focus Light/Dark, Feld-Focus Light/Dark (echter Fokus via
  Play-Funktion, Desktop)
- Feld-Matrix Light/Dark, Feld-Readonly Light/Dark (Desktop)
- Status-Matrix Light/Dark, Sprintzeilen-Matrix Light/Dark (Desktop)
- Kontext-States Light/Dark, Takeover-Create Light/Dark (Desktop)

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
Case: Case-ID, Story-ID, Args/Theme, Viewport, Selektor, SHA-256,
Chromium-/ChromeDriver-Version, OS-/Referenzumgebung, DPR und Diff-Schwelle
(pixelmatch-Farbschwelle 0,1; erlaubte Diff-Rate 0,1 % der Pixel).
Die Schwellen werden bei jeder Prüfung **exakt gegen `cases.json`
validiert** (endliche Werte im Intervall (0,1); manipulierte Manifestwerte
wie `diffSchwelle: 1` werden abgelehnt), der Runner vergleicht
ausschließlich mit den validierten Werten aus `cases.json`, und jede
per-Case-`umgebung` muss exakt der globalen `referenzumgebung`
entsprechen (OS, Arch, Chromium, ChromeDriver, DPR — kein Mischmanifest).
Der PNG-Dateibestand wird **mengengleich** gegen die Manifest-Referenzen
geprüft: Fehlende **und zusätzliche** PNGs sind Fehler.

**Referenzumgebung:** Die Baselines wurden auf **Manjaro Linux (x86_64) mit
Chromium 159.0.8154.112 und ChromeDriver 159.0.8154.112, DPR 1** erzeugt und
sind im Manifest vollständig benannt (die beiden Mobil-Baselines mit
echter Mobil-Emulation auf derselben Umgebung neu erzeugt). Nur auf dieser
Umgebung ist ein Pixel-Diff ein harter Fehler (Gate). **Abweichende Hosts
erzeugen nur Diagnose-Reports** (Status „diagnose", Exit 0 bei reinen
Pixel-Abweichungen; technische Fehler wie fehlende Baselines oder
fehlgeschlagene Aufnahmen schlagen weiterhin fehl) — es gibt bewusst
**kein CI-Pixel-Gate** mit unausgesprochener Browserumgebung.
Baseline-Updates sind der festgelegten Referenzumgebung vorbehalten;
ein bewusster Wechsel ist nur als vollständige Neuaufnahme mit
`--allow-env-change` möglich. Die Ergebnis-/Exit-Entscheidung liegt in
browserfrei testbaren Funktionen (`fallStatus`/`exitEntscheidung` in
`visual/lib.mjs`): Pixel-Diff auf der Referenzumgebung → Fehler/Exit 1,
auf Diagnose-Hosts nur Diagnose; technische Fehler bleiben auf jedem Host
Fehler.

**Berichte:** `storybook/.visual-output/` (gitignored) enthält je Case
`*.actual.png`, bei Abweichungen `*.diff.png`, sowie `report.json` und
`report.html` (Kontaktbogen); `update:visual` schreibt zusätzlich
`kontaktbogen.html` über den neuen Baselines.

**Unit-Tests ohne Browser:** `src/visual.test.js` (Teil von `npm test`,
läuft auch im Node-Container ohne Chromium/Go/Penpot) prüft Case-/Manifest-
Konsistenz, eindeutige IDs, vorhandene PNGs mit passendem SHA-256 und
mengengleichen Dateibestand (Negativtests im Temp-Verzeichnis: fehlende,
zusätzliche und hash-abweichende PNGs), die Schwelllogik und Negativproben
(synthetische PNGs sowie eine im Speicher veränderte echte Baseline).
Mutationsproben sichern die Fail-closed-Validierung: manipulierte Schwellen
(`diffSchwelle: 1`, `pixelmatchSchwelle: 1`, abweichende, NaN-, Infinity-,
String- und fehlende Werte), ungültige Manifeste und Mischmanifeste
(abweichende per-Case-Umgebung) werden abgelehnt; die Argumentprüfung
(`--allow-env-change` nur bei vollständiger Neuaufnahme, unbekannte
`--only`-IDs), die Fail-closed-Gate-Entscheidung (Referenzhost/Diagnosehost/
technischer Fehler) und das Verbot impliziter Updates durch `npm test`/
Build sind ebenfalls browserfrei getestet. Die Story-ID-Existenz gegen den
Build wird geprüft, sobald `storybook-static/index.json` vorliegt.
`src/components.test.js` prüft die CSS-Deklarationen über einen kleinen
CSS-Parser, der Selektorlisten vollständig liest (gruppierte Selektoren an
jeder Position, verschachtelte Media-Regeln); positive Mutationsproben
weisen nach, dass die Negativproben wieder eingefügte direkte und
gruppierte Alt-Regeln an `running-status` und Summary zuverlässig finden.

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
- **Verbleibende Übergangsrenderer (ehrlich benannt):** `empty()` in
  `src/context.js` (KB-Leerzustand; wie vereinbart ohne produktive
  Designänderung, strukturelle Gegenprobe in `context.test.js`), die
  Fehlerhülle in `errorState()` (Überschrift/Meldungstext; die Aktionen kommen
  aus dem `ctxErrorActions`-Fixture), die Prototyp-Hüllen `desktopPrototype()`
  und `mobilePrototype()` (Controls, Tabs, Titelzeile, Device-Rahmen) sowie
  `bindKbInteractive` als storybook-seitige Spiegelung des produktiven
  Takeover-Skripts (verhaltenstestet in `kb-interaktion.test.js`).
  Knöpfe mit `data-action` bleiben wie in der Produktion außerhalb der
  Partial-Parität.
- **Offene Designfragen (nicht als gelöst behauptet):** Summary-Footer in
  Penpot (Desktop mit oder ohne Footer) und der SSR-Cold-Start beim Loading
  (der implementierte Indikator deckt nur Reload/Navigation ab). Die früheren
  Kontrastbefunde an Summary und `running-status` sind mit Revision 307
  behoben und ohne Allowlist browser-geprüft.
- Doppel-IDs auf der Docs-Seite sind weiterhin möglich, wenn mehrere Stories
  dasselbe Fixture mit fester HTML-ID rendern (wie bereits zuvor bei den
  Button-Playground-Fixtures); Matrix-Fixtures tragen deshalb eigene IDs.
- Die visuelle Regression (22 Cases) pinnt nur den Storybook-Stand gegen die
  committeten Baselines der benannten Referenzumgebung; sie ersetzt keine
  Penpot-/Go-Paritätsprüfung, keine Cross-Browser- oder Interaktionsprüfung
  und ist bewusst kein CI-Gate (Details im Abschnitt „Visuelle Regression“).
