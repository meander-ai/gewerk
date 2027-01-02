// Package ui ist das lokale Board — ein Client der Command-Registry.
//
// HANDOVER.md §2, Invariante 3: "Nur die CLI schreibt Zustand. UI und MCP sind
// Clients derselben Command-Registry, niemals eigene Schreibpfade."
//
// Und §5.1 sagt, warum das eine Eigenschaft und kein Versprechen ist:
//
//	Kommandos werden einmal als Daten definiert; daraus generiert werden:
//	CLI-Parser, MCP-Tool-Schema, HTTP-Routen der UI, Referenzdoku. Parität
//	zwischen UI und CLI ist damit eine Eigenschaft, kein Versprechen.
//
// In diesem Paket steht deshalb kein einziger Kommandoname. Jede Route
// entsteht aus registry.All(); ein neues Kommando ist ohne Zutun erreichbar,
// und ein Test verlangt genau das.
package ui

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/registry"
)

// Envelope ist dieselbe Antwortform wie in der CLI (§5.2).
type Envelope struct {
	OK    bool          `json:"ok"`
	Data  any           `json:"data,omitempty"`
	Error *engine.Error `json:"error,omitempty"`
}

// Server ist das lokale Board.
type Server struct {
	Root string
	Now  func() time.Time
	// Poll ist der Abstand, in dem der Live-Strom das Log abfragt; 0 heißt 1 s.
	Poll time.Duration
	// UebersichtURL ist optional die Adresse einer Projektübersicht. Ist sie
	// gesetzt, verlinkt die Navigationsleiste zusätzlich auf sie (ADR 0036:
	// Projektwechsel aus dem Board). Die Desktop-Hülle setzt "/projekte";
	// unter `gewerk ui` im Repo bleibt das Feld leer und damit alles wie
	// bisher, weil es dort genau ein Projekt gibt.
	UebersichtURL string
}

// Route ist der Pfad, unter dem ein Kommando erreichbar ist.
//
// Aus dem Namen abgeleitet, nicht von Hand vergeben: `task.move` wird zu
// `/api/task/move`. Damit ist die Route eine Funktion des Registryeintrags.
func Route(name string) string {
	return "/api/" + strings.ReplaceAll(name, ".", "/")
}

// Handler baut die Routen aus der Registry.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Die Registry selbst als Daten — §5.1 nennt die Referenzdoku als
	// weiteren Erzeugnis derselben Quelle.
	mux.HandleFunc("/api/commands", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, Envelope{OK: true, Data: describe()})
	})

	for _, cmd := range registry.All() {
		mux.HandleFunc(Route(cmd.Name), s.dispatch(cmd))
	}

	mux.HandleFunc("/einstellungen", s.einstellungen)
	mux.HandleFunc("/einstellungen/", s.einstellungen)
	mux.HandleFunc("/aufgabe", s.aufgaben)
	mux.HandleFunc("/aufgabe/", s.aufgaben)
	mux.HandleFunc("/lauf/", s.laeufe)
	mux.HandleFunc("/events", s.live)
	mux.HandleFunc("/teil/probleme", s.problemeTeil)
	mux.HandleFunc("/probleme", s.problemeVoll)
	mux.Handle("/static/", staticHandler())
	mux.HandleFunc("/sprint", s.sprints)
	mux.HandleFunc("/sprint/", s.sprints)
	mux.HandleFunc("/adr", s.adrs)
	mux.HandleFunc("/adr/", s.adrs)
	mux.HandleFunc("/board", s.board)
	mux.HandleFunc("/", s.startseite)
	return mux
}

// dispatch führt ein Kommando aus. Hier steht der einzige Schreibpfad der UI
// — und er geht durch dieselbe Effect-Funktion wie die CLI.
func (s *Server) dispatch(cmd registry.Command) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "METHOD", "nur POST", cmd.Usage())
			return
		}
		if cmd.NeedsStdin {
			writeErr(w, http.StatusBadRequest, "NEEDS_STDIN",
				fmt.Sprintf("%q liest einen Datenstrom und ist über HTTP nicht aufrufbar", cmd.Name),
				"über die CLI aufrufen")
			return
		}
		if cmd.CLIOnly {
			writeErr(w, http.StatusBadRequest, "CLI_ONLY",
				fmt.Sprintf("%q ist nur über die CLI aufrufbar", cmd.Name),
				"über die CLI aufrufen")
			return
		}

		args := registry.Args{}
		if r.Body != nil {
			raw := map[string]any{}
			if err := json.NewDecoder(r.Body).Decode(&raw); err != nil && err.Error() != "EOF" {
				writeErr(w, http.StatusBadRequest, "BAD_BODY", "Rumpf ist kein JSON-Objekt", cmd.Usage())
				return
			}
			for k, v := range raw {
				args[k] = fmt.Sprintf("%v", v)
			}
		}
		if missing := missingArgs(cmd, args); len(missing) > 0 {
			writeErr(w, http.StatusBadRequest, "MISSING_ARGS",
				"fehlende Argumente: "+strings.Join(missing, ", "), cmd.Usage())
			return
		}

		ctx, err := s.context(cmd)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, Envelope{Error: engine.AsError(err)})
			return
		}
		data, err := cmd.Effect(ctx, args)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, Envelope{Error: engine.AsError(err)})
			return
		}
		writeJSON(w, http.StatusOK, Envelope{OK: true, Data: data})
	}
}

func (s *Server) context(cmd registry.Command) (*registry.Ctx, error) {
	// Am Board sitzt ein Mensch. §4.1s requireHuman gilt hier also, und die
	// Kommandobeschränkung der Rollen (§4.6) greift nicht — sie beschränkt
	// die Werkzeugoberfläche von Agenten, nicht die von Personen.
	c := &registry.Ctx{Root: s.Root, Actor: engine.Human(), Now: s.Now}
	if !cmd.NeedsProject {
		return c, nil
	}
	root, err := engine.FindRoot(s.Root)
	if err != nil {
		return nil, err
	}
	p, err := engine.Open(root, s.Now)
	if err != nil {
		return nil, err
	}
	c.Root, c.Project = root, p
	return c, nil
}

func missingArgs(cmd registry.Command, args registry.Args) []string {
	var out []string
	for _, a := range cmd.Positional() {
		if strings.TrimSpace(args[a.Name]) == "" {
			out = append(out, a.Name)
		}
	}
	return out
}

// CommandDesc beschreibt ein Kommando für Clients.
type CommandDesc struct {
	Name    string         `json:"name"`
	Route   string         `json:"route"`
	Summary string         `json:"summary"`
	Args    []registry.Arg `json:"args,omitempty"`
	Stdin   bool           `json:"needs_stdin,omitempty"`
}

func describe() []CommandDesc {
	cmds := registry.All()
	out := make([]CommandDesc, 0, len(cmds))
	for _, c := range cmds {
		out = append(out, CommandDesc{
			Name: c.Name, Route: Route(c.Name), Summary: c.Summary,
			Args: c.Args, Stdin: c.NeedsStdin,
		})
	}
	return out
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, code int, errCode, msg, hint string) {
	writeJSON(w, code, Envelope{Error: &engine.Error{Code: errCode, Message: msg, Hint: hint}})
}

// Listen bindet ausschließlich auf die Rückschleife.
//
// §8 nennt es ein "lokales Board-UI". Es gibt keine Anmeldung, und jeder
// Aufruf schreibt Zustand — an ein Netz gehört das nicht.
func Listen(addr string) (net.Listener, error) {
	if addr == "" {
		addr = "127.0.0.1:7777"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("adresse %q: %w", addr, err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("%s bindet nur auf die Rückschleife; %q ist keine", brand.Name, host)
	}
	return net.Listen("tcp", addr)
}
