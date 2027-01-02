package registry

// Die project-Kommandos verwalten zentrale Projekte (ADR 0036).
//
// Sie sind bewusst NeedsProject: false: Sie beantworten die Frage, welches
// Projekt es geben soll, bevor eines geladen werden kann. Entsprechend
// wirken sie auf die zentrale Ablage (workspace.Home), nicht auf c.Root —
// das wäre bei NeedsProject: false ohnehin nur das aktuelle Verzeichnis.
//
// AgentVisible ist bei allen vier false: Das Anlegen und Wechseln von
// Projekten ist eine Entscheidung des Menschen über seine Arbeitsumgebung,
// keine Arbeitsanweisung an eine Rolle (§5.2).

import (
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/workspace"
)

// ProjectView ist ein Projekt in der Antwort von project.list.
type ProjectView struct {
	Name      string `json:"name"`
	Root      string `json:"root"`
	Workspace string `json:"workspace,omitempty"`
	Created   string `json:"created"`
	Active    bool   `json:"active"`
}

// ProjectListView ist die Antwort von project.list.
type ProjectListView struct {
	Home     string        `json:"home"`
	Projects []ProjectView `json:"projects"`
}

func init() {
	commands = append(commands,
		Command{
			Name:    "project.create",
			Summary: "legt ein zentrales Projekt ohne Repo-Bindung an (ADR 0036)",
			Args: []Arg{
				{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Projekts, wird Verzeichnisname"},
				{Name: "workspace", Type: TypeStr, Desc: "optional: Pfad zum Code-Repo, zu dem das Projekt gehört"},
			},
			NeedsProject: false,
			AgentVisible: false,
			Effect: func(c *Ctx, a Args) (any, error) {
				return workspace.Create(a.Str("name"), a.Str("workspace"), c.Now)
			},
			Human: func(v any) string {
				e := v.(*workspace.Entry)
				var b strings.Builder
				fmt.Fprintf(&b, "projekt angelegt unter %s\n", e.Root)
				if e.Workspace != "" {
					fmt.Fprintf(&b, "workspace  %s\n", e.Workspace)
				}
				return b.String()
			},
		},
		Command{
			Name:         "project.list",
			Summary:      "listet die zentralen Projekte, das aktive markiert",
			NeedsProject: false,
			AgentVisible: false,
			Effect: func(c *Ctx, a Args) (any, error) {
				home, err := workspace.Home()
				if err != nil {
					return nil, err
				}
				names, reg, err := workspace.List(home)
				if err != nil {
					return nil, err
				}
				active, err := workspace.Active(home)
				if err != nil {
					return nil, err
				}
				view := &ProjectListView{Home: home}
				for _, name := range names {
					e := reg.Projects[name]
					view.Projects = append(view.Projects, ProjectView{
						Name: name, Root: e.Root, Workspace: e.Workspace,
						Created: e.Created, Active: name == active,
					})
				}
				return view, nil
			},
			Human: func(v any) string {
				view := v.(*ProjectListView)
				var b strings.Builder
				fmt.Fprintf(&b, "zentrale ablage %s\n", view.Home)
				if len(view.Projects) == 0 {
					fmt.Fprintf(&b, "  keine projekte — `gewerk project create <name>` legt eines an\n")
					return b.String()
				}
				for _, p := range view.Projects {
					mark := "  "
					if p.Active {
						mark = "* "
					}
					fmt.Fprintf(&b, "%s%s\n", mark, p.Name)
					fmt.Fprintf(&b, "    root      %s\n", p.Root)
					if p.Workspace != "" {
						fmt.Fprintf(&b, "    workspace %s\n", p.Workspace)
					}
				}
				return b.String()
			},
		},
		Command{
			Name:    "project.use",
			Summary: "setzt das aktive zentrale Projekt",
			Args: []Arg{
				{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Projekts"},
			},
			NeedsProject: false,
			AgentVisible: false,
			Effect: func(c *Ctx, a Args) (any, error) {
				home, err := workspace.Home()
				if err != nil {
					return nil, err
				}
				reg, err := workspace.Load(home)
				if err != nil {
					return nil, err
				}
				name := a.Str("name")
				if err := workspace.SetActive(home, reg, name); err != nil {
					return nil, err
				}
				return reg.Projects[name], nil
			},
			Human: func(v any) string {
				e := v.(*workspace.Entry)
				return fmt.Sprintf("aktiv ist jetzt %s\n", e.Root)
			},
		},
		Command{
			Name:    "project.workspace",
			Summary: "verknüpft oder ändert den Code-Pfad eines zentralen Projekts",
			Args: []Arg{
				{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Projekts"},
				{Name: "pfad", Type: TypeStr, Required: true, Desc: "Pfad zum Code-Repo"},
			},
			NeedsProject: false,
			AgentVisible: false,
			Effect: func(c *Ctx, a Args) (any, error) {
				home, err := workspace.Home()
				if err != nil {
					return nil, err
				}
				return workspace.SetWorkspace(home, a.Str("name"), a.Str("pfad"))
			},
			Human: func(v any) string {
				e := v.(*workspace.Entry)
				return fmt.Sprintf("workspace gesetzt: %s\n", e.Workspace)
			},
		},
		Command{
			Name:    "project.import",
			Summary: "überführt ein Repo-Projekt in die zentrale Ablage (verschieben mit Archiv, ADR 0036)",
			Args: []Arg{
				{Name: "pfad", Type: TypeStr, Required: true, Desc: "Pfad zum Repo mit .gewerk/"},
				{Name: "name", Type: TypeStr, Desc: "Projektname; Standard ist der Verzeichnisname des Repos"},
			},
			NeedsProject: false,
			AgentVisible: false,
			Effect: func(c *Ctx, a Args) (any, error) {
				return workspace.Import(a.Str("pfad"), a.Str("name"), c.Now)
			},
			Human: func(v any) string {
				r := v.(*workspace.ImportResult)
				var b strings.Builder
				fmt.Fprintf(&b, "projekt %q importiert und aktiv gesetzt\n", r.Name)
				fmt.Fprintf(&b, "  zustand   %s/.gewerk (bestand inkl. event-log übernommen)\n", r.Root)
				fmt.Fprintf(&b, "  workspace %s\n", r.Workspace)
				fmt.Fprintf(&b, "  archiv    %s\n", r.Archiv)
				fmt.Fprintf(&b, "  hinweis   repo-.gewerk ist archiviert; im git des repos sichtbars als änderung.\n")
				fmt.Fprintf(&b, "            aufrufe im repo wirken jetzt über das zentrale projekt.\n")
				return b.String()
			},
		},
		Command{
			Name:    "project.remove",
			Summary: "entfernt ein zentrales Projekt aus der Registry; Dateien bleiben liegen",
			Args: []Arg{
				{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Projekts"},
			},
			NeedsProject: false,
			AgentVisible: false,
			Effect: func(c *Ctx, a Args) (any, error) {
				home, err := workspace.Home()
				if err != nil {
					return nil, err
				}
				name := a.Str("name")
				if err := workspace.Remove(home, name); err != nil {
					return nil, err
				}
				return name, nil
			},
			Human: func(v any) string {
				return fmt.Sprintf("projekt %q aus der registry entfernt; dateien bleiben liegen\n", v.(string))
			},
		},
	)
}
