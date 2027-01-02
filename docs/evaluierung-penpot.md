# Evaluierung: Penpot als Design-Werkzeug für gewerk

- Datum: 2026-12-23
- Status: historisch; der Workflow ist seit [ADR 0034](adr/0034-design-system-workflow.md) entschieden
- Anlass: Soll Penpot den Design-Workflow des Projekts unterstützen?

> Dieses Dokument hält die ursprüngliche Evaluierung fest. Verbindlich sind
> heute [ADR 0034](adr/0034-design-system-workflow.md) für den Workflow,
> [ADR 0037](adr/0037-lokale-design-werkbank.md) für den lokalen Betrieb und
> die [Design-System-Coverage](design-system/coverage.md); die folgende
> Code-first-Empfehlung beschreibt nur den damaligen Entscheidungsstand.

## Zusammenfassung

Penpot ist ein Open-Source-Werkzeug für UI/UX-Design und interaktive
Prototypen (Lizenz MPL 2.0, Alternative zu Figma). Es passt inhaltlich gut zu
gewerk, weil das Projekt eine Frontend-Spec und eine HTML-Template-Basis hat
und Designs damit visuell entworfen und mit CSS/SVG an den Code übergeben
werden können. **Empfehlung: Als optionales Design-Werkzeug evaluieren, nicht
als Pflicht im Build.** Ein Pilot an einer Seite (etwa der Sprint-Startseite)
zeigt den Nutzen, bevor über Self-Hosting oder einen festen Workflow
entschieden wird.

## Kurzprofil

| Aspekt | Lage |
|---|---|
| Lizenz | MPL 2.0 (Open Source) |
| Einsatz | UI/UX-Design, Wireframes, interaktive Prototypen, Kollaboration |
| Hosting | gehostet (penpot.app) oder selbst gehostet (Docker Compose/Kubernetes) |
| Self-Hosting | Docker-Stack: Frontend, Backend, Exporter, PostgreSQL, Redis; mind. 2 CPU, 4 GB RAM |
| Design zu Code | Inspect-Panel liefert echtes CSS, SVG und Layout; Exporter für PNG/SVG/PDF |
| Extendbarkeit | Plugin-System, offene API, MCP-Server |

## Passung zum gewerk-Workflow

Im heutigen Workflow entsteht das Design direkt im Code: Go-`html/template`,
eingebettetes htmx, handgeschriebenes CSS (`internal/ui/`). Die Spec
(`docs/superpowers/specs/2026-11-28-frontend-design.md`) beschreibt Struktur
und Verhalten, nicht das visuelle Design.

Penpot ergänzt das um einen visuellen Entwurfsschritt:

- **Wireframes und Prototypen** lassen sich mit Nicht-Entwicklern
  besprechen, bevor sie ins Template gehen.
- **Inspect/Export** liefert CSS und SVG, die in die Templates und das
  Stylesheet übernommen werden können (Developer Handoff).
- **Design-Tokens und Komponenten** können die wiederkehrenden Bausteine
  (Leiste, Karten, Formulare) konsistent halten.

Grenzen:

- Es gibt **keinen automatischen Export nach Go-Templates**. Der Übertrag
  Design → HTML/CSS bleibt ein manueller Schritt; Penpot ersetzt das
  Template-System nicht.
- Penpot ist auf **Team-Kollaboration** ausgelegt. Für ein Einzelprojekt ist
  der Nutzen kleiner als in einem Design-Team.
- Self-Hosting bringt Betrieb (Docker-Stack, PostgreSQL, Redis, Exporter)
  mit, der für ein einzelnes Projekt überdimensioniert wirkt.

## Betriebsmodelle

| Modell | Aufwand | Wann sinnvoll |
|---|---|---|
| Gehostet (penpot.app) | niedrig; kostenlos mit Limits | Zum Evaluieren und für erste Prototypen |
| Self-hosted (Docker) | mittel; laufender Betrieb | Wenn Designs intern bleiben müssen oder teamintern genutzt wird |

## Historische Empfehlung und nächste Schritte

1. **Pilot:** Eine Seite (Vorschlag: `/` Sprint-Startseite oder `/board`) in
   Penpot entwerfen und mit dem bestehenden Template vergleichen — Nutzen und
   Übertragbarkeit des Hand-offs prüfen.
2. **Entscheidung:** Erst nach dem Pilot über einen festen Workflow oder
   Self-Hosting entscheiden. Bis dahin bleibt der Code-first-Workflow der
   Standard.

Der Pilot ist inzwischen fortgeschritten. ADR 0034 legt den design-first
Workflow mit Storybook-Abgleich und produktiver Gegenprobe fest; Self-Hosting
ist in dieser historischen Evaluierung weiterhin nicht Teil der Entscheidung.
Die spätere, akzeptierte ADR 0037 erlaubt den lokalen Betrieb ausdrücklich
und ist dafür maßgeblich.

## Praxistest (2026-12-23)

Getestet mit der gehosteten Version (penpot.app) über den gehosteten
MCP-Server, gesteuert von Vibe per `execute_code` (JavaScript in der
Penpot-Plugin-Umgebung).

Funktionsfähig:

- **MCP-Anbindung:** Server-URL + Token in der Vibe-Config, Plugin im
  Browser verbunden; Teams, Projects und Files lassen sich auflisten und
  Files öffnen.
- **Token-System:** Token-Set anlegen und Tokens der Typen `color`,
  `spacing`, `fontSize` hinzufügen; Token-Bindung an Shapes
  (`applyToken`) löst den Fill mit dem Token-Wert auf.
- **Components:** `createComponent` macht Boards zu Library-Components.
- **Prototyp:** Boards anlegen und `addInteraction("click", navigate-to)`
  verbindet Screens.
- **Export:** `generateMarkup` liefert HTML-Struktur,
  `generateStyle` liefert CSS mit aufgelösten Token-Werten.

Erkenntnisse und Fallstricke:

- Der Export ist generisches HTML/CSS/SVG — keine eigenen Web Components
  oder Framework-Components. Für Go-`html/template` ist das der passende
  Weg; Web Components bräuchten einen eigenen Generator.
- Änderungen sind asynchron: `waitForLayoutUpdate` kann in ein Timeout
  laufen; Reads direkt nach einer Änderung können den alten Stand
  liefern.
- `fontSize` nimmt eine Zahl, nicht `"14px"`; Token-Werte für
  `spacing`/`fontSize` nehmen Strings wie `"8px"`.
- Shapes hängen am `penpot.root` („Root Frame"), nicht an
  `currentPage.children`.

## Quellen

- Penpot-Projekt: https://github.com/penpot/penpot
- Self-Hosting (Docker): https://help.penpot.app/technical-guide/getting-started/docker/
- Penpot: https://penpot.app/
- MCP-Server: https://help.penpot.app/mcp/
