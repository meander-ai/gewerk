# ADR 0015 — Spalten ändern, ohne die Config zu verlieren

- Status: akzeptiert
- Datum: 2026-08-25
- Betrifft: HANDOVER.md §4.2, §2 (Invariante 2), §5.1
- Folgt aus: [ADR 0002](0002-config-json-schema.md), [ADR 0003](0003-strenge-der-zustandsmaschine.md)

## Kontext

Das Board war nie fest verdrahtet — `board.states` und `transitions` stehen in
`.gewerk/config.json`, und kein Spaltenname steht im Programmtext. Wer eine
Spalte wollte, editierte die Datei. Das ging, hatte aber zwei Kanten.

**Erstens** war eine gelöschte Spalte eine Falle. Wer `doing` aus
`board.states` strich, während eine Aufgabe darin stand, bekam keine Meldung.
Die Aufgabe verschwand aus `board show` und war zugleich unbeweglich: aus einem
Zustand, den die Config nicht kennt, führt keine Kante, und `task move` lehnte
mit `NO_SUCH_TRANSITION` ab — einer Meldung, die auf den Zug zeigt statt auf die
Config. Es gab keinen Weg heraus außer dem Editor.

**Zweitens** muss man beim Einfügen an mehr denken als an den Namen. §4.2
verlangt, dass jede Spalte erreichbar und keine eine Sackgasse ist; eine neue
Spalte ohne Kanten lässt die Config nicht mehr laden. Und die Kante, die man
aufschneidet, trägt womöglich Gates, eine Zuweisung oder `requireHuman`.

## Entscheidung

Zwei Kommandos in der Registry, `board.add` und `board.remove`. Sie sind der
einzige neue Schreibpfad, gehen aber durch dieselbe Registry wie alles andere —
CLI-Parser und HTTP-Route entstehen daraus ohne Zutun (§5.1).

### Eigenschaften wandern mit dem Ziel

Wird eine Spalte eingefügt, müssen fremde Kanten umgehängt werden. Die Frage
ist, was dabei mitwandert. Die Regel lautet: **Gates, `assign` und
`requireHuman` beschreiben, was beim *Ankommen* gilt, und bleiben deshalb an der
Kante, die ihr ursprüngliches Ziel behält.**

```
vorher:   review --requireHuman--> done
add deploy --before done
nachher:  review --> deploy --requireHuman--> done
```

Die Gegenrichtung — die Eigenschaft bleibt an der Kante, die ihren Ursprung
behält — hätte den einzigen menschlichen Kontrollpunkt der ausgelieferten
Config eine Spalte nach vorn verschoben und `done` ohne Bewachung gelassen. Das
ist nicht, was jemand meint, der eine Spalte vor `done` schiebt.

Beim Entfernen gilt dieselbe Regel, um eine zweite Stufe ergänzt: Die Brücke
`A -> B` erbt von `s -> B`; trägt diese Kante nichts und `A -> s` schon, erbt
sie von dort. Ohne die zweite Stufe verlöre ein Board Gates an einer Stelle, an
der sie niemand vermisst, bis sie fehlen.

Zusammen machen die beiden Regeln `add` und `remove` zu exakten Umkehrungen —
ein Test prüft das byteweise für vier Einfügestellen.

Wo mehrere Kanten mit *verschiedenen* Eigenschaften auf ein Ziel fallen, gibt es
keine ehrliche Zusammenfassung. Dann bleibt jede, wo sie war, und der Bericht
sagt es. Jede eingefügte und jede verschwundene Kante wird ohnehin genannt: das
Kommando ändert eine Datei, nach deren Inhalt nicht gefragt wurde.

### Aufgaben ziehen über das Log um

`board remove --to <spalte>` bewegt die Aufgaben aus der verschwindenden Spalte.
Das geht bewusst **nicht** durch `Move()`: es gibt keine Kante, über die dieser
Zug liefe, und darum auch keine Gates, die etwas zu prüfen hätten. Was bleibt,
ist Invariante 2 — erst das Ereignis, dann der Frontmatter-Cache.

Die Events tragen `source: "board_edit"`, und `stats` liest das: §6 zählt mit
Nacharbeit, „wie oft wird am Prozess vorbei gearbeitet". Ein Umzug aus einer
entfernten Spalte zeigt rückwärts, ist aber kein Rückschritt *im* Prozess — der
Prozess selbst wurde geändert. Ohne die Unterscheidung erschiene jede
Boardänderung als eine Reihe gescheiterter Reviews. Die Verweildauer zählt
dagegen weiter mit: die Aufgabe stand wirklich so lange in dieser Spalte.

Ohne `--to` wird abgelehnt, solange Aufgaben in der Spalte stehen. Die
Alternative wäre, sie stillschweigend zurückzulassen — also genau der Schaden,
den dieses Kommando beseitigen soll.

Die Reihenfolge ist: prüfen, ob die neue Config lädt → Aufgaben bewegen → Config
schreiben. Bricht es dazwischen ab, stehen die Aufgaben im Ziel und die Spalte
ist noch da; ein erneuter Aufruf räumt das auf. Andersherum wären sie
gestrandet.

### Gestrandetes wird gemeldet, nicht verschluckt

Für Configs, die von Hand entstanden sind, bleibt der Schaden möglich. Er wird
jetzt sichtbar:

- `board show` hängt einen Block **gestrandet** an — unter dem Board, nicht als
  weitere Spalte darin. Das Board zeigt den Vertrag; diese Aufgaben stehen
  außerhalb davon, und sie mitzuzeichnen hieße zu behaupten, es sei alles in
  Ordnung.
- `task move` antwortet mit `TASK_STRANDED` statt `NO_SUCH_TRANSITION`, und die
  Handlungsanweisung nennt beide Wege: die Spalte zurückholen oder sie abräumen.
- `board remove` nimmt auch eine Spalte an, die gar nicht mehr in `board.states`
  steht. Dann bleibt die Config unberührt und nur die Aufgaben ziehen um — ein
  Kommando für beide Fälle, weil es dieselbe Frage beantwortet.

Ermittelt wird die Liste aus derselben Gruppierung, aus der das Board entsteht.
Damit kann sie nicht von dem abweichen, was angezeigt wird.

### Kein Kommando für Agenten

Beide sind `agentVisible: false`. Das Board ist der Vertrag, unter dem Agenten
arbeiten; wer ihn ändern darf, arbeitet nicht mehr darunter. §5.2 gibt einem
Agenten eine Arbeitsanweisung, nicht die Werkbank, auf der sie entsteht.

### Geschrieben wird die Änderung, nicht die Datei

`json.MarshalIndent` hätte den Inhalt richtig zurückgeschrieben und dabei alles
andere zerlegt: jede Liste auf eine Zeile pro Eintrag (aus sechs Spalten werden
acht Zeilen, aus sieben Übergängen dreißig), die Abschnitte in der Reihenfolge
der Go-Felder und die Schlüssel jeder Map alphabetisch. Wer sein Team in der
Reihenfolge aufgeschrieben hat, in der es arbeitet, fände es sortiert wieder.
Die Config ist eine Datei, die Menschen im Editor pflegen (ADR 0002).

`internal/config/write.go` geht deshalb zweistufig vor:

1. **Die vorhandene Datei wird gelesen und nur an zwei Stellen ersetzt** —
   `board` und `transitions`. Jeder andere Eintrag wird buchstäblich
   durchgereicht, mit seinem Platz, seinen Schlüsseln und seinen Zeilenumbrüchen.
   Auch dann, wenn seine Zeilen länger sind, als der Formatierer sie schriebe:
   der Nutzer hat sie so geschrieben.
2. **Was neu geschrieben wird, folgt der Schreibweise der Vorlage.** Ein Wert
   bleibt auf seiner Zeile, solange er in 80 Spalten passt *und* nichts
   Verschachteltes enthält — die zweite Bedingung verhindert, dass ein
   handgeschriebener Gate-Block auf eine unlesbare Zeile schrumpft. Das ist die
   Umkehrung desselben Fehlers.

Zwei Tests nageln das fest: die ausgelieferte Vorlage muss Laden und Schreiben
byteweise unverändert überstehen, und ein Abschnitt jenseits von `transitions`
muss Zeile für Zeile derselbe bleiben. Was der Nutzer weggelassen hat, bleibt
weggelassen — `start` und `end` tauchen nicht auf, nur weil `board add` einmal
darüber gelaufen ist.

## Was `board add` nicht kann

Ein Board bleibt eine Kette. Kanten quer über mehrere Spalten, ein anderer
Start- oder Endzustand, Gates an einer neuen Kante — das schreibt man weiter im
Editor. Die Kommandos decken den häufigen Fall ab (eine Spalte kommt dazu, eine
fällt weg) und lassen den seltenen dort, wo er ohnehin besser aufgehoben ist.
§10.2: nicht vorbauen.

## Was noch nicht mitgezogen wird

Ein `states`-Block in der Config, der die entfernte Spalte nennt, wird **nicht**
mit entfernt. `validateRoles()` lehnt die Änderung dann ab:

```
CONFIG_INVALID: spalte "review" entfernen: states: "review" ist keine Spalte
aus board.states
```

Das ist die richtige Reihenfolge — nichts stirbt still —, aber die Meldung zeigt
auf das Symptom statt auf den Handgriff. Der Block muss von Hand weg, dann geht
der Aufruf durch. Ihn automatisch mitzunehmen hieße, Rechtekonfiguration ohne
Nachfrage zu löschen; das ist eine andere Entscheidung als eine Spalte
umzuhängen.

## Konsequenzen

- Ein Projekt kann mit zwei Spalten anfangen und wachsen; das Minimum bleibt
  zwei, weil §4.2 genau einen Start- und einen Endzustand verlangt.
- Eine von Hand entfernte Spalte ist kein stiller Datenverlust mehr.
- `config.json` wird von einem Programm geschrieben. Innerhalb von
  `transitions` schreibt es Vorgabewerte aus, die vorher weggelassen waren —
  ein Gate ohne `type` bekommt `"cmd"` eingetragen. Das ist bedeutungsgleich
  und geschieht genau einmal; alles außerhalb bleibt unberührt.
- Die Verdrahtungsregel ist eine Entscheidung, keine Naturgegebenheit. Der
  Bericht nennt jede berührte Kante, damit sie nachprüfbar bleibt.
