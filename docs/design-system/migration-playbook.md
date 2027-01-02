# Migrations-Playbook: Seiten durch den Design-Workflow bringen

> Arbeitsanleitung für Coding-Agenten, die eine Bestandsseite in das Design
> System überführen. Verbindlich bleiben [ADR 0034](../adr/0034-design-system-workflow.md)
> und [ADR 0037](../adr/0037-lokale-design-werkbank.md); der Nachweis steht in
> [coverage.md](coverage.md). Stand: 2027-01-02.

## 1. Workflow (ADR 0034)

`Penpot → Coverage-Matrix → Storybook und States → Go-Umsetzung → Paritäts-,
Interaktions-, Responsive- und Browser-Checks → Matrix nachführen`

- **Penpot** ist die Quelle für visuelles Design (Cloud-Datei „Startseite
  Pilot", Team mäander, Projekt gewerk; neue Seiten-Boards auf der Page
  **„04 Seiten“**).
- **Go-Templates und produktive CSS/Statics** sind die ausgelieferte
  Implementierung (`internal/ui/`, `internal/ui/static/`).
- **Storybook** ist Katalog und Verifikation; Markup kommt aus generierten
  Fixtures (`go run ./cmd/fixtures` → `storybook/src/generated/`), niemals als
  zweite Komponentenimplementierung in JavaScript.
- **Coverage-Matrix** wird mit jeder Änderung nachgeführt — ehrlich, also mit
  benannten offenen Punkten statt Stillschweigen.

## 2. Aktueller Stand (2027-01-02)

Fertig und verifiziert: Sprint-Liste + Anlegeformular (voller Umbau),
Board Desktop + Recovery (voller Umbau), mobile Sprint-Startkarte
(Partial-Extraktion), Aufgaben-Detail und Läufe/Verlauf (Pilot-Scope +
CSS-Overrides), Probleme, Einstellungen/Workflow-Detail und ADRs (Muster B),
Kontext-Shell/Controls/Tabs, Sprint-Detail-Hüllen und mobiles Board
(Partial-Extraktion), B5-Fanout-Real-Seiten-Parität und B6-Recovery-Story
(Partial-Extraktion `boardStranded` + Registry-Szenario), Sprint-Header und
Leer-Zustand (Partial-Extraktion `sprintheader.html` + Stories
`sprint-start.stories.js`), Kontext-Zustände produktiv partiabel (Paket D1:
`kontextstates.html`, 12 Partiale, 15 Fixtures) und Storybook-Rewiring auf
diese Fixtures (Paket D2: `empty()`/`errorState()`/Listen-Köpfe/Fußnoten in
`context.js` rendern aus den Fixtures, die zwei seit D1 roten strukturellen
Proben in `context.test.js` angepasst und grün) und Story-Matrix für die neun
übrigen D1-Fixtures (Paket D3: `ZustaendeMatrix` in `states.stories.js`, alle
15 D1-Fixtures haben jetzt Story-Nutzung). Katalogstand:
**134 Stories / 135 Fixtures** (nachzählen:
`grep -c "^export const" storybook/src/*.stories.js`,
`ls storybook/src/generated/*.html | wc -l`).

Offen: nichts mehr aus den Seiten-Blöcken — alle acht Vollseiten und die
App-Shell sind migriert (Stand 2027-01-02). Dauerhaft offen benannte Punkte
(in der Coverage geführt): Browser-/Responsive-Prüfung der Overrides und neuer
Stories, Fanout-Zeile der mobilen Board-Karte ohne eigenes Fixture,
verbleibende Prototyp-Hüllen ohne eigenes Partial in `context.js` (mobile
Titelzeile, Device-Rahmen, KB-Überschrift mit Zählern, Takeover-Knopf/-Panel,
TakeoverModeMatrix-Fußnote) sowie die Interaktions-Bindung `bindKbInteractive`
(Verhalten, mittelfristig geteiltes Skript),
Legacy-Detailansicht ohne Stories (produktiv erreichbar,
bewusst Bestand). Erledigt mit Paket D3 (2027-01-02): die neun übrigen
D1-Fixtures ohne Story-Nutzung rendern jetzt in der Matrix-Story
`ZustaendeMatrix` (`states.stories.js`; Details im D3-Abschnitt der Coverage).
Erledigt mit Paket E (2027-01-02): die sieben
wcag2aa-Kontrastpunkte (inkl. Light-Theme-Kontrast der Live-Pille — die
ID-freien Sprint-Header haben jetzt eine LightDark-Story) und die
#out-Feinjusterung 901–1200px (vermessen: pixelgenaue Ausrichtung, kein Fix
nötig).

Bewährte Muster aus den fertigen Blöcken:

### Muster A — Voller Umbau (wenige Markup-Pins)
Geeignet für Seiten, deren Markup kaum in Tests gepinnt ist (Sprint-Liste,
Board-Desktop). Schritte:
1. Penpot-Board(s) auf „04 Seiten“ bauen (Helper siehe §5).
2. Handler setzt `d.Pilot = true` (Feld der eingebetteten `chrome`-Struct).
3. Template auf Design-System-Klassen umbauen (`.pilot-header`, `.card`,
   `.ds-table`, `.form-grid`, `.field`, Partiale `dsButton`/`dsStatus`/`dsField`).
4. Wiederkehrende Zeilen/Muster als **Partial in eigener Datei** extrahieren
   (z. B. `boardtask.html`, `mobilecards.html`) und in `page(...)` bzw. den
   Handler-Templateaufruf aufnehmen; Template-Funcs in `pages.go` `funcs`
   registrieren.
5. CSS in `internal/ui/static/app.css` unter `body.pilot` ergänzen.
6. Fixtures in `internal/ui/fixtures.go` (+ Allowlist in
   `TestFixtureNamenSindEindeutig`, + Parse-Liste in `fixtureTemplates()`),
   `go run ./cmd/fixtures`, Paritätstest in `fixtures_test.go`.
7. Stories `storybook/src/<seite>.stories.js` + jsdom-Test
   `storybook/src/<seite>.test.js` nach den vorhandenen Mustern.
8. Coverage: Zeile in „Produktive Bereiche außerhalb des Penpot-Piloten“
   aktualisieren, Abschnitt „Seiten-Migration“ erweitern, Katalogstand im
   Kopf nachzählen und setzen.

### Muster B — Pilot-Scope + CSS-Overrides (viele Markup-Pins)
Geeignet für pin-dichte Seiten (Aufgabe, Läufe/Verlauf): Die Tests pinnen
Markup als Substrings (`class="on">Verlauf`, Formular-Haken
`titel`/`data-alt`, Stil-Regeln wie `.richter {`). Schritte:
1. Penpot-Board bauen (Designquelle bleibt Pflicht).
2. Handler setzt `d.Pilot = true`.
3. **Minimale** Markup-Änderungen: Header-Guard anpassen
   (z. B. `{{if not .Pilot}}` → `{{if ne .Tab "kontext"}}`), Eyebrow
   ergänzen, Tabelle auf `.card` + `.ds-table` mit `data-label` umstellen.
   Alle gepinnten Hooks bleiben bytegleich.
4. Gestaltung über `body.pilot`-Overrides für die Bestands-Klassen in
   `app.css` (Beispiele: Abschnitt „Aufgabenseite“, „Läufe und Verlauf“).
5. Coverage ehrlich als „Gestaltung migriert, Markup Bestand, keine
   Partial-Parität“ dokumentieren; Browser-Prüfung als offen benennen.
6. Keine neuen Stories erzwingen — der Overrides-Ansatz erzeugt keine
   Partial-Fixtures; Katalogstand bleibt dann unverändert.

## 3. Pins-Disziplin (vor jedem Umbau Pflicht)

- Zuerst die Tests lesen: `internal/ui/ui_test.go` (~2300 Zeilen),
  `mobile_test.go`, `fixtures_test.go`, seitenspezifische `*_test.go`
  (z. B. `adrs_test.go`, `kontext_test.go`).
- Pins sind oft **Substring-Checks** auf gerendertes HTML
  (`class="on">Verlauf`, `id="anlegen"`, `>kaputt<`, `hx-swap-oob`,
  `id="mobile-probleme-zahl"` genau einmal). Markup-Änderungen können sie
  brechen — im Zweifel Muster B wählen oder den Pin im Test bewusst
  mitbegründen und anpassen.
- Bestandsverhalten bleibt Vertrag: Routen, JS-Funktionsnamen und
  Aufrufsignaturen (`onclick="move(...)"`, `onsubmit="anlegen(event)"`),
  Formular-IDs und -Namen, `data-*`-Haken für das Seiten-JS
  (`taskOf` nutzt `closest('.task')` + `data-task`).
- Nach jeder Änderung: `go build ./... && go test ./internal/ui/` — grün
  bevor weitergemacht wird.

## 4. Technische Stolperfallen

- **html/template verbietet doppelte `define`-Namen** beim gemeinsamen
  Parsen („stil“ existiert in sprints.html und board.html). Neue Partiale
  deshalb in **eigene Dateien** legen und in `page(...)` bzw.
  `fixtureTemplates()` aufnehmen — nicht die ganze Seiten-HTML in den
  Generator parsen.
- **CSS-Kommentare ohne literale `{`/`}`**: `TestPilotStylesheetWirdEingebettet`
  zählt Klammern naiv über die ganze Datei (Kommentare inklusive).
- **Node im Bash-Tool**: `LD_LIBRARY_PATH` zeigt auf die Vibe-AppImage-Libs
  und bricht das System-Node (GLIBCXX). Immer prefixen:
  `env -u LD_LIBRARY_PATH npm test`.
- **Fixture-Daten müssen exakt passen**: Bei Real-Seiten-Parität müssen
  Task-IDs, Titel, `Brand` (`brand.Name` = „gewerk“), `Moves`
  (`Config.AllowedNext`) und `End` mit der echten Seite übereinstimmen;
  sonst template-level mit geteilten Beispieldaten arbeiten
  (Muster `sprintListeBeispielEintraege()` / `mobileBeispielDaten()`).
- **JSON-Feldnamen der Fixture-Daten beachten** (z. B. `FanoutView` ist
  lowercase `have`/`total`/`open`).
- **Penpot-PNG-Export ist defekt** („Input Bit Array is empty“) — nur
  Struktur-Dumps über `execute_code` möglich.
- **Keine Commits** ohne ausdrücklichen Auftrag; fremde uncommittete Arbeit
  im Repo nicht anfassen (Stand 2027-01-02: `internal/config/config.go`,
  `roles.go`, `internal/engine/run.go`, `rundir.go`,
  `internal/registry/advancecheck.go`, `run.go`, `internal/runner/pi.go`,
  `runner.go`, `internal/scaffold/templates/*`, `internal/usage/usage.go`
  sowie diverse Docs — ein dort roter Test
  `TestUneinheitlicheKantenBleibenLiegen` gehört nicht zur Migration).

## 5. Penpot-Arbeit (MCP `mcp_penpot`)

Datei „Startseite Pilot“ öffnen (Team mäander → Projekt gewerk), Page
„04 Seiten“ aktivieren. Boards: Desktop 1440×900, Mobil 390×844 (bei
scrollendem Inhalt höher). Bisherige x-Positionen: 0/1500 Sprint-Liste,
3000/4500 Board, 6000 Aufgabe, 7500 Läufe — nächstes freies x = 9000.

Helper liegen im Plugin-`storage`; vor Benutzung prüfen
(`typeof storage.mkText === 'function'`) und bei Bedarf neu definieren:

```js
storage.P = {
  fill: (c) => [{ fillColor: c, fillOpacity: 1 }],
  stroke: (c, w) => [{ strokeColor: c, strokeWidth: w || 1, strokeStyle: 'solid', strokeOpacity: 1, strokeAlignment: 'inner' }],
};
storage.mkText = function(parent, name, x, y, w, h, content, o) {
  o = o || {};
  if (!content || String(content).length === 0) content = ' ';
  const t = penpot.createText(content);
  t.name = name; t.x = x; t.y = y;
  t.fontFamily = o.mono ? 'IBM Plex Mono' : (o.font || 'Inter');
  t.fontSize = String(o.size || 14);
  t.fontWeight = String(o.weight || 400);
  t.fills = storage.P.fill(o.fill || '#262626');
  if (w || h) { t.growType = 'fixed'; t.resize(w || 100, h || 20); }
  else { t.growType = 'auto-height'; }
  if (o.align) { try { t.textAlign = o.align; } catch (e) {} }
  parent.appendChild(t);
  return t;
};
storage.mkRect = function(parent, name, x, y, w, h, o) {
  o = o || {};
  const r = penpot.createRectangle();
  r.name = name; r.x = x; r.y = y; r.resize(w, h);
  r.fills = storage.P.fill(o.fill || '#ffffff');
  if (o.stroke) r.strokes = storage.P.stroke(o.stroke, o.strokeWidth);
  if (o.radius) r.borderRadius = o.radius;
  parent.appendChild(r);
  return r;
};
storage.mkBoard = function(parent, name, x, y, w, h, o) {
  o = o || {};
  const b = penpot.createBoard();
  b.name = name; b.x = x; b.y = y; b.resize(w, h);
  b.fills = storage.P.fill(o.fill || '#ffffff');
  if (o.stroke) b.strokes = storage.P.stroke(o.stroke, o.strokeWidth);
  if (o.radius) b.borderRadius = o.radius;
  parent.appendChild(b);
  return b;
};
```

Weitere Helper (`mkPill`, `mkButton`, `mkField`, `mkPageHeader`,
`shellDesktop`, `shellMobile`, `mkChip`, `dumpShape`) sind im Storage
vorhanden; `dumpShape(s, depth)` liest Text über `.characters`.
Koordinaten sind absolut (Kind-Position = Board-Position + Offset);
`width`/`height` sind getter-only → `resize(w, h)` verwenden; leere
Textinhalte substituiert `mkText` durch ein Leerzeichen. Boards idempotent
neu bauen: vorher `page.findShapes({ name })` → `remove()`.

Design-Tokens: `docs/design-tokens/gewerk.tokens.json` bzw. `:root` in
`app.css` (Inter/IBM Plex Mono, Farben light/dark, spacing 4–48,
radius 4/8/12/999). Shell-Muster: Nav-Leiste 80px `#fafafa` mit 1px-Trenner,
Probleme-Aside 340px, Inhalt ab x=112 (32px Padding), Karten `#fafafa` mit
1px `#d4d4d4` und radius 12, Buttons 180×44.

Falls der Penpot-Zugang in einer Session nicht verfügbar ist: Design-Schritt
als offen in der Coverage benennen und mit Code fortfahren — nicht blockieren.

## 6. Verifikation (nach jedem Block)

```sh
go build ./...
go test ./internal/ui/ ./internal/registry/
cd storybook && env -u LD_LIBRARY_PATH npm test
cd storybook && env -u LD_LIBRARY_PATH npm run build
```

Danach Coverage-Matrix prüfen: Zeile des Blocks aktualisiert, offene Punkte
benannt, Katalogstand gezählt und gesetzt. Die visuelle Regression
(`npm run test:visual`) ist kein CI-Gate und hat für neue Stories keine
Baselines — das als offenen Punkt benennen, nicht still schießen.
