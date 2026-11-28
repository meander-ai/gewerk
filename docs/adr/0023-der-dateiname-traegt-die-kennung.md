# ADR 0023 — Der Dateiname trägt die Kennung, und ein Kommando stellt das her

- Status: akzeptiert
- Datum: 2026-11-28
- Betrifft: HANDOVER.md §3, §2 (Invariante 2)
- Folgt aus: [ADR 0021](0021-eine-vorhandene-datei-wird-aufgenommen-nicht-ueberschrieben.md), [ADR 0022](0022-fremdfelder-ziehen-um-das-schema-bleibt.md)
- Ersetzt: die Konsequenz „ein `--rename` wäre vorgebaut" in [ADR 0022](0022-fremdfelder-ziehen-um-das-schema-bleibt.md)

## Kontext

Im Framework gibt es zwei Wege zu einer Datei. `task.Find` sucht über den
**Dateinamen** (`104.md` oder `104-*.md`, §3); `reconcile`, `task import` und
`task adopt` lesen die Kennung aus dem **Frontmatter**. Solange beide dasselbe
sagen, merkt man das nicht.

Sagen sie Verschiedenes, ist die Aufgabe für jeden Zug unerreichbar. ADR 0021
hat das an einer echten Datei nachgeprüft: `task advance` läuft durch, das
Frontmatter wird nicht nachgezogen, und der nächste `reconcile` findet eine
Abweichung, die niemand verursacht hat. `task adopt` lehnt solche Dateien
deshalb ab.

Karten aus einem fremden Board heißen fast immer anders — `auth-refresh.md`,
nicht `210-auth-refresh.md`. ADR 0022 hielt das Umbenennen für einen
Handgriff, den man dem Nutzer lässt: „ein `git mv` und keine Entscheidung, die
ein Kommando treffen muss; ein `--rename` wäre vorgebaut."

Das war falsch gewichtet. Für ein Board mit 104 Karten ist es kein Handgriff,
sondern 104 Handgriffe, bei denen jeder einzelne den Zielnamen aus Kennung und
Titel selbst bilden muss — und zwar nach genau der Regel, die das Framework
ohnehin kennt und anwendet. Ein Kommando, das sie anwendet, erfindet nichts.

## Entscheidung

Ein Kommando `task rename`: es gibt Dateien den Namen, unter dem die
Zustandsmaschine sie findet. Trocken, bis `--write` kommt.

### Umbenannt wird nur, was unauffindbar ist

Die tragende Regel, und sie ist eine Einschränkung: eine Datei wird nur
angefasst, wenn `Find` sie über ihre Kennung **nicht** findet. Eine Datei, die
`212-ganz-alter-slug.md` heißt und deren Titel längst ein anderer ist, bleibt
wie sie heißt.

Die Alternative — jeden Namen an seinen Titel anpassen — hätte nach jedem
`task edit --title` die Dateinamen wandern lassen. Dann ist jeder Verweis auf
eine Karte regelmäßig falsch: in Notizen, in Skripten, in Links, in
Commit-Nachrichten. Der Dateiname ist eine Adresse, und Adressen sollen
langweilig sein. Auffindbar zu sein ist eine Anforderung, hübsch zu heißen
nicht.

### Der Zielname kommt aus derselben Quelle wie beim Anlegen

`task.FileName(id, title)` ist ab jetzt die eine Stelle, die Dateinamen bildet.
`Create` legt Dateien so an, `rename` benennt so um, `Find` sucht über genau
diesen Präfix. Vorher stand die Regel in `Create`; zwei Regeln hätten
irgendwann eine Datei ergeben, die angelegt wird und nicht gefunden werden
kann.

Der Slug kommt aus dem **Titel**, nicht aus dem alten Dateinamen. Das ist
dieselbe Regel wie beim Anlegen, und sie ist vorhersagbar; den alten Namen zu
übernehmen hieße, zwei Quellen für dasselbe zu haben.

### `os.Rename`, nicht `git mv`

Git erkennt eine Umbenennung am Inhalt — eine unveränderte Datei unter neuem
Namen steht in `git status` als Rename, ohne dass jemand `git mv` gesagt hat.
`git mv` hätte nur einen Eingriff in den Index hinzugefügt, nach dem niemand
gefragt hat, und das Kommando von einem vorhandenen Git-Repo abhängig gemacht.

### Zwei Fälle werden abgelehnt

- **Dieselbe Kennung in zwei Dateien.** Beide wollten denselben Namen; das ist
  kein Umzug, sondern ein Datenverlust. Welche gilt, kann nur der Autor sagen
  (dieselbe Grenze wie in ADR 0019). Deshalb werden erst alle Kennungen
  gelesen und dann umbenannt — nicht Datei für Datei.
- **Der Zielname ist von einer auffindbaren Datei belegt.** Dann bleibt alles
  stehen. Eine Umbenennung, die eine andere Karte überschreibt, wäre genau der
  Datenverlust, den ADR 0021 beseitigt hat.

Liegt auf dem Zielnamen eine Datei, die **selbst** falsch heißt, bekommt zuerst
sie ihren Namen; danach ist das Ziel frei. Beide Karten sind hinterher
auffindbar, keine ist verloren. Ein Test geht diesen Platztausch durch.

Eine Datei ohne lesbares Frontmatter ist keine Karte und wird übergangen —
genannt, aber ohne Einfluss auf den Exitcode, wie bei `task import` (ADR 0022).

### Fünf Schritte, und das bleibt so

Ein fremdes Board kommt damit so herein:

| Schritt | Beseitigt |
|---|---|
| `task import --write` | Felder, die das Schema nicht kennt (ADR 0022) |
| `task rename --write` | einen Dateinamen, unter dem die Datei unauffindbar ist (dieses ADR) |
| `migrate --write` | eine fehlende Schemaversion (ADR 0020) |
| `task adopt --write` | den fehlenden Eintrag im Log (ADR 0021) |
| `reconcile` | sagt, dass nichts mehr aussteht (ADR 0019) |

Fünf Kommandos für einen Import sind viele. Sie bleiben trotzdem fünf: es sind
fünf verschiedene Fragen, jede mit einer eigenen Antwort, die man einzeln
ansehen und einzeln zurücknehmen kann. Ein Sammelkommando hätte fünf
Entscheidungen zu einer gemacht — und das Kommando, das die Dateien des
Nutzers umbenennt, wäre darin verschwunden. Jedes der fünf ist trocken, bis
`--write` kommt, und `task adopt` nennt jeweils den nächsten fälligen Schritt.

Ein eigenes Kommando und kein `--rename` an `task import`: eine Datei zu
verschieben ist eine andere Art von Änderung, als ein Feld in ihr zu
verschieben. Ein Pfad steht in anderen Dokumenten, in Links und in Skripten;
wer das als Nebenwirkung von „import" bekommt, ist überrascht.

### Nur Menschen

`agentVisible: false`, und ohne geladenes Projekt (`NeedsProject: false`) wie
`task import` und `migrate`. Wie die Dateien eines Projekts heißen, entscheidet
der Mensch; und eine Karte, deren Datei unauffindbar ist, soll nicht daran
scheitern, dass die Config nicht lädt.

## Konsequenzen

- Der Grund, aus dem `task adopt` eine Datei ablehnt, hat jetzt ein Kommando.
  Die Ablehnung nennt es samt dem Zielnamen, statt nur ein Muster zu zeigen.
- Die Regel für Dateinamen steht an einer Stelle. Wer sie ändert, ändert
  Anlegen, Umbenennen und Suchen zugleich — was richtig ist.
- Ein Projekt kann Dateinamen haben, die nicht zu ihren Titeln passen. Das ist
  kein Mangel, sondern die Regel oben: auffindbar genügt.
- ADR 0022 sagt in seinen Konsequenzen, ein solches Kommando wäre vorgebaut.
  Das gilt nicht mehr; dort steht ein Nachtrag, der hierher verweist.
