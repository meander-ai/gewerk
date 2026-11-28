# ADR 0021 — Eine vorhandene Datei wird aufgenommen, nicht überschrieben

- Status: akzeptiert
- Datum: 2026-11-28
- Betrifft: HANDOVER.md §2 (Invariante 1 und 2), §6, §5.2
- Folgt aus: [ADR 0019](0019-reconcile-saugt-in-eine-richtung-auf.md), [ADR 0020](0020-migrate-schritte-als-daten-dokumente-statt-strukturen.md)

## Kontext

ADR 0019 ließ einen Befund offen: eine Task-Datei, die im Log nicht steht
(`untracked`). `reconcile` meldet sie, löst sie aber nicht — und es gab keinen
Weg, sie zu lösen.

Schlimmer als „kein Weg": der naheliegende Weg zerstörte Arbeit. `task create`
prüfte nur, ob die Aufgabe im **Log** steht. Eine von Hand geschriebene Datei
steht dort nicht, also legte `Create` die Aufgabe an und schrieb die Datei über
`Save()` neu. Von Hand nachgeprüft: nach `gewerk task create 210 "Von Hand"`
war aus einer Karte mit Beschreibung und `meta:`-Block ein leeres Gerüst
geworden. Kein `TASK_EXISTS`, keine Warnung.

Das traf genau den Fall, für den `reconcile` und `migrate` gebaut wurden: ein
Projekt, das sein Board als Dateien mitbringt. Dessen Karten stehen alle im
`untracked`-Zustand, CI bleibt rot, und das einzige angebotene Kommando hätte
jede Karte geleert.

## Entscheidung

Zwei Teile, und der erste ist der wichtigere.

### `create` legt an, es überschreibt nicht

`Create` prüft jetzt beides: das Log **und** das Verzeichnis. Liegt zu einer
Kennung schon eine Datei, wird abgelehnt — mit `TASK_EXISTS` und dem Verweis
auf `task adopt`.

Die Prüfung läuft über `task.Paths()` und nicht über `task.Find()`, also über
den Dateinamen und nicht über das geladene Frontmatter. Das ist Absicht: die
Frage „gibt es dazu schon eine Datei?" darf nicht daran hängen, ob die Datei
lädt. Sonst überschriebe `create` ausgerechnet die kaputte Datei, an der gerade
jemand arbeitet.

### `task adopt` nimmt vorhandene Dateien ins Log auf

Ohne Kennung alle Dateien, die im Log fehlen; mit Kennung genau eine. Trocken,
bis `--write` kommt.

Geschrieben wird genau ein Ereignis je Datei: `task_created` mit `title` und
`state` aus dem Frontmatter, `actor: human`, `source: manual_edit`.

Von der Datei wird **höchstens die Zeile `state`** angefasst, und nur wenn sie
fehlt: ohne sie stünde die Karte vom ersten Augenblick an als Abweichung da,
und ein Import von hundert Karten zählte hundertmal als „am Prozess vorbei"
(§6). Nach dem Aufnehmen stimmen Datei und Log überein — dieselbe Zusage wie
bei `reconcile`. Prosa, `meta:`-Block und Kommentare bleiben unberührt
(Invariante 1).

Kein neuer Ereignistyp. Die Aufgabe ist wirklich entstanden; dass sie neben dem
Prozess entstand, sagt `source` — genau die Unterscheidung, für die es das Feld
gibt („was im Prozess geschehen ist, von solchem, was am Prozess geschehen
ist"). Alle drei Leser des Logs — Projektion, `stats`, OCEL-Export — nehmen den
Zustand ohnehin aus den Attributen und brauchen keine Änderung.

### Die Spalte kommt aus der Datei, und das ist eine Grenze

Eine aufgenommene Karte landet in der Spalte, die ihr Frontmatter nennt. Nicht
am Anfang des Boards: ein mitgebrachtes Board, das vollständig in `backlog`
landet, ist kein übernommenes Board, und 104 Karten durch die Kette zu bewegen
hieße, 104 Gates über historische Arbeit laufen zu lassen.

Damit nimmt dieses Kommando dem Frontmatter einmal ab, was ADR 0019 ihm
ausdrücklich verweigert: es bestimmt einen Zustand. Der Unterschied ist, dass
es hier **keine Projektion gibt, der es widerspräche**. Bei `reconcile` steht
im Log eine Geschichte, und ein Handedit will sie überschreiben; hier steht
nichts, und die Datei ist die einzige Quelle. Aufgenommen wird eine Karte
genau einmal — danach gilt das Log, und ein Handedit ist wieder eine Abweichung.

Daraus folgen drei Grenzen:

- **Nur Menschen.** `agentVisible: false`. Wer eine Datei ins Log heben darf,
  kann sich eine Aufgabe in jeder Spalte erfinden — mit `state: done` auch
  hinter jedem Gate. §4.8 lässt Karten und Läufe dem Menschen.
- **Nur bekannte Spalten.** Nennt die Datei eine Spalte, die das Board nicht
  hat, wird sie nicht aufgenommen: die Aufgabe stünde vom ersten Ereignis an
  gestrandet da (ADR 0015). Dieses Kommando soll ein Board herüberholen, nicht
  einen Schaden anlegen.
- **Sichtbar in der Auswertung.** `gewerk stats` zählt die aufgenommenen Karten
  getrennt (`adopted`) und sagt dazu, dass ihre Verweildauer erst ab dem
  Aufnehmen zählt. Das ist keine Kosmetik: eine mitgebrachte Karte hat vor
  ihrem ersten Ereignis keine Geschichte, und ohne die Zahl daneben sieht ein
  Import aus wie hundert Karten, die gerade erst in `review` gekommen sind.

Eine Datei ohne `state` landet am Anfang. Das ist die einzige Annahme des
Kommandos und die harmloseste, die es gibt; die Zeile wird dabei ergänzt.

### Diese Regel wurde ausdrücklich bestätigt

Sie berührt Invariante 2 näher als alles andere in diesem Repo, und sie wurde
deshalb nicht nebenbei getroffen, sondern vorgelegt. Zwei Alternativen standen
daneben:

- **Immer am Boardanfang aufnehmen.** Hätte die Invariante unberührt gelassen,
  und das mitgebrachte Board verloren: hundert Karten stünden in `backlog`,
  und die Information, wo sie wirklich stehen, wäre genau einmal vorhanden
  gewesen — in der Datei, die man gerade gelesen hat. Sie wieder einzusortieren
  hieße, hundert Gates über fertige Arbeit laufen zu lassen.
- **Spalte aus der Datei nur mit einem ausdrücklichen Flag.** Hätte dieselbe
  Tür gelassen und einen Schalter davor gestellt. Ein Flag, das beim Import
  immer gesetzt wird, ist keine Grenze, sondern eine Zeile mehr in der
  Anleitung.

Entschieden wurde für die Spalte aus der Datei. Der Preis ist benannt: `adopt`
bleibt auch nach dem Import ein Weg für Menschen, eine Karte hinter jedem Gate
entstehen zu lassen — neue Datei mit `state: done`, ein `adopt --write`, fertig.
Dagegen steht, was §6 ohnehin über Durchsetzung sagt: ein Agent lässt sich
technisch nicht am Schreiben hindern, und die Reihenfolge ist „CLI so gut
machen, dass direkter Dateizugriff unattraktiv ist", nicht „jeden Weg
versperren". Was zählt, ist dass dieser Weg eng ist, Menschen vorbehalten
bleibt und im Log als `source: manual_edit` steht, statt sich als regulärer Zug
auszugeben.

### Vier Dinge werden abgelehnt, nicht entschieden

Beim Aufnehmen eines fremden Boards ist keiner dieser Fälle exotisch:

| Abgelehnt | Warum |
|---|---|
| Spalte nicht im Board | Die Aufgabe stünde vom ersten Ereignis an gestrandet da (ADR 0015). |
| Dateiname trägt die Kennung nicht | Die Zustandsmaschine sucht die Datei über den Dateinamen (`task.Find`), dieses Kommando liest die Kennung aus dem Frontmatter. Weichen beide ab, ist die Aufgabe im Log und ihre Datei für jeden Zug unerreichbar: `task advance` liefe durch, ohne das Frontmatter nachzuziehen, und jeder `reconcile` danach fände eine Abweichung, die niemand verursacht hat. |
| Datei lädt nicht | Ein eigenes Feld auf oberster Ebene lehnt `task.Load` ab (Invariante 1) — beim Übernehmen eines fremden Formats der Normalfall. Würden solche Dateien übergangen, meldete das Kommando „keine Datei, die im Log fehlt" und endete mit 0, während hundert Karten unlesbar im Verzeichnis liegen. Das ist die Antwort, die am teuersten falsch ist. |
| Doppelte Kennung | Welche von zwei Dateien gilt, kann nur der Autor sagen — ADR 0019 nennt genau das die Entscheidung, die kein Kommando trifft. |

Alle vier erscheinen im Bericht mit `!` und halten mit `--write` den Exitcode
oben.

### Trocken ist der Standard, aber dies ist kein Gate

Wie `reconcile` und `migrate` schreibt `adopt` erst mit `--write`. Der Grund
ist hier ein eigener: **das Log ist append-only.** Ein Ereignis darin bleibt
darin; es gibt kein Zurücknehmen, nur ein Danebenschreiben. Wer 104 Karten
aufnimmt, soll vorher sehen, mit welcher Spalte jede ankommt.

Anders als die beiden anderen antwortet der trockene Lauf aber mit **Exitcode
0** und dem Bericht, auch wenn eine Datei darin nicht aufnehmbar ist. „Würde
aufnehmen" ist die Antwort auf die gestellte Frage und kein Zustand, der
jemanden aufhalten soll — `adopt` ist kein CI-Gate, es ist ein Handgriff. Eine
einzelne Karte mit unbekannter Spalte darf den Plan für die anderen hundert
nicht verdecken; im Bericht trägt sie ein `!`.

Mit `--write` ist es umgekehrt: was liegen bleibt, ergibt einen Exitcode
ungleich null, und die Meldung nennt beides — was ankam und was nicht. Wer
erfährt, dass drei Karten liegen blieben, muss im selben Atemzug erfahren, dass
hundert jetzt im Log stehen.

## Der Weg eines mitgebrachten Boards

```sh
gewerk migrate --write        # Dateien auf den Frontmatter-Vertrag heben
gewerk task adopt             # ansehen, mit welcher Spalte jede Karte ankommt
gewerk task adopt --write     # ins Log aufnehmen; die Dateien bleiben unberührt
gewerk reconcile              # still
```

Ein Test geht diesen Weg vollständig, bis zum ersten `task advance` danach.

## Konsequenzen

- Der `untracked`-Befund aus ADR 0019 hat einen Weg. Der Hinweis dort nennt ihn.
- Eine Task-Datei kann nicht mehr durch ein Kommando verloren gehen. Es gibt
  keinen Schreibpfad mehr, der eine vorhandene Datei neu erzeugt, ohne sie
  gelesen zu haben.
- `task adopt` ist der einzige Weg, auf dem ein Zustand aus einer Datei ins Log
  kommt. Er ist auf einen Menschen, auf bekannte Spalten und auf Karten ohne
  Log-Geschichte begrenzt, und er ist im Log als solcher erkennbar.
- Was `adopt` **nicht** tut: Prosa erfinden. Eine Aufgabe, die im Log steht und
  keine Datei hat, bleibt ein Befund von `reconcile` — in diese Richtung gibt
  es nichts aufzunehmen.
- Fremde Frontmatter-Felder bleiben ein Hindernis: `task.Load` lehnt unbekannte
  Systemfelder ab (Invariante 1), und `adopt` liest über denselben Leser. Wer
  Karten mit eigenen Feldern mitbringt, legt sie zuerst unter `meta:`. Das ist
  Arbeit am fremden Format und gehört in einen Importeur, nicht hierher.
