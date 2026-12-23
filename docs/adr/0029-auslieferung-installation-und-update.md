# ADR 0029 — Auslieferung: Releases, Installation und `gewerk update`

- Status: akzeptiert
- Datum: 2026-12-23
- Umgesetzt in: [Plan 4](../superpowers/plans/2026-12-23-plan-4-auslieferung-und-update.md)
- Betrifft: HANDOVER.md §8 (Migration ab Tag eins), [ADR 0001](0001-runtime.md) (Distribution als einzelne Binary), [ADR 0020](0020-migrate-schritte-als-daten-dokumente-statt-strukturen.md) (`migrate`), [ADR 0027](0027-die-app-lebt-mit-dem-log.md) (eingebettete Assets, kein CDN)
- Folgt aus: [ADR 0001](0001-runtime.md), [ADR 0020](0020-migrate-schritte-als-daten-dokumente-statt-strukturen.md), [ADR 0027](0027-die-app-lebt-mit-dem-log.md)

## Kontext

Installiert wird gewerk bisher aus dem Quelltext (`go build`). Es gibt keine CI,
keine Releases und kein Skript — der Weg des Binaries zum Nutzer ist ein
Handgriff, der bei jedem Update wieder anfällt.

ADR 0001 hat die Verteilung als einzelne statische Binary entschieden. Das
bedeutet für die Auslieferung: Ein Release ist eine cross-kompilierte Binary
pro Plattform, kein Installer-Projekt mit Abhängigkeiten. Die UI ist
eingebettet (ADR 0027), es gibt nichts weiter auszuliefern.

Für die Projekt-Dateien existiert die Migration schon (ADR 0020): `gewerk
migrate` führt Config und Task-Dateien versionsweise nach, trocken ohne
`--write`. Was fehlt, ist die Kopplung der beiden Ebenen: Ein neues Binary
allein aktualisiert kein Projekt, und ein Projekt auf neuer Schemaversion
braucht ein neues Binary. HANDOVER.md §8 gilt dabei für beide Richtungen: Eine
nicht migrierbare Version wäre das Ende des Projekts.

## Entscheidung

### 1. Releases über GitHub Actions

Ein Tag `v*` löst einen Workflow aus, der die Matrix linux/darwin ×
amd64/arm64 baut. Die Version wird per `-ldflags -X` injiziert; dazu wird
`const Version` in `internal/cli` zu einer Variablen (oder wandert in ein
eigenes Package `internal/version`).

Je Plattform liegt ein Asset `gewerk_<version>_<os>_<arch>.tar.gz` beim
Release, dazu `checksums.txt` (sha256, im Format von `sha256sum`) und
`install.sh`.

### 2. Installation per Skript

`scripts/install.sh` liegt versioniert im Repo und wird als Asset am Release
ausgeliefert:

```sh
curl -fsSL https://github.com/meander-ai/gewerk/releases/latest/download/install.sh | sh
```

Das Skript erkennt OS und Architektur über `uname`, lädt das passende Tarball
und `checksums.txt`, verifiziert die Prüfsumme (`sha256sum` unter Linux,
`shasum -a 256` unter macOS) und installiert nach
`${GEWERK_INSTALL_DIR:-$HOME/.local/bin}` — mit Hinweis, falls das Verzeichnis
nicht im `PATH` liegt. Es ist idempotent und mit `--version <tag>` auf eine
bestimmte Fassung pinbar; das ist zugleich der Rollback-Weg.

### 3. Update als Self-Update: `gewerk update`

Das Kommando ist `NeedsProject: false` — wie `migrate` aus derselben
Begründung (ADR 0020, „ohne Projekt, mit Absicht"): Es aktualisiert die global
installierte Binary, nicht ein Projekt.

Der Ablauf:

1. Den neuesten Tag über die GitHub-API lesen (`releases/latest`) und mit der
   eingebauten Version vergleichen.
2. Das passende Asset und `checksums.txt` laden, die sha256-Prüfsumme
   verifizieren.
3. Die Binary atomar ersetzen: in eine Temp-Datei im selben Verzeichnis
   schreiben, verifizieren, per `rename` über den eigenen Pfad legen.
4. Die **neue** Binary per Re-Exec starten (siehe Abschnitt 5).

Die Basis-URL ist für Tests überschreibbar (Umgebungsvariable oder Flag),
damit der ganze Pfad gegen einen lokalen Testserver läuft und nie gegen die
echte Release-Seite.

Es gibt kein Hintergrund-Auto-Update und keinen Netzaufruf zur Laufzeit außer
auf ausdrücklichen Befehl — das folgt dem Geist von ADR 0027: Ein lokales
Werkzeug telefoniert nicht heimlich nach Hause.

Verifiziert wird mit der SHA-256-Prüfsumme aus demselben Release. Eine
Signatur (minisign/cosign, öffentlicher Schlüssel im Skript) ist eine spätere
Ausbaustufe, sobald externe Nutzer da sind.

### 4. Migration nach dem Update — automatisch, aber berichtet

Nach dem Ersetzen führt die neue Binary die Migration des **aktuellen
Projekts** aus: erst den Bericht (was sich je Datei ändern würde), dann
`--write`.

Das weicht bewusst von der Dry-Run-Regel des direkten `migrate`-Aufrufs ab
(ADR 0020): Wer `gewerk update` aufruft, hat das Nachführen der Projekt-Dateien
mit dem Update beauftragt. Die Berichtspflicht bleibt — nichts geschieht
stumm, und `git diff` zeigt hinterher jeden Eingriff.

Ein Schutz bleibt Pflicht: Projekte mit uncommitteten Änderungen unter
`.gewerk/` werden übersprungen und mit Grund gemeldet. Das Repo *ist* die
Transaktion (ADR 0020) — `git diff` prüfen und `git checkout` zurücknehmen
funktioniert nur, wenn der Baum vor der Migration sauber war.

Die Reihenfolge ist verbindlich: erst das Binary aktualisieren, dann
migrieren. Umgekehrt meldet das alte Binary die neuen Dokumente als
`SCHEMA_TOO_NEW`.

Der Scope ist das aktuelle Projekt. Außerhalb eines Projekts aktualisiert
`gewerk update` nur die Binary und weist darauf hin, in den Projekten
`gewerk migrate --write` zu laufen. Eine Projekt-Registry unter
`~/.config/gewerk/`, die alle bekannten Projekte nachführt, ist eine spätere
Ausbaustufe.

### 5. Re-Exec statt Migration durch den alten Prozess

Nach dem Ersetzen läuft der Prozess noch mit dem alten Code — und ein altes
Binary darf nicht auf eine Version migrieren, die es nicht lesen kann (ADR
0020: „ein Programm, das auf eine Version migriert, die es nicht lesen kann,
hat nichts migriert"). Der Migrationsschritt läuft deshalb in der neuen
Binary, die der Update-Prozess per Re-Exec startet.

## Konsequenzen

- `const Version` wird zur per `-ldflags` setzbaren Variablen; Release-Workflow
  (`.github/workflows/`) und `scripts/install.sh` kommen ins Repo.
- Windows bleibt vorerst ausgenommen: Eine laufende `.exe` lässt sich nicht
  selbst ersetzen. Ein Windows-Update bräuchte einen Hilfsprozess; die
  Installation dort läuft über das Zip-Asset von Hand.
- ADR 0020 wird nicht umgeschrieben, aber bei Akzeptanz dieses ADR sollte er
  einen Verweis auf den Update-Pfad erhalten: Dry-Run-zuerst gilt für den
  direkten Aufruf, der Update-Pfad schreibt automatisch und berichtet.
- Rollback nach einer Migration: altes Binary über `install.sh --version
  <tag>` installieren und die Migrationsänderungen per `git checkout --
  .gewerk` zurücknehmen. Ein altes Binary auf migrierten Dokumenten meldet
  `SCHEMA_TOO_NEW` und verweist auf ein neueres Binary.
- Spätere Ausbaustufen, heute nicht vorgebaut: Signatur der Releases,
  Projekt-Registry, Windows-Update, Versionshinweis auf Zuruf
  (`gewerk update --check`).
