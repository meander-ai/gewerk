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
