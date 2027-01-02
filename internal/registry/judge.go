package registry

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/runner"
)

// Das judge-Gate braucht einen Lauf, und einen Lauf vorbereiten — Kontext
// rendern, Runner auflösen — kann nur dieses Paket. Eingehängt wird beim
// Laden des Pakets: CLI und UI importieren es beide, keiner kann es
// vergessen (ADR 0024).
func init() {
	engine.Judge = judgeRun
}

func judgeRun(p *engine.Project, call engine.JudgeCall) (*engine.RunResult, error) {
	c := &Ctx{Root: p.Root, Project: p, Actor: call.Actor}
	cfg := p.Config

	name, spec, err := cfg.RunnerFor(call.Role)
	if err != nil {
		return nil, err
	}
	timeout := runner.DefaultTimeout
	if spec.Timeout != "" {
		if d, err := time.ParseDuration(spec.Timeout); err == nil {
			timeout = d
		}
	}

	// Das Modell kommt aus derselben Kaskade wie bei `gewerk run` (ADR 0026).
	mc, err := cfg.ModelFor(call.Role, call.State, taskModelOf(c, call.Task))
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeConfigInvalid, Message: err.Error(),
			Hint: "`model` an Gewerk, Spalte, Rolle oder Aufgabe eindeutig setzen (ADR 0026)"}
	}

	// Gerendert wie jeder andere Lauf: für die Rolle des Richters, in der
	// Spalte, aus der übergeben werden soll. Was er von der Arbeit sieht,
	// bestimmen seine Layer — die Ergebnisdatei bringt `taskArtifacts`.
	b, err := buildBundle(c, call.Task, call.Role)
	if err != nil {
		return nil, err
	}
	markdown, messages, err := contextRepresentation(b, spec.ContextFormat)
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeConfigInvalid, Message: err.Error()}
	}
	rel, err := filepath.Rel(p.Root, call.Verdict)
	if err != nil {
		return nil, fmt.Errorf("urteilsdatei: %w", err)
	}

	req := runner.Request{
		Run: call.Run, Task: call.Task, Title: b.Task.Title,
		Role: call.Role, State: call.State,
		Workspace:     call.Workspace,
		Model:         mc.Model,
		Context:       markdown,
		ContextFormat: spec.ContextFormat,
		Messages:      messages,
		// Ein Richter übergibt nicht. Keine Ziele, und der Adapter
		// erfährt über Kind, dass er nur urteilt.
		AllowedNext: nil,
		Artifacts: []runner.Artifact{{
			Path: filepath.ToSlash(rel),
			For:  call.State,
		}},
		Commands: cfg.Roles[call.Role].Commands,
		Kind:     runner.KindJudge,
		Gate:     call.Gate.ID(),
		Accept:   call.Gate.Accept,
		Reject:   call.Gate.Reject,
	}
	return p.ExecuteRun(
		runner.Spec{Name: name, Command: spec.Run, Timeout: timeout},
		req,
		call.Actor,
	)
}
