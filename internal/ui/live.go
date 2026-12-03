package ui

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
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
	store, err := s.eventStore()
	if err != nil {
		http.Error(w, "Kein Projekt gefunden: "+oneLine(err.Error()), http.StatusInternalServerError)
		return
	}

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	poll := s.Poll
	if poll <= 0 {
		poll = time.Second
	}
	tick := time.NewTicker(poll)
	defer tick.Stop()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()

	// Den Ausgangsstand lesen, bevor die Begrüßung hinausgeht: Wer
	// "verbunden" liest, weiß, dass der Stand gesetzt ist.
	cur, serr := store.Stamp()
	last := cur
	if v, ok := seit(r); ok {
		last = v
	}
	fmt.Fprint(w, ": verbunden\n\n")
	if serr != nil {
		fmt.Fprintf(w, ": fehler %s\n\n", oneLine(serr.Error()))
	} else if last != cur {
		last = cur
		fmt.Fprintf(w, "event: log\nid: %d\ndata: %d\n\n", cur, cur)
	}
	fl.Flush()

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
				fmt.Fprintf(w, "event: log\nid: %d\ndata: %d\n\n", cur, cur)
				fl.Flush()
			}
		}
	}
}

// eventStore öffnet das Log des Projekts. Nur lesend benutzt.
func (s *Server) eventStore() (*event.Store, error) {
	root, err := engine.FindRoot(s.Root)
	if err != nil {
		return nil, err
	}
	return event.NewStore(filepath.Join(root, brand.Dir, "events"), nil), nil
}

// seit liest den Stand, den der Client zuletzt kannte: Last-Event-ID (der
// Browser schickt sie beim Wiederverbinden), sonst ?seit= (der Stand beim
// Rendern der Seite).
func seit(r *http.Request) (int64, bool) {
	for _, v := range []string{r.Header.Get("Last-Event-ID"), r.URL.Query().Get("seit")} {
		if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n >= 0 {
			return n, true
		}
	}
	return 0, false
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
