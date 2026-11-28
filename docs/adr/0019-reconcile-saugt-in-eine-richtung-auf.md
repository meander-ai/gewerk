# ADR 0019 — `reconcile` saugt in genau eine Richtung auf

- Status: akzeptiert
- Datum: 2026-11-28
- Betrifft: HANDOVER.md §6, §2 (Invariante 1 und 2), §5.2
- Folgt aus: [ADR 0003](0003-strenge-der-zustandsmaschine.md), [ADR 0015](0015-spalten-aendern-ohne-die-config-zu-verlieren.md)

## Kontext

§6 sagt zu: „Handedits werden nicht bekämpft, sondern aufgesogen: `gewerk
reconcile` erkennt eine Abweichung zwischen Frontmatter-Cache und
Log-Projektion und schreibt einen Event mit `actor: human,
source: manual_edit`." Gebaut war davon die Hälfte. `prepare()` meldete eine
Abweichung — aber nur, wenn die CLI dieselbe Aufgabe wieder anfasste. Eine
Karte, die jemand von Hand ändert und danach liegen lässt, tauchte nie auf.

Das ist nicht nur eine Lücke in der Erkennung, es macht die Kennzahl falsch.
§6 nennt die Häufigkeit solcher Änderungen ausdrücklich eine nützliche
Prozesskennzahl („wie oft wird am Prozess vorbeigearbeitet"). Eine Kennzahl,
die nur zählt, was ohnehin vorbeikommt, misst nicht das Projekt, sondern den
Zufall.

## Entscheidung

Ein Kommando `reconcile` in der Registry, das **jede** Aufgabe mit dem Log
vergleicht: die aus dem Log und die im `tasks`-Verzeichnis, als Vereinigung.

### Aufgesogen wird nur der Cache, nie der Zug

Die Richtung ist nicht verhandelbar: **die Datei folgt dem Log.** Das Ereignis
hält fest, dass von Hand geändert wurde; danach steht im Frontmatter wieder
der projizierte Zustand.

Die Gegenrichtung wäre die naheliegende Lesart von „aufsaugen" — der Handedit
wird zum Zug, das Log übernimmt, was in der Datei steht. Sie ist ausgeschlossen:

- Invariante 2: der `state` im Frontmatter ist ein Cache. Das Glossar sagt es
  für den Leser, der es benutzen will: „Wer ihn von Hand ändert, ändert nichts."
- Es wäre ein Weg um jedes Gate. Wer `state: done` in die Datei schreibt und
  `reconcile` aufruft, hätte das Review übersprungen. Ein Kommando, das den
  Prozess an genau der Stelle aushebelt, an der es ihn messen soll, ist
  schlimmer als keines.

Deshalb schreibt `reconcile` **niemals** `task_moved`. Wer eine Aufgabe
wirklich bewegen will, ruft `task move` — dort prüfen die Gates.

### Nur prüfen ist der Normalfall, `--write` ist der Zuruf

`gewerk reconcile` prüft und schreibt nichts. Gefundene Befunde ergeben einen
Fehler mit `code: DRIFT` und damit einen Exitcode ungleich null. `--write`
saugt auf.

Damit ist der Modus, den §6 für `pre-commit` und CI braucht, der Standard und
braucht keinen eigenen Namen. Die Form hat das Repo schon: `pricing learn`
rechnet und übernimmt erst mit `--write`. Die Umkehrung — schreiben als
Standard, `--check` für CI — hätte ein Kommando ergeben, das beim bloßen
Nachsehen Dateien ändert.

Im `pre-commit` gehört die Prüfform und nicht `--write`: ein Hook, der Dateien
ändert, ändert sie nach dem `git add`, und was committet wird, ist dann nicht
das, was geprüft wurde.

### Die Befunde stehen in `reasons`, das Urteil im Exitcode

Der Envelope aus §5.2 trägt `{ok, data, error}` — entweder Daten oder einen
Fehler, nicht beides. Ein Bericht mit Befunden *und* Exitcode ungleich null
passt da nicht hinein, ohne eine dritte Form zu erfinden.

Erfunden wird nichts. Bleiben Befunde stehen, ist die Antwort der Fehler, und
die Befunde stehen in `reasons` — dem Feld, das es genau dafür gibt („was alles
im Weg steht", eine Zeile je Aufgabe). Läuft alles glatt oder ist mit `--write`
alles aufgelöst, ist die Antwort der Bericht in `data`.

Das heißt: `gewerk reconcile` ist entweder still und endet mit 0, oder es sagt
in Zeilen, was los ist, und endet mit 1. Für ein Gate ist das die ganze
Schnittstelle.

### Vier Befunde werden gemeldet und nicht aufgelöst

Nur ein Befund ist eine Abweichung im Sinne von §6 — Datei und Log sagen beide
etwas über dieselbe Aufgabe, und zwar etwas Verschiedenes (`cache`). Die
übrigen sind unvollständige Paare, und keines davon löst `reconcile` auf:

| Befund | Warum kein Kommando das auflöst |
|---|---|
| `missing_file` | Die Datei trägt Prosa. Sie ist das einzige im System, was nicht aus dem Log wiederherstellbar ist; ein erzeugter Rumpf wäre eine Behauptung. |
| `untracked` | Eine Datei ohne Eintrag im Log beschreibt eine Aufgabe, die es im Prozess nie gab. Sie ins Log zu heben ist eine Entscheidung und ein eigener Handgriff: `task adopt` ([ADR 0021](0021-eine-vorhandene-datei-wird-aufgenommen-nicht-ueberschrieben.md)). |
| `unreadable` | Ein kaputtes Frontmatter ist ein Fehler in der Datei, keine Abweichung. |
| `ambiguous` | Zwei Dateien mit derselben Kennung: welche gilt, kann niemand außer dem Autor sagen. |

Sie erscheinen trotzdem im Bericht und halten den Exitcode oben. Wer fragt, ob
Datei und Log übereinstimmen, fragt nach beiden Richtungen; der Unterschied
zwischen „nichts gefunden" und „nichts angesehen" ist der Sinn des Kommandos.

Eine unlesbare Datei bricht den Bericht nicht ab. Sonst verdeckte ein einzelnes
halbfertiges Frontmatter jede Abweichung im restlichen Verzeichnis — und das
Kommando läuft im `pre-commit`, also genau dann, wenn Dateien halbfertig sind.

### `actor: human`, auch wenn eine Rolle aufruft

Das Ereignis trägt `actor: human`, wie §6 es wörtlich nennt — unabhängig davon,
wer `reconcile` aufgerufen hat. Der Grund ist, dass es keinen Aufrufkontext
gibt: die Änderung ist irgendwann zwischen zwei Läufen geschehen, und wer
nachsieht, ist nicht, wer geändert hat. `prepare()` trägt weiter den Akteur
seines Aufrufs ein; dort gibt es diesen Kontext.

Damit das keine Frage der Sorgfalt bleibt, nimmt `Reconcile()` **keinen**
Akteur an. Ein Kommando, das einen annimmt und dann verwirft, schreibt beim
nächsten Umbau doch den Aufrufer hinein.

Beide schreiben das Ereignis über eine Stelle (`logDrift`). Zwei Schreiber
desselben Typs laufen auseinander, und `stats` zählt diese Ereignisse: die
Kennzahl aus §6 darf nicht davon abhängen, auf welchem Weg eine Abweichung
auffiel.

### Das Aufsaugen muss idempotent sein

Nach `--write` steht im Frontmatter der projizierte Zustand. Beim nächsten Lauf
gibt es nichts zu finden. Ohne das Zurücksetzen zählte jeder `pre-commit`-Lauf
dieselbe Hand-Änderung erneut, und die Kennzahl aus §6 wäre „wie oft lief
`reconcile`". Ein Test prüft das über drei Läufe.

### Geschrieben wird eine Zeile, nicht die Datei

`task.Save()` erzeugt das Frontmatter neu. `yaml.Marshal` sortiert dabei die
Schlüssel des `meta:`-Blocks alphabetisch, wirft Kommentare weg und rückt mit
vier Leerzeichen ein. Für ein Kommando, das `state` korrigiert, ist das zu
viel: §2, Invariante 1 trennt die Nutzerdaten in `meta:` ab, und sie gehören
dem Nutzer.

`internal/task/front.go` setzt deshalb genau die Zeile, um die es geht, und
reicht alles andere Byte für Byte durch — dieselbe Entscheidung wie in
`internal/config/write.go` und ADR 0015, aus demselben Grund. Geschrieben wird
über eine Nachbardatei und `rename`.

## Konsequenzen

- Eine Hand-Änderung an einer Karte, die niemand mehr anfasst, wird gefunden.
  Die Kennzahl aus §6 zählt damit Hand-Änderungen und nicht Gelegenheiten.
- `gewerk reconcile` ist in `pre-commit` und in CI aufrufbar und braucht dort
  kein Flag.
- Die Reihenfolge beim Aufsaugen ist wie in `commit()`: erst das Ereignis, dann
  der Cache. Bricht es dazwischen ab, steht die Abweichung im Log und die Datei
  hinkt weiter hinterher; der nächste Lauf räumt das auf. Andersherum wäre die
  Hand-Änderung verschwunden, ohne je gezählt zu werden.
- `task.Save()` normalisiert den `meta:`-Block weiterhin — jeder `task move`
  tut das. Das ist eine Ungleichheit, die bleibt, bis `Save()` ebenfalls über
  `Front` schreibt. Sie hier mitzuerledigen hätte jeden Schreibpfad des Kerns
  berührt, und das ist eine andere Änderung als dieses Kommando.
- **Nachtrag:** der `untracked`-Befund hatte zunächst keinen Ausweg, und der
  naheliegende zerstörte Arbeit — `engine.Create` prüfte nur das Log und
  schrieb die Datei über `Save()` neu. Beides ist mit `task adopt` und einer
  Prüfung in `Create` geregelt
  ([ADR 0021](0021-eine-vorhandene-datei-wird-aufgenommen-nicht-ueberschrieben.md)).
  Die Richtungsregel dieses ADRs bleibt unberührt: aufgenommen wird eine Karte
  genau einmal, solange das Log nichts über sie sagt. Danach gilt das Log.
- `reconcile` ist `agentVisible: false`. §6 handelt von Hand-Änderungen an
  Dateien; ein Agent, der sie aufsaugen dürfte, bekäme einen Weg, seinen
  eigenen Zug am Prozess vorbei zu beglaubigen.

## Nachtrag: `--move` — durch die Gates, nicht um sie herum

Parallel zu diesem ADR war eine zweite Fassung von `reconcile` entstanden, die
jeden Handedit als Zug durch die Gates versuchte; der Projektinhaber hatte sie
so gewählt. Beim Zusammenführen blieb dieser ADR die Grundlage, und die zweite
Fassung kam als ausdrücklicher Zusatz dazu:

```sh
gewerk reconcile --move
```

- Eine Abweichung des Caches wird zuerst als Zug versucht, über denselben Weg
  wie `task move`: dieselben Gates, `requireHuman`, ein `judge`-Gate startet
  seinen Richter. Das Ereignis trägt `source: manual_edit`, der Akteur ist
  `human`.
- Geht der Zug nicht durch — keine Kante, ein Gate lehnt ab oder ist defekt —,
  gilt die Regel dieses ADRs: die Datei folgt dem Log, zeilengenau über
  `task.Front`.
- Gezählt wird jede Abweichung genau einmal: `prepare()` hält sie fest, ob der
  Zug gelingt oder nicht; danach schreibt `--move` kein zweites
  `drift_detected`.
- `--move` schreibt immer. Wer es sagt, will ziehen; eine Vorschau ist der
  Aufruf ohne Flag.

Der Einwand oben — „es wäre ein Weg um jedes Gate" — gilt für das
unbedingte Übernehmen und bleibt richtig. `--move` übernimmt nicht unbedingt:
es fragt dieselben Gates, die `task move` fragt. Der Standard bleibt, dass die
Datei dem Log folgt; nur wer `--move` sagt, meint den Handedit als Zug.
