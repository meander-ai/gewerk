# ADR 0020 — `migrate`: Schritte als Daten, Dokumente statt Strukturen

- Status: akzeptiert
- Datum: 2026-11-28
- Betrifft: HANDOVER.md §8, §2 (Invariante 1 und 2), §4.1
- Folgt aus: [ADR 0002](0002-config-json-schema.md), [ADR 0015](0015-spalten-aendern-ohne-die-config-zu-verlieren.md), [ADR 0019](0019-reconcile-saugt-in-eine-richtung-auf.md)

## Kontext

§8 führt `gewerk migrate` nicht unter den Meilensteinen, sondern daneben: „Ab
Tag eins mitlaufen lassen. Der Frontmatter-Vertrag wird sich ändern, und wenn
Nutzer das Log schon in Git haben, ist eine nicht-migrierbare Version das Ende
des Projekts."

Die Verträge tragen ihre Version schon: `config.version` seit ADR 0002,
`schema` im Frontmatter seit M1, beide mit dem ausdrücklichen Hinweis, dass
`migrate` daran etwas haben soll. Das Kommando fehlte.

Dass es heute nur eine Version gibt, ist kein Grund, es leer zu lassen — es ist
der Grund, es jetzt zu bauen. Ein Migrationsweg, der erst mit der zweiten
Version entsteht, entsteht unter Zeitdruck und an echten Daten.

## Entscheidung

Ein Kommando `migrate` in der Registry. Es erkennt, welche Version vorliegt,
zeigt trocken, was sich ändern würde, und schreibt mit `--write` — dieselbe
Form wie `reconcile` (ADR 0019) und `pricing learn`. Steht etwas aus, ist die
Antwort ein Fehler mit `code: MIGRATION_PENDING` und damit ein Exitcode: so
läuft es „ab Tag eins mit", ohne dass jemand daran denken muss.

### Zwei Versionslinien, nicht eine

`config.Version` und `task.SchemaVersion` sind zwei Konstanten, und sie bleiben
es. Es gibt zwei Listen von Schritten, eine je Dokumentart.

Eine gemeinsame Zählung — eine „Schemageneration" über beidem — hätte bei jeder
Änderung beide Dokumente angefasst, auch wenn nur eines sich ändert. Dann
trügen Task-Dateien eine neue Version, weil ein Eintrag der Config umbenannt
wurde, und die Angabe im Frontmatter sagte nichts mehr darüber, was in der
Datei steht.

### Ein Schritt führt um genau eine Version weiter

Ein Schritt ist ein Datensatz mit `From`, `To` und einer Funktion. Der Weg von
N nach M ist die Kette der Schritte N→N+1→…→M. Eine Lücke heißt: es gibt keinen
Weg, und das wird gemeldet.

Schritte, die zwei Versionen überspringen, sind ausgeschlossen. Wer 1→3
schreibt, hat 2 nicht bedacht — und das fällt sonst erst bei dem Nutzer auf,
der genau auf 2 stand. Dass die Kette ein Datum ist und keine Verzweigung, ist
dieselbe Entscheidung wie in §4.2 für die Zustandsmaschine: solange es eine
Liste ist, kann man sie lesen.

Weil die Schritte und die Zielversionen von außen kommen (`Options`), lässt
sich der Weg von N auf N+1 prüfen, obwohl es nur eine Version gibt. Die Tests
setzen eigene Schritte ein und führen eine Datei über zwei Versionen. Geprüft
werden muss dieser Weg, bevor er gebraucht wird; danach ist es zu spät.

### Version 0 heißt „unversioniert", und das ist ein Fall

Eine Task-Datei ohne `schema` ist nie durch die Hand des Frameworks gegangen —
`Save()` schreibt das Feld in jede Datei, die es anfasst. Dasselbe gilt für eine
Config ohne `version`.

Das ist keine erfundene Version, sondern eine Angabe, und die beiden
ausgelieferten Schritte 0→1 machen aus ihr eine geschriebene Angabe. Damit hat
das Kommando von Anfang an etwas zu tun — nämlich genau an den Projekten, die
von Hand entstanden sind, und das sind die, bei denen eine Migration später
wehtut.

`Load` liest eine fehlende Version als die aktuelle, weil ein Leser
weiterarbeiten muss. `migrate` darf das nicht: für ein Kommando, das Versionen
unterscheidet, ist „steht nicht drin" nicht dasselbe wie „steht auf 1". Deshalb
liest es die Dokumente selbst.

### Ohne Projekt, mit Absicht

`migrate` ist `NeedsProject: false`. `engine.Open` lädt die Config über
`config.Load`, und das lehnt unbekannte Felder ab (`DisallowUnknownFields`,
ADR 0002). Eine Config, deren Vertrag sich geändert hat, fällt dort durch —
also genau die Config, die migriert werden soll. Mit `NeedsProject: true` wäre
das Kommando unbenutzbar, wann immer es gebraucht wird. Es sucht die
Projektwurzel selbst.

Die Folge: `permit` aus der CLI läuft nicht (es gilt nur für Kommandos mit
Projekt). Die Frage stellt das Kommando deshalb selbst und weist Rollen ab. Wer
das Schema der Dateien umschreiben darf, arbeitet nicht mehr unter ihnen.

### Gearbeitet wird auf Dokumenten, nicht auf Strukturen

Ein Schritt bekommt `task.Front` beziehungsweise `config.Doc` — die Datei, wie
sie geschrieben wurde, mit Zugriff auf die Einträge der obersten Ebene.
**Nicht** `task.Task` und `config.Config`.

Zwei Gründe, und der erste ist eine Invariante:

1. **§2, Invariante 1**: der `meta:`-Block gehört dem Nutzer und wird
   unverändert durchgereicht. Ein Schritt durch die Struktur schriebe die Datei
   neu; `yaml.Marshal` sortiert dabei die Schlüssel, wirft Kommentare weg und
   rückt anders ein. Eine Migration, die nebenbei die Notizen des Nutzers
   umsortiert, ist in `git diff` nicht mehr prüfbar — und prüfen will man sie.
2. Die Struktur kennt nur die *heutigen* Felder. Ein Schritt, der ein Feld
   umbenennt, müsste das alte Feld in der Struktur behalten, sonst verschwindet
   es beim Einlesen. Über die Jahre trüge `Task` jedes Feld, das es je gab.

Geschrieben wird je Dokument über eine Nachbardatei und `rename` — dieselbe
Begründung wie in ADR 0015, hier mit mehr Gewicht: in einer Task-Datei steht
die Prosa, und sie ist das einzige im System, was nicht aus dem Log
wiederherstellbar ist.

### Geprüft wird mit dem Leser, der die Datei danach laden muss

Nach den Schritten und vor dem Schreiben läuft das Ergebnis durch den regulären
Leser: `Front.Validate()` beziehungsweise `Doc.Validate()`. Schlägt das fehl,
bleibt die Datei stehen und der Befund steht im Bericht.

Daraus folgt eine Regel, die der Code nicht erzwingen kann, aber einhält: das
Ziel einer Migration ist immer die Version des laufenden Binaries. `Default()`
setzt die Konstanten; ein Ziel darüber hinaus fällt in der Prüfung durch, weil
der Leser eine Version ablehnt, die neuer ist als er selbst. Das ist die
richtige Richtung — ein Programm, das auf eine Version migriert, die es nicht
lesen kann, hat nichts migriert.

Das Gegenteil, ein Dokument **neuer** als das Programm, ist ebenfalls ein
Befund und kein Fehler des Nutzers. Dagegen hilft kein Schritt, nur ein neueres
Binary; der Bericht sagt genau das.

### Keine Transaktion, sondern eine Version je Dokument

Es gibt kein Alles-oder-nichts über viele Dateien. Stattdessen trägt jedes
Dokument seine Version selbst, und daraus folgt die Wiederaufnahme: ein Lauf,
der auf halber Strecke abbricht, lässt die geschriebenen Dateien auf der neuen
und die übrigen auf der alten Version stehen. Der nächste Lauf nimmt genau die
übrigen.

Eine Transaktion über das Dateisystem wäre eine Kopie des halben Repos. Das
Repo *ist* die Transaktion: `git diff` zeigt, was sich geändert hat, `git
checkout` nimmt es zurück. Genau dafür liegen diese Dateien in Git (§1).

Eine unlesbare Datei blockiert nur sich selbst. Sonst verdeckte ein einzelnes
kaputtes Frontmatter die Migration des ganzen Verzeichnisses.

### Das Event-Log wird nicht angefasst

`migrate` liest und schreibt das Log nicht. Es ist append-only (Invariante 2);
eine Formatänderung dort ist Sache der Leser, und §4.4 legt das schon fest:
„unbekannte Event-Typen sind für die Projektion kein Fehler, sondern werden
ignoriert — ein älterer Client darf ein neueres Log lesen."

Ein Kommando, das alte Zeilen umschreibt, hätte aus dem Log ein Dokument
gemacht, das sich im Nachhinein ändert. Dann wäre es kein Log.

## Konsequenzen

- Der Weg von N auf N+1 existiert und ist geprüft, bevor es ein N+1 gibt.
- Ein von Hand entstandenes Projekt lässt sich in einem Zug auf den Vertrag
  heben: `gewerk migrate --write`.
- Wer einen Schritt hinzufügt, schreibt eine Funktion über `Front` oder `Doc`
  und trägt sie in die Liste ein. Die Konstante hochzuzählen ist Teil
  desselben Handgriffs — ohne sie findet `Default()` den Schritt nicht.
- Ein Schritt kann nur Felder der obersten Ebene umbenennen, setzen und
  entfernen. Reicht das nicht — etwa wenn sich die Struktur *innerhalb* von
  `transitions` ändert —, braucht `Doc` mehr Zugriff. Das ist dann die
  Entscheidung, die dort fällig ist; vorzubauen hieße, sie heute zu erfinden
  (§10.2: nicht vorbauen).
- `migrate` legt keine Aufgaben an und bewegt keine. Eine Datei ohne Eintrag im
  Log bleibt eine Datei ohne Eintrag im Log; das meldet `reconcile` (ADR 0019),
  und ins Log hebt sie `task adopt` (ADR 0021) — `migrate` führt Dateien nach,
  es legt keine Aufgaben an.
- Ein blockiertes Dokument trägt seinen Grund als Art (`too_new`, `no_path`,
  `unreadable`, `step_failed`, `invalid_result`). Nur wenn jedes blockierte
  Dokument zu neu ist, lautet die Antwort `SCHEMA_TOO_NEW` samt "nimm ein
  neueres Binary"; sonst `MIGRATION_BLOCKED`. Ein kaputtes Frontmatter mit
  einem Update zu beantworten schickte den Nutzer an die falsche Stelle.
- Der Update-Pfad ergänzt die Dry-Run-Regel um eine Ausnahme
  ([ADR 0029](0029-auslieferung-installation-und-update.md)): `gewerk update`
  lässt nach dem Selbst-Update die **neue** Binary migrieren — berichtet
  vorher und schreibt nur auf sauberem Git-Baum. Dry-Run-zuerst gilt für den
  direkten Aufruf von `migrate`; wer `update` aufruft, hat das Nachführen mit
  beauftragt.
