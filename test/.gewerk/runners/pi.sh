#!/bin/sh
# Runner-Adapter für Pi (https://github.com/earendil-works/pi-mono).
#
# Ein Runner ist ein Prozess, kein Plugin (HANDOVER.md §7, analog zu §4.3 für
# Gates). gewerk reicht die Lauf-Beschreibung als JSON auf stdin herein und
# setzt zusätzlich die GEWERK_*-Variablen; zurück erwartet es einen
# Nutzungsbericht auf stdout.
#
# Dieses Skript gehört dir. Modell, Denktiefe und Werkzeugauswahl sind
# Projektentscheidungen — hier stehen nur Vorgaben.
set -eu

MODEL="${GEWERK_PI_MODEL:-anthropic/claude-opus-5}"
THINKING="${GEWERK_PI_THINKING:-medium}"

stream=$(mktemp)
trap 'rm -f "$stream"' EXIT

# Die Arbeitsanweisung. Der gerenderte Kontext (§4.7) sagt dem Agenten, wer er
# ist und was gilt; hier steht nur das Mechanische: was zu schreiben und wie zu
# übergeben ist.
prompt="Du arbeitest an Aufgabe ${GEWERK_TASK} in der Rolle ${GEWERK_ROLE}.
Die Aufgabe steht in der Spalte ${GEWERK_STATE}.

Wenn du fertig bist:
1. Schreibe dein Ergebnis nach ${GEWERK_ARTIFACT:-(kein Artefakt verlangt)}.
   Die Datei ist Markdown und muss diese Abschnitte als Überschriften
   enthalten, jeweils mit Text darunter: ${GEWERK_ARTIFACT_SECTIONS:-(keine vorgeschrieben)}
   Eine Überschrift schreibt man als: ## Name
   Ohne diese Datei lehnt das Gate den Übergang ab, und der nächste Lauf
   startet blind.
2. Übergib mit: gewerk task move ${GEWERK_TASK} <spalte> --actor ${GEWERK_ROLE}
   Erlaubte Spalten: ${GEWERK_ALLOWED_NEXT}

Ändere nichts unter .gewerk/ von Hand. Zustand wird ausschließlich über die
CLI geschrieben."

# --append-system-prompt nimmt einen Dateipfad und hängt den Inhalt an.
# Der Kontext steht damit im stabilen Teil des Prompts — §4.7 nennt das
# gemeinsame Präfix den größten einzelnen Kostenhebel.
# Der Exitcode wird festgehalten und am Ende durchgereicht. Ihn zu
# verschlucken wäre die schlimmere Variante: ein gescheiterter Aufruf (falsches
# Modell, fehlende Zugangsdaten, Drosselung) sähe im Log aus wie ein Lauf, der
# stattfand und nichts verbraucht hat.
# stdin wird bewusst geschlossen. Das Runner-Protokoll legt dort die
# Lauf-Beschreibung als JSON ab (§4.3, analog für Runner), und `pi` liest
# stdin und stellt es der Nutzernachricht voran. Ohne die Umleitung landete
# der gerenderte Kontext ein zweites Mal im Prompt — einmal im stabilen
# Präfix, wo er hingehört, und einmal als JSON-Klumpen im flüchtigen Teil.
# Das verdoppelt die Eingabetoken und zerschlägt den Prompt-Cache, den §4.7
# den größten einzelnen Kostenhebel nennt.
#
# Alles, was dieses Skript braucht, steht in den GEWERK_*-Variablen.
if pi --print --mode json \
      --model "$MODEL" \
      --thinking "$THINKING" \
      --append-system-prompt "$GEWERK_CONTEXT_FILE" \
      -- "$prompt" < /dev/null > "$stream"; then
  rc=0
else
  rc=$?
fi

# Nutzungsdaten zur Laufzeit aus dem Strom dieses Laufs, nicht nachträglich
# aus gespeicherten Sessions rekonstruiert (§7) — sonst fehlte die Zuordnung
# zur Aufgabe. Auch bei einem Fehlschlag: was verbraucht wurde, ist verbraucht.
gewerk usage --from pi --task "$GEWERK_TASK" < "$stream"
exit "$rc"
