# ADR 0040 — Die native App aktualisiert sich über denselben Release

- Status: experimentell (Feature-Branch `vibe/desktop-update`)
- Datum: 2027-01-02
- Betrifft: [ADR 0029](0029-auslieferung-installation-und-update.md), [ADR 0036](0036-zentrale-projekte-ohne-repo.md), `.github/workflows/release.yml`, `internal/update`, `desktop-wails`

## Kontext

[ADR 0029](0029-auslieferung-installation-und-update.md) ließ `gewerk update` die eigene Binary
e Atomar ersetzen — aber nur die, aus der der Befehl läuft. Die native App
(`gewerk-desktop`, eigenes Wails-Modul aus ADR 0036) blieb außen vor, aus
drei Gründen: der Mechanismus ersetzt definitionsgemäß die laufende Binary,
der Release-Workflow baute keine Desktop-Assets, und `update` ist
`CLIOnly` — „das Board (HTTP) darf niemals ein Selbst-Update auslösen".

Zugleich hat die App mit `/nativ/workspace-dialog` ein erfahrenes Muster
für native Fähigkeiten: ein HTTP-Endpunkt unter `/nativ/` im selben Prozess
wie das Fenster, der dessen context für native Dialoge benutzt — bewusst
statt Wails-JS-Bindings, weil die Oberfläche über den localhost-Server
läuft und dort keine Bindings existieren.

## Entscheidung

**Ein Release trägt beide Binary-Familien.** Der Workflow legt je Plattform
ein `gewerk-desktop_<version>_<os>_<arch>.tar.gz` neben das CLI-Asset;
`checksums.txt` deckt alle Tarballs ab. Ein zweiter Release-Track ist
bewusst verworfen: Versionen von CLI und App bleiben so synchron, und
`releases/latest` bleibt für beide Updater eindeutig.

**Die App aktualisiert sich über `/nativ/update`.** Der Endpunkt folgt dem
Muster aus `/nativ/workspace-dialog`: POST, Fenster-context, nativer
Dialog. „Update suchen…" in der Projekt-Übersicht prüft das neueste
Release (`internal/update.Check`), fragt nativ nach, installiert
(`internal/update.Install`: laden, sha256 gegen `checksums.txt`, entpacken,
atomar ersetzen) und startet die App neu. Die Orchestrierung liegt in
`internal/update` und ist gegen einen faux Release getestet; die
Wails-Schicht hält nur Dialoge und Neustart.

**Die HTTP-Grenze aus ADR 0029 bleibt gewahrt.** `/nativ/` wird allein im
Mux der nativen App gemountet (`desktop-wails/main.go`), nicht im
Board-Handler: Task-Inhalte und Web-Seiten erreichen den Endpunkt nicht.
Auslöser ist ein Mensch in der App, kein Web-Inhalt. Unter Windows bleibt
das Ersetzen einer laufenden .exe verboten (wie bei der CLI).

## Konsequenzen

- CLI und App lassen sich mit demselben Tag releasen und bleiben
  versionsgleich; der Desktop-Updater filtert am Release nach seinem
  Asset-Namen.
- `internal/update` ist um Asset- und Binary-Namen parametrisiert
  (`AssetFor`, `ExtractAs`); `Asset` und `Extract` delegates unverändert
  für die CLI. Die CLI-eigene Orchestrierung in `registry.doUpdate`
  (mit Migrationsphase) ist noch nicht zusammengeführt — Folge-Schritt.
- Der erste Release mit Desktop-Assets validiert die Runner-Namen des
  Workflows (Intel-Mac-Runner, `ubuntu-24.04-arm`) und die
  Webview-Dev-Pakete auf den Linux-Runnern.

## Was bewusst offen bleibt

- Ein Update-Hinweis beim App-Start (stiller Check mit Badge) statt nur
  auf Knopfdruck.
- Die Zusammenführung der CLI-Orchestrierung (`registry.doUpdate`) mit
  `internal/update.Install`.
