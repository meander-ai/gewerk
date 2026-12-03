# Plan 1 — Sichtbarkeit der Läufe

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Jeder Lauf hinterlässt seinen Kontext, seinen Chat-Verlauf und sein vorgesehenes wie benutztes Modell samt API; die Aufgabenseite zeigt das als Zeitleiste links und gewählten Lauf rechts.

**Architecture:** `ExecuteRun` legt je Lauf ein Verzeichnis `.gewerk/runs/<lauf>/` an (nicht in Git), schreibt dort den Kontext hin und nennt dem Runner den Pfad für seinen Verlauf. Der Pi-Adapter übersetzt Pis Strom in ein anbieterneutrales JSONL-Format (`internal/transcript`). Zwei neue Registry-Kommandos (`task.history`, `run.show`) liefern die Daten; die Aufgabenseite in `internal/ui` rendert sie — weiter mit Go-Vorlagen, ohne htmx (das kommt in Plan 2).

**Tech Stack:** Go (Standardbibliothek), `html/template`, POSIX-sh für den Runner-Adapter.

**Spec:** `docs/superpowers/specs/2026-11-28-frontend-design.md` — dieser Plan setzt §5.3, §5.4 und §6.2 um.

Folgepläne (nicht hier): Plan 2 App-Gerüst (Layout C, htmx, SSE, Probleme), Plan 3 Sprints, Plan 4 Workflow-Graph/Kosten/Team.

## Global Constraints

- Invarianten HANDOVER §2 gelten; insbesondere „Nur die CLI schreibt Zustand“: die UI liest über `s.run`/`s.runWith`, nie direkt aus Dateien.
- Neue Kommandos sind Registry-Einträge mit `AgentVisible: false`; `TestJedesKommandoHatEineRoute` muss weiter grün sein.
- Kein Geldbetrag ins Log (§4.5); Kosten entstehen beim Lesen über `stats.EventCost`.
- Runner bleiben anbieterneutral (§7): nur `internal/runner/pi.go` und `pi.sh` kennen Pi.
- `.gewerk/runs/` ist standardmäßig nicht in Git.
- Alte Runner ohne Verlauf und alte Läufe ohne Laufverzeichnis bleiben gültig.
- Texte, Bezeichner in Kommentaren und Fehlermeldungen auf Deutsch, im Stil des Repos.
- Jede Task endet mit `go test ./...` grün und einem Commit.

**Abweichung vom Design (§5.3), bewusst:** Statt dass der Runner den Pfad seiner Verlaufsdatei im stdout-Bericht meldet, nennt gewerk ihm den Zielpfad (`GEWERK_TRANSCRIPT`, Feld `transcript` im Request) und der Runner schreibt direkt dorthin. Gleiche Wirkung, kein Kopieren, kein neues Berichtsfeld. Im ADR (Task 1) begründen.

**Abweichung vom Design (§5.4), bewusst:** `model` wird in diesem Plan auf den Ebenen Board, Gewerk, Spalte und Rolle eingeführt. Die Ebene Aufgabe braucht ein neues Systemfeld im Frontmatter und damit einen `migrate`-Schritt (Invariante 1) — das folgt mit Plan 3, wo Aufgaben ohnehin Sprint-Werte bekommen.

## Review Focus

1. **Lauf-Kennung aus der URL** (`/aufgabe/7?lauf=../../config`) — `RunDir` darf nur Kennungen aus `[0-9a-f]` (1–64 Zeichen) annehmen, sonst Fehler; Test in Task 1.
2. **Alte Läufe ohne Laufverzeichnis** — Laufansicht zeigt „nicht aufgezeichnet“, kein Fehler, kein leerer Bereich; Test in Task 4.
3. **Abgebrochener Lauf (Timeout) mit halber letzter Zeile im Verlauf** — lesbare Einträge werden gezeigt, die kaputte Zeile übersprungen; Test in Task 2.
4. **Riesige Werkzeugausgabe** (z. B. `cat` einer 5-MB-Datei) — Text je Eintrag auf 64 KiB gekürzt mit Vermerk; Test in Task 2.
5. **Kontextdatei nachträglich verändert** — Laufansicht meldet, dass der Hash nicht mehr passt; Test in Task 4.

---

### Task 1: Laufverzeichnis, festgehaltener Kontext, Verlaufspfad

**Files:**
- Create: `internal/engine/rundir.go`
- Modify: `internal/engine/run.go:76-118` (Temp-Datei ersetzen, Attribute ergänzen)
- Modify: `internal/runner/runner.go` (`Request` um `RunDir`, `Transcript`; Env `GEWERK_RUN_DIR`, `GEWERK_TRANSCRIPT`)
- Create: `docs/adr/0025-der-lauf-hinterlaesst-kontext-und-verlauf.md`
- Test: `internal/engine/run_test.go`, `internal/runner/runner_test.go`

**Interfaces:**
- Produces:
  - `engine.RunDir(root, run string) (string, error)` — `<root>/.gewerk/runs/<run>`; Fehler `CodeInternal`, wenn `run` nicht `^[0-9a-f]{1,64}$` erfüllt.
  - `engine.ContextFileName = "prompt.md"`, `engine.TranscriptFileName = "transcript.jsonl"`
  - `run_started`-Attribute neu: `context_sha256` (hex, nur wenn Kontext nicht leer), `run_dir` (relativ zu root, Slash-getrennt).
  - `runner.Request.RunDir string \`json:"run_dir,omitempty"\``, `runner.Request.Transcript string \`json:"transcript,omitempty"\``; Env `GEWERK_RUN_DIR`, `GEWERK_TRANSCRIPT`.

- [ ] **Step 1: Failing tests schreiben**

In `internal/engine/run_test.go`:

```go
func TestLaufHaeltKontextFest(t *testing.T) {
	p := setup(t, "")
	res, err := execRun(t, p, reportScript)
	if err != nil { t.Fatal(err) }
	dir, err := RunDir(p.Root, res.Run)
	if err != nil { t.Fatal(err) }
	raw, err := os.ReadFile(filepath.Join(dir, ContextFileName))
	if err != nil { t.Fatal(err) }
	if string(raw) != "# Rolle: dev\n" { t.Fatalf("kontext %q", raw) }
	st := events(t, p, event.TypeRunStarted)[0]
	sum := sha256.Sum256(raw)
	if st.Attrs["context_sha256"] != hex.EncodeToString(sum[:]) { t.Fatalf("hash %v", st.Attrs) }
	if st.Attrs["run_dir"] != ".gewerk/runs/"+res.Run { t.Fatalf("run_dir %v", st.Attrs["run_dir"]) }
}

func TestLaufverzeichnisIstNichtInGit(t *testing.T) {
	p := setup(t, "")
	if _, err := execRun(t, p, reportScript); err != nil { t.Fatal(err) }
	raw, err := os.ReadFile(filepath.Join(p.Root, ".gewerk", "runs", ".gitignore"))
	if err != nil { t.Fatal(err) }
	if string(raw) != "*\n" { t.Fatalf(".gitignore %q", raw) }
}

func TestEntfernteGitignoreBleibtEntfernt(t *testing.T) {
	// Wer Verläufe in Git will, löscht die Datei; der nächste Lauf legt sie nicht neu an.
	p := setup(t, "")
	if _, err := execRun(t, p, reportScript); err != nil { t.Fatal(err) }
	gi := filepath.Join(p.Root, ".gewerk", "runs", ".gitignore")
	if err := os.Remove(gi); err != nil { t.Fatal(err) }
	if _, err := execRun(t, p, reportScript); err != nil { t.Fatal(err) }
	if _, err := os.Stat(gi); !os.IsNotExist(err) { t.Fatal(".gitignore wurde neu angelegt") }
}

func TestRunDirWeistFremdeKennungenAb(t *testing.T) {
	for _, bad := range []string{"", "../x", "a/b", "ABC", strings.Repeat("a", 65)} {
		if _, err := RunDir("/p", bad); err == nil { t.Errorf("%q angenommen", bad) }
	}
}
```

In `internal/runner/runner_test.go` (`TestUmgebungUndStdin` erweitern oder neu):

```go
func TestRunnerKenntLaufverzeichnis(t *testing.T) {
	spec, dir := script(t, `printf '%s|%s' "$GEWERK_RUN_DIR" "$GEWERK_TRANSCRIPT" > "$GEWERK_RUN_DIR/env"`)
	r := req(dir)
	r.RunDir = dir
	r.Transcript = filepath.Join(dir, "transcript.jsonl")
	if _, err := Run(spec, r); err != nil { t.Fatal(err) }
	raw, _ := os.ReadFile(filepath.Join(dir, "env"))
	if string(raw) != dir+"|"+r.Transcript { t.Fatalf("env %q", raw) }
}
```

- [ ] **Step 2: Tests laufen lassen, sie scheitern**

Run: `go test ./internal/engine/ ./internal/runner/ -run 'Kontext|Laufverzeichnis|Gitignore|RunDir' -v`
Expected: FAIL — `undefined: RunDir`, `r.RunDir undefined`.

- [ ] **Step 3: `RunDir` und `ensureRunsDir(root string) error` in `internal/engine/rundir.go`**

`ensureRunsDir` legt `.gewerk/runs/` an und schreibt `.gitignore` mit `*\n` **nur, wenn es das Verzeichnis `runs/` dabei neu anlegt** — so bleibt das Löschen der Datei der Schalter für „Verläufe in Git“. Kennungsprüfung per `regexp.MustCompile("^[0-9a-f]{1,64}$")`.

- [ ] **Step 4: `ExecuteRun` umstellen (`internal/engine/run.go`)**

Die `os.CreateTemp`-Kontextdatei samt `defer os.Remove` entfällt. Stattdessen nach `mintRunID`: `ensureRunsDir`, `RunDir`, `os.MkdirAll`, Kontext nach `prompt.md` (nur wenn `req.Context != ""`, dann auch `req.ContextFile` und `context_sha256`), `req.RunDir = dir`, `req.Transcript = filepath.Join(dir, TranscriptFileName)`, `startAttrs["run_dir"] = relTo(p.Root, dir)`.

- [ ] **Step 5: `runner.Request` und Env ergänzen (`internal/runner/runner.go`)**

Zwei Felder wie in Interfaces, zwei Einträge in der `Env`-Map; den Protokollkommentar oben in der Datei um `run_dir, transcript` ergänzen.

- [ ] **Step 6: Tests grün**

Run: `go test ./...`
Expected: PASS (auch die bestehenden Lauf- und Richtertests).

- [ ] **Step 7: ADR 0025 schreiben**

`docs/adr/0025-der-lauf-hinterlaesst-kontext-und-verlauf.md` im Format der übrigen ADRs (Status, Datum 2026-11-28, Betrifft §4.7, §7, ADR 0008). Inhalt: warum der Kontext festgehalten wird, obwohl Rendern rein ist (Config und Task ändern sich danach); Hash im Log als Beweis; `runs/` außerhalb Git und der Lösch-Schalter; gewerk nennt dem Runner den Verlaufspfad (Abweichung vom Design und warum); Verlaufsformat (verweist auf Task 2).

- [ ] **Step 8: Commit**

```bash
git add internal/engine/rundir.go internal/engine/run.go internal/engine/run_test.go internal/runner/runner.go internal/runner/runner_test.go docs/adr/0025-der-lauf-hinterlaesst-kontext-und-verlauf.md
git commit -m "Lauf: Kontext und Verlaufspfad im Laufverzeichnis, nicht in Git"
```

---

### Task 2: Das Verlaufsformat

**Files:**
- Create: `internal/transcript/transcript.go`
- Test: `internal/transcript/transcript_test.go`

**Interfaces:**
- Produces:

```go
package transcript

const (
	KindMessage           = "message"            // Role: system | user | assistant
	KindThinking          = "thinking"
	KindToolCall          = "tool_call"
	KindToolResult        = "tool_result"
	KindQuestion          = "question"           // Schritt 2; hier nur lesbar
	KindPermissionRequest = "permission_request" // Schritt 2; hier nur lesbar
)

// MaxText begrenzt Text je Eintrag; darüber wird gekürzt.
const MaxText = 64 << 10

type Entry struct {
	Kind      string          `json:"kind"`
	Role      string          `json:"role,omitempty"`
	Text      string          `json:"text,omitempty"`
	Truncated bool            `json:"truncated,omitempty"`
	Tool      string          `json:"tool,omitempty"`
	CallID    string          `json:"call_id,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	Error     bool            `json:"error,omitempty"`
	Model     string          `json:"model,omitempty"`
	Provider  string          `json:"provider,omitempty"`
	API       string          `json:"api,omitempty"`
	At        string          `json:"at,omitempty"` // RFC 3339, falls der Runner es kennt
}

func Write(w io.Writer, es []Entry) error           // eine JSON-Zeile je Eintrag; kürzt Text > MaxText und setzt Truncated
func Read(r io.Reader) (es []Entry, skipped int, err error) // unlesbare Zeilen überspringen und zählen
func ReadFile(path string) (es []Entry, skipped int, err error) // os.ErrNotExist durchreichen (errors.Is)
```

- [ ] **Step 1: Failing tests**

```go
func TestHinUndZurueck(t *testing.T) {
	in := []Entry{
		{Kind: KindMessage, Role: "user", Text: "Bitte Tests reparieren"},
		{Kind: KindToolCall, Tool: "read", CallID: "c1", Input: json.RawMessage(`{"path":"a.go"}`), Model: "m", Provider: "p", API: "anthropic-messages"},
		{Kind: KindToolResult, Tool: "read", CallID: "c1", Text: "blockiert", Error: true},
	}
	var b bytes.Buffer
	if err := Write(&b, in); err != nil { t.Fatal(err) }
	out, skipped, err := Read(&b)
	if err != nil || skipped != 0 { t.Fatal(err, skipped) }
	if !reflect.DeepEqual(in, out) { t.Fatalf("%+v", out) }
}

func TestHalbeLetzteZeileWirdUebersprungen(t *testing.T) {
	src := `{"kind":"message","role":"assistant","text":"a"}` + "\n" + `{"kind":"mess`
	out, skipped, err := Read(strings.NewReader(src))
	if err != nil { t.Fatal(err) }
	if len(out) != 1 || skipped != 1 { t.Fatalf("%d einträge, %d übersprungen", len(out), skipped) }
}

func TestLangerTextWirdGekuerzt(t *testing.T) {
	var b bytes.Buffer
	_ = Write(&b, []Entry{{Kind: KindToolResult, Text: strings.Repeat("x", MaxText+10)}})
	out, _, _ := Read(&b)
	if len(out[0].Text) != MaxText || !out[0].Truncated { t.Fatalf("len %d truncated %v", len(out[0].Text), out[0].Truncated) }
}

func TestFehlendeDatei(t *testing.T) {
	_, _, err := ReadFile(filepath.Join(t.TempDir(), "nix.jsonl"))
	if !errors.Is(err, os.ErrNotExist) { t.Fatal(err) }
}
```

- [ ] **Step 2: Laufen lassen** — Run: `go test ./internal/transcript/ -v` — Expected: FAIL (Paket fehlt).
- [ ] **Step 3: Implementieren.** `Read` mit `bufio.Scanner`, Puffer bis 16 MiB wie `ParsePi`; Kürzen an UTF-8-Grenze (`utf8.RuneStart` rückwärts suchen), damit kein kaputtes Zeichen entsteht.
- [ ] **Step 4: Grün** — Run: `go test ./internal/transcript/ -v` — Expected: PASS.
- [ ] **Step 5: Commit** — `git commit -m "transcript: anbieterneutrales Verlaufsformat"` (Dateien aus Files).

---

### Task 3: Pi-Adapter schreibt den Verlauf, und die API kommt ins Log

**Files:**
- Modify: `internal/runner/pi.go` (`ParsePi` → `ParsePiAll`, `piMessage` erweitern)
- Modify: `internal/usage/usage.go:27` (`Record.API`)
- Modify: `internal/engine/run.go` (`recordUsage`: Attribut `api`)
- Modify: `internal/registry/registry.go:369-382`, `internal/registry/run.go:85-99` (`usage --transcript`)
- Modify: `internal/scaffold/templates/runners/pi.sh` (Aufruf von `gewerk usage`)
- Test: `internal/runner/runner_test.go`, `internal/engine/run_test.go`

**Interfaces:**
- Consumes: `transcript.Entry`, `transcript.Write` (Task 2).
- Produces:
  - `runner.ParsePiAll(r io.Reader, task string) (usage.Report, []transcript.Entry, error)`; `ParsePi` bleibt als dünne Hülle (gibt nur den Bericht zurück).
  - `usage.Record.API string \`json:"api,omitempty"\``; `llm_request`-Attribut `api`.
  - Kommando `usage` bekommt optionales Argument `transcript` (TypeStr, „schreibt den Verlauf dorthin“).

Abbildung Pi → Verlauf, nur aus `message_end` (die `tool_execution_*`-Ereignisse doppeln das und werden ignoriert):

| Pi `message.role` | Inhalt | Einträge |
|---|---|---|
| `user` | `content` String oder `text`-Teile | `message`, Role `user` |
| `assistant` | je Teil `text` / `thinking` / `toolCall` | `message` Role `assistant` / `thinking` / `tool_call` (CallID = `id`, Tool = `name`, Input = `arguments`); jeder Eintrag trägt `model` (= `responseModel` oder `model`), `provider`, `api` der Nachricht |
| `toolResult` | `toolCallId`, `toolName`, `content` (Textteile verbunden), `isError` | `tool_result` |

`timestamp` (ms seit Epoche, an `user`/`assistant`) wird als `At` in RFC 3339 übernommen, wenn vorhanden.

- [ ] **Step 1: Failing tests** in `internal/runner/runner_test.go`, mit eigener Fixture `piChatStream` (vier `message_end`-Zeilen: user-Text; assistant mit `text` + `toolCall{id:"c1",name:"write",arguments:{"path":"infra/redis.tf"}}`, `api:"anthropic-messages"`, `provider:"anthropic"`, `model:"claude-sonnet-5-5"`; toolResult `c1` mit `isError:true`, Text „blockiert: deny role.backend“; assistant-Text):

```go
func TestPiVerlauf(t *testing.T) {
	rep, es, err := ParsePiAll(strings.NewReader(piChatStream), "108")
	if err != nil { t.Fatal(err) }
	kinds := []string{}
	for _, e := range es { kinds = append(kinds, e.Kind) }
	want := []string{"message", "message", "tool_call", "tool_result", "message"}
	if !reflect.DeepEqual(kinds, want) { t.Fatalf("%v", kinds) }
	if es[2].Tool != "write" || es[2].CallID != "c1" || es[2].API != "anthropic-messages" || es[2].Model != "claude-sonnet-5-5" { t.Fatalf("%+v", es[2]) }
	if !es[3].Error || !strings.Contains(es[3].Text, "deny role.backend") { t.Fatalf("%+v", es[3]) }
	if len(rep.Usage) != 2 || rep.Usage[0].API != "anthropic-messages" { t.Fatalf("%+v", rep.Usage) }
}
```

`TestPiJeNachrichtEinAufruf` muss unverändert grün bleiben (Hülle `ParsePi`).

In `internal/engine/run_test.go`: `TestLaufSchreibtNutzungsereignisse`-Fixture `report` um `"api":"anthropic-messages"` ergänzen und `llm_request.Attrs["api"]` prüfen.

- [ ] **Step 2: Laufen lassen** — Run: `go test ./internal/runner/ ./internal/engine/ -run 'Pi|Nutzung' -v` — Expected: FAIL (`ParsePiAll` undefiniert, `api` fehlt).
- [ ] **Step 3: Implementieren.** `piMessage` um `API string \`json:"api"\``, `Content json.RawMessage`, `ToolCallID`, `ToolName`, `IsError`, `Timestamp int64` ergänzen; `content` kann String oder Array sein — erst als String versuchen, dann als Array von `{type,text,thinking,id,name,arguments}`.
- [ ] **Step 4: `usage --transcript <pfad>`** in `doUsage`: nach `ParsePiAll` die Einträge mit `transcript.Write` in die Datei schreiben (`os.Create`). Ein Schreibfehler wird als Fehler des Kommandos zurückgegeben; `pi.sh` hält den Exitcode des Laufs davon getrennt fest.
- [ ] **Step 5: `pi.sh` anpassen** — letzte Zeile wird:

```sh
gewerk usage --from pi --task "$GEWERK_TASK" ${GEWERK_TRANSCRIPT:+--transcript "$GEWERK_TRANSCRIPT"} < "$stream"
```

Kommentar darüber: der Verlauf wird übersetzt statt gelöscht (ADR 0025).

- [ ] **Step 6: Grün** — Run: `go test ./...` — Expected: PASS. `internal/scaffold`-Tests vergleichen ausgelieferte Runner-Dateien; falls ein Golden-File existiert, mit aktualisieren.
- [ ] **Step 7: Commit** — `git commit -m "Pi-Adapter: Verlauf statt Löschen, und die API ins Log"`.

---

### Task 4: Vorgesehenes Modell in der Kaskade

**Files:**
- Modify: `internal/config/config.go` (`Board.Model`, `Gewerk.Model`), `internal/config/roles.go` (`StateScope.Model`, `Role.Model`)
- Modify: `internal/config/kaskade.go` (`ModelFor`)
- Modify: `internal/scaffold/templates/config.schema.json` (Feld `model` an board, gewerke, states, roles)
- Modify: `internal/runner/runner.go` (`Request.Model`, Env `GEWERK_MODEL`)
- Modify: `internal/registry/run.go:13-50` (`doRun` setzt `Model`), `internal/engine/run.go` (`run_started`: `model_planned`)
- Modify: `internal/scaffold/templates/runners/pi.sh` (`MODEL=`)
- Create: `docs/adr/0026-werte-ueberschreiben.md`
- Test: `internal/config/kaskade_test.go`, `internal/engine/run_test.go`

**Interfaces:**
- Produces:

```go
// ModelChoice ist das vorgesehene Modell und woher es stammt.
type ModelChoice struct {
	Model string `json:"model,omitempty"`
	Level string `json:"level,omitempty"` // LevelBoard | LevelGewerk | LevelState | LevelRole; leer, wenn nirgends gesetzt
	From  string `json:"from,omitempty"`  // Name des Gewerks/der Spalte/der Rolle
}
func (c *Config) ModelFor(role, state string) (ModelChoice, error)
```

  - `runner.Request.Model string \`json:"model,omitempty"\``, Env `GEWERK_MODEL`.
  - `run_started`-Attribut `model_planned` (nur wenn gesetzt).

Regel: **die speziellere Ebene gewinnt** — Rolle vor Spalte vor Gewerk vor Board. Gewerke: alle aus `GewerkeFor(role, state)` mit nicht leerem `Model`; sagen zwei Verschiedenes, ist das ein Fehler `mehrdeutig: gewerk a sagt x, gewerk b sagt y`, der nur dann zählt, wenn keine speziellere Ebene (Spalte, Rolle) entscheidet.

- [ ] **Step 1: Failing tests** in `internal/config/kaskade_test.go` (Config als JSON-Literal laden, wie die Nachbartests):

```go
func TestModellSpeziellereEbeneGewinnt(t *testing.T) {
	// board: m-board; gewerk redaktion (Rolle lektor, Spalte entwurf): m-gewerk; Spalte entwurf: m-spalte; Rolle lektor: m-rolle
	cases := []struct{ name, role, state, want, level string }{
		{"rolle", "lektor", "entwurf", "m-rolle", LevelRole},
		{"spalte ohne rollenwert", "setzer", "entwurf", "m-spalte", LevelState},
		{"gewerk", "setzer", "review", "m-gewerk", LevelGewerk},
		{"board", "setzer", "backlog", "m-board", LevelBoard},
	}
	// … je Fall ModelFor aufrufen und Model/Level prüfen
}

func TestModellZweiGewerkeWidersprechen(t *testing.T) {
	// Rolle in zwei Gewerken derselben Spalte, m-a gegen m-b, keine Spalte/Rolle setzt etwas
	_, err := cfg.ModelFor("setzer", "review")
	if err == nil || !strings.Contains(err.Error(), "mehrdeutig") { t.Fatal(err) }
}

func TestModellNirgendsGesetzt(t *testing.T) {
	mc, err := cfg.ModelFor("setzer", "backlog")
	if err != nil || mc.Model != "" || mc.Level != "" { t.Fatal(mc, err) }
}
```

In `internal/engine/run_test.go`: `TestLaufKenntDasVorgeseheneModell` — `runner.Request{…, Model: "m-rolle"}` an `ExecuteRun`; Skript schreibt `$GEWERK_MODEL` in eine Datei; prüfen: Datei = `m-rolle`, `run_started.Attrs["model_planned"] == "m-rolle"`.

Nur `model_planned` kommt ins Log. Die Herkunft (Ebene, Name) berechnet `run.show` (Task 5) aus der aktuellen Config.

- [ ] **Step 2: Laufen lassen** — Run: `go test ./internal/config/ ./internal/engine/ -run 'Modell' -v` — Expected: FAIL.
- [ ] **Step 3: Felder, `ModelFor`, Schema.** In `config.schema.json` an den vier Stellen `"model": {"type": "string", "description": "vorgesehenes Modell; die speziellere Ebene gewinnt (ADR 0026)"}`.
- [ ] **Step 4: Durchreichen.** `doRun` ruft `cfg.ModelFor(roleName, b.State)`; Fehler → `engine.Error{Code: CodeConfigInvalid, …}`; `Request.Model` setzen; `ExecuteRun` schreibt `model_planned`, wenn nicht leer; Env `GEWERK_MODEL`.
- [ ] **Step 5: `pi.sh`:** `MODEL="${GEWERK_MODEL:-${GEWERK_PI_MODEL:-anthropic/claude-opus-5-5}}"` mit Kommentar: Config vor Umgebung vor Vorgabe.
- [ ] **Step 6: ADR 0026** `docs/adr/0026-werte-ueberschreiben.md`: dritte Verknüpfungsregel neben „Rechte schneiden“ (Invariante 5 betrifft nur Berechtigungen und bleibt unberührt) und „Prompts reihen“; Ebenen je Wert (Tabelle aus Spec §5.2); Widerspruch zweier Gewerke ist ein Fehler, kein stiller Gewinner; Aufgaben-Ebene folgt mit Plan 3 (Schema).
- [ ] **Step 7: Grün** — Run: `go test ./...` — Expected: PASS.
- [ ] **Step 8: Commit** — `git commit -m "model in der Kaskade: die speziellere Ebene gewinnt (ADR 0026)"`.

---

### Task 5: Lesekommandos `task.history` und `run.show`

**Files:**
- Create: `internal/registry/history.go`
- Modify: `internal/registry/registry.go` (zwei Einträge in `commands`)
- Test: `internal/registry/history_test.go`

**Interfaces:**
- Consumes: `engine.RunDir`, `engine.ContextFileName`, `engine.TranscriptFileName` (Task 1); `transcript.ReadFile` (Task 2); `config.ModelFor` (Task 4); `stats.EventCost`, `pricing.Load`.
- Produces:

```go
// HistoryEntry ist ein Eintrag der Zeitleiste einer Aufgabe.
type HistoryEntry struct {
	At      string `json:"at"`
	Kind    string `json:"kind"`              // created | moved | run | gate | denied | drift
	Summary string `json:"summary"`           // eine Zeile für Menschen, z. B. "entwurf → review", "Gate tests abgelehnt: …"
	Run     string `json:"run,omitempty"`     // bei kind=run und bei denied mit Lauf
	Failed  bool   `json:"failed,omitempty"`  // run nicht ok, gate nicht bestanden, denied
}
type HistoryView struct {
	Task    string         `json:"task"`
	Entries []HistoryEntry `json:"entries"` // chronologisch, älteste zuerst
}

type RunCall struct {
	Model, Provider, API string
	Input, Output, CacheRead, CacheWrite int
	Cost      float64  `json:"cost"`
	CostKnown bool     `json:"cost_known"`
}
type RunDenial struct{ At, Tool, Path, Reason string }
type RunView struct {
	Run, Task, Role, State, Runner, Actor, Kind, Gate string
	Started, Finished string
	OK        bool
	Error     string
	Planned   config.ModelChoice // model_planned aus dem Log; Level/From aus der heutigen Config, falls das Modell noch übereinstimmt
	Calls     []RunCall
	Cost      float64
	CostKnown bool                // false, sobald ein Aufruf ohne Preissatz dabei ist
	Mismatch  []string            // benutzte Modelle, die nicht model_planned sind (leer, wenn nichts vorgesehen)
	Context        string         // Inhalt von prompt.md
	ContextState   string         // "ok" | "fehlt" | "verändert"
	Transcript     []transcript.Entry
	TranscriptState string        // "ok" | "fehlt" | "unvollständig" (skipped > 0)
	Denied    []RunDenial
}
```

(JSON-Tags im Implementieren in snake_case ergänzen, wie in `TaskView`.)

Kommandos:
- `task.history <task>` — Ereignisse mit Relation auf `task-<id>` (`subject`, `works_on`, `charged_to`); `llm_request` und `compaction` **nicht** als Einträge (sie gehören zum Lauf). `run_started` + `run_finished` desselben Laufs werden **ein** Eintrag `run` (Zeit = Start, Failed = `ok == false`).
- `run.show <run>` — Ereignisse mit Relation auf `run-<id>`; Fehler `CodeInternal` „lauf %q ist nicht im Log“, wenn kein `run_started` existiert.
Beide `NeedsProject: true`, `AgentVisible: false`, `Human` als kurze Textform.

- [ ] **Step 1: Failing tests** in `internal/registry/history_test.go` mit einem Projekt aus `scaffold.Init`, einer Aufgabe und einem Lauf über `engine.ExecuteRun` mit Shell-Runner, der einen Bericht (Modell `m-benutzt`, API `a1`) ausgibt und eine Verlaufsdatei nach `$GEWERK_TRANSCRIPT` schreibt:

```go
func TestHistoryFasstDenLaufZusammen(t *testing.T) {
	// angelegt, ein Lauf, ein Zug → drei Einträge in dieser Reihenfolge
	kinds := …
	if !reflect.DeepEqual(kinds, []string{"created", "run", "moved"}) { t.Fatal(kinds) }
}
func TestRunShowZeigtModellKontextUndChat(t *testing.T) {
	v := runShow(t, run)
	if v.Planned.Model != "m-vorgesehen" || v.Calls[0].Model != "m-benutzt" || v.Calls[0].API != "a1" { t.Fatal(v) }
	if !reflect.DeepEqual(v.Mismatch, []string{"m-benutzt"}) { t.Fatal(v.Mismatch) }
	if v.ContextState != "ok" || v.TranscriptState != "ok" || len(v.Transcript) == 0 { t.Fatal(v) }
}
func TestRunShowAlterLauf(t *testing.T) {
	// Laufverzeichnis nach dem Lauf löschen (os.RemoveAll)
	if v.ContextState != "fehlt" || v.TranscriptState != "fehlt" { t.Fatal(v) }
}
func TestRunShowVeraenderterKontext(t *testing.T) {
	// prompt.md überschreiben
	if v.ContextState != "verändert" { t.Fatal(v.ContextState) }
}
func TestRunShowUnbekannterLauf(t *testing.T) { /* Fehler erwartet */ }
func TestRunShowFremdeKennung(t *testing.T) { /* "../config" → Fehler aus RunDir, kein Dateizugriff */ }
func TestRunShowZeigtAblehnungenDesKaefigs(t *testing.T) {
	// p.LogDenied(&engine.Verdict{Tool:"write", Path:"infra/redis.tf", Role:"dev", Task:"1", Reasons:[]string{"deny role.dev"}}, run)
	if len(v.Denied) != 1 || v.Denied[0].Path != "infra/redis.tf" { t.Fatal(v.Denied) }
}
```

- [ ] **Step 2: Laufen lassen** — Run: `go test ./internal/registry/ -run 'History|RunShow' -v` — Expected: FAIL.
- [ ] **Step 3: Implementieren** in `history.go`; Kosten je `llm_request` über `stats.EventCost(e, table)`; `CostKnown` false, sobald `missing` nicht leer. Hash-Vergleich gegen `context_sha256` aus `run_started`; fehlt das Attribut (Lauf vor Task 1), ist `ContextState` „fehlt“.
- [ ] **Step 4: In `commands` eintragen.**
- [ ] **Step 5: Grün** — Run: `go test ./...` — Expected: PASS, inkl. `TestJedesKommandoHatEineRoute` (neue Routen `/api/task/history`, `/api/run/show`).
- [ ] **Step 6: Commit** — `git commit -m "task history und run show: die Zeitleiste und der Lauf als Daten"`.

---

### Task 6: Aufgabenseite — Reiter „Verlauf“, Zeitleiste links, Lauf rechts

**Files:**
- Modify: `internal/ui/aufgaben.go` (Tab `verlauf` als Standard, Daten über `runWith`)
- Create: `internal/ui/verlauf.html` (eigene Vorlage, wird in `aufgaben.html` per `{{template "verlauf" .}}` eingebunden; `page()` parst sie mit — dafür `aufgabenTmpl = page("aufgaben", aufgabenHTML + verlaufHTML)`)
- Modify: `internal/ui/aufgaben.html` (Reiterleiste: **Verlauf** · Beschreibung · Kontext)
- Modify: `README.md` (Abschnitt „Das Board im Browser“: Reiter Verlauf, Laufverzeichnis)
- Test: `internal/ui/ui_test.go`

**Interfaces:**
- Consumes: `task.history`, `run.show` über `s.runWith` (Task 5); `registry.HistoryView`, `registry.RunView`.
- Produces: URL-Form `/aufgabe/{id}` (= Verlauf, neuester Lauf gewählt), `/aufgabe/{id}?lauf={run}`, `?tab=text`, `?tab=kontext`.

Darstellung (Spec §6.2, Entwurf „B“): links die Einträge mit Zeit, Kennzeichen ✓/✗, Läufe als Links `?lauf=`; der gewählte Lauf hervorgehoben. Rechts: Kopfzeile Rolle · Runner · Dauer · Kosten (`CostKnown` false → „Kosten unbekannt: Preissatz fehlt“); Zeile **Modell**: benutzt (Modell, Provider, API) und „laut Config“; bei `Mismatch` rot. Darunter `<details>` **Kontext** (geschlossen, mit Zustand „ok/fehlt/verändert“), dann der Chat: `message` als Blase je Rolle, `thinking` und `tool_call`/`tool_result` als `<details>`, `Error`-Ergebnisse und `Denied` rot. `TranscriptState` „fehlt“ → Satz „Für diesen Lauf ist kein Verlauf aufgezeichnet (älterer Lauf oder Runner ohne Verlauf).“; „unvollständig“ → Hinweis über dem Chat. Kein JavaScript.

- [ ] **Step 1: Failing tests** in `internal/ui/ui_test.go` (Projekt aus `server(t)`, Aufgabe per `post(... "/api/task/create" ...)`, Lauf per `engine.Open(root, now)` + `ExecuteRun` mit Shell-Runner wie in Task 5):

```go
func TestVerlaufIstDerStandardReiter(t *testing.T) {
	html := seite(t, s, "/aufgabe/1")
	for _, want := range []string{`class="on">Verlauf`, "angelegt"} {
		if !strings.Contains(html, want) { t.Errorf("fehlt %q", want) }
	}
}
func TestLaufansichtZeigtModellApiUndChat(t *testing.T) {
	html := seite(t, s, "/aufgabe/1?lauf="+run)
	for _, want := range []string{"m-benutzt", "a1", "laut Config", "infra/redis.tf"} {
		if !strings.Contains(html, want) { t.Errorf("fehlt %q", want) }
	}
}
func TestLaufansichtOhneAufzeichnung(t *testing.T) {
	// Laufverzeichnis löschen
	if !strings.Contains(seite(t, s, "/aufgabe/1?lauf="+run), "kein Verlauf aufgezeichnet") { t.Fatal() }
}
func TestFremdeLaufkennungInDerUrl(t *testing.T) {
	html := seite(t, s, "/aufgabe/1?lauf=..%2F..%2Fconfig")
	if strings.Contains(html, `"board"`) { t.Fatal("Config-Inhalt ausgeliefert") }
}
```

`TestKontextIstEinReiterDerAufgabe` anpassen, falls er „Beschreibung“ als Standard voraussetzt — der Reiter heißt jetzt `?tab=text`.

- [ ] **Step 2: Laufen lassen** — Run: `go test ./internal/ui/ -v` — Expected: FAIL.
- [ ] **Step 3: Implementieren** (`aufgabenData` um `History *registry.HistoryView`, `Lauf *registry.RunView`, `LaufID string`; ohne `?lauf=` den letzten Eintrag `kind=run` wählen).
- [ ] **Step 4: Grün** — Run: `go test ./...` — Expected: PASS.
- [ ] **Step 5: Von Hand ansehen.** `go build -o /tmp/gewerk ./cmd/gewerk && /tmp/gewerk -C test ui` und `/aufgabe/1` öffnen; einen Lauf mit `pi` nur, wenn Zugangsdaten da sind — sonst reicht die Testabdeckung. Ergebnis (Bildschirmfoto oder Beschreibung) im Bericht der Task nennen.
- [ ] **Step 6: README** — im Abschnitt „Das Board im Browser“ den Absatz zu **Aufgaben** um den Reiter **Verlauf** ergänzen; im Runner-Abschnitt `GEWERK_RUN_DIR`, `GEWERK_TRANSCRIPT`, `GEWERK_MODEL` und `.gewerk/runs/` nennen.
- [ ] **Step 7: Commit** — `git commit -m "Aufgabe: Verlauf links, Lauf rechts — mit Modell, API, Kontext und Chat"`.
