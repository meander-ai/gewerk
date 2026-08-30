# ADR 0017 — Die Kaskade: Board → Gewerk → Spalte → Rolle → Aufgabe

- Status: akzeptiert
- Datum: 2026-08-30
- Betrifft: HANDOVER.md §2 (Invariante 4 und 5), §4.6, §4.7
- Folgt aus: [ADR 0006](0006-berechtigungen.md), [ADR 0007](0007-assign-haengt-an-der-ausgehenden-kante.md)

## Kontext

Bis hierher gab es zwei Achsen (Rolle × Zustand) und eine Zuordnung von Arbeit
über `assign` an der ausgehenden Kante. Das Board war eine Spaltenfolge, die
Rollen waren eine flache Liste, und dazwischen stand nichts.

Gefehlt hat die Ebene, die ein Team tatsächlich hat: **ein Board besteht aus
Spalten, die Spalten sind Gewerken zugeordnet, die Gewerke bestehen aus
Agenten.** Und jede dieser Ebenen hat etwas zu sagen — zum Prompt wie zu den
Rechten. Was in `review` gilt, gilt dort für jeden, der hineinkommt; was die
Redaktion ausmacht, gilt für jeden ihrer Agenten.

## Zum Begriff

§4.6 des Handovers nennt eine Gruppe von *Scopes* „Gewerk":

```ts
const gewerk = { frontend: [scope.glossary, scope.adr, scope.ux, scope.webCode] };
```

Diese Gruppe heißt in der Config `bundles` und behält ihren Namen. `gewerke`
bezeichnet ab hier eine Gruppe von **Agenten**. Der Handover-Text bleibt
stehen, wie er ist; das Glossar hält beide Bedeutungen auseinander.

## Entscheidung

Fünf Ebenen, die zweierlei beitragen: Prompt und Rechte.

### Rechte — eine Regel

> **Nur die Rolle gewährt. Board, Gewerk, Spalte und Aufgabe verengen nur.**

```
Read  = Rolle ∩ Board ∩ Gewerk ∩ Spalte ∩ Aufgabe
Write = dasselbe, plus die leere Menge, wenn die Spalte readonly ist
Deny  = Projekt ∪ Gewerk ∪ Rolle
```

Das ist Invariante 5 wörtlich: Schnittmenge, kommutativ, keine
Spezifitätsregeln, keine Ebene holt etwas zurück. `scope.Intersect` ist
variadisch und bringt die Terme in kanonische Ordnung — die Reihenfolge der
Ebenen ist Leseordnung, nicht Vorrang, und das ist testbar statt behauptet.

Warum nur die Rolle gewährt: §4.6 nennt für `scope` den Standard „eng". Das
gilt für die Achse, die etwas *zuteilt*. Eine Spalte, die nichts sagt, will
nichts wegnehmen — sie ist das Universum, und ein Universum verengt keine
Schnittmenge. Andernfalls müsste jede Spalte aufzählen, was sie *nicht* meint.

`readonly` ist kein Sonderfall im Operator, sondern ein weiterer Term: die
leere Menge schneidet alles weg. Damit bleibt die Auflösung eine
Schnittmenge und wird keine Fallunterscheidung.

### Prompt — dieselbe Reihenfolge

```
Board → Gewerk → Spalte → Rolle (ihre `layers`) → Aufgabe
```

Die ersten drei sind **nicht** Teil von `layers`, und das ist Absicht: sie
gehören nicht der Rolle. Eine Aufgabe *ist* in einer Spalte, ein Agent *ist* in
seinem Gewerk. Wäre der Beitrag der Spalte pro Rolle abwählbar, könnte eine
Rolle die Regeln ihrer Spalte stillschweigend überhören — und genau dafür gibt
es den Text („in review wird beurteilt, nicht gebaut").

Alle drei sind stabil im Sinne von §4.7 und bilden damit den Anfang des
cachefähigen Präfixes. Der Preis: der Spalten-Block liegt vor den Layern der
Rolle, und wechselt ein Agent die Spalte, ist alles danach neu. Wenn das
drückt, ist die Antwort ein kürzerer Spalten-Text und keine andere Reihenfolge.

Invariante 4 bleibt gewahrt: die Kaskade ist eine reine Funktion aus Config,
Rolle, Spalte und Aufgabe. Keine Suche, keine Zeit, keine Modellaufrufe.

### Ein Gewerk wirkt nur, wo es zuständig ist

Ein Gewerk, in dem die Rolle zwar steht, das aber für eine andere Spalte gilt,
trägt **weder Text noch Einschränkung** bei. Sein Brief stünde sonst in einem
Prompt, in dem er nicht gilt; und eine Rolle in zwei Gewerken verengte sich
überall auf den Schnitt beider, auch dort, wo keines zuständig ist.

Beide Seiten benutzen dieselbe Auswahl — das war beim Bauen zunächst nicht so,
und ein Test hat die Abweichung gefunden.

### Arbeit finden

`next` findet Arbeit für eine Rolle in den Spalten ihrer Gewerke. `assign` an
der ausgehenden Kante gilt daneben weiter: es war der Weg vor den Gewerken und
ist der feinere von beiden. ADR 0007 wird damit nicht abgelöst, sondern
ergänzt — die grobe Zuordnung macht das Gewerk, die feine die Kante.

### Die Aufgabe bekommt `grant`, aber kein `deny`

Die unterste Ebene darf verengen: `grant: ["auth"]` im Frontmatter heißt „hier
geht es nur um diesen Teilbaum". Sie kann dabei nie zu weit gehen — eine
Schnittmenge wird durch einen weiteren Term nur kleiner.

Ein `deny` gibt es dort **nicht**. §4.6 nennt deny die „echte
Sicherheitsgrenze, nur zentral änderbar"; über hunderte Aufgabendateien
verteilt wäre es keine Grenze mehr, sondern eine Suchaufgabe. Ein Gewerk darf
eines führen — es ist eine zentrale Stelle, eine Aufgabe ist keine.

### Sichtbar bleiben

`context --explain` nennt jetzt zuerst die Kaskade: welche Ebene was beigetragen
hat, samt der Ebenen, die schweigen. Der Bericht beantwortete bisher „warum ist
diese Datei drin"; bei fünf Ebenen ist die erste Frage aber „**wer** hat hier
eingeschränkt".

Dazu: eine Gewährung kann jetzt von mehr als einer Stelle zurückgenommen
werden. Der Bericht zeigt alle — wer nur eine sieht, hebt sie auf und wundert
sich, dass sich nichts ändert.

## Konsequenzen

- Der Config-Vertrag wächst um `gewerke`, `board.brief`, `board.grant` und
  `states.<spalte>.brief`; der Frontmatter-Vertrag um `grant`. Beides additiv,
  eine alte Config lädt unverändert weiter.
- `Config.Access` nimmt statt zweier Zeichenketten ein `Subject` — die
  Aufgabe gehört zur Frage, sobald sie eine Ebene ist.
- Fünf Ebenen sind fünf Stellen, an denen ein Prompt dünn werden kann. Das ist
  der Preis der Struktur; die Antwort darauf ist `--explain`, nicht weniger
  Ebenen.
- Was ein Gewerk *nicht* ist: eine Rechtequelle. Es gewährt nichts, es
  schneidet. Wer einer Gruppe von Agenten etwas geben will, gibt es den Rollen
  oder dem Board.
