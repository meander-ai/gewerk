// Package cli erzeugt Parser und Ausgabe aus der Command-Registry.
//
// Hier steht bewusst keine Liste von Kommandos. Alles, was dieses Paket kann,
// leitet es aus registry.All() ab — sonst wäre §5.1 ("einmal als Daten
// definiert") eine Absichtserklärung statt einer Eigenschaft.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/desktop"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/registry"
	"github.com/meander-ai/gewerk/internal/ui"
	"github.com/meander-ai/gewerk/internal/version"
)

// Exitcodes.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// Envelope ist die Antwortform aller Kommandos (§5.2): "`--json` überall,
// gleicher Envelope {ok, data, error}".
type Envelope struct {
	OK    bool          `json:"ok"`
	Data  any           `json:"data,omitempty"`
	Error *engine.Error `json:"error,omitempty"`
}

type options struct {
	jsonOut bool
	actor   string
	dir     string
	help    bool
	version bool
}

func init() {
	// Damit die Config einen Tippfehler in `commands` beim Laden meldet und
	// nicht erst als stille Verweigerung zur Laufzeit.
	config.SetCommandCheck(func(name string) bool {
		_, ok := registry.Lookup(name)
		return ok
	})
	// Das Board ist ein Client der Registry, nicht ihr Bestandteil. Hier
	// werden die beiden verbunden — an der einzigen Stelle, die ohnehin
	// beides kennt.
	registry.SetUIServer(serveBoard)
	// Dieselbe Verbindung für die Standalone-App (ADR 0036): Die Hülle
	// kennt die zentrale Ablage, die Registry kennt sie nicht.
	registry.SetDesktopServer(func(home string, now func() time.Time) (string, error) {
		return desktop.New(home, now).Run()
	})
}

// serveBoard startet das lokale Board.
func serveBoard(root, addr string, now func() time.Time) (string, error) {
	ln, err := ui.Listen(addr)
	if err != nil {
		return "", err
	}
	defer ln.Close()
	// Die Adresse gehört auf stderr: stdout trägt Daten (§5.2), und der
	// Server liefert erst am Ende welche.
	fmt.Fprintf(os.Stderr, "Board läuft auf http://%s\n", ln.Addr())
	fmt.Fprintln(os.Stderr, "Beenden mit Strg-C.")

	srv := &ui.Server{Root: root, Now: now}
	if err := http.Serve(ln, srv.Handler()); err != nil {
		return ln.Addr().String(), err
	}
	return ln.Addr().String(), nil
}

// Run führt einen Aufruf aus und gibt den Exitcode zurück.
func Run(argv []string, stdout, stderr io.Writer, now func() time.Time) int {
	opts, rest, err := parseGlobals(argv)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	if opts.version {
		fmt.Fprintf(stdout, "%s %s\n", brand.Name, version.Number)
		return exitOK
	}

	cmd, args, perr := resolve(rest)
	// Die Hilfe zu einem Kommando steht vor dem Bindefehler: `board add
	// --help` fragt nach der Aufrufform und soll sie bekommen, statt zu
	// hören, dass ein Argument fehlt — es fehlt ja genau deshalb.
	if opts.help && cmd.Name != "" {
		printCommandHelp(stdout, cmd)
		return exitOK
	}
	if perr != nil {
		if opts.help || len(rest) == 0 {
			printHelp(stdout)
			return exitOK
		}
		fmt.Fprintln(stderr, perr)
		fmt.Fprintf(stderr, "\n`%s --help` listet die Kommandos.\n", brand.Name)
		return exitUsage
	}

	ctx, err := setup(cmd, opts, now)
	if err != nil {
		return fail(stdout, stderr, opts, engine.AsError(err))
	}
	data, err := cmd.Effect(ctx, args)
	if err != nil {
		return fail(stdout, stderr, opts, engine.AsError(err))
	}

	if opts.jsonOut {
		writeJSON(stdout, Envelope{OK: true, Data: data})
		return exitOK
	}
	if cmd.Human != nil {
		fmt.Fprint(stdout, cmd.Human(data))
	}
	return exitOK
}

func setup(cmd registry.Command, opts options, now func() time.Time) (*registry.Ctx, error) {
	dir := opts.dir
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		dir = wd
	}
	// Ohne Angabe handelt ein Mensch. Ein Agent muss sich ausweisen — so
	// wirkt requireHuman (§4.1) auch dann, wenn ein Runner das Flag vergisst,
	// nur eben zugunsten des Menschen.
	actor := engine.Human()
	if run := os.Getenv("GEWERK_RUN"); run != "" {
		// Innerhalb eines Laufs ist der Akteur die Rolle des Laufs, nicht
		// wer er zu sein behauptet. Sonst reicht ein freigegebenes
		// `gewerk task advance *` für `--actor human`, und der Agent umgeht
		// die Kommandoprüfung und requireHuman mit einem Wort (ADR 0018).
		role := os.Getenv("GEWERK_ROLE")
		if opts.actor != "" && opts.actor != role {
			return nil, &engine.Error{
				Code:    engine.CodeCommandDenied,
				Message: fmt.Sprintf("im Lauf %s handelt die Rolle %q, nicht %q", run, role, opts.actor),
				Hint:    "--actor weglassen oder die Rolle des Laufs nennen",
			}
		}
		opts.actor = role
		if role == "" {
			// Ein Lauf ohne Rolle ist ein kaputter Aufbau. Als Mensch
			// weiterzumachen wäre der eine Ausgang, der etwas freigibt.
			opts.actor = "?"
		}
	}
	if opts.actor != "" && opts.actor != "human" {
		// Wer nicht Mensch ist, handelt als Rolle. Ein zweites Flag dafür
		// wäre redundant und kollidierte mit `context --role` aus §5.3.
		actor = engine.Actor{Name: opts.actor, Role: opts.actor}
	}
	c := &registry.Ctx{Actor: actor, Now: now}
	if !cmd.NeedsProject {
		c.Root = dir
		return c, nil
	}
	root, err := engine.FindRoot(dir)
	if err != nil {
		return nil, err
	}
	p, err := engine.Open(root, now)
	if err != nil {
		return nil, err
	}
	if err := permit(p, actor, cmd); err != nil {
		return nil, err
	}
	c.Root, c.Project = root, p
	return c, nil
}

// permit prüft die Werkzeugoberfläche einer Rolle (§4.6: `commands`).
//
// Die Prüfung steht hier und nicht in den einzelnen Effekten. Sonst wäre sie
// eine Sache des Erinnerns: ein neu hinzugefügtes Kommando wäre standardmäßig
// ungeschützt statt standardmäßig geschützt.
//
// Für Menschen gilt sie nicht — sie ist eine Beschränkung der Agenten-Fläche,
// keine Rechteverwaltung für Personen. Ein Akteur, der sich als Rolle
// ausweist, die es nicht gibt, wird abgewiesen und nicht durchgelassen.
func permit(p *engine.Project, actor engine.Actor, cmd registry.Command) error {
	if actor.IsHuman() {
		return nil
	}
	// Die Erlaubnisfrage selbst stellt der Käfig, nicht der Agent — aber aus
	// dem Prozess des Laufs, also mit dessen Rolle als Akteur. Sie hier
	// abzuweisen sperrte jedes Werkzeug. Sie verrät nur ja oder nein und
	// ändert nichts außer dem Log einer Ablehnung.
	if cmd.Name == "permit" {
		return nil
	}
	if p.Config.MayRun(actor.Role, cmd.Name) {
		return nil
	}
	hint := fmt.Sprintf("die Rolle %q darf: %s", actor.Role,
		strings.Join(p.Config.Roles[actor.Role].Commands, ", "))
	if _, known := p.Config.Roles[actor.Role]; !known {
		hint = fmt.Sprintf("die Rolle %q ist nicht definiert (bekannt: %s)",
			actor.Role, strings.Join(p.Config.RoleNames(), ", "))
	}
	return &engine.Error{
		Code:    engine.CodeCommandDenied,
		Message: fmt.Sprintf("%q darf %q nicht aufrufen", actor.Name, cmd.Name),
		Hint:    hint,
	}
}

func fail(stdout, stderr io.Writer, opts options, e *engine.Error) int {
	if opts.jsonOut {
		// Auch der Fehler ist Daten und geht nach stdout — ein Agent liest
		// genau einen Strom und muss nicht zwei zusammenführen.
		writeJSON(stdout, Envelope{OK: false, Error: e})
		return exitError
	}
	fmt.Fprintf(stderr, "%s: %s\n", e.Code, e.Message)
	if len(e.AllowedNext) > 0 {
		fmt.Fprintf(stderr, "  möglich: %s\n", strings.Join(e.AllowedNext, ", "))
	}
	for _, r := range e.Reasons {
		fmt.Fprintf(stderr, "  %s\n", r)
	}
	if e.Hint != "" {
		fmt.Fprintf(stderr, "  %s\n", e.Hint)
	}
	return exitError
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	// Ohne das würden <, > und & als \u003c escapt. "doing -\u003e review"
	// ist für Mensch wie Agent schlechter zu lesen, und der Envelope wird
	// nicht in HTML eingebettet.
	enc.SetEscapeHTML(false)
	// Der Envelope stammt aus unserem eigenen Code; ein Serialisierungsfehler
	// wäre ein Programmfehler und darf nicht still verschwinden.
	if err := enc.Encode(v); err != nil {
		panic(fmt.Sprintf("envelope nicht serialisierbar: %v", err))
	}
}

// globalFlags sind die Flags, die vor jedem Kommando gelten. Sie werden vorab
// entfernt, damit die Kommandoauflösung nur noch Kommandonamen und
// Kommandoargumente sieht.
var globalFlags = map[string]bool{ // name -> braucht Wert
	"--json": false, "--help": false, "-h": false, "--version": false,
	"--actor": true, "-C": true,
}

func parseGlobals(argv []string) (options, []string, error) {
	var o options
	var rest []string
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		name, inline, hasInline := strings.Cut(a, "=")
		needsValue, known := globalFlags[name]
		if !known {
			rest = append(rest, a)
			continue
		}
		value := inline
		if needsValue && !hasInline {
			if i+1 >= len(argv) {
				return o, nil, fmt.Errorf("%s erwartet einen Wert", name)
			}
			i++
			value = argv[i]
		}
		switch name {
		case "--json":
			o.jsonOut = true
		case "--help", "-h":
			o.help = true
		case "--version":
			o.version = true
		case "--actor":
			o.actor = value
		case "-C":
			o.dir = value
		}
	}
	return o, rest, nil
}

// resolve findet das Kommando und bindet die Argumente.
//
// Aufrufform: erforderliche Argumente positionell in Deklarationsreihenfolge,
// optionale als Flags. Diese Regel gilt für alle Kommandos gleichermaßen und
// steht deshalb hier, nicht in der Registry.
func resolve(tokens []string) (registry.Command, registry.Args, error) {
	if len(tokens) == 0 {
		return registry.Command{}, nil, fmt.Errorf("kein Kommando angegeben")
	}
	// Kommandonamen sind gepunktet ("task.move"), aufgerufen wird mit
	// Leerzeichen. Längste Übereinstimmung zuerst, damit "task" und
	// "task.move" nebeneinander bestehen könnten.
	var lead []string
	for _, t := range tokens {
		if strings.HasPrefix(t, "-") {
			break
		}
		lead = append(lead, t)
	}
	for n := len(lead); n > 0; n-- {
		name := strings.Join(lead[:n], ".")
		cmd, ok := registry.Lookup(name)
		if !ok {
			continue
		}
		args, err := bind(cmd, tokens[n:])
		return cmd, args, err
	}
	return registry.Command{}, nil, fmt.Errorf("unbekanntes Kommando: %s", strings.Join(lead, " "))
}

func bind(cmd registry.Command, tokens []string) (registry.Args, error) {
	args := registry.Args{}
	byName := map[string]registry.Arg{}
	for _, a := range cmd.Args {
		byName[a.Name] = a
	}
	slots := cmd.Slots()

	// Erforderliche Argumente dürfen positionell *oder* benannt kommen.
	// §5.3 schreibt `context --task 104 --role frontend-dev`, während
	// `task move 104 doing` positionell gemeint ist; beide Formen müssen
	// gelten, also füllt eine positionelle Angabe den nächsten noch
	// offenen Platz.
	filled := map[string]bool{}
	nextSlot := func() (registry.Arg, bool) {
		for _, a := range slots {
			if !filled[a.Name] {
				return a, true
			}
		}
		return registry.Arg{}, false
	}

	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if !strings.HasPrefix(t, "--") {
			slot, ok := nextSlot()
			if !ok {
				return nil, fmt.Errorf("zu viele Argumente: %q\n  %s", t, cmd.Usage())
			}
			args[slot.Name] = t
			filled[slot.Name] = true
			continue
		}
		name, inline, hasInline := strings.Cut(strings.TrimPrefix(t, "--"), "=")
		spec, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("unbekanntes Flag --%s für %s\n  %s", name, cmd.Name, cmd.Usage())
		}
		if spec.Type == registry.TypeFlag {
			if hasInline {
				return nil, fmt.Errorf("--%s ist ein Schalter und nimmt keinen Wert", name)
			}
			args[name] = "true"
			continue
		}
		value := inline
		if !hasInline {
			if i+1 >= len(tokens) {
				return nil, fmt.Errorf("--%s erwartet einen Wert", name)
			}
			i++
			value = tokens[i]
		}
		args[name] = value
		filled[name] = true
	}

	// Verlangt werden nur Pflichtargumente; optionsfähige Slots (etwa die
	// Rolle bei `run`) dürfen leer bleiben — der Effekt löst dann den
	// Default auf (etwa den assignee der Aufgabe).
	var missing []string
	for _, a := range cmd.Args {
		if a.Required && !filled[a.Name] {
			missing = append(missing, "<"+a.Name+">")
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("fehlende Argumente: %s\n  %s", strings.Join(missing, " "), cmd.Usage())
	}
	return args, nil
}

func printHelp(w io.Writer) {
	fmt.Fprintf(w, "%s %s — Board, Workflow und Kontext als Dateien im Repo\n\n", brand.Name, version.Number)
	fmt.Fprintf(w, "Aufruf:\n  %s <kommando> [argumente] [--json]\n\nKommandos:\n", brand.Name)
	for _, c := range registry.All() {
		mark := " "
		if c.AgentVisible {
			mark = "*"
		}
		fmt.Fprintf(w, "  %s %-14s %s\n", mark, strings.ReplaceAll(c.Name, ".", " "), c.Summary)
	}
	fmt.Fprintf(w, "\n  * auch für Agenten sichtbar\n")
	fmt.Fprintf(w, "\nGlobale Flags:\n")
	fmt.Fprintf(w, "  --json           Ausgabe als {ok, data, error} auf stdout\n")
	fmt.Fprintf(w, "  --actor <name>   Akteur des Aufrufs; zugleich seine Rolle (Standard: human)\n")
	fmt.Fprintf(w, "  -C <verzeichnis> Verzeichnis, in dem gearbeitet wird\n")
}

func printCommandHelp(w io.Writer, c registry.Command) {
	fmt.Fprintf(w, "%s\n\n%s\n", c.Usage(), c.Summary)
	if len(c.Args) == 0 {
		return
	}
	fmt.Fprintf(w, "\nArgumente:\n")
	for _, a := range c.Slots() {
		mark, close := "<", ">"
		if !a.Required {
			mark, close = "[<", ">]"
		}
		fmt.Fprintf(w, "  %s%s%s%s (%s) %s\n", mark, a.Name, close, strings.Repeat(" ", max(1, 12-len(a.Name))), a.Type, a.Desc)
	}
	for _, a := range c.Flags() {
		fmt.Fprintf(w, "  --%s%s (%s) %s\n", a.Name, strings.Repeat(" ", max(1, 12-len(a.Name))), a.Type, a.Desc)
	}
}
