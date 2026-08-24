# ADR 0009 — Anbieterkosten als Gegenprobe, Sätze zurückgerechnet

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §4.5
- Revidiert eine Auslegung aus [ADR 0008](0008-runner-als-prozess.md)

## Kontext

M3 verwarf die vom Anbieter gemeldeten Kosten. Begründet war das mit §4.5:

> **Token sind Fakten, Geld ist abgeleitet.** Niemals nur einen Dollarbetrag
> speichern. Preistabelle versioniert im Repo, Umrechnung beim Auswerten.

Das war zu streng gelesen. Der Satz sagt „niemals **nur**" — Token *und*
Betrag zu speichern verbietet er nicht. Und die Kosten wegzuwerfen hatte einen
konkreten Preis: die Cache-Sätze standen in `pricing.json` als `null`, weil
keine belegte Quelle vorlag, und ohne sie ließ sich kein Betrag ausrechnen.

Dabei liefert Pi die Kosten **je Klasse**, nicht als Summe:

```typescript
cost: { input, output, cacheRead, cacheWrite, total }
```

Aus jedem Paar aus Tokenzahl und Betrag lässt sich der Satz zurückrechnen.
Genau die Zellen, die leer waren.

## Entscheidung

**Der gemeldete Betrag kommt mit ins Log**, unter Namen, die seine Herkunft
tragen: `provider_cost_input_micros`, `provider_cost_total_micros` und so
fort. Nie als `cost` allein — er soll von einer eigenen Rechnung nicht zu
verwechseln sein.

**Als ganze Mikroeinheiten, nicht als Kommazahl.** Das Log ist git-diffbar
gedacht (§4.4), und `0.42` kann auf zwei Rechnern als `0.42000000000000004`
herauskommen. Unterhalb eines Millionstels ist ohnehin nichts
bedeutungstragend.

**Die Ableitungsrichtung bleibt Token → Geld über die eigene Tabelle.** Der
Betrag des Anbieters ist nie die verbindliche Zahl. Er entstand mit *dessen*
Preistabelle zum Zeitpunkt des Laufs; ist die veraltet oder gilt ein anderer
Vertrag (Bedrock, Vertex, Rabatte), hat man den Fehler eingefroren und kann
ihn nie zurückrechnen. Mit Token geht das immer.

## `pricing learn`

Ein Kommando rechnet aus den beobachteten Paaren Sätze zurück und **schlägt
sie vor**. Es schreibt nur mit `--write`, und auch dann nur, was eindeutig ist.

Das spiegelt bewusst §4.7s eigenes Muster für `kb suggest`:

> läuft *offline* und schlägt einem Menschen Verweise vor. Die Entscheidung
> landet im Dokument, nicht im Lauf.

Drei Vorkehrungen, ohne die das Kommando schädlich wäre:

1. **Kein Mittelwert über einen Preiswechsel.** Widersprechen sich die
   Beobachtungen um mehr als zwei Prozent, wird die Spanne gemeldet und
   *kein* Satz vorgeschlagen. Ein gemittelter Satz über einen Preiswechsel
   hinweg ist falscher als gar keiner, weil er wie eine Zahl aussieht.
2. **Kleine Beobachtungen begründen keinen Widerspruch.** Beträge sind ganze
   Mikroeinheiten; bei zehn Token macht die Rundung allein ein Prozent aus.
   Solche Beobachtungen fließen in die Summe ein, aber nicht in die Frage, ob
   sich zwei Sätze widersprechen.
3. **Null Token belegen keinen Satz von null.** „Keine Cache-Writes, keine
   Kosten" ist kein Beleg.

Der Satz selbst wird aus den *Summen* gebildet, nicht als Mittel der
Einzelsätze — so mitteln sich die Rundungsfehler heraus.

## Konsequenzen

- Der Nutzer kommt zu belegten Sätzen, ohne sie abzutippen, und sieht, woher
  jeder stammt.
- Die Gegenprobe zeigt, wenn die Tabelle veraltet: weicht die eigene Rechnung
  vom gemeldeten Betrag ab, hat sich ein Preis geändert. In der Erprobung fiel
  genau so ein Fall auf — eigene Rechnung 4,50, Anbieter 4,62, und die
  Differenz waren exakt die Token eines Laufs zum neuen Satz.
- `stats` weist einen Betrag nur aus, wenn *jeder* Aufruf der Zelle
  vollständig bepreist war. Sonst nennt es die fehlenden Klassen. Eine
  Teilsumme, die wie eine Gesamtsumme aussieht, wäre die schlechtere Antwort.
