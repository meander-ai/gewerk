package ui

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
)

// live ist der Weckruf der App: ein Server-Sent-Events-Strom, der nur eine
// Zahl ausliefert — die Größe des Logs. Er schreibt nichts und ruft kein
// Kommando der Registry auf (ADR 0027).
func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Der Strom braucht eine Verbindung, die Zwischenspeicher leert.", http.StatusInternalServerError)
		return
	}
	root, err := engine.FindRoot(s.Root)
	if err != nil {
		http.Error(w, "Kein Projekt gefunden: "+oneLine(err.Error()), http.StatusInternalServerError)
		return
	}
	store := event.NewStore(filepath.Join(root, brand.Dir, "events"), nil)

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, ": verbunden\n\n")
	fl.Flush()

	poll := s.Poll
	if poll <= 0 {
		poll = time.Second
	}
	tick := time.NewTicker(poll)
	defer tick.Stop()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()

	last, _ := store.Stamp()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		case <-tick.C:
			cur, err := store.Stamp()
			if err != nil {
				fmt.Fprintf(w, ": fehler %s\n\n", oneLine(err.Error()))
				fl.Flush()
				continue
			}
			if cur != last {
				last = cur
				fmt.Fprintf(w, "event: log\ndata: %d\n\n", cur)
				fl.Flush()
			}
		}
	}
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
