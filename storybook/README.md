# Storybook Design-Workbench

Dieser Bereich ist **ausschließlich Entwicklungswerkzeug**. Er ist kein zweites
Produktions-Frontend und wird nicht in das Go-Binary eingebettet. Die
ausgelieferte Anwendung bleibt Go-only mit den vorhandenen eingebetteten
Templates und Statics.

## Verbindlicher UI-Ablauf

Verbindlich sind [ADR 0034](../docs/adr/0034-design-system-workflow.md) und die
[Design-System-Coverage](../docs/design-system/coverage.md):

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
`internal/ui/components.html`. Dieselben Partials rendern

- die **Produktion** (jede Seite über `page()` in `internal/ui/pages.go`;
  `sprints.html` und `board.html` rufen die Partials auf) und
- der **Generator** `cmd/fixtures`, der sie mit deterministischen Daten zu
  `storybook/src/generated/` rendert (je Fixture eine HTML-Datei plus
  `fixtures.json`).

Die generierten Dateien sind committed, damit der Node-Container ohne Go
baut. `src/fixtures.js` liest sie; die Controls der Stories wählen Fixtures
aus, statt Markup in JavaScript zusammenzubauen. `components.js` (die
Übergangsrenderer) ist entfernt.

Zwei Go-Tests sichern die Verbindung: `TestGenerierteFixturesSindAktuell`
meldet veraltete oder verwaiste Dateien unter `storybook/src/generated`, und
`TestFixtureMarkupErscheintInProduktion` prüft, dass Fixture-Markup bei
gleichen Daten bytegleich in produktiven Seiten erscheint (Anlegen-Knopf des
Boards, Readonly-Feld und Statuszeile der Sprint-Planung, Kostenlimit der
mobilen Startkarte). Die Parität gilt dabei nur für die tatsächlich
renderierten Varianten; Browser-, Responsive- und A11y-Grenzen bleiben in der
Coverage-Matrix sichtbar.

Nach Änderungen an `internal/ui/components.html`, den Fixture-Daten in
`internal/ui/fixtures.go` oder den produktiven Aufrufstellen neu erzeugen und
committen:

```sh
go run ./cmd/fixtures   # im Repo-Root; Ziel: storybook/src/generated
```

## Katalogstand: Foundations und Basiskomponenten

Der Katalog umfasst aktuell 56 Stories:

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
- **26 Bestandsstories:** 25 Kontext-/Prototyp-Stories und ein Smoke-Test.

`@storybook/addon-docs` liefert die Doku-Seiten, `@storybook/addon-a11y` prüft
die Stories mit axe-core; Controls ist in Storybook 11 Core. Telemetrie ist in
der Storybook-Konfiguration deaktiviert. Die versionierte
`docs/design-tokens/gewerk.tokens.json` enthält beide Penpot-Sets mit je 49
Tokens; `tokens.test.js` vergleicht sie mit CSS und Katalog.

## Bestand: Message-/KB-Kontext

Die Penpot-Datei **Startseite Pilot**, Seite **03 Kontext**, enthält 15 neue
Hauptkomponenten sowie Desktop-, Mobile- und Takeover-Prototypen mit fünf
Navigationsinteraktionen und zwei Flows. Die Storybook-Seite bildet diesen Stand
mit 25 ProduktStories plus einem Container-Smoke-Test ab:

- Message: System Stable, User Fluechtig, Rolle/Auftrag, mobile Varianten und
  Light/Dark.
- KB: Default, Selected, Already in Context, interaktive Auswahl und Light/Dark.
- States: Loading, Empty, Error, Summary, mobile Summary und Light/Dark.
- Takeover: Create, Append und Light/Dark. Beide Varianten sind reine Vorschau
  und schreiben nicht automatisch; die Übernahme bleibt manuelle Handarbeit.
- Prototypen: Desktop, Mobile und Takeover, jeweils in Light und Dark.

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

`src/context.js` enthält die vanillen HTML-Komponenten und statischen Fixtures.
`src/context.css` enthält nur noch Storybook-Matrix, Story-Scopes und den Rahmen
der Prototypen. Die Komponentenregeln selbst liegen in `internal/ui/static/app.css`
und `mobile.css`; sämtliche Farben, Fonts, Radien und Abstands-Tokens kommen aus
den produktiven CSS-Variablen.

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
Node-Image und führt dort `npm ci && npm run dev` aus. Der Fallback umgeht damit
sowohl den nicht verfügbaren Overlay-Treiber als auch Buildahs Kontext-Mount.
`--network=host` umgeht das auf diesem Host fehlende `/dev/net/tun`; Storybook
bindet ausdrücklich nur an `127.0.0.1:6006`.

`make stop` beendet den Dev-Container. `make clean` entfernt außerdem das
npm-Volume; das ist nur für einen bewussten Neuaufbau nötig.

## Prüfen

Mit installierten npm-Abhängigkeiten (Node 22 oder neuer):

```sh
npm test
npm run build
```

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

Die npm-Suite umfasst 46 Tests. Ein frischer Node-22-Container nach
dem `run-dev`-Fallback hat `npm ci`, `npm test` und `npm run build` erfolgreich
ausgeführt. Der separate `podman build` scheitert auf diesem Host weiterhin am
dokumentierten Buildah-Overlay-Problem; ein erfolgreicher Image-Bau wird
daher nicht behauptet.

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
