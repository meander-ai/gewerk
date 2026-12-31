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
Board-Zustand und gibt eine rangierte Liste mit Begründung aus — plus einen
direkt übernehmbaren `kb:`-Block, den ein Mensch in das Frontmatter kopiert.
Die Entscheidung über jeden Verweis bleibt beim Menschen; `AgentVisible` ist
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
`grant` aus dem Task-Frontmatter (ADR 0017). Drei Ausschlüsse sind bewusste
Scope-Entscheidungen, keine neuen Rechte:

1. **Bereits in `kb:` referenzierte Dokumente** werden nicht doppelt
   vorgeschlagen (mit demselben `.md`-Fallback wie der `taskRefs`-Layer).
2. **Treffer, die die Rolle über ihre Layer ohnehin im Kontext hat**, werden
   als solche gekennzeichnet statt als Mehrwert verkauft: ein `kb:`-Verweis
   auf sie änderte den Prompt nicht, weil `collect` über `seen` entdoppelt.
   Sie stehen deshalb nicht im Übernehmen-Block.
3. **Der Framework-eigene Zustand unter `.gewerk/`** (Log, Läufe, Config) und
   die eigene Task-Datei sind keine Wissensbasis (§3) und keine Kandidaten.
   Symlinks verfolgt der Baum nicht, und das Größenlimit des Kontexts
   (`assemble.MaxDocBytes`) gilt für Kandidaten ebenso.

**Fehlende Treffer sind ein normaler leerer Bericht** (`ok: true` mit leerer
Liste), kein Fehler und kein erfundener Vorschlag. `--json` liefert dieselben
Daten strukturiert über den normalen Registry-Envelope.

## Konsequenzen

- Die `kb:`-Pflege wird zum Übernehmen statt zum Suchen; §4.7 bleibt
  durchsetzbar, weil das Kommando selbst nie in einen Lauf gehört.
- Die Vorschlagsliste ist nur so gut wie die Begriffe in Titel und Text der
  Aufgabe. Eine Aufgabe, die ihr Thema nicht benennt, bekommt zu Recht keine
  Treffer — das ist eine Eigenschaft des deterministischen Rankings, kein Fehler.
- Bewusste Grenzen: keine semantische Ähnlichkeit (nur Begriffsübereinstimmung,
  kein Stemming), keine Bewertung über die Lesbarkeit hinaus, keine
  Berücksichtigung von Dokumenten, die die Rolle nicht lesen darf — auch dann
  nicht, wenn sie fachlich passten. Wer die Sichtbarkeit ändern will, ändere
  die Kaskade, nicht das Kommando.
- ADR 0031 bleibt für ein anderes paralleles Feature reserviert; diese
  Entscheidung vergibt bewusst keine andere Nummer.
