# ADR 0031 — Event-Log-Lesepfad mit Snapshots kompaktieren

- Status: akzeptiert
- Datum: 2026-12-31
- Betrifft: HANDOVER.md §2 (Invariante 2 und 3), §3, [ADR 0021](0021-eine-vorhandene-datei-wird-aufgenommen-nicht-ueberschrieben.md), [ADR 0027](0027-die-app-lebt-mit-dem-log.md)
- Folgt aus: [ADR 0021](0021-eine-vorhandene-datei-wird-aufgenommen-nicht-ueberschrieben.md), [ADR 0027](0027-die-app-lebt-mit-dem-log.md)

## Kontext

Der Board-Zustand ist eine Projektion über dem append-only Event-Log
(Invariante 2). Jede Board-Sicht — `board show`, `task show`, `next`, jeder
Move, der seinen Ist-Zustand prüft — las bisher das gesamte Log mit
`Events.All()` und faltete es neu. Mit wachsender Geschichte wird genau dieser
häufige Lesepfad zum Flaschenhals, während die monatlichen Rohdateien
`.gewerk/events/YYYY-MM.jsonl` selbst unverändert bleiben müssen: Sie sind die
Wahrheit (Invariante 2, ADR 0021), und ADR 0027 macht ihre Summe (`Stamp`) zum
Weckruf der App.

Zwei Versuchungen lagen nahe und wurden ausdrücklich verworfen:

- **Das Rohlog selbst kompaktieren** (ältere Ereignisse zusammenfassen,
  Monatsdateien kürzen). Das würde die Wahrheit verändern oder ihre
  Auswertbarkeit nehmen — Stats, OCEL-Export, Pricing und die Run-/Task-Historie
  brauchen die einzelnen Rohereignisse. Verworfen: Invariante 2.
- **Den Snapshot zur neuen Wahrheit machen** oder Auswertungen auf ihn
  umstellen. Ein Cache darf keine Entscheidung begründen — dasselbe Prinzip,
  nach dem der `state` im Frontmatter nur Cache ist. Verworfen.

Entschieden wurde die dritte Richtung: **den Lesepfad kompaktieren, nicht den
Speicher.**

## Entscheidung

### 1. Ein abgeleiteter, entbehrlicher Snapshot nur für die Board-Projektion

`gewerk event compact` baut unter `.gewerk/events/compact/board.json` einen
Snapshot des projizierten Board-Zustands. Die Datei ist eine abgeleitete
Cache-Datei:

- Sie ist **jederzeit löschbar**. Ihr Verlust ist kein Datenverlust; der
  nächste Lesezugriff projiziert voll über das Rohlog, und der nächste
  Compact-Lauf baut sie neu.
- Sie wird **niemals vom Log selbst eingelesen**: `event.Store.Files()`
  erfasst nur `*.jsonl` im obersten Verzeichnis des Logs; `compact/` ist ein
  Unterverzeichnis, die Datei heißt zusätzlich bewusst nicht `*.jsonl`.
- Sie verändert **`event.Store.Stamp()` nicht** und löst damit keinen
  SSE-Weckruf aus (ADR 0027): Das Schreiben eines Snapshots ist kein
  fachliches Ereignis.
- Sie spart **keinen Speicher** ein — Rohlog und Snapshot liegen nebeneinander.
  Kompaktiert wird ausschließlich die Lesearbeit.

Die monatlichen Rohdateien bleiben **byte-identisch**. Sie werden von keinem
Codepfad dieses Features überschrieben, gekürzt, umbenannt, komprimiert oder
gelöscht — auch nicht mit `--write`. `--write` schreibt genau eine Datei: den
Snapshot, atomar (Tempdatei + Umbenennen).

### 2. Cursor-Metadaten und Integrität

Der Snapshot trägt Schema-Version, Projektions-Version (`projection.Version`)
und einen eindeutigen Rohlog-Cursor: je Monatsdatei Name, gelesene
Byte-Offsets, SHA-256 der gelesenen Bytes, Eventzahl und letzte Event-ID;
dazu die Gesamteventzahl und die letzte Event-ID. Der projizierte Zustand
(Title/State/Updated/Moves je Aufgabe) ist vollständig serialisiert — als nach
`projection.LessID` sortierte Liste, ohne Map-Iteration, die Ausgabe ist
deterministisch. Die Datei trägt eine Prüfsumme über die kanonische
Serialisierung ihrer Nutzlast.

Geprüft wird auf drei Ebenen:

- **Datei**: Prüfsumme, Versionen und innere Stimmigkeit (Cursor und Tasks
  passen zusammen). Ein veralteter oder inkompatibler Snapshot wird
  verworfen, nie interpretiert.
- **Cursor-Grenze**: Die letzte Zeile vor jedem Offset muss das Event mit der
  protokollierten ID sein — und die ID ist inhaltsadressiert
  (`event.VerifyID` rechnet sie aus Inhalt und Zeilenoffset nach). Eine
  Veränderung an der Grenzzeile fällt damit kryptografisch auf, ohne den
  Präfix zu lesen.
- **Versiegelung**: Ältere Monatsdateien dürfen seit dem Compact nicht
  gewachsen sein (Append schreibt nur in die aktuelle Datei); die letzte
  Cursor-Datei darf nur hinten angewachsen sein. Das hält die
  Faltungsreihenfolge eindeutig.

Bewusste Grenze, benannt statt verschwiegen: Das **Innere** des gelesenen
Präfix wird beim schnellen Lesen nicht erneut geprüft — das wäre genau die
Lesearbeit, die der Snapshot einsparen soll. `Events.All()` parst das innere
Präfix bei jedem Lesen und erkennt dort beschädigtes JSON; der
Snapshot-Lesepfad prüft stattdessen die Prüfsumme der eigenen Nutzlast, die
Dateigrößen und die Cursor-Grenzzeile. Innere nachträgliche Änderungen am
rohen Präfix können so unentdeckt bleiben. Unter der Append-only-Annahme ist
das als Cache-Entscheidung vertretbar: Bei intaktem Log liefert der Lesepfad
dasselbe Ergebnis wie die volle Projektion. Bei Verdacht auf Veränderung
heißt der Reparaturweg: Snapshot löschen und voll projizieren —
`gewerk event compact` liest und validiert beim Neubau ohnehin alle Bytes.
Eine kryptografische Vollprüfung des Präfix beim Lesen wird nicht
behauptet.

### 3. Lesepfad mit sicherem Fallback

`engine.Project.Board()` benutzt den neuesten gültigen kompatiblen Snapshot
und liest nur die danach angehängten Rohereignisse nach: den Rest der letzten
Cursor-Datei ab ihrem Offset und neue Monatsdateien vollständig. Bei
intaktem append-only Log muss das Ergebnis exakt
`projection.Project(Events.All())` entsprechen — das ist in Tests
byte-gleich nachgewiesen, einschließlich Append in derselben Monatsdatei und
neuer Monatsdateien (jeweils genau einmal).

Fehlender, beschädigter, veralteter oder inkompatibler Snapshot ist **kein
Datenverlust und kein Board-Ausfall**: Der Pfad fällt auf die volle
Rohlog-Projektion zurück, still und bei intaktem Log mit demselben
Ergebnis. Niemals wird ein fragwürdiger Snapshot als Wahrheit akzeptiert. Der Reparaturweg ist das
Löschen genau dieser einen abgeleiteten Datei oder `gewerk event compact
--write`.

**Grenze des Features:** Stats, OCEL-Export, Pricing, Run-/Task-Historie und
alle anderen Auswertungen, die einzelne Rohereignisse brauchen, bleiben
bewusst auf `Events.All()`. Der Board-Snapshot ersetzt sie nicht und darf es
nicht — er enthält keine Rohereignisse.

### 4. Parallelität: Sperren statt Read-Check-Write

Ein während des Compact-Laufs oder eines Lesezugriffs ankommendes Event darf
weder verloren gehen noch doppelt projiziert werden. Gelöst wird das mit den
vorhandenen Mustern, nicht mit einer unsicheren Lese-Prüf-Schreib-Sequenz:

- `event compact --write` nimmt die **Zustandssperre** (`projectlock.LockState`,
  wie ein Move-Commit) und hält auf jeder Monatsdatei eine **Lesesperre**
  (`flock LOCK_SH`), während `Append` dort mit `LOCK_EX` schreibt.
- Alle Rohdaten werden **vor dem ersten Snapshot-Schreibzugriff vollständig
  gelesen und validiert** (parsebar, Zeilenenden intakt).
- Der **Lesepfad** (`ReadBoard`) sperrt **alle aktuellen Monatsdateien
  gleichzeitig** mit `flock LOCK_SH`, in lexikografischer Reihenfolge wie
  Compact und **ohne Zustandssperre**, und hält die Sperren, bis Cursor und
  Tails vollständig gelesen sind. Öffnen, `Stat`, Cursor-Grenzprüfung und
  Tail laufen je Datei am selben gesperrten Deskriptor. Die Dateiliste wird
  nach dem Sperren erneut geprüft; hat sie sich geändert (neue oder
  verschwundene Monatsdatei), werden alle Sperren freigegeben und der
  Versuch wiederholt (begrenzt, danach volle Projektion). So kann keine
  vorhandene Datei nach ihrer Sperrung unbemerkt wachsen, und der gelesene
  Stand ist über alle Dateien hinweg konsistent: ein global alter oder
  global neuer Stand, niemals ein Gemisch aus altem A und neuem B/C.
  Dateien, die erst nach dem stabilen Listenzeitpunkt entstehen, gelten als
  gleichzeitiger später Stand und werden ausgeschlossen.
- Die Sperrreihenfolge ist überall gleich (Zustandssperre → Monatsdateien,
  lexikografisch); der Leser wartet niemals auf die Zustandssperre, und
  SHARED/SHARED zwischen Leser und Compact ist kompatibel. Ein Deadlock mit
  Move (Zustand → Datei) ist damit ausgeschlossen.
- Ein Event, das während des Laufs ankommt, landet hinter dem
  protokollierten Cursor oder in einer neuen Monatsdatei und wird vom
  Lesepfad genau einmal nachgelesen. Monatsrotation während des Laufs ist
  gedeckt: Neue Dateien sind vom Cursor nicht erfasst und werden voll
  gelesen. Wuchs eine versiegelte ältere Monatsdatei doch (etwa bei
  zurückgestellter Uhr), verwirft der Leser den Snapshot und projiziert
  voll.
- Der trockene Lauf (ohne `--write`) nimmt keine Zustandssperre und erzeugt
  keine Dateien — er hat keine Schreibzugriffe.

Bei unverändertem Cursor ist `--write` **idempotent** und schreibt nichts
(verglichen wird die kanonische Serialisierung der ganzen Nutzlast).

### 5. Das Kommando

`gewerk event compact [--write]`: ohne Flag nur Bericht (Monatsdateien mit
Eventzahlen, Bytes, letzte Event-IDs; projizierte Aufgaben), mit `--write`
das atomare Schreiben genau des Snapshots. `NeedsProject: true`,
`AgentVisible: false` — wie `reconcile`, `migrate` und `adopt` ist es ein
Wartungskommando für Menschen. Bewusst **nicht** `CLIOnly`: Die vorhandenen
Wartungskommandos sind es ebenfalls nicht, und der Snapshot ist eine
abgeleitete, beim Lesen verifizierte Cache-Datei — über HTTP aufrufbar ist
er nicht mächtiger als `reconcile --write`, das ins Log selbst schreibt.

## Konsequenzen

- Der häufige Board-Lesepfad liest bei gültigem Snapshot nur noch die
  Cursor-Grenzen und den angehängten Rest statt der ganzen Geschichte; ein
  instrumentierter Test zählt die Lesezugriffe (bei ~66 KB Log: ~0,7 KB
  gelesen), ein Benchmark stellt beide Pfade gegenüber. Keine
  Performance-Behauptung ohne diese Messung.
- `projection.Version` ist neue Pflegepflicht: Änderungen an der Faltung
  erhöhen sie, sonst würden alte Snapshots still falsch gelesen — stattdessen
  fallen sie jetzt kontrolliert zurück.
- Der Snapshot ist ein weiterer flüchtiger Zustand unter `.gewerk/`; wer ihn
  versionieren will, versioniert einen Cache. Das Rohlog bleibt die
  alleinige Wahrheit.
