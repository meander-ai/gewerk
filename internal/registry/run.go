package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/runner"
	"github.com/meander-ai/gewerk/internal/transcript"
)

func doRun(c *Ctx, a Args) (*engine.RunResult, error) {
	return runOne(c, a.Str("task"), a.Str("role"), "")
}

// runOne führt einen Lauf aus. sprintName ist leer, wenn ein Mensch den Lauf
// von Hand startet; die Sprint-Schleife nennt ihren Sprint (ADR 0028).
func runOne(c *Ctx, id, roleName, sprintName string) (*engine.RunResult, error) {
	cfg := c.Project.Config

	// Ohne explizite Rollenangabe gilt der assignee der Aufgabe als Default;
	// die explizite CLI-Angabe geht vor. Die Sprint-Schleife übergibt ihre
	// Rolle immer explizit und bleibt davon unberührt.
	var err error
	roleName, err = defaultRole(c, id, roleName)
	if err != nil {
		return nil, err
	}
	if roleName == "" {
		return nil, missingRole(id)
	}

	role, ok := cfg.Roles[roleName]
	if !ok {
		return nil, &engine.Error{
			Code:    engine.CodeNoSuchRole,
			Message: fmt.Sprintf("rolle %q ist nicht definiert", roleName),
			Hint:    "bekannt: " + strings.Join(cfg.RoleNames(), ", "),
		}
	}
	name, spec, err := cfg.RunnerFor(roleName)
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeConfigInvalid, Message: err.Error(),
			Hint: "ein Runner ist ein Prozess; siehe `runners` in der Config"}
	}
	timeout := runner.DefaultTimeout
	if spec.Timeout != "" {
		if d, err := time.ParseDuration(spec.Timeout); err == nil {
			timeout = d
		}
	}

	b, err := buildBundle(c, id, roleName)
	if err != nil {
		return nil, err
	}
	markdown, messages, err := contextRepresentation(b, spec.ContextFormat)
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeConfigInvalid, Message: err.Error()}
	}
	allowed := cfg.AllowedNext(b.State)
	mc, err := cfg.ModelFor(roleName, b.State, b.Task.Model)
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeConfigInvalid, Message: err.Error(),
			Hint: "`model` an Gewerk, Spalte, Rolle oder Aufgabe eindeutig setzen (ADR 0026)"}
	}

	req := runner.Request{
		Task: id, Title: b.Task.Title, Role: roleName, State: b.State,
		Context: markdown, ContextFormat: spec.ContextFormat, Messages: messages,
		AllowedNext: allowed,
		Artifacts:   requiredArtifacts(c, id, b.State, roleName, allowed),
		Commands:    role.Commands,
		Model:       mc.Model,
		Sprint:      sprintName,
	}
	return c.Project.ExecuteRun(
		runner.Spec{Name: name, Command: spec.Run, Timeout: timeout},
		req,
		c.Actor,
	)
}

func runHuman(val any) string {
	v := val.(*engine.RunResult)
	var b strings.Builder
	fmt.Fprintf(&b, "lauf %s  task %s  rolle %s  (%s, %s)\n", v.Run, v.Task, v.Role, v.Runner, v.Duration)
	u := v.Usage
	if u.Calls > 0 {
		fmt.Fprintf(&b, "  %d Aufrufe   ein %d  aus %d  cache-lesen %d  cache-schreiben %d\n",
			u.Calls, u.Input, u.Output, u.CacheRead, u.CacheWrite)
		if u.Reasoning > 0 {
			fmt.Fprintf(&b, "               davon denkend %d (Teil von aus)\n", u.Reasoning)
		}
	} else {
		b.WriteString("  keine Nutzungsdaten gemeldet\n")
	}
	if v.Note != "" {
		fmt.Fprintf(&b, "  hinweis: %s\n", v.Note)
	}
	if v.Worktree != "" {
		fmt.Fprintf(&b, "  worktree %s auf %s — das Zurückführen ist Menschensache\n", v.Worktree, v.Branch)
	}
	if v.StderrFile != "" {
		fmt.Fprintf(&b, "  runner-stderr: %s\n", v.StderrFile)
	}
	if v.RunnerAdvance {
		// Mit GEWERK_RUNNER_ADVANCE hat nicht der Agent, sondern der Runner
		// nach dem Lauf geprüft und übergeben — der Stock-Satz wäre hier
		// irreführend. Der Präfix „steht in <spalte>;" bleibt in beiden
		// Fällen gleich, darauf ist die Ausgabe gepinnt.
		fmt.Fprintf(&b, "  die Aufgabe steht in %s; der Runner hat nach dem Lauf geprüft und übergeben, wenn alles passte\n", v.State)
	} else {
		fmt.Fprintf(&b, "  die Aufgabe steht in %s; der Übergang ist Sache des Agenten\n", v.State)
	}
	return b.String()
}

// doUsage wandelt den Ereignisstrom eines Agenten in einen Nutzungsbericht.
//
// Gedacht für Runner-Adapter, die den Strom eines Agenten weiterreichen, statt
// selbst zu rechnen — siehe .gewerk/runners/pi.sh.
func doUsage(c *Ctx, a Args) (any, error) {
	from := a.Str("from")
	if from != "pi" {
		return nil, &engine.Error{
			Code:    engine.CodeInternal,
			Message: fmt.Sprintf("unbekanntes Format %q", from),
			Hint:    "bekannt: pi",
		}
	}
	return usageFrom(os.Stdin, os.Stderr, a)
}

// usageFrom ist doUsage ohne die festverdrahteten Ströme, damit sich der Weg
// prüfen lässt.
func usageFrom(in io.Reader, errw io.Writer, a Args) (any, error) {
	rep, entries, err := runner.ParsePiAll(in, a.Str("task"))
	if err != nil {
		return nil, err
	}
	if len(rep.Unparsed) > 0 {
		// Die Summen zählen diese Ereignisse nicht mit — das muss der
		// Aufrufer wissen, bevor er den Bericht weiterreicht oder
		// weiterrechnet.
		fmt.Fprintf(errw, "warnung: message_end-Ereignisse unlesbar (%d), in den Summen nicht enthalten (Details im Bericht unter \"unparsed\")\n",
			len(rep.Unparsed))
	}
	if path := a.Str("transcript"); path != "" {
		// Token sind Tatsachen (§4.5), der Verlauf ist nachrangig. Scheitert
		// das Schreiben, wird gewarnt und der Bericht trotzdem geliefert:
		// pi.sh läuft unter `set -eu`, ein Fehler hier risse Bericht und
		// Exitcode des Laufs mit.
		if err := writeTranscript(path, entries); err != nil {
			fmt.Fprintf(errw, "warnung: verlauf nicht geschrieben: %v\n", err)
		}
	}
	return rep, nil
}

func writeTranscript(path string, entries []transcript.Entry) (err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("verlauf schreiben: %w", err)
	}
	defer func() {
		if cerr := f.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("verlauf schreiben: %w", cerr)
		}
	}()
	if err := transcript.Write(f, entries); err != nil {
		return fmt.Errorf("verlauf schreiben: %w", err)
	}
	return nil
}

func usageHuman(val any) string {
	raw, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return ""
	}
	return string(raw) + "\n"
}
