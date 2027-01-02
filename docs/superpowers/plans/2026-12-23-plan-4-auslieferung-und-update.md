# Plan 4 — Auslieferung: Releases, Installation und `gewerk update`

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** gewerk lässt sich per `curl | sh` installieren und mit `gewerk update` auf das neueste Release bringen; das Update führt das aktuelle Projekt automatisch auf die neue Schemaversion nach — berichtet, nicht stumm, und nur auf sauberem Git-Baum.

**Architecture:**
- Releases entstehen in GitHub Actions bei Tag `v*`: vier cross-kompilierte Binaries (linux/darwin × amd64/arm64), `checksums.txt` (sha256) und `install.sh` als Assets.
- `scripts/install.sh` erkennt OS/Arch, lädt Tarball und Prüfsummen, verifiziert und installiert nach `~/.local/bin`. Idempotent, mit `--version` pinbar (Rollback-Weg).
- `gewerk update` ist ein Registry-Kommando (`NeedsProject: false`, `CLIOnly`, weist Rollen ab wie `migrate`). Es lädt über die GitHub-API, verifiziert die sha256, ersetzt die eigene Binary atomar (Temp-Datei + `rename`) und startet die **neue** Binary für die Migrationsphase als Kindprozess mit `--json`.
- Die Migrationsphase zeigt den Bericht des Trockenlaufs und schreibt nur, wenn `.gewerk/` keine uncommitteten Änderungen trägt — das Repo ist die Transaktion (ADR 0020).

**Tech Stack:** Go (Standardbibliothek: `net/http`, `crypto/sha256`, `archive/tar`, `compress/gzip`, `os/exec`), POSIX `sh` für das Install-Skript, GitHub Actions.

**Spec:** [ADR 0029](../../adr/0029-auslieferung-installation-und-update.md). Baut auf [ADR 0020](../../adr/0020-migrate-schritte-als-daten-dokumente-statt-strukturen.md) (`migrate`, Fehlercodes, „ohne Projekt, mit Absicht") und dem Registry-Muster aus Plan 3.

## Global Constraints

- **Invarianten aus HANDOVER §2.** Nur die CLI schreibt Zustand; `update` ist `CLIOnly`, damit das Board (HTTP) niemals ein Selbst-Update auslöst.
- **Kein Netz zur Laufzeit außer auf ausdrücklichen Befehl** (Geist von ADR 0027). Kein Hintergrund-Auto-Update, kein Versions-Polling.
- **Standardbibliothek nur** (ADR 0001). Auch das Tarball-Entpacken läuft über `archive/tar` + `compress/gzip`, nicht über einen Prozess.
- **Beide Basis-URLs sind für Tests überschreibbar** (`GEWERK_UPDATE_URL` für die API, `GEWERK_BASE_URL` im Skript). Kein Test ruft je die echte Release-Seite auf.
- Texte, Kommentare und Meldungen auf Deutsch, im Stil des Repos.
- Jede Task endet mit `go test ./...` grün und einem Commit. `.superpowers/` wird nie committet. Die ursprünglich angenommene Unversioniertheit von `docs/design-tokens/` ist durch [ADR 0034](../../adr/0034-design-system-workflow.md) ersetzt; `gewerk.tokens.json` ist versioniert. Dennoch nur einzelne Dateien hinzufügen, nie `git add -A`.

**Rulings dieses Plans:**

- **R-A: Die Version wandert nach `internal/version`.** `const Version` in `internal/cli` wird zu `var Number` in einem eigenen Package; injiziert wird per `-ldflags -X github.com/meander-ai/gewerk/internal/version.Number=<version>`. Grund: Die Registry darf `internal/cli` nicht importieren (Importzyklus), das Update-Kommando braucht die Version aber.
- **R-B: Asset-Namen.** `gewerk_<version>_<os>_<arch>.tar.gz` (Version ohne führendes `v`), dazu `checksums.txt` im `sha256sum`-Format und `install.sh`. Das Tarball enthält genau eine Datei: die Binary `gewerk`.
- **R-C: `gewerk update [--check]`.** `--check` vergleicht nur die Versionen und lädt nichts. Ist die installierte Version aktuell oder neuer, ist das kein Fehler, sondern eine Meldung.
- **R-D: Die Migrationsphase läuft in der neuen Binary.** Der alte Prozess darf nicht auf eine Version migrieren, die er nicht lesen kann (ADR 0020).Gestartet wird die neue Binary als Kindprozess mit `migrate --json`; der Envelope wird geparst. Der Trockenlauf liefert den Bericht (die `reasons` von `MIGRATION_PENDING`), geschrieben wird mit `migrate --write --json` nur bei sauberem `.gewerk/`-Baum. Außerhalb eines Projekts wird die Phase übersprungen — mit Hinweis, nicht als Fehler. Schlägt das Schreiben fehl, trägt der Fehler des Update-Kommandos Code, Hint und Reasons des Kindprozesses weiter, mit dem Zusatz, dass die Binary bereits aktuell ist.
- **R-E: Ersetzen atomar, Windows verweigert.** Temp-Datei im selben Verzeichnis wie die Binary, dann `rename`. Unter Windows ist eine laufende `.exe` gesperrt; das Kommando weist dort mit Begründung ab, statt es zu versuchen.
- **R-F: Alle vier Ziele cross-kompilieren auf einem Runner.** `CGO_ENABLED=0` auf `ubuntu-latest` für die ganze Matrix — reines Go, kein cgo (auch das optionale SQLite ist cgo-frei). Das vermeidet das Raten von macOS-Runner-Labels.
- **R-G: Prüfsumme vor dem Anfassen.** Ein Download, dessen sha256 nicht zu `checksums.txt` passt, wird verworfen; die bestehende Binary bleibt in jedem Fehlerfall unangetastet.

## Review Focus

1. **Prüfsummenverletzung:** Die installierte Binary bleibt byte-identisch, der Fehler trägt `UPDATE_FAILED` mit Handlungsanweisung. Test in Task 2 und 5.
2. **Schmutziger `.gewerk/`-Baum:** Der Bericht erscheint, geschrieben wird nicht, der Grund wird genannt. Test in Task 5.
3. **Update außerhalb eines Projekts:** Exit 0, Hinweis auf `gewerk migrate --write` in den Projekten. Test in Task 5.
4. **`--check` lädt nichts:** Der Testserver zählt die Requests. Test in Task 5.
5. **Alle vier Cross-Builds** (linux/darwin × amd64/arm64) laufen lokal grün. Verifikation in Task 4.

---

### Task 1: Version injizierbar machen

**Files:**
- Create: `internal/version/version.go`
- Modify: `internal/cli/cli.go` (`const Version` → `version.Number`)
- Modify: `internal/cli/cli_test.go` (`TestVersion`)
- Test: `internal/version/version_test.go`

**Interfaces:**

```go
// package version
// Number ist die Version des Programms. Sie wird im Release-Build per
// -ldflags -X github.com/meander-ai/gewerk/internal/version.Number=<version>
// injiziert; ohne Injektion gilt der Entwicklungsstand.
var Number = "0.25.0"
```

- [x] **Step 1:** `internal/version/version.go` anlegen (Paketkommentar im Stil von `internal/brand`), `cli.go` auf `version.Number` umstellen (Ausgaben in `Run`, `printHelp`).
- [x] **Step 2:** Test, dass `--version` den Wert aus `version.Number` ausgibt und dass ein per ldflags injizierter Wert ankommt (`go build -ldflags -X ...` in den Test oder als Verifikation nach Task 4).
- [x] **Step 3:** `go test ./...` grün.
- [x] **Step 4: Commit:** `git commit -m "Version: injizierbar für Release-Builds (ADR 0029)"`.

### Task 2: Paket `internal/update` — Vergleichen, Laden, Prüfen, Ersetzen

**Files:**
- Create: `internal/update/update.go`, `internal/update/update_test.go`
- Modify: `internal/brand/brand.go` (`EnvUpdateURL`, `DefaultUpdateURL`)
- Modify: `internal/engine/engine.go` (`CodeUpdateFailed = "UPDATE_FAILED"`)

**Interfaces:**

```go
// package update
type Asset struct { Name, URL string }
type Release struct {
	Tag    string
	Assets []Asset
}

func Latest(baseURL string) (*Release, error)          // GET <base>/releases/latest, User-Agent Pflicht
func Compare(a, b string) int                           // -1/0/+1; führendes "v" egal, Suffix verliert gegen Release
func (r *Release) Asset(goos, goarch, version string) *Asset // gewerk_<version>_<goos>_<goarch>.tar.gz
func Fetch(url, dest string, maxBytes int64) error     // Download mit Größenlimit
func Verify(path string, checksums []byte, name string) error // sha256 gegen checksums.txt
func Extract(tarball, destDir string) (string, error)   // genau eine Datei "gewerk" → destDir/gewerk
func Replace(exePath, newBinary string) error           // Temp im selben Verzeichnis + rename
```

- [x] **Step 1: Failing tests** — `TestCompare` (v-Präfix, Suffix, Gleichstand), `TestLatestLiestTagUndAssets` (httptest), `TestAssetWähltPlattform`, `TestVerifyErkenntManipulation`, `TestExtractGenauEineBinary`, `TestReplaceAtomar` (Temp-Verzeichnis).
- [x] **Step 2:** Implementieren. `Latest` scheitert mit `UPDATE_FAILED` und Hint bei Netzfehler/HTTP ≠ 200/kaputtem JSON.
- [x] **Step 3:** `go test ./internal/update/ -v` grün, dann `go test ./...`.
- [x] **Step 4: Commit:** `git commit -m "Update: Laden, Prüfen und atomares Ersetzen als Paket"`.

### Task 3: `scripts/install.sh` mit Test gegen lokalen Server

**Files:**
- Create: `scripts/install.sh`
- Create: `internal/update/install_test.go` (package `update_test`; ruft das Skript per `sh` auf)

**Interfaces:**
- Aufruf: `curl -fsSL <base>/releases/latest/download/install.sh | sh` bzw. `sh install.sh [--version <tag>] [--dir <pfad>]`.
- Umgebungsvariablen: `GEWERK_BASE_URL` (Standard `https://github.com/meander-ai/gewerk`), `GEWERK_INSTALL_DIR` (Standard `$HOME/.local/bin`).
- Neuesten Tag auflösen über die weitergeleitete URL von `<base>/releases/latest` (`curl -w '%{url_effective}'`), nicht über JSON-Parsing.

- [x] **Step 1: Failing test** — `TestInstallSkriptInstalliertUndPrüft`: httptest-Server mit Redirect auf `/releases/tag/v9.9.9`, Tarball (enthält ein Faux-`gewerk`-Skript, das `--version` beantwortet) und `checksums.txt`; Skript mit `GEWERK_BASE_URL` und `--dir` aufrufen; installierte Binary existiert, ist ausführbar, meldet die Faux-Version. Zweiter Test: falsche Prüfsumme → Exit ungleich null, nichts installiert.
- [x] **Step 2:** Skript schreiben (POSIX sh, `set -eu`, `uname`-Erkennung, `sha256sum`/`shasum -a 256`, `mktemp -d` + Trap, PATH-Hinweis).
- [x] **Step 3:** Tests grün, `go test ./...` grün.
- [x] **Step 4: Commit:** `git commit -m "Installation: install.sh mit Prüfsummenverifikation"`.

### Task 4: Release-Workflow und Cross-Builds

**Files:**
- Create: `.github/workflows/release.yml`

**Interfaces:**
- Trigger: Tag `v*`. Jobs: `test` (`go test ./...` und `-tags sqlite`), `build` (Matrix vier Ziele, `CGO_ENABLED=0`, `-trimpath -ldflags "-s -w -X …/internal/version.Number=${TAG#v}"`), `release` ( checksums.txt über alle Tarballs, `gh release create` mit Tarballs, `checksums.txt`, `scripts/install.sh`).

- [x] **Step 1:** Workflow schreiben.
- [x] **Step 2:** Verifikation lokal: alle vier Cross-Builds mit demselben ldflags-Aufruf bauen (`GOOS/GOARCH`-Matrix, `CGO_ENABLED=0`), YAML parsbar (python3 yaml oder benzer).
- [x] **Step 3:** `go test ./...` grün.
- [x] **Step 4: Commit:** `git commit -m "Releases: Workflow für vier Plattformen mit Checksummen"`.

### Task 5: Kommando `gewerk update` mit Migrationsphase

**Files:**
- Create: `internal/registry/update.go`, `internal/registry/update_test.go`
- Create: `internal/cli/update_test.go`
- Modify: `internal/registry/registry.go` (Setter `SetExecutable` für Tests, analog `SetUIServer`)

**Interfaces:**

```go
// registry
type UpdateResult struct {
	From, To      string
	Asset         string
	Check         bool // --check: nur verglichen
	UpToDate      bool
	Migration     *MigrationResult
}
type MigrationResult struct {
	Root    string
	Report  []string // was sich ändern würde (Trockenlauf der neuen Binary)
	Written bool
	Skipped string   // Grund, warum nicht geschrieben wurde
	Warning string   // z.B. kein Git-Repo
}
```

Ablauf in `doUpdate`: Rolle abweisen (wie `doMigrate`) → Windows abweisen → `Latest` → `Compare` → bei `--check` oder Aktualität nur berichten → Asset für `runtime.GOOS/GOARCH` suchen (fehlt es: `UPDATE_FAILED` mit Hint auf Quelltext-Installation) → Tarball + `checksums.txt` laden, `Verify`, `Extract`, `Replace` → Migrationsphase: `FindRoot` (fehlt: überspringen mit Hinweis) → Git-Guard (`git status --porcelain -- .gewerk`; kein Repo: Warung, trotzdem schreiben) → neue Binary als Kindprozess `migrate --json` (Bericht) → bei `MIGRATION_PENDING` und sauberem Baum `migrate --write --json`; Kindfehler werden mit Code/Hint/Reasons weitergereicht und um den Zusatz „Binary ist bereits auf "><To>" ergänzt.

- [x] **Step 1: Failing tests** (CLI-Ebene, `internal/cli/update_test.go`): `TestUpdateCheckLädtNichts` (Request-Zähler am Testserver), `TestUpdateIstAktuell`, `TestUpdateInstalliertUndMigriert` (Faux-Binary als Shell-Skript, das Envelope-JSON für `migrate [--write] --json` ausgibt und Aufrufe in eine Datei schreibt; `registry.SetExecutable` zeigt auf eine Kopie im Temp-Verzeichnis), `TestUpdatePrüfsummeVerletzt` (Binary bleibt byte-identisch), `TestUpdateÜberspringtSchmutzigenBaum` (echtes Git-Repo, uncommittete Änderung unter `.gewerk/`), `TestUpdateOhneProjekt`, `TestUpdateWeistRollenAb` (`GEWERK_RUN`/`GEWERK_ROLE`), `TestUpdateOhnePassendesAsset`.
- [x] **Step 2:** Implementieren inkl. `Human`-Renderer (deutscher Bericht: Version, Asset, Migrationsbericht, Überspring-Gründe, Hinweise).
- [x] **Step 3:** `go test ./internal/cli/ ./internal/registry/ -run Update -v` grün, dann `go test ./...` (u.a. `TestJedesKommandoHatEineRoute` muss die neue Route automatisch finden; `CLIOnly` wird im Dispatch abgewiesen — dafür ein Test in `internal/ui` prüfen, ob ein bestehender Test CLIOnly abdeckt, sonst ergänzen).
- [x] **Step 4: Commit:** `git commit -m "Update: gewerk update mit Selbst-Update und Migrationsphase"`.

### Task 6: Doku und ADR-Status

**Files:**
- Modify: `README.md` (Abschnitt „Wenn das Werkzeug sich ändert" nach „Wenn der Vertrag sich ändert": Installation per Skript, `gewerk update`, Ablauf und Reihenfolge Binary-vor-Migration, Rollback)
- Modify: `docs/adr/0029-auslieferung-installation-und-update.md` (Status: akzeptiert; Verweis auf Plan 4)
- Modify: `docs/adr/0020-migrate-schritte-als-daten-dokumente-statt-strukturen.md` (Verweis: Dry-Run-zuerst gilt für den direkten Aufruf; der Update-Pfad nach ADR 0029 schreibt automatisch und berichtet)
- Modify: dieses Plan-Dokument (Checkboxen abhaken)

- [x] **Step 1:** README-Abschnitt schreiben (kurz, im Stil der Nachbarabschnitte, mit Beispiel-Ausgabe).
- [x] **Step 2:** ADR 0029 auf `akzeptiert` setzen, ADR 0020 um den Verweis ergänzen.
- [x] **Step 3:** `go test ./...` grün (README-Golden-Tests, falls vorhanden, mitlaufen lassen).
- [x] **Step 4: Commit:** `git commit -m "Doku: Installation und Update (ADR 0029 akzeptiert)"`.
