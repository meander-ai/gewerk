# ADR 0036 — Zentrale Projekte: Zustand löst sich vom Repo

- Status: experimentell (Feature-Branch `feature/standalone-app`)
- Datum: 2026-01-02
- Betrifft: HANDOVER.md §2 (Invarianten 1–3), §3 (Verzeichnislayout), §4.9

## Kontext

gewerk bindet den Zustand heute an das Git-Repo: `.gewerk/` liegt in der
Projektwurzel, `FindRoot` sucht aufwärts danach. Das hat Vorteile (git-diffbar,
Team-Sync), erzeugt aber einen Zielkonflikt für einen Menschen, der parallel am
Code (in Branches) und an Tasks (auf main) arbeitet: beide schreiben in
denselben Baum, Merge-Konflikte sind vorprogrammiert.

Dieser ADR erprobt ein zweites Betriebsmodell neben dem bestehenden: **Projekte
mit zentralem Zustand**, die nicht in einem Repo liegen. Der repo-gebundene
Modus bleibt unverändert der Default und vollständig funktionsfähig.

## Entscheidung

### Ablage

```
~/.gewerk/                          # GEWERK_HOME überschreibt (Tests)
├── projects.json                   # Registry: Name → Pfad, Workspace, Meta
├── active                          # Name des aktiven Projekts (Klartext)
└── projects/
    └── <name>/                     # Projektwurzel (entspricht bisher Repo-Root)
        └── .gewerk/                # unverändertes Layout aus §3
            ├── config.json
            ├── tasks/
            ├── events/
            └── ...
```

Die Projektwurzel eines zentralen Projekts trägt weiterhin ein `.gewerk/`.
Die Invariante "Root ist das Verzeichnis, unter dem `.gewerk/` liegt" bleibt
damit für **alle** vorhandenen Codepfade wahr (`Project.Dir()`,
`config.Load`, `event.NewStore`, `rundir.go`, Gates mit `${root}`). Eine
Verflachung (`projects/<name>/` ohne inneres `.gewerk/`) wäre möglich, ist
aber ein eigener, größerer Eingriff und nicht Gegenstand dieses Experiments.

### Auflösung (FindRoot)

Reihenfolge in `engine.FindRoot`:

1. `GEWERK_ROOT` — unverändert, härteste Überschreibung.
2. Aufwärts-Suche nach `.gewerk/` — unverändert, repo-gebundener Modus.
3. **Neu:** aktives zentrales Projekt aus der Registry, falls vorhanden.
4. Sonst der bisherige `NOT_INITIALIZED`-Fehler.

Folge: In einem Verzeichnis ohne Repo-Projekt wirken Kommandos auf das
aktive zentrale Projekt. Das ist gewollt (Standalone-Nutzung überall am
Rechner), ändert aber das bisherige Fehlerverhalten — deshalb experimentell.

### Registry und Workspace-Verknüpfung

`projects.json` ordnet jedem Namen einen Eintrag zu:

```json
{
  "projekte": {
    "mein-projekt": {
      "root": "/home/user/.gewerk/projects/mein-projekt",
      "workspace": "/home/user/Projekte/mein-code",
      "created": "2026-01-02T10:00:00Z"
    }
  }
}
```

`workspace` ist optional und nennt das Code-Repo, zu dem das Projekt gehört.
Ohne Verknüpfung entfallen alles, was Code braucht: `cmd`-Gates, Runner,
Worktrees (ADR 0013). Task-Pflege, Board, Kontext-Rendering laufen ohne
Workspace uneingeschränkt — der Zustand ist dann vollständig unabhängig vom
Git-Status, genau der Zweck des Experiments.

### Kommandos

Vier neue Kommandos, alle `NeedsProject: false` (sie verwalten Projekte erst):

- `project create <name> [--workspace <pfad>]` — legt Projekt an (scaffold),
  trägt es in die Registry ein; das erste Projekt wird aktiv.
- `project list` — alle Projekte, aktives markiert, mit Workspace-Angabe.
- `project use <name>` — setzt das aktive Projekt.
- `project remove <name>` — entfernt den Registry-Eintrag; das Verzeichnis
  bleibt auf der Platte (kein Datenverlust durch ein Kommando).

### scaffold ohne Git

`scaffold.Init` schreibt heute `.gitignore`-Einträge und `.gitkeep`-Dateien —
beides setzt ein Git-Repo voraus. Künftig nur noch, wenn `<root>/.git`
existiert. Für repo-gebundene Projekte ändert sich nichts.

## Was bewusst offen bleibt

- **Keine UI-Änderung.** `gewerk ui` serving das aktive Projekt funktioniert
  über den vorhandenen Pfad. Ein Projekt-Switcher in der Oberfläche ist ein
  eigener Schritt.
- **Keine native Verpackung** (Wails/Lorca). Die Packaging-Frage ist von der
  Datenhaltungsfrage unabhängig und wird separat entschieden.
- **Workspace-Auflösung zur Laufzeit** (Gates automatisch im verknüpften
  Repo ausführen) ist vorbereitet über das Registry-Feld, aber nicht
  verdrahtet; `GEWERK_WORKSPACE` bleibt der bisherige Mechanismus.
- **Synchronisation/Backup** der zentralen Ablage ist nicht Gegenstand.

### Nachtrag 2026-01-02: Workspace-Verdrahtung und Desktop-App

Drei Ergänzungen, die aus dem PoC eine benutzbare App machen:

**Workspace-Verdrahtung.** `workspace.WorkspaceFor(root)` löst den
verknüpften Code zu einer Projektwurzel auf. `engine.codeWorkspace` fragt
sie nach `GEWERK_WORKSPACE` ab: Die Umgebung behält ihren restriktiven
Vorrang (ADR 0013), die Registry-Verknüpfung darf dagegen außerhalb der
Projektwurzel liegen — sie wurde vom Nutzer selbst angelegt und ist eine
andere Vertrauensstufe als eine Prozessumgebung. Runner erben den Default
über `req.Workspace = p.codeWorkspace()`, und Worktree-Isolation entsteht
am Code-Ort statt zwingend an `p.Root`, weil nur dort ein Git-Repo liegt.
Verifiziert mit einem `cmd`-Gate, dessen Markerdatei nur im verknüpften
Repo liegt: Mit Marker passiert der Übergang, ohne scheitert er.

**projectlock ohne Repo.** Die Sperren schreiben ihre `.gitignore`-Einträge
nur noch, wenn `<root>/.git` existiert — dasselbe Muster wie `scaffold.Init`.
Das Sperren selbst (flock) funktioniert ohne Git unverändert.

**Desktop-App (`gewerk desktop`).** Das Paket `internal/desktop` ist eine
Hülle um die bestehende UI, kein Umbau: Eigene Routen sind nur `/` (Einstieg),
`/projekte` (Übersicht) und `/open` (Projektwahl per Cookie); alles andere
delegiert an den `ui.Server` des gewählten Projekts, pro Wurzel einmal gebaut
und zwischengespeichert. Das Fenster ist der App-Mode des installierten
Chromium (`--app=URL` mit eigenem `user-data-dir`, damit kein Tab im
laufenden Browser entsteht). Eine Webview-Bibliothek (Wails) bleibt eine
Option und würde dieselbe Server-Schicht nutzen.

**Umgebungs-Neutralisierung.** `ui.Server.context` ruft `engine.FindRoot`,
und das wertet `GEWERK_ROOT` mit härtestem Vorrang aus. Geerbt aus der
startenden Shell würde es jeden Projekt-Handler auf dasselbe Verzeichnis
lenken; `GEWERK_WORKSPACE` täte dasselbe für den Code-Ort. Die App räumt
beide beim Start ab (`neutralisiereUmgebung`) und löst Projekt und Code
selbst auf — pro Projekt, nicht global. Unter `gewerk ui` bleiben beide
Variablen unverändert gültig.

**Installiert als `gewerk-standalone`** (Binary unter `~/.local/bin`,
Desktop-Eintrag `gewerk-standalone.desktop`), damit eine bestehende
`gewerk`-Installation unangetastet bleibt.

### Nachtrag 2026-01-02, später: native App mit Wails

Das Modul `desktop-wails/` baut die App als echte native Anwendung
(System-Webview statt Chromium). Drei Entscheidungen daraus:

**Eigenes Modul.** Wails zieht cgo/webkit2gtk-Abhängigkeiten mit, die im
Hauptmodul `go build ./...` und `go test ./...` brechen würden. Das Modul
heißt `github.com/meander-ai/gewerk/desktop-wails` — erst dieser Name
macht die internal-Importe regelkonform (die Prüfung folgt dem Importpfad,
nicht dem Dateisystem), die replace-Direktive bindet `../` ein.

**Brücke statt wails://-Oberfläche.** Erprobt und verworfen wurde, die
bestehende UI direkt über den AssetServer unter `wails://` zu serven:
Ressourcen über absolute Pfade laden dort korrekt (nachgewiesen mit
`/static/app.css -> 200`), aber die Webview folgt keinen HTTP-Redirects
(`GET / -> 303` blieb ohne Folgeanfrage). Da die UI für HTTP gebaut ist
(Redirects, htmx, SSE), startet die App stattdessen den bekannten
localhost-Server der Hülle, und ein JavaScript-Einzeiler navigiert die
Webview beim Start dorthin. Verifiziert bis in den Schreibpfad: Übersicht,
Projektwahl mit Cookie, Board, API lesend und schreibend, statische
Ressourcen — alles über den Server der laufenden nativen App.

**Build-Tags.** `webkit2_41` für das installierte webkit2gtk-4.1 und
`production`, das sonst das wails CLI setzt; ohne es verweigert Wails zur
Laufzeit den Start. Beides steht in desktop-wails/README.md.

**Installation.** Die native App liegt als `~/.local/bin/gewerk-desktop`
und trägt den Menüeintrag "gewerk Standalone"; die Chromium-Variante
bleibt als `gewerk-standalone desktop` per CLI erhalten. `desktop.
NeutralisiereUmgebung` ist für beide Varianten exportiert.

### Nachtrag 2026-01-02, dritte Runde: Navigation, nativer Dialog, Käfig

**Projektwechsel aus der Board-Navigation.** `ui.Server.UebersichtURL` ist
optional: Nur gesetzt verlinkt die Leiste zusätzlich auf die Übersicht (⇄).
Die Desktop-Hülle setzt `/projekte`, `gewerk ui` im Repo bleibt unverändert.

**Nativer Workspace-Dialog.** `workspace.SetWorkspace` plus CLI-Kommando
`project workspace` verknüpfen den Code-Pfad nachträglich. Die Wails-App
öffnet über `POST /nativ/workspace-dialog` den Verzeichnis-Dialog des
Systems (`runtime.OpenDirectoryDialog`) und trägt die Auswahl ein. Bewusst
HTTP statt JS-Binding: Die Oberfläche läuft über localhost, dort gibt es
keine wails://-Bindings; der Endpunkt nutzt den Fenster-Kontext im selben
Prozess. Die Übersicht zeigt den Knopf nur bei gesetztem `NativeDialoge`.

**Permit-Käfig.** Der Runner setzt `GEWERK_WORKSPACE` bereits aus dem
aufgelösten Workspace — die Kette war dort also schon geschlossen. Die
Lücke war der direkte Aufruf ohne Runner-Umgebung: Dann wäre allein der
Zustands-Root Basis und jeder Code-Pfad läge "draußen". `permitWorkspace`
fragt deshalb bei leerer Angabe die Registry ab; die Umgebung behält den
Vorrang, und an den Regeln (Scope-Muster, Deny-Liste) ändert sich nichts.
Repo-Projekte und zentrale Projekte ohne Verknüpfung fallen unverändert
auf das bisherige Verhalten zurück.

**Test-Isolierung.** `TestUpdateOhneProjekt` hing seit dem FindRoot-
Fallback von der echten Ablage ab und ist jetzt wie die anderen
"ohne Projekt"-Tests über `GEWERK_HOME` hermetisch.

**Weiter offen:** nichts aus dieser Liste. Der modale native Dialog ist
nicht automatisierbar und wird von Hand geprüft; Routing und CLI-Pfad
sind getestet.

## Konsequenzen

- Positiv: Tasks sind unabhängig vom Git-Status änderbar; mehrere Boards
  parallel auf einem Rechner; `gewerk ui` ohne Repo-Kontext.
- Negativ: Wer im Standalone-Modus in einem fremden Verzeichnis Kommandos
  aufruft, wirkt auf das aktive Projekt statt auf einen Fehler zu stoßen.
  Die Invocation über `GEWERK_ROOT` oder innerhalb eines Repo-Projekts hat
  weiterhin Vorrang.
- Die Invarianten aus §2 bleiben im Kern erhalten: Event-Log ist die Wahrheit
  (jetzt eben zentral), nur die CLI schreibt Zustand, Schema gehört dem
  Framework. Geändert ist allein *wo* die Dateien liegen, nicht *wie* sie
  geführt werden.
