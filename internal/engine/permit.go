package engine

// Die Erlaubnisfrage zur Laufzeit.
//
// Bis hierher war `deny` ein Kontextfilter: `scope.Access.CanWrite` hatte im
// ganzen Programm keinen Aufrufer, und die Rechteauflösung entschied nur, was
// in einen Prompt darf. Hier entsteht der erste Punkt, an dem eine Antwort
// etwas verhindert.
//
// Was gewerk dabei ist und was nicht: es *entscheidet*, durchgesetzt wird im
// Harness. Der Käfig hält so weit, wie der Hook nicht umgangen wird — und für
// eine gewährte Shell nur so weit, wie eine Isolation darunterliegt (ADR 0018).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/scope"
	"github.com/meander-ai/gewerk/internal/workspace"
)

// Verdict ist die Antwort auf eine Erlaubnisfrage.
type Verdict struct {
	OK   bool   `json:"ok"`
	Tool string `json:"tool"`
	Arg  string `json:"arg,omitempty"`
	Path string `json:"path,omitempty"`

	Role  string `json:"role"`
	State string `json:"state"`
	Task  string `json:"task,omitempty"`

	// Reasons nennt jeden Grund, nicht den erstbesten. Wer nur einen sieht,
	// hebt ihn auf und wundert sich, dass sich nichts ändert.
	Reasons []string `json:"reasons,omitempty"`
}

// Ask ist eine Erlaubnisfrage.
type Ask struct {
	Tool string
	Arg  string
	Path string

	Role  string
	State string
	Task  string
	// Workspace ist das Verzeichnis, in dem der Agent arbeitet — unter
	// Isolation ein Worktree, sonst das Projekt selbst (§4.9).
	Workspace string
	// TaskTools und TaskGrant stammen aus dem Frontmatter, falls die Aufgabe
	// bekannt ist.
	TaskTools []string
	TaskGrant []string
	// Artifact ist die Ergebnisdatei dieses Laufs (GEWERK_ARTIFACT). §4.8
	// schreibt sie vor, und sie liegt unter .gewerk/tasks/ — in keinem
	// Scope einer Rolle. Ohne Ausnahme sperrte der Käfig genau den einen
	// Write, ohne den das Gate den Übergang ablehnt.
	Artifact string
}

// Permit beantwortet, ob eine Rolle in einer Spalte ein Werkzeug benutzen darf.
//
// Bewusst ohne Blick ins Event-Log: `Board()` faltet jede Monatsdatei, und
// diese Frage wird einmal je Werkzeugaufruf gestellt. Geladen wird nur die
// Config, aufgelöst nur die Kaskade.
func (p *Project) Permit(a Ask) (*Verdict, error) {
	v := &Verdict{Tool: a.Tool, Arg: a.Arg, Path: a.Path,
		Role: a.Role, State: a.State, Task: a.Task}

	// Fehlende Angabe ist Ablehnung, nicht "unbekannt, also erlaubt". Ein
	// Käfig, der bei Unklarheit aufgeht, ist keiner.
	if strings.TrimSpace(a.Tool) == "" {
		v.Reasons = append(v.Reasons, "kein Werkzeug genannt")
	}
	if strings.TrimSpace(a.Role) == "" {
		v.Reasons = append(v.Reasons, "keine Rolle genannt — GEWERK_ROLE fehlt oder ist leer")
	}
	if strings.TrimSpace(a.State) == "" {
		v.Reasons = append(v.Reasons, "keine Spalte genannt — GEWERK_STATE fehlt oder ist leer")
	}
	if len(v.Reasons) > 0 {
		return v, nil
	}
	if _, ok := p.Config.Roles[a.Role]; !ok {
		v.Reasons = append(v.Reasons, fmt.Sprintf("die Rolle %q ist nicht definiert (bekannt: %s)",
			a.Role, strings.Join(p.Config.RoleNames(), ", ")))
		return v, nil
	}
	if !p.Config.HasState(a.State) {
		v.Reasons = append(v.Reasons, fmt.Sprintf("%q ist keine Spalte dieses Boards", a.State))
		return v, nil
	}

	subject := config.Subject{Role: a.Role, State: a.State,
		TaskGrant: a.TaskGrant, TaskTools: a.TaskTools}
	tools, err := p.Config.Tools(subject)
	if err != nil {
		return nil, &Error{Code: CodeConfigInvalid, Message: err.Error()}
	}

	if !tools.Has(a.Tool) {
		if eng, ok := tools.Eng[a.Tool]; ok {
			v.Reasons = append(v.Reasons, fmt.Sprintf("%q ist der Rolle gewährt — weggenommen von: %s", a.Tool, eng))
		} else if len(p.Config.Roles[a.Role].Tools) == 0 {
			v.Reasons = append(v.Reasons, fmt.Sprintf("die Rolle %q führt keine `tools` — ohne sie hat sie keine Werkzeuge", a.Role))
		} else {
			v.Reasons = append(v.Reasons, fmt.Sprintf("%q steht in keinem Toolset der Rolle %q (erlaubt: %s)",
				a.Tool, a.Role, listOr(tools.Names, "nichts")))
		}
		return v, nil
	}

	// Die Kommandozeile einer gewährten Shell.
	if a.Arg != "" {
		if grund, ok := config.BashAllowed(tools.Bash, a.Arg); !ok {
			v.Reasons = append(v.Reasons, grund)
			return v, nil
		}
	}

	// Was das Werkzeug mitbringen muss, damit die Frage beantwortbar ist.
	switch verlangt[a.Tool] {
	case "arg":
		if strings.TrimSpace(a.Arg) == "" {
			v.Reasons = append(v.Reasons, fmt.Sprintf(
				"%q ist gewährt, aber ohne --arg ist nicht zu sagen, was es täte", a.Tool))
			return v, nil
		}
	case "path":
		if strings.TrimSpace(a.Path) == "" {
			v.Reasons = append(v.Reasons, fmt.Sprintf(
				"%q ist gewährt, aber ohne --path ist nicht zu sagen, worauf", a.Tool))
			return v, nil
		}
	}

	// Der Pfad, den das Werkzeug anfassen will.
	if a.Path != "" {
		access, err := p.Config.Access(subject)
		if err != nil {
			return nil, &Error{Code: CodeConfigInvalid, Message: err.Error()}
		}
		if reasons := p.pathReasons(access, subject, a); len(reasons) > 0 {
			v.Reasons = append(v.Reasons, reasons...)
			return v, nil
		}
	}

	v.OK = true
	return v, nil
}

// schreibende nennt die Werkzeuge, die eine Datei verändern.
//
// gewerk kennt keine Werkzeuge — hier braucht es trotzdem eine Auskunft, ob
// Lese- oder Schreibrecht zu prüfen ist. Die Liste ist deshalb eine
// *Konvention über Namen*, keine Kenntnis über Harnesses: wer sein Werkzeug
// anders nennt, trägt es hier nach.
var schreibende = map[string]bool{
	"edit": true, "write": true, "apply_patch": true, "notebook_edit": true,
}

// verlangt nennt je bekanntem Werkzeug, was mitzuliefern ist.
//
// Ohne das hinge die schärfste Zusicherung des Systems daran, dass die
// Erweiterung jedes Eingabeschema richtig errät: `permit --tool edit` ohne
// Pfad wäre eine Erlaubnis, und ein umbenanntes Feld (`file_path` statt
// `path`) machte den Käfig lautlos auf. Fehlt die Angabe, wird abgelehnt —
// dann fällt es beim ersten Lauf auf statt gar nicht.
//
// Unbekannte Namen verlangen nichts: für sie ist der Name die ganze
// Entscheidung, und mehr weiß gewerk über sie auch nicht (ADR 0008).
var verlangt = map[string]string{
	"bash": "arg", "powershell": "arg",
	"read": "path", "write": "path", "edit": "path",
	"apply_patch": "path", "notebook_edit": "path",
	"grep": "path", "find": "path", "ls": "path",
}

// pathReasons sammelt jeden Grund, aus dem ein Pfad nicht darf.
//
// Zusammengesetzt wie der --explain-Bericht (internal/assemble/report.go):
// scope.Set.Why hilft hier nicht, es schweigt genau dann, wenn ein Pfad
// draußen ist. Die Auskunft entsteht aus Deny.Blocks, RoleRead und
// ScopeOwners.
// permitWorkspace ist die Basis, gegen die ein Pfad relativiert wird.
//
// Der Runner setzt GEWERK_WORKSPACE selbst aus dem aufgelösten Workspace
// (ADR 0036), und dieser Wert hat hier unverändert den Vorrang. Greift er
// nicht — etwa bei einem direkten `gewerk permit`, mit dem ein Mensch eine
// Lage nachstellt —, wäre bei zentralen Projekten allein der Zustands-Root
// die Basis und jeder Code-Pfad läge "draußen": Die Scope-Muster griffen
// ins Leere, statt über dem Code zu urteilen. Dann fragt diese Methode die
// Registry-Verknüpfung ab. An den Regeln selbst ändert sich nichts —
// dieselben Scope-Muster und dieselbe Deny-Liste wie im Repo-Modus, nur
// die Basis wird richtig aufgelöst. Repo-Projekte stehen nicht in der
// Registry, und zentrale Projekte ohne Verknüpfung liefern "": beides
// fällt auf das bisherige Verhalten zurück.
func (p *Project) permitWorkspace(a Ask) string {
	if a.Workspace != "" {
		return a.Workspace
	}
	return workspace.WorkspaceFor(p.Root)
}

func (p *Project) pathReasons(access scope.Access, subject config.Subject, a Ask) (out []string) {
	rel := relOf(p.Root, p.permitWorkspace(a), a.Path)

	if pat, blocked := access.Deny.Blocks(rel); blocked {
		out = append(out, fmt.Sprintf("%s ist gesperrt: deny %s (%s)", rel, pat.Glob, pat.Source))
		// Eine Sperre überstimmt alles; weitere Gründe wären Beiwerk.
		return out
	}
	// Die eigene Ergebnisdatei, und nur sie: Invariante 6 sagt, kein anderer
	// Lauf fasst sie an — also darf dieser es. Ein breiter Scope über
	// .gewerk/tasks/** ließe ihn die Dateien anderer Läufe überschreiben.
	// Die Sperrliste oben hat trotzdem schon gesprochen.
	if a.Artifact != "" && filepath.IsAbs(a.Path) &&
		echt(filepath.Clean(a.Path)) == echt(filepath.Clean(a.Artifact)) {
		return nil
	}
	// §6, Punkt 2: wer am Zustand vorbeischreiben will, bekommt gesagt, wie
	// es richtig geht. Agenten korrigieren sich dann meist selbst.
	defer func() {
		if len(out) > 0 && schreibende[a.Tool] && strings.HasPrefix(rel, brand.Dir+"/") {
			out = append(out, "Zustand schreibt nur die CLI: `gewerk task advance <id>` meldet die Arbeit fertig")
		}
	}()
	if !access.Read.Contains(rel) {
		if p.Config.RoleRead(subject.Role).Contains(rel) {
			out = append(out, fmt.Sprintf("%s liegt im Scope der Rolle, aber nicht mehr nach der Kaskade in %q", rel, subject.State))
		} else {
			out = append(out, fmt.Sprintf("%s liegt in keinem Scope der Rolle %q", rel, subject.Role))
			if owners := p.Config.ScopeOwners(rel); len(owners) > 0 {
				out = append(out, "abgedeckt wäre er von: "+strings.Join(owners, ", "))
			}
		}
		return out
	}
	if schreibende[a.Tool] && !access.Write.Contains(rel) {
		if st, ok := p.Config.States[subject.State]; ok && st.Readonly {
			out = append(out, fmt.Sprintf("in %q wird nicht geschrieben (readonly)", subject.State))
		} else {
			out = append(out, fmt.Sprintf("%s ist lesbar, aber nicht beschreibbar", rel))
		}
	}
	return out
}

// LogDenied hält eine Ablehnung im Log fest.
//
// Nur Ablehnungen. `Append` ist billig, aber `All()` liest jede Monatsdatei —
// jeden Lesezugriff zu protokollieren machte jedes `board show` langsamer und
// die Kennzahlen unlesbar. Eine Ablehnung dagegen ist eine Prozesskennzahl im
// Sinne von §6: wer versucht wiederholt, was er nicht darf.
func (p *Project) LogDenied(v *Verdict, run string) {
	attrs := map[string]any{
		"tool": v.Tool, "role": v.Role, "state": v.State,
		"reason": strings.Join(v.Reasons, "; "),
	}
	if v.Arg != "" {
		attrs["arg"] = v.Arg
	}
	if v.Path != "" {
		attrs["path"] = v.Path
	}
	var rel []event.Rel
	if v.Task != "" {
		rel = append(rel, event.Rel{Object: event.TaskObj(v.Task), Qualifier: "subject"})
	}
	if v.Role != "" {
		rel = append(rel, event.Rel{Object: event.RoleObj(v.Role), Qualifier: "acting_as"})
	}
	if run != "" {
		rel = append(rel, event.Rel{Object: event.RunObj(run), Qualifier: "emitted_by"})
	}
	if _, err := p.Events.Append(event.TypeToolDenied, attrs, rel); err != nil {
		// Ein nicht schreibbares Log darf die Ablehnung nicht in eine
		// Erlaubnis verwandeln.
		fmt.Fprintf(os.Stderr, "warnung: ablehnung nicht protokolliert: %v\n", err)
	}
}

func listOr(items []string, leer string) string {
	if len(items) == 0 {
		return leer
	}
	return strings.Join(items, ", ")
}

// relOf macht aus einem Pfad einen, den die Muster kennen: relativ zur Basis,
// mit Schrägstrichen, aufgeräumt.
//
// Drei Dinge, jedes davon nötig:
//
// Erstens meldet ein Werkzeug meist einen absoluten Pfad, während die Muster
// relativ sind — ohne Umrechnung träfe kein einziges.
//
// Zweitens ist die Basis unter Isolation der Worktree und nicht die Wurzel
// (§4.9). Rechnete man immer gegen die Wurzel, verböte der Käfig bei
// eingeschalteter Isolation jeden Pfad — und ein Käfig, der alles verbietet,
// wird abgeschaltet.
//
// Drittens muss `..` verschwinden, bevor ein Muster prüft: doublestars `**`
// überquert Schrägstriche, also trifft `src/web/**` auch
// `src/web/../../etc/passwd`. Clean macht daraus `../etc/passwd`, und das
// trifft nichts mehr.
//
// Viertens werden Symlinks aufgelöst, bei Pfad und Basis. Sonst zeigt
// `src/web/x.ts` als Link auf `.env`, der Name trifft den Scope, und das
// Werkzeug liest, was die Sperrliste verbietet.
func relOf(root, workspace, path string) string {
	if !filepath.IsAbs(path) {
		return filepath.ToSlash(filepath.Clean(path))
	}
	path = echt(filepath.Clean(path))
	for _, basis := range []string{workspace, root} {
		if basis == "" {
			continue
		}
		if r, err := filepath.Rel(echt(basis), path); err == nil && r != ".." && !strings.HasPrefix(r, "../") {
			return filepath.ToSlash(r)
		}
	}
	// Außerhalb von beidem: unverändert lassen, damit kein Muster
	// versehentlich trifft.
	return filepath.ToSlash(filepath.Clean(path))
}

// echt löst Symlinks auf, auch für einen Pfad, den es noch nicht gibt.
//
// Eine Datei, die `write` gleich anlegt, existiert noch nicht; ihr Verzeichnis
// aber schon, und das kann ein Link sein. Aufgelöst wird deshalb der längste
// existierende Vorfahr, der Rest wird angehängt.
func echt(path string) string {
	rest := ""
	cur := path
	for {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return path
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}
