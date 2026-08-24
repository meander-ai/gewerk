package registry

import (
	"fmt"
	"strings"

	"github.com/easyt1ger/gewerk/internal/assemble"
	"github.com/easyt1ger/gewerk/internal/brand"
	"github.com/easyt1ger/gewerk/internal/engine"
	"github.com/easyt1ger/gewerk/internal/render"
	"github.com/easyt1ger/gewerk/internal/task"
)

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

func showContext(c *Ctx, a Args) (*ContextView, error) {
	id := a.Str("task")
	roleName := a.Str("role")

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

	blocks := render.Blocks(res.Input)
	v := &ContextView{
		Task: id, Role: roleName, State: pt.State,
		Markdown:     render.Markdown(res.Input),
		Blocks:       blocks,
		StableTokens: res.Explain.StableTokens,
		explain:      a.Flag("explain"),
	}
	for _, b := range blocks {
		v.Tokens += b.Tokens()
	}
	if v.explain {
		v.Explain = res.Explain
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
