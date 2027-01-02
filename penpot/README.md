# Lokale Penpot-Instanz für gewerk

Diese Instanz ergänzt Storybook als **Designquelle**. Sie ersetzt weder
Storybook noch die produktiven Go-Templates. Verbindlich sind
[ADR 0034](../docs/adr/0034-design-system-workflow.md) und
[ADR 0037](../docs/adr/0037-lokale-design-werkbank.md).

| Werkzeug | Lokale Adresse | Verantwortung |
|---|---|---|
| Penpot 2.19.6 | http://127.0.0.1:9001 | Visuelles Design, Komponenten, Tokens und Prototyp-Flows |
| Storybook | http://127.0.0.1:6006 | Katalog, Dokumentation und Verifikation gegen Go/CSS |
| Mailpit | http://127.0.0.1:8025 | Nur lokale, von Penpot erzeugte Test-E-Mails |

## Start, Status und Stopp

Alle gemeinsamen Targets liegen im Repo-Root:

```sh
make design-up
make design-status
make design-down
```

`design-up` startet nur fehlende Werkzeuge. Ein bereits erreichbares
Storybook oder ein vorhandener Container wird anhand seines Status erkannt;
auch während `npm ci` wird nicht doppelt gestartet. Ein gestoppter
projekteigener Container wird wieder gestartet.
`design-down` stoppt den projekteigenen Storybook-Container und den
Penpot-Compose-Stack; einen manuell gestarteten Storybook-Prozess beendet es
nicht. Die benannten Penpot-Volumes für PostgreSQL und Assets bleiben bei
`down` erhalten. Niemals `-v` oder `--volumes` ergänzen, wenn die Designs
erhalten bleiben sollen.

Vorausgesetzt werden Podman mit `podman-compose` oder Docker mit Compose.
Das Makefile wählt passend zu `PODMAN` den Provider und übergibt die
`PODMAN_FLAGS` bei Podman als `--podman-args`; `COMPOSE=...` überschreibt
die Auswahl. Für diesen Btrfs-Host mit dem nativen btrfs-Treiber:

```sh
make design-up PODMAN_FLAGS="--storage-driver=btrfs --root ${HOME}/.local/share/gewerk-podman-storage"
make design-status PODMAN_FLAGS="--storage-driver=btrfs --root ${HOME}/.local/share/gewerk-podman-storage"
make design-down PODMAN_FLAGS="--storage-driver=btrfs --root ${HOME}/.local/share/gewerk-podman-storage"
```

Der Storage liegt bewusst nicht im flüchtigen `/tmp`, damit die Penpot-Volumes
einen Neustart überdauern. Dieselben `PODMAN_FLAGS` auch bei den folgenden
Einzel-Targets und Logs verwenden. Die Images werden mit `--parallel 1`
nacheinander geladen.

Beim ersten Start erzeugt `make penpot-init` beziehungsweise `penpot-up` die
Datei `penpot/.env` aus `.env.example`: mit `chmod 600` und einem zufälligen
512-Bit-Secret. `.env` ist gitignored und muss zusammen mit den Volumes
gesichert werden. Vorhandene `.env`-Dateien werden nicht überschrieben.
Für `penpot-down` und `penpot-logs` ist `.env` nicht zwingend; es wird dann
kein Ersatz-Secret erzeugt. Nach einem Verlust der Datei vor einem erneuten
`penpot-up` die gesicherte `.env` wiederherstellen.

Die Compose-Datei ist auf Penpot **2.19.6** gepinnt, bindet Ports nur an
`127.0.0.1`, deaktiviert Telemetrie und startet Container nicht automatisch
mit der Runtime neu. Sie ist ausschließlich für die lokale Entwicklung
bestimmt, nicht für eine öffentliche Bereitstellung.

Hilfreiche Einzel-Targets:

```sh
make penpot-logs       # Penpot-Logs folgen
make storybook-logs    # Logs des Storybook-Containers folgen
make penpot-down       # nur Penpot stoppen, Volumes behalten
make storybook-down    # nur den projekteigenen Storybook-Container stoppen
```

## Wenn `pasta` mit `/dev/net/tun` scheitert

Storybook verwendet Host-Netzwerk und braucht dafür kein TUN. Das Penpot-
Compose-Netzwerk mit seinen Servicenamen verwendet bei rootless Podman
dagegen `pasta` und benötigt ein funktionierendes TUN-Kernelmodul. Die
vorhandene Gerätedatei `/dev/net/tun` allein genügt nicht. Prüfen:

```sh
python3 -c 'import os; fd=os.open("/dev/net/tun", os.O_RDWR); os.close(fd); print("TUN bereit")'
```

Meldet der Aufruf `errno 19` („No such device“), passt das TUN-Modul nicht
zum laufenden Kernel oder ist nicht geladen. `uname -r` und die installierten
Module unter `/usr/lib/modules` vergleichen; mit Administratorfreigabe kann
`sudo modprobe tun` helfen. Bei einem Kernelwechsel muss gegebenenfalls in
einen Kernel mit passend installierten Modulen neu gestartet werden.

## Cloud-Datei „Startseite Pilot“ migrieren

Die führende Designquelle ist die Cloud-Datei **Startseite Pilot** auf
**Designrevision 317**. Davon getrennt steht die versionierte Token-JSON auf
**Token-Exportrevision 307**. Die lokale Instanz startet leer. Der Umzug ist
erst nach den folgenden Schritten abgeschlossen; bis dahin bleiben
Designrevision 317 in der Coverage und Token-Exportrevision 307 in der
Token-JSON ausdrücklich die Referenzen.

1. **In der Penpot Cloud exportieren:** Im Dashboard das Datei-Menü der
   Datei öffnen und die Download-/Exportoption wählen. Falls verknüpfte
   Libraries vorhanden sind, **„Export file + libraries“** wählen, damit die
   Verknüpfungen mit exportiert werden. Nicht „Treat assets as basic
   objects“ wählen, wenn Libraries erhalten bleiben sollen.
2. **Lokal starten und Konto anlegen:** `make penpot-up` ausführen, nach dem
   Initialisieren http://127.0.0.1:9001 öffnen und ein lokales Konto sowie
   Team/Projekt anlegen. Danach kann in `penpot/.env` bei `PENPOT_FLAGS` das
   Flag `disable-registration` ergänzt und mit `make penpot-up` übernommen
   werden.
3. **Importieren:** Im lokalen Projects-Menü **„Import files“** wählen und
   die exportierte `.penpot`-Datei auswählen. Den Import-Dialog mit Check,
   Upload und Zusammenfassung abwarten. Pro Datei gilt standardmäßig ein
   Limit von 500 MB; bei einer Ablehnung Limits und Logs prüfen, statt den
   Import als erfolgreich zu verbuchen.
4. **Sichtprüfung gegen Designrevision 317 und Token-Exportrevision 307:**
   Seiten, 18 Library-Einträge beziehungsweise 40 logische States, beide
   Token-Sets, Varianten, Prototyp-Interaktionen und Library-Verknüpfungen mit
   [der Coverage-Matrix](../docs/design-system/coverage.md) vergleichen.
   Erst ein vollständig geprüfter Import wird als neue Designquelle
   akzeptiert.
5. **Rücklink zu Storybook ergänzen:** Im lokalen Penpot-Prototyp eine
   Interaktion mit der Aktion **„Open URL“** auf diese Workflow-Story setzen:

   ```text
   http://127.0.0.1:6006/?path=/story/design-workflow-verbindlicher-ablauf--ablauf
   ```

   Die Story verlinkt ihrerseits auf http://127.0.0.1:9001. Diese bewusste
   Designänderung erzeugt eine neue lokale Revision, die festzuhalten ist.
6. **Quellen nachführen:** In
   [`docs/design-tokens/gewerk.tokens.json`](../docs/design-tokens/gewerk.tokens.json)
   `source.instance` von `https://design.penpot.app` auf
   `http://127.0.0.1:9001` und `source.revision` auf die geprüfte lokale
   Revision umstellen. Den Designquellen-Eintrag in der Coverage-Matrix
   ebenfalls umstellen. Anschließend aus `storybook/` `npm test` und
   `npm run build` sowie im Repo-Root `go test ./...` ausführen.
7. **Cloud-Bestand vorerst behalten:** Die Cloud-Datei wird durch diesen
   Prozess nicht gelöscht. Erst nach lokalem Export/Backup und erfolgreicher
   Gegenprobe kann sie als archiviert gelten.

Offizielle Anleitung:
[Export/Import Penpot files](https://help.penpot.app/user-guide/export-import/export-import-files/).

## Read-only Export-Spieß

[`cmd/penpot-export`](../cmd/penpot-export) liest eine lokale `.penpot`-v3-Datei
ohne Browser oder MCP und erzeugt einen deterministischen JSON-Report zu
Tokens, Themes und Library-Komponenten. Aufruf, Formaterkenntnisse, gegengeprüfte
öffentliche Fixtures und Grenzen stehen im
[Export-Spieß](../docs/penpot-export-spike.md). Er ist kein Write-back und
ersetzt die manuelle Migration oben nicht: Kanonische Token-JSON und Coverage
werden dadurch nicht verändert.

## Tokens, Backups und Grenzen

- Die versionierte Token-JSON bleibt der manuelle Austauschstand. Sie nennt
  mit `source.instance` und `source.revision` jetzt eindeutig, welche Penpot-
  Instanz gemeint ist. `storybook/src/tokens.test.js` prüft weiterhin ihre
  Werte gegen die produktiven CSS-Variablen.
- Es gibt **keine automatische Synchronisation** von Penpot nach JSON, CSS,
  Storybook oder Go. Auch der lokale MCP-Container ändert daran nichts.
- Für ein portables Design-Backup regelmäßig dieselbe `.penpot`-Exportfunktion
  nutzen. Für eine vollständige Instanz-Wiederherstellung zusätzlich `.env`
  und die benannten Volumes sichern.
- `make design-down` löscht keine Volumes. Ein separates, ausdrückliches
  Lösch-Target ist bewusst nicht Teil der Werkbank.
- Penpot und Storybook bleiben Entwicklungswerkzeuge. Es gibt keine
  produktive Go-Route, kein Embedding in das Go-Binary und keinen
  automatischen Export nach Go-Templates.
