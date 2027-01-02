# Penpot-Export-Spieß (read-only)

- Stand: 2027-01-02
- Status: experimenteller, lokaler Lesespieß; **kein Write-back und keine automatische Synchronisation**
- Einordnung: [ADR 0034](adr/0034-design-system-workflow.md), [ADR 0037](adr/0037-lokale-design-werkbank.md)

## Zweck

`cmd/penpot-export` liest eine lokal vorliegende **`.penpot`-v3-Datei**
(ZIP mit `manifest.json`) ohne Browser, Penpot-Konto, MCP-Session oder
laufende Penpot-Instanz. Er erzeugt einen deterministischen JSON-Report mit

- Manifest-Quelle (`generatedBy`, `refer` beziehungsweise älterem `referer`)
  und Library-Relationen,
- Dateimetadaten,
- Token-Sets als flache, punktnotierte Pfade einschließlich `$type`-Vererbung,
  Werten, Beschreibungen und als Alias erkannten, **unaufgelösten**
  Referenzen,
- Themes einschließlich der rohen `selectedTokenSets`, der enabled-Sets sowie
  `tokenSetOrder`, `activeSets` und `activeThemes`,
- Library-Komponenten mit Metadaten, Varianten und `deleted`-Kennzeichen.

Das Ausgabeformat heißt `gewerk/penpot-export-spike-v1`; `containerVersion: 3`
bezeichnet das `.penpot`-Containerformat, nicht die Penpot-Cloud-Revision.

Der Spieß ist bewusst ein **Export-, nicht ein Synchronisationswerkzeug**:
Er schreibt weder in das Quellarchiv noch in Penpot, CSS, Go, Storybook,
`docs/design-tokens/gewerk.tokens.json` oder die Coverage-Matrix.

## Aufruf

Im Repo-Root:

```sh
go run ./cmd/penpot-export \
  -file /pfad/Startseite-Pilot.penpot \
  -out /tmp/startseite-pilot.report.json
```

Ohne `-out` erscheint der Report auf stdout. Eine vorhandene Zieldatei wird
nur mit ausdrücklichem `-force` ersetzt. Quellarchiv und JSON-Ziel dürfen
nicht dieselbe Datei sein; das gilt auch für Symlinks und Hardlinks. `-force`
ist deshalb nur für eine ausdrücklich gewählte JSON-Zieldatei gedacht, niemals
für das Quellarchiv.

Die Standardlimits betragen 64 MiB pro gelesenem JSON-Eintrag, 256 MiB für alle
gelesenen JSON-Daten zusammen, 1000 Dateien im Manifest und 100000 ZIP-Einträge.
Das Gesamtbudget begrenzt bereits den Lesevorgang, nicht erst das fertige
Ergebnis. Ungültige ZIPs,
Legacy-Binärarchive, unbekannte Manifestversionen/-typen, unsichere oder
doppelte ZIP-Pfade, nicht unterstützte Single-Set-/Legacy-Tokenformate sowie
fehlerhafte Token- und Komponentenstrukturen werden abgelehnt.

Gezielte Tests:

```sh
go test ./internal/penpot ./cmd/penpot-export
```

## Formaterkenntnisse und bisherige Gegenprobe

Die öffentlichen Beispieldateien haben gezeigt, dass die vereinfachte
Online-Dokumentation nicht allein als Parsergrundlage ausreicht:

- Reale Multi-Set-`tokens.json`-Dateien haben die Sets **top-level** neben
  `$themes` und `$metadata`. Nur diese beiden Namen sind reserviert; auch ein
  $-präfixierter Set-Name wie `$metrics` wird exportiert. Token-Blätter
  verwenden `$value`, `$type` und optional `$description`; Gruppen können
  `$type` vererben.
- Themes verwenden `selectedTokenSets` mit `enabled`/`disabled`. Sowohl
  `isSource` als auch das ältere `is-source` werden gelesen. Nur `enabled`
  erzeugt die Komfortliste `Theme.Sets`; der Rohstatus bleibt zusätzlich
  erhalten.
- Komponenten liegen unter `files/{file-id}/components/{component-id}.json`.
  `variantId`, `variantProperties` und der `variantName` des Hauptinstanz-
  Roots bleiben erhalten. Für aktive Varianten wird dafür gegebenenfalls nur
  die referenzierte Page-Root-JSON gelesen; für gelöschte Komponenten gilt der
  Penpot-Fallback auf `objects[component-id]`. Gelöschte Komponenten werden
  markiert und nicht als aktiv gezählt.
- Ältere Archive schreiben `referer` statt `refer`.
- Eine Zahl wie `version: 67` in den Dateimetadaten ist **keine** ableitbare
  Cloud-Revision. Der Report erfindet daher keine Revision.

Mit einer unabhängigen Python-`zipfile`/`json`-Gegenprobe wurden die
Reportwerte vollständig abgeglichen:

| Öffentliche Fixture | Beobachtetes Ergebnis |
|---|---|
| `penpot-tokens-starter.penpot` (`penpot/2.9.0-RC8`) | 14 Sets, 582 Tokens, 8 Themes, 4 aktive Themes, 0 Library-Komponenten |
| `svg-attrs-camel-case.penpot` (`penpot/2.19.0-RC1-2-g77c4072b43`) | 4 Komponenten, alle `deleted`, 3 mit Varianten |
| `penpot-library.penpot` (`penpot/2.15.2`) | 2 Dateien, 1 Relation, 1 aktive Komponente `Board`; `referer` |

Die SHA-256-Hashes der Quelldateien waren nach den Läufen unverändert;
wiederholte Exporte waren byte-identisch. Eine Legacy-Binärdatei wurde
erwartungsgemäß mit `zip: not a valid zip file` abgelehnt. Auch das
Überschreiben einer vorhandenen Zieldatei ohne `-force`, identische
Quelle/Ziele und ein Symlink auf das Quellarchiv wurden in echten CLI-Läufen
abgelehnt. Regressionstests decken zusätzlich $-Set-Namen, Page-Root- und
Tombstone-Varianten, Entry-Limits und das vorzeitige Gesamt-Byte-Limit ab.

**Diese öffentlichen Dateien sind keine gewerk-Designquelle.** Sie durften und
dürfen nicht verwendet werden, um die vorhandene
`docs/design-tokens/gewerk.tokens.json` oder `docs/design-system/coverage.md`
zu überschreiben.

## Bewusste Grenzen

Der Spieß löst derzeit **keine** Token-Referenzen und keine Theme-Werte auf.
Er exportiert keine Pages/Shapes, Colors, Typographies, Media oder
Prototyp-Interaktionen und leitet keine Cloud-Revision ab. Komponenten-
Shape-Objekte werden nicht in den Report kopiert; die erwähnte Page-Root-JSON
liefert ausschließlich das Variantenmetadatum. Unbekannte Theme-Stati werden
nicht still als `enabled` interpretiert.

Der Parser zielt auf das beobachtete DTCG-Multi-Set-Format. Single-Set-Bäume
ohne `$themes`/`$metadata` und Legacy-Tokenblätter mit `value`/`type` werden
explizit abgelehnt, statt sie mehrdeutig umzudeuten. Die vereinfachte
Wrapper-Darstellung aus der Online-Doku (`sets`/`themes`/`activeThemes`) ist
ebenso nicht validiert wie ein echter aktueller gewerk-Export.

## Nächster Schritt für „Startseite Pilot“

1. In der Penpot Cloud **Startseite Pilot** einschließlich verknüpfter
   Libraries als `.penpot` exportieren und die Datei lokal ablegen.
2. Den obigen Befehl auf genau diese Datei ausführen und den Report gegen
   **Designrevision 317** sowie die davon getrennte **Token-Exportrevision
   307** und die Coverage-Matrix prüfen. Erst danach ist die Formatannahme
   für den echten gewerk-Bestand belegt.
3. Die Datei lokal importieren und die Sichtprüfung aus
   [`penpot/README.md`](../penpot/README.md) durchführen. Erst nach dieser
   Prüfung `source.instance`/`source.revision` und die Coverage manuell
   umstellen; der Spieß tut das nicht automatisch.

Ein Fork von Penpot, ein Write-back und eine automatische Token-
Synchronisation sind nicht Teil dieses Spießes.
