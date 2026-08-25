# ADR 0014 — Das Board hat keinen eigenen Schreibpfad

- Status: akzeptiert
- Datum: 2026-08-25
- Betrifft: HANDOVER.md §2 (Invariante 3), §5.1, §8 (M5)

## Kontext

Invariante 3 lautet:

> Nur die CLI schreibt Zustand. UI und MCP sind Clients derselben
> Command-Registry, niemals eigene Schreibpfade.

Und §5.1 sagt, warum das überhaupt einlösbar ist:

> Kommandos werden einmal als Daten definiert; daraus generiert werden:
> CLI-Parser, MCP-Tool-Schema, HTTP-Routen der UI, Referenzdoku. Parität
> zwischen UI und CLI ist damit eine **Eigenschaft, kein Versprechen**.

Ein Board ist die Oberfläche, bei der die Versuchung am größten ist, sie zu
brechen: eine Spalte verschieben ist ein Klick, und ein direkter Schreibzugriff
wäre zwanzig Zeilen kürzer als der Umweg über ein Kommando.

## Entscheidung

**In `internal/ui` steht kein einziger Kommandoname** außer dem, das die Seite
anzeigt. Jede Route entsteht aus `registry.All()`; der Pfad ist eine Funktion
des Namens (`task.move` → `/api/task/move`).

Der Test dazu ist der eigentliche Gegenstand dieses ADR: er zählt die Registry
durch, ruft jede Route auf und verlangt, dass keine mit 404 antwortet. Damit
ist die Zusage aus §5.1 prüfbar — ein neu hinzugefügtes Kommando ist ohne
Zutun erreichbar, und eine von Hand gepflegte Routenliste fällt sofort auf.
Ohne die Erzeugung fällt der Test.

Ein zweiter Test schließt die andere Richtung: nach einem Zug über HTTP steht
das Ereignis im Log der CLI, nicht an einem UI-eigenen Ort.

## Der Zyklus und wie er aufgelöst ist

Das Board muss die Registry kennen — es ist ihr Client. Die Registry darf
umgekehrt nichts vom Board wissen, sonst hinge sie an einer ihrer Oberflächen
und die nächste (MCP) bekäme dasselbe Problem.

Aufgelöst durch einen Haken, den `cli` beim Start einhängt
(`registry.SetUIServer`) — dieselbe Bauform wie `config.SetCommandCheck`. Die
Verbindung entsteht an der einzigen Stelle, die ohnehin beides kennt.

## Nur die Rückschleife

`gewerk ui` bindet ausschließlich auf `127.0.0.1` und weist andere Adressen
ab. §8 nennt es ein „lokales Board-UI": es hat keine Anmeldung, und jeder
Aufruf schreibt Zustand. An ein Netz gehört es nicht, und die Weigerung ist
besser als eine Warnung, die niemand liest.

## Was das Board *nicht* kann

Kommandos, die einen Datenstrom lesen (`usage --from pi`), sind über HTTP
nicht aufrufbar. Sie tragen dafür ein Merkmal in der Registry, und die Route
antwortet mit einer Begründung statt ins Leere zu laufen.

Am Board sitzt ein Mensch: `requireHuman` (§4.1) gilt also, und die
Kommandobeschränkung der Rollen (§4.6) greift nicht — sie beschränkt die
Werkzeugoberfläche von Agenten, nicht die von Personen.
