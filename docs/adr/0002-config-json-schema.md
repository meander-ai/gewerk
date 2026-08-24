# ADR 0002 — Config ist JSON, Typisierung kommt aus JSON Schema

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §4.1, §3
- Folgt aus: [ADR 0001](0001-runtime.md)

## Kontext

§4.1 verlangt „keine eigene DSL" und eine typisierte Config im Stil von
`vite.config.ts`. Der genannte Zweck der TS-Datei ist ausdrücklich begrenzt:
**Autovervollständigung und Typprüfung**. Der kanonische Eingang ist laut
demselben Absatz das serialisierte JSON.

Mit Go als Kern (ADR 0001) würde eine TS-Config bedeuten, dass jeder Nutzer eine
Node-Toolchain im Projekt braucht, nur um eine Datenstruktur zu schreiben — und
zwar genau den Runtime-Ballast, den ADR 0001 vermeiden wollte.

## Entscheidung

`.gewerk/config.json` ist die kanonische Config. Autovervollständigung,
Inline-Dokumentation und Validierung liefert ein **JSON Schema**, auf das die
Datei per `$schema` in der ersten Zeile verweist:

```json
{
  "$schema": "./config.schema.json",
  "version": 1,
  "board": { "states": ["backlog", "ready", "doing", "review", "done"] }
}
```

Jeder verbreitete Editor (VS Code, Zed, Neovim mit LSP, JetBrains) liefert
daraus Vervollständigung und Fehleranzeige beim Tippen — ohne dass im
Nutzerprojekt irgendeine Laufzeitumgebung installiert ist.

Das ist keine Ersatzlösung, sondern erfüllt den in §4.1 genannten Zweck direkt.
§3 listet ohnehin bereits `.gewerk/schema.json` im Verzeichnislayout —
Schema-als-Vertrag ist in diesem Projekt bereits die Hausvokabel.

## Zwei Schemata, klar getrennt

§3 meint mit `schema.json` den **Frontmatter**-Vertrag. Die Config braucht ein
eigenes. Um Verwechslung zu vermeiden:

| Datei | Vertrag über |
|---|---|
| `.gewerk/config.schema.json` | Aufbau von `config.json` (Board, Übergänge, Rollen) |
| `.gewerk/schema.json` | Systemfelder im Task-Frontmatter (§2, Invariante 1) |

Beide werden von `gewerk init` mit ausgeschrieben und tragen eine Version, damit
`gewerk migrate` (§8) ab Tag eins etwas hat, woran es sich orientieren kann.

## Verhältnis zu `defineProject()`

Ein optionales npm-Paket, das `defineProject()` exportiert und `config.json`
erzeugt, bleibt jederzeit nachrüstbar und widerspricht dem hier nicht — §4.1
beschreibt genau dieses Verhältnis („nicht die einzige Eingangstür").
Es ist ausdrücklich **kein** M1-Gegenstand (§10.2: nicht vorbauen).

## Konsequenzen

- Keine Sprachlaufzeit im Nutzerprojekt, nur zum Schreiben von Config.
- Die Config bleibt für Menschen wie für Agenten mit denselben Mitteln lesbar
  und schreibbar — kein Codepfad muss TypeScript auswerten.
- Kommentare fallen weg (JSON kann keine). Erklärungsbedarf wandert damit ins
  Schema (`description`-Felder), wo er auch im Editor sichtbar wird — das ist
  der bessere Ort als eine Kommentarzeile, die nur beim Lesen der Datei hilft.
- Das Schema muss bei jeder Änderung des Config-Vertrags mitgezogen werden.
  Wird durch einen Test abgesichert, der die eingebaute Beispielkonfiguration
  gegen das ausgelieferte Schema validiert.
