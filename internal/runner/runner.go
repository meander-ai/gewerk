// Package runner startet einen Agenten für einen Lauf.
//
// Ein Runner ist ein Prozess, kein eingebauter Anbieter — dieselbe Bauform,
// die §4.3 für Gates wählt, und aus demselben Grund: das Framework muss nichts
// über Sprachen, Modelle oder Werkzeugoberflächen wissen. §7 verlangt genau
// das ("Runner-Adapter halten: Claude Code und andere müssen später ohne
// Kernumbau anschließbar sein").
//
//	stdin markdown: { run, task, role, state, context, context_file, … }
//	stdin messages: { run, task, role, state, context_format: "messages", messages, context_file, … }
//	stdout:         { usage: [...], compactions: [...], note }
//	exit:   0 = gelaufen, != 0 = der Runner ist kaputt
//
// Anders als bei `cmd`-Gates ist ein Exitcode ungleich null hier *kein*
// Urteil. Ein Runner fällt keine Entscheidung über die Aufgabe; das tun die
// Gates beim Übergang, den der Agent selbst über die CLI auslöst.
package runner

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/proc"
	"github.com/meander-ai/gewerk/internal/prompt"
	"github.com/meander-ai/gewerk/internal/usage"
)

// DefaultTimeout begrenzt einen Lauf. Großzügig, weil ein Agent lange
// arbeiten darf — aber nicht unbegrenzt, sonst hängt das Board an einem
// Prozess, den niemand mehr beobachtet.
const DefaultTimeout = 30 * time.Minute

// Artifact beschreibt die Ergebnisdatei, die der Lauf schreiben muss.
//
// §4.8: "Jeder Lauf endet mit einem vorgeschriebenen Artefakt-Write." Damit
// der Agent das erfüllen kann, muss er wissen, was verlangt ist — die Angabe
// stammt aus dem Artefakt-Gate der Kante, die er nehmen soll.
type Artifact struct {
	Path     string   `json:"path"`
	Sections []string `json:"sections,omitempty"`
	// For nennt die Zielspalte, für die dieses Artefakt verlangt wird.
	For string `json:"for"`
}

// Request ist die Eingabe eines Runners.
type Request struct {
	Run   string `json:"run"`
	Task  string `json:"task"`
	Title string `json:"title,omitempty"`
	Role  string `json:"role"`
	State string `json:"state"`

	// Workspace ist das Verzeichnis, in dem der Agent arbeitet. Ohne
	// Isolation das Projekt selbst, sonst ein Git-Worktree (§4.9).
	Workspace string `json:"workspace"`
	// Root ist das echte Projektverzeichnis und bleibt es auch bei
	// Isolation.
	//
	// Die Trennung ist die eigentliche Entscheidung bei Worktrees: der
	// *Code* wandert mit, der *Zustand* nicht. Event-Log, Config und
	// Artefakte liegen immer unter Root — andernfalls entstünden zwei
	// Logs, die nichts voneinander wissen, und Invariante 2 wäre nicht
	// mehr haltbar. Siehe ADR 0013.
	Root string `json:"root"`

	// Context ist der gerenderte Markdown-Kontext (§4.7). Im Messages-Modus
	// bleibt er leer; die beiden Repräsentationen werden nie gemeinsam gesendet.
	Context string `json:"context"`
	// ContextFile ist die ausgewählte Serialisierung als Datei, für Runner,
	// die einen Pfad erwarten statt eines Stroms: prompt.md oder messages.json.
	ContextFile string `json:"context_file,omitempty"`
	// ContextFormat ist leer oder "markdown" für den bisherigen Pfad und
	// "messages" für die strukturierte Liste (ADR 0033).
	ContextFormat string `json:"context_format,omitempty"`
	// Messages ist die strukturierte Kontextliste. Sie ist nur im
	// Messages-Modus gefüllt; Markdown und Messages schließen sich aus.
	Messages []prompt.Message `json:"messages,omitempty"`

	// RunDir ist das Verzeichnis des Laufs, Transcript der Pfad, unter dem
	// der Runner seinen Verlauf ablegen soll (ADR 0025).
	RunDir     string `json:"run_dir,omitempty"`
	Transcript string `json:"transcript,omitempty"`

	// Model ist das vorgesehene Modell aus der Kaskade (ADR 0026). Leer
	// heißt: die Config sagt nichts, der Runner nimmt seine Vorgabe.
	Model string `json:"model,omitempty"`

	AllowedNext []string   `json:"allowed_next"`
	Artifacts   []Artifact `json:"artifacts,omitempty"`
	// Commands nennt die Kommandos, die die Rolle aufrufen darf (§4.6).
	Commands []string `json:"commands,omitempty"`

	// Kind ist leer für einen gewöhnlichen Lauf und "judge" für den Lauf
	// eines Richters (ADR 0024). Der Adapter braucht die Unterscheidung: ein
	// Richter schreibt sein Urteil und übergibt nicht.
	Kind string `json:"kind,omitempty"`
	// Gate nennt bei einem Richterlauf das Gate, für das er urteilt.
	Gate string `json:"gate,omitempty"`
	// Sprint nennt den Sprint, für den die Schleife diesen Lauf startet. Er
	// geht als GEWERK_SPRINT an den Runner, damit ein Richterlauf, den der
	// Agent auslöst, ihn erbt (ADR 0028).
	Sprint string `json:"sprint,omitempty"`
	// Accept und Reject sind bei einem Richterlauf die Worte aus der Config,
	// an denen das Gate sein Urteil erkennt. Der Adapter muss sie dem Modell
	// wörtlich nennen — geraten trifft es sie nicht.
	Accept string `json:"accept,omitempty"`
	Reject string `json:"reject,omitempty"`
}

// MarshalJSON hält den alten Markdown-Vertrag auch für einen leeren Kontext
// bytegleich und validiert die Kontextform bereits beim Serialisieren. Die
// Alias-Struktur vermeidet eine zweite Feldliste, die beim Erweitern des
// Requests auseinanderlaufen könnte.
func (r Request) MarshalJSON() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	type requestJSON Request
	return prompt.MarshalContext(requestJSON(r), r.ContextFormat)
}

// KindJudge kennzeichnet den Lauf eines Richters.
const KindJudge = "judge"

// Result ist das, was nach einem Lauf feststeht.
type Result struct {
	Report usage.Report
	Output string
	// Stderr ist die vollständige stderr-Ausgabe des Runner-Prozesses.
	// ExecuteRun legt sie im Run-Verzeichnis ab, damit Meldungen des
	// Adapters (etwa Ablehnungsgründe des advance-check) nicht unsichtbar
	// bleiben.
	Stderr   string
	Duration time.Duration
}

// Spec ist die Konfiguration eines Runners.
type Spec struct {
	Name    string
	Command string
	Timeout time.Duration
}

// Validate prüft die Kontextform einer Runner-Anfrage, bevor ein Prozess
// startet oder ein Laufartefakt geschrieben wird. Genau eine Repräsentation
// darf vorhanden sein; ein leeres Format bleibt der Markdown-Standard.
func (r Request) Validate() error {
	if !prompt.ValidFormat(r.ContextFormat) {
		return fmt.Errorf("unbekanntes context_format %q (bekannt: %q, %q)",
			r.ContextFormat, prompt.FormatMarkdown, prompt.FormatMessages)
	}
	if r.ContextFormat == prompt.FormatMessages {
		if r.Context != "" {
			return fmt.Errorf("context_format %q und markdown-context schließen sich aus", prompt.FormatMessages)
		}
		if len(r.Messages) == 0 {
			return fmt.Errorf("context_format %q braucht eine nicht leere message-liste", prompt.FormatMessages)
		}
		return nil
	}
	if len(r.Messages) != 0 {
		return fmt.Errorf("messages sind nur mit context_format %q erlaubt", prompt.FormatMessages)
	}
	return nil
}

// Run führt den Runner aus.
//
// Der Fehler bedeutet immer: der Runner selbst hat versagt (nicht startbar,
// Zeitüberschreitung, Exitcode ungleich null, unlesbare Ausgabe). Was die
// Aufgabe angeht, entscheidet nicht der Runner, sondern das Gate am Übergang.
func Run(s Spec, req Request) (*Result, error) {
	if err := req.Validate(); err != nil {
		return nil, fmt.Errorf("runner %q: ungültige Anfrage: %w", s.Name, err)
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	started := time.Now()
	out, err := proc.Run(proc.Call{
		Name:    "runner " + strconv.Quote(s.Name),
		Command: expandPaths(s.Command, req),
		Dir:     req.Workspace,
		Stdin:   req,
		Env: map[string]string{
			// GEWERK_ROOT lenkt jeden `gewerk`-Aufruf des Agenten auf das
			// echte Projekt zurück, auch wenn er in einem Worktree steht.
			// Ohne das fände die CLI dort das mitausgecheckte .gewerk/ und
			// schriebe in ein zweites Log — Invariante 2 wäre dahin.
			"GEWERK_ROOT":              rootOr(req),
			"GEWERK_WORKSPACE":         req.Workspace,
			"GEWERK_RUN":               req.Run,
			"GEWERK_TASK":              req.Task,
			"GEWERK_ROLE":              req.Role,
			"GEWERK_STATE":             req.State,
			"GEWERK_CONTEXT_FILE":      req.ContextFile,
			"GEWERK_CONTEXT_FORMAT":    req.ContextFormat,
			"GEWERK_RUN_DIR":           req.RunDir,
			"GEWERK_TRANSCRIPT":        req.Transcript,
			"GEWERK_MODEL":             req.Model,
			"GEWERK_ALLOWED_NEXT":      strings.Join(req.AllowedNext, ","),
			"GEWERK_ARTIFACT":          firstArtifact(req.Artifacts, rootOr(req)),
			"GEWERK_ARTIFACT_SECTIONS": firstSections(req.Artifacts),
			"GEWERK_KIND":              req.Kind,
			"GEWERK_JUDGE_ACCEPT":      req.Accept,
			"GEWERK_JUDGE_REJECT":      req.Reject,
			brand.EnvSprint:            req.Sprint,
		},
		Timeout: timeout,
	})
	elapsed := time.Since(started)
	if err != nil {
		return nil, err
	}
	res := &Result{Output: out.Tail(20), Stderr: string(out.Stderr), Duration: elapsed}

	// Der Bericht wird auch bei einem Fehlschlag gelesen. §4.5: Token sind
	// Fakten — ein Lauf, der auf halber Strecke scheitert, hat trotzdem
	// gekostet, und diese Kosten gehören ins Log. Der Fehler wird zusätzlich
	// zurückgegeben, nicht statt des Berichts.
	if trimmed := strings.TrimSpace(string(out.Stdout)); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &res.Report); err != nil {
			if out.OK() {
				return nil, fmt.Errorf("runner %q: Ausgabe ist kein Nutzungsbericht: %w\n%s",
					s.Name, err, out.Tail(5))
			}
			// Bei einem Fehlschlag ist unlesbare Ausgabe zu erwarten und
			// nicht der eigentliche Befund.
			res.Report = usage.Report{}
		}
	}
	if !out.OK() {
		return res, fmt.Errorf("runner %q endete mit Exitcode %d\n%s",
			s.Name, out.ExitCode, out.Tail(20))
	}
	// Ein Runner ohne Bericht ist erlaubt: nicht jeder Adapter kann
	// Nutzungsdaten liefern. Der Lauf gilt trotzdem als geschehen.
	return res, nil
}

// expandPaths setzt ${root} und ${workspace} in die Befehlszeile ein.
//
// Ohne ${root} liefe ein isolierter Lauf den Adapter aus dem *Worktree* — also
// den eingecheckten Stand. Wer sein Skript bearbeitet und nicht committet,
// bekäme still das alte Verhalten. Der Adapter gehört zu `.gewerk/`, und das
// liegt bei Isolation immer an der echten Wurzel (ADR 0013); der Befehl muss
// das sagen können.
func expandPaths(cmd string, req Request) string {
	cmd = strings.ReplaceAll(cmd, "${root}", rootOr(req))
	return strings.ReplaceAll(cmd, "${workspace}", req.Workspace)
}

func rootOr(req Request) string {
	if req.Root != "" {
		return req.Root
	}
	return req.Workspace
}

// firstArtifact liefert den Pfad der Ergebnisdatei, absolut.
//
// Absolut, weil er in einem Worktree sonst mehrdeutig wäre: relativ zum
// Arbeitsverzeichnis zeigte er ins mitausgecheckte .gewerk/ statt ins echte.
func firstArtifact(as []Artifact, root string) string {
	if len(as) == 0 {
		return ""
	}
	p := as[0].Path
	if root != "" && !filepath.IsAbs(p) {
		return filepath.Join(root, p)
	}
	return p
}

// firstSections nennt die Abschnitte, die im Artefakt stehen müssen.
//
// Ohne sie kann ein Agent die Bedingung nicht erfüllen: er erfährt erst am
// abgelehnten Übergang, dass eine Überschrift verlangt war. Genau das ist beim
// ersten Lauf mit einem echten Modell passiert — die Datei wurde geschrieben,
// die Überschrift fehlte, und das Gate lehnte zu Recht ab.
func firstSections(as []Artifact) string {
	if len(as) == 0 {
		return ""
	}
	return strings.Join(as[0].Sections, ", ")
}
