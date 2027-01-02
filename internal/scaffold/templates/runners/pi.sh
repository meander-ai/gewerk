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

# Dieser Adapter ist bewusst ein Markdown-Adapter (ADR 0033). Eine
# Message-Liste darf nicht still als JSON-Systemprompt an Pi gehen; eine echte
# strukturierte Pi-Injektion braucht einen eigenen, versionsfixierten Nachweis.
case "${GEWERK_CONTEXT_FORMAT:-markdown}" in
  markdown) ;;
  messages)
    echo "gewerk: pi.sh unterstützt nur context_format=markdown; messages braucht einen strukturierten Pi-Adapter (ADR 0033)" >&2
    exit 2
    ;;
  *)
    echo "gewerk: unbekanntes GEWERK_CONTEXT_FORMAT: ${GEWERK_CONTEXT_FORMAT}" >&2
    exit 2
    ;;
esac

# Config vor Umgebung vor Vorgabe: was die Kaskade vorsieht (GEWERK_MODEL),
# gewinnt gegen GEWERK_PI_MODEL, und das gegen den Standard.
MODEL="${GEWERK_MODEL:-${GEWERK_PI_MODEL:-anthropic/claude-opus-5-5}}"
THINKING="${GEWERK_PI_THINKING:-medium}"

# Runner-seitiger Advance (Folge zu ADR-0026), ausdrückliches Opt-in: Der
# Runner prüft nach dem Lauf Usage, Modell und Budget und übergibt die Aufgabe
# als Rolle, statt es dem Agenten zu überlassen. Werte: 1, on, true, ja, yes —
# Groß-/Kleinschreibung egal, alles andere heißt aus. Ohne das Flag bleibt
# alles beim Alten: Der Agent meldet sich selbst fertig. An GEWERK_BWRAP ist
# das Flag bewusst nicht gekoppelt.
runner_advance=0
case "$(printf '%s' "${GEWERK_RUNNER_ADVANCE:-}" | tr '[:upper:]' '[:lower:]')" in
  1|on|true|ja|yes) runner_advance=1 ;;
esac

# Der Käfig (ADR 0018): pi-permit.ts fragt vor jedem Werkzeugaufruf
# `gewerk permit`. Fehlt die Datei, startet kein Lauf — ein Agent ohne Käfig,
# der glaubt, in einem zu sitzen, ist schlimmer als keiner.
#
# --no-extensions schaltet die Suche nach weiteren Erweiterungen ab. Pis
# `tool_call`-Handler sehen und ändern die Eingabe der Reihe nach, und nichts
# prüft danach erneut. Eine Erweiterung aus dem Worktree, die der Agent selbst
# schreiben kann, liefe sonst nach dieser und könnte den erlaubten Pfad
# umbiegen. Wer weitere will, hängt sie hier mit -e an.
here=$(cd "$(dirname "$0")" && pwd)
permit_ext="$here/pi-permit.ts"
if [ ! -f "$permit_ext" ]; then
  echo "gewerk: $permit_ext fehlt — ohne den Käfig startet kein Lauf" >&2
  exit 1
fi

stream=$(mktemp)
trap 'rm -f "$stream"' EXIT

# Die Arbeitsanweisung. Der gerenderte Kontext (§4.7) sagt dem Agenten, wer er
# ist und was gilt; hier steht nur das Mechanische: was zu schreiben und wie zu
# übergeben ist.
if [ "${GEWERK_KIND:-}" = "judge" ]; then
  # Ein Richterlauf (ADR 0024): gestartet von einem judge-Gate, mitten in
  # einem Übergang. Er urteilt und übergibt nicht — ein `advance` aus diesem
  # Lauf heraus wiese gewerk ohnehin ab.
  prompt="Du urteilst als ${GEWERK_ROLE} über Aufgabe ${GEWERK_TASK}, bevor sie
die Spalte ${GEWERK_STATE} verlassen darf.

Prüfe die Arbeit. Dann schreibe dein Urteil nach ${GEWERK_ARTIFACT}.
Die Datei ist Markdown. Ihre erste Zeile ist genau eines dieser Worte:
  ${GEWERK_JUDGE_ACCEPT}   wenn die Arbeit die Aufgabe erfüllt
  ${GEWERK_JUDGE_REJECT}   wenn nicht
Darunter steht deine Begründung. Schreibe das andere Wort nirgends in die
Datei — steht das ablehnende darin, gilt die Arbeit als abgelehnt.

Übergib die Aufgabe nicht und ändere keinen Code. Ändere nichts unter
.gewerk/ von Hand außer deiner Urteilsdatei."
else
  # Schritt 2 hängt am Opt-in (siehe oben): Mit runner-seitigem Advance soll
  # der Agent gerade NICHT selbst übergeben — zwei Übergebende wären ein
  # Wettlauf um denselben Übergang. Ohne Flag bleibt der Wortlaut bytegleich.
  if [ "$runner_advance" = 1 ]; then
    fertig="2. Übergib die Aufgabe nicht selbst: Rufe gewerk task advance nicht auf.
   Der Runner prüft nach deinem Lauf Usage, Modell und Budget und übergibt
   die Aufgabe, wenn alles passt. Wohin sie danach geht, entscheiden Router
   und Gates, nicht du."
  else
    fertig="2. Melde dich fertig mit: gewerk task advance ${GEWERK_TASK} --actor ${GEWERK_ROLE}
   Wohin die Aufgabe danach geht, entscheiden Router und Gates, nicht du."
  fi
  prompt="Du arbeitest an Aufgabe ${GEWERK_TASK} in der Rolle ${GEWERK_ROLE}.
Die Aufgabe steht in der Spalte ${GEWERK_STATE}.

Wenn du fertig bist:
1. Schreibe dein Ergebnis nach ${GEWERK_ARTIFACT:-(kein Artefakt verlangt)}.
   Die Datei ist Markdown und muss diese Abschnitte als Überschriften
   enthalten, jeweils mit Text darunter: ${GEWERK_ARTIFACT_SECTIONS:-(keine vorgeschrieben)}
   Eine Überschrift schreibt man als: ## Name
   Ohne diese Datei lehnt das Gate den Übergang ab, und der nächste Lauf
   startet blind.
${fertig}

Ändere nichts unter .gewerk/ von Hand. Zustand wird ausschließlich über die
CLI geschrieben."
fi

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
      --no-extensions -e "$permit_ext" \
      --model "$MODEL" \
      --thinking "$THINKING" \
      --append-system-prompt "$GEWERK_CONTEXT_FILE" \
      -- "$prompt" < /dev/null > "$stream"; then
  rc=0
else
  rc=$?
fi

# Runner-seitiger Advance (nur mit Opt-in GEWERK_RUNNER_ADVANCE, nie bei
# Richterläufen, nie nach einem gescheiterten Pi-Lauf): advance-check prüft
# den Strom fail-closed; bei Exit 0 übergibt genau ein `task advance` als
# Rolle des Laufs — die Attribuierung im Log ist die Rolle, und Permit wie
# Gates greifen unverändert. Ein requireHuman-Übergang bleibt für die Rolle
# blockiert; das ist gewollt, kein Defekt.
# Beide Ausgaben gehen nach stderr: stdout gehört ab hier dem Nutzungsbericht,
# den gewerk als JSON liest. Ein abgelehnter Advance ist kein Skriptfehler —
# Bericht und Exitcode des Laufs bleiben unverändert.
if [ "$runner_advance" = 1 ] && [ "${GEWERK_KIND:-}" != "judge" ] && [ "$rc" = 0 ]; then
  if gewerk advance-check --from pi < "$stream" >&2; then
    if ! gewerk task advance "$GEWERK_TASK" --actor "$GEWERK_ROLE" >&2; then
      echo "gewerk: runner-seitiger Advance abgelehnt — die Aufgabe bleibt stehen (Grund oben)" >&2
    fi
  fi
fi

# Nutzungsdaten zur Laufzeit aus dem Strom dieses Laufs, nicht nachträglich
# aus gespeicherten Sessions rekonstruiert (§7) — sonst fehlte die Zuordnung
# zur Aufgabe. Auch bei einem Fehlschlag: was verbraucht wurde, ist verbraucht.
#
# Der Verlauf wird übersetzt statt gelöscht (ADR 0025): `--transcript` lässt
# gewerk aus demselben Strom den anbieterneutralen Verlauf schreiben, den die
# Oberfläche anzeigt. Ohne GEWERK_TRANSCRIPT entfällt er.
gewerk usage --from pi --task "$GEWERK_TASK" ${GEWERK_TRANSCRIPT:+--transcript "$GEWERK_TRANSCRIPT"} < "$stream"

# Den Strom des Laufs aufbewahren, solange das Run-Verzeichnis genannt ist:
# Das Transkript (ADR 0025) trägt keine Cost-Daten, und ohne den Strom ließe
# sich ein Usage-Bericht nicht nachrechnen noch eine Ablehnung nachvollziehen.
# Das Kopieren darf weder den Bericht noch den Exitcode berühren — ein
# Fehlschlag hier kostet Nachprüfbarkeit, kein Lauf-Fehlschlag. Der trap oben
# räumt weiterhin nur das mktemp-Original ab.
if [ -n "${GEWERK_RUN_DIR:-}" ]; then
  cp "$stream" "$GEWERK_RUN_DIR/pi-stream.jsonl" || true
fi
exit "$rc"
