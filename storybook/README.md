# Storybook Design-Workbench

Dieser Bereich ist **ausschließlich Entwicklungswerkzeug**. Er ist kein zweites
Produktions-Frontend und wird nicht in das Go-Binary eingebettet. Die
ausgelieferte Anwendung bleibt Go-only mit den vorhandenen eingebetteten
Templates und Statics.

## Verbindlicher UI-Ablauf

1. **Penpot:** Board, Komponenten, Varianten, Interaktionen und Tokens gestalten.
2. **Storybook:** dieselbe Komponente mit Stories für ihre fachlichen und
   visuellen States abbilden (Default, Hover, Focus, Disabled, Loading, Empty,
   Error sowie Light/Dark und mobil/Desktop, soweit zutreffend).
3. **Go-UI:** erst nach diesem Abgleich Templates, CSS und Registry-Anbindung
   implementieren und mit Go-Tests sowie Browser-Checks verifizieren.

Die Stories verwenden Vanilla HTML/JavaScript statt React, damit sie nah an den
späteren Go-Templates bleiben. `preview.js` lädt die vorhandenen Styles aus
`internal/ui/static`; es gibt keine zweite produktive CSS-Wahrheit.

## Aktueller Fachstand: Message-/KB-Kontext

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
Datei keine zweiten Komponentenregeln mehr enthält.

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
Dateien aus `internal/ui/static` wie die Go-UI lädt. Die Dockerfile kopiert für
den eigenständigen Image-Betrieb gezielt nur die Storybook-Konfiguration, Stories,
npm-Manifeste und diese Statics. `node_modules` liegt in einem eigenen Volume und
wird beim Start mit `npm ci` reproduzierbar befüllt.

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

Zusätzlich wurden alle 26 Stories sowie 36 Responsive-Checks über
320/390/640/701/900/1440 px im Browser geprüft: keine Dokument-Overflows,
doppelten IDs, Error-Überlappungen oder Browser-Exceptions. Light/Dark, die
mobile Titelzeile, die KB-Interaktion einschließlich Disabled, Takeover und
Zurück sowie 72 gemessene Text-/Hintergrund-Kontraste sind grün. Die npm-Suite
umfasst 13 Tests einschließlich Negativproben für die CSS-Duplikatprüfung;
18 zusätzliche Padding-Checks sichern Einzelstories und Prototyp-Rahmen ab.
Die produktive Go-UI wurde separat in Chromium über
320/390/640/701/900/1280/1440/1600 px, Markdown, Explain sowie Create- und
Append-Interaktion ohne Schreibrequests geprüft. Weitere 17 Review-Checks
messen die korrigierten Kaskaden, View-State-Links, formatabhängigen Kennzahlen
und YAML-Sonderzeichen in beiden Modi.

## Grenzen

- Keine Storybook-, npm- oder Vite-Dateien werden von `go:embed` aufgenommen.
- Keine produktive Route und kein produktives Asset wird aus diesem Verzeichnis
  erzeugt.
- ProduktStories werden erst nach dem jeweiligen Penpot-Entwurf angelegt. Der
  vorhandene `Design Workflow`-Eintrag ist nur ein Container-Smoke-Test.
- Die Go-Implementierung verwendet dieselben produktiven Styles und
  Registry-Kommandos; Storybook bleibt davon getrennt und ist kein Apply- oder
  Produktionspfad.
