# ADR 0030 — KB-Verweise offline vorschlagen (`gewerk kb suggest`)

- Status: akzeptiert
- Datum: 2026-12-31
- Betrifft: HANDOVER.md §4.7 (Kontext-Rendering, KB-Auswahl), [ADR 0009](0009-anbieterkosten-als-gegenprobe.md) (Vorschlagen statt Entscheiden als Muster), [ADR 0017](0017-die-kaskade.md) (die Kaskade als Sichtbarkeitsgrenze)
- Umgesetzt in: `internal/registry/kb_suggest.go`

## Kontext

§4.7 verbietet, dass ein Agent zur Prompt-Bauzeit die KB durchsucht — das
würde die Nicht-Determiniertheit durch die Hintertür wieder einführen. Zugleich
steht dort das Gegenstück als Option: "`gewerk kb suggest` läuft *offline* und
schlägt einem Menschen Verweise vor. Die Entscheidung landet im Dokument, nicht
im Lauf." ADR 0009 hat dasselbe Muster für `pricing learn` bereits geprägt: ein
Kommando rechnet nach und *schlägt vor*, geschrieben wird nur durch einen
Menschen.

Ohne ein solches Kommando bliebe die Pflege der `kb:`-Einträge Handarbeit, und
der Druck, sie dem Agenten zu überlassen, wüchse mit jeder Aufgabe. Mit einem
Kommando, das im Lauf selbst söge, wäre §4.7 dagegen nur ein Versprechen.

## Entscheidung

**`gewerk kb suggest <task> <role>` schlägt vor, es entscheidet nicht.** Das
Kommando ist strikt lesend: kein `--write`, keine Änderung an Task-, Config-
oder anderen Projektdateien, kein LLM, kein Netz. Es lädt Task und
Board-Zustand und gibt eine rangierte Liste mit Begründung aus. Fehlt ein
`kb:`-Schlüssel noch, kommt ein direkt übernehmbarer Block hinzu; bei einem
vorhandenen Schlüssel erfolgt die Übernahme manuell in der vorhandenen
Schreibweise. Die Entscheidung über jeden Verweis bleibt beim Menschen;
`AgentVisible` ist
false, damit die Vorschlagsliste nicht zur Arbeitsanweisung eines Agenten wird.

**Offline und deterministisch.** Das Ranking ist eine reine Funktion aus
Task-Titel/-Text und Dokumentpfad/-titel/-inhalt: Jeder gemeinsame Begriff
zählt dort, wo er im Dokument am stärksten steht (Pfad vor Überschrift vor
Text), Begriffe aus dem Aufgabentitel doppelt. Sortiert wird stabil (Score
absteigend, bei Gleichstand der Pfad aufsteigend), die Zahl der Treffer ist
begrenzt, und jeder Treffer nennt die Begriffe, aus denen sein Score
entsteht. Keine Map-Zufallsreihenfolge, keine Uhr, kein Modell. Zweimal
aufgerufen, antwortet es byte-gleich — das ist getestet, nicht behauptet.

**Die Scope-Grenze ist die der Kaskade, nicht eine neue.** Vorgeschlagen wird
nur, was die Rolle in der Spalte der Aufgabe tatsächlich lesen darf —
dieselbe `Config.Access`-Auflösung wie `context`, inklusive `deny` und
`grant` aus dem Task-Frontmatter (ADR 0017). Vier Ausschlüsse und Filter sind
bewusste Scope-Entscheidungen, keine neuen Rechte:

1. **Bereits in `kb:` referenzierte Dokumente** werden nicht doppelt
   vorgeschlagen (mit demselben `.md`-Fallback wie der `taskRefs`-Layer). Zur
   Entdopplung zählt jeder Treffer der Referenz; die sichtbare Liste
   `already_referenced` enthält aber nur Pfade, die die Rolle lesen darf
   (`CanRead`) — ein Glob wie `docs/**` darf keine deny- oder
   grant-ausgeschlossenen Pfade auflisten, die der Kontext nie zeigen würde.
2. **Treffer, die die Rolle über ihre Layer ohnehin im Kontext hat**, werden
   nicht pauschal als wertlos einsortiert. Ein zusätzlicher Verweis *kann* den
   Kontext ändern: Steht `taskRefs` vor dem bisherigen Layer, verschiebt er
   das Dokument nach vorn — Kind/Stable und damit das Cache-Präfix können
   sich ändern (§4.7). Darum rendert das Kommando den Kontext ein zweites
   Mal mit dem Verweis in der `kb:`-Liste und vergleicht Blöcke (Kind,
   Stable, Reihenfolge, Inhalt) und Markdown. Nur ein byte- und
   inhaltsgleicher Kontext bleibt als `already_in_context` gekennzeichnet;
   jede echte Änderung wird ein Suggestion mit der Verschiebung als
   Begründung (etwa `von layer "kb" nach "taskRefs"`). Stable- und
   Cache-Präfix-Aussagen in der Begründung stammen dabei aus dem
   tatsächlichen Vergleich (gemessene Block-Flags und Präfixlängen), nicht
   aus einer Pauschale — nicht jeder Layerwechsel ändert beides. Schlägt
   der zweite Build fehl, bricht das Kommando mit Fehler ab, statt den
   Treffer als nachweislich unverändert auszugeben.
3. **Der Framework-eigene Zustand unter `.gewerk/`** (Log, Läufe, Config) und
   die eigene Task-Datei sind keine Wissensbasis (§3) und keine Kandidaten.
   Symlinks verfolgt der Baum nicht, und das Größenlimit des Kontexts
   (`assemble.MaxDocBytes`) gilt für Kandidaten ebenso.
4. **Die Übernahme nennt nur die neuen Vorschlagspfade und ist
   sichtbarkeitstreu.** Bei vorhandenem `kb:`-Schlüssel — erkannt am
   Frontmatter selbst (`task.LoadFront`/`Front.Has`, also auch bei leerem
   `kb:` oder `kb: []`) — ist der Modus `take_over.mode: "append"`. Die
   Human-Ausgabe verweist dann auf die manuelle Übernahme der rangierten
   Pfade in die vorhandene Liste; sie gibt keine vermeintlich direkt
   einfügefertige YAML-Ergänzung aus. Das ist notwendig, weil Flow-Stil und
   Einrückung des Bestandsblocks variieren und eine feste Liste darin
   ungültig wäre. Original-Einträge werden nicht wiederholt, daher erscheint
   auch kein gesperrter Originalverweis in Human- oder JSON-Ausgabe. Ohne
   vorhandenen Schlüssel wird ein vollständiger neuer `kb:`-Block
   ausgegeben (`mode: "create"`). Dieselbe Struktur liegt als `take_over`
   (`mode`, `entries`) im JSON.

**Fehlende Treffer sind ein normaler leerer Bericht** (`ok: true` mit leerer
Liste), kein Fehler und kein erfundener Vorschlag. `--json` liefert dieselben
Daten strukturiert über den normalen Registry-Envelope.

## Konsequenzen

- Die `kb:`-Pflege wird zum Übernehmen statt zum Suchen; §4.7 bleibt
  durchsetzbar, weil das Kommando selbst nie in einen Lauf gehört.
- Die Vorschlagsliste ist nur so gut wie die Begriffe in Titel und Text der
  Aufgabe. Eine Aufgabe, die ihr Thema nicht benennt, bekommt zu Recht keine
  Treffer — das ist eine Eigenschaft des deterministischen Rankings, kein
  Fehler.
- Der Kontextvergleich je Layer-Treffer kostet einen zweiten
  `assemble.Build` pro Treffer; bei vielen Layer-Dokumenten mit
  Begriffsübereinstimmung summiert sich das. Bewusst in Kauf genommen, weil
  die Alternative — eine pauschale "ändert nichts"-Behauptung — nachweislich
  falsch ist, sobald `taskRefs` vor dem bisherigen Layer steht. Ein
  Fehlschlag des Vergleichs ist ein Abbruch mit Fehler, keine stille
  Gleichheit.
- Bewusste Grenzen: keine semantische Ähnlichkeit (nur Begriffsübereinstimmung,
  kein Stemming), keine Bewertung über die Lesbarkeit hinaus, keine
  Berücksichtigung von Dokumenten, die die Rolle nicht lesen darf — auch dann
  nicht, wenn sie fachlich passten. Wer die Sichtbarkeit ändern will, ändere
  die Kaskade, nicht das Kommando.
