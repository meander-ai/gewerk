package registry

import (
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/assemble"
	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/render"
	"github.com/meander-ai/gewerk/internal/task"
)

// taskModelOf liest `model` aus der Task-Datei. Fehlt die Datei oder lässt
// sie sich nicht lesen, sagt die Aufgabe nichts: "".
func taskModelOf(c *Ctx, id string) string {
	tk, err := task.Find(c.Project.TasksDir(), id)
	if err != nil {
		return ""
	}
	return tk.Model
}

// ContextView ist die Antwort von `context`.
type ContextView struct {
	Task  string `json:"task"`
	Role  string `json:"role"`
	State string `json:"state"`

	Markdown string         `json:"markdown"`
	Blocks   []render.Block `json:"blocks"`

	Tokens       int `json:"tokens"`
	StableTokens int `json:"stable_tokens"`

	Explain *assemble.Report `json:"explain,omitempty"`

	// explain steuert nur die Textausgabe; im JSON entscheidet die Anwesenheit
	// des Berichts.
	explain bool
}

// bundle ist der aufgebaute Kontext einer Aufgabe für eine Rolle. `context`,
// `next` und `run` brauchen dasselbe; hier steht es einmal.
type bundle struct {
	Task     *task.Task
	State    string
	Markdown string
	Blocks   []render.Block
	Explain  *assemble.Report
	Tokens   int
}

func buildBundle(c *Ctx, id, roleName string) (*bundle, error) {
	board, err := c.Project.Board()
	if err != nil {
		return nil, err
	}
	pt, ok := board.Task(id)
	if !ok {
		return nil, &engine.Error{
			Code:    engine.CodeNoSuchTask,
			Message: fmt.Sprintf("task %s ist im Event-Log unbekannt", id),
			Hint:    fmt.Sprintf("`%s task create %s` legt sie an", brand.Name, id),
		}
	}
	tk, err := task.Find(c.Project.TasksDir(), id)
	if err != nil {
		return nil, &engine.Error{
			Code:    engine.CodeNoSuchTask,
			Message: err.Error(),
			Hint:    "der Kontext wird aus der Task-Datei gerendert; ohne sie gibt es nichts zu rendern",
		}
	}
	if _, ok := c.Project.Config.Roles[roleName]; !ok {
		return nil, &engine.Error{
			Code:    engine.CodeNoSuchRole,
			Message: fmt.Sprintf("rolle %q ist nicht definiert", roleName),
			Hint:    "bekannt: " + strings.Join(c.Project.Config.RoleNames(), ", "),
		}
	}

	tree, err := assemble.Walk(c.Project.Root)
	if err != nil {
		return nil, err
	}
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	res, err := assemble.Build(assemble.Request{
		Tree: tree, Config: c.Project.Config, Task: tk,
		State: pt.State, Role: roleName, Events: evs,
	})
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeConfigInvalid, Message: err.Error()}
	}

	b := &bundle{
		Task: tk, State: pt.State,
		Markdown: render.Markdown(res.Input),
		Blocks:   render.Blocks(res.Input),
		Explain:  res.Explain,
	}
	for _, blk := range b.Blocks {
		b.Tokens += blk.Tokens()
	}
	return b, nil
}

func showContext(c *Ctx, a Args) (*ContextView, error) {
	b, err := buildBundle(c, a.Str("task"), a.Str("role"))
	if err != nil {
		return nil, err
	}
	v := &ContextView{
		Task: a.Str("task"), Role: a.Str("role"), State: b.State,
		Markdown: b.Markdown, Blocks: b.Blocks,
		Tokens: b.Tokens, StableTokens: b.Explain.StableTokens,
		explain: a.Flag("explain"),
	}
	if v.explain {
		v.Explain = b.Explain
	}
	return v, nil
}

func contextHuman(val any) string {
	v := val.(*ContextView)
	if !v.explain {
		return v.Markdown
	}
	var b strings.Builder
	fmt.Fprintf(&b, "task %s · rolle %s · spalte %s\n\n", v.Task, v.Role, v.State)
	b.WriteString(v.Explain.Text())
	return b.String()
}
