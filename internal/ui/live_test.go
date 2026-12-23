package ui

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/scaffold"
)

func liveServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	root := t.TempDir()
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv(brand.EnvRoot, root)
	s := httptest.NewServer((&Server{Root: root, Poll: 20 * time.Millisecond}).Handler())
	t.Cleanup(s.Close)
	return s, root
}

// lines liefert die Zeilen des Stroms über einen Kanal.
func lines(t *testing.T, url string) (<-chan string, context.CancelFunc) {
	t.Helper()
	return linesAt(t, url, "/events", nil)
}

func linesAt(t *testing.T, url, path string, hdr map[string]string) (<-chan string, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url+path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type %q", ct)
	}
	out := make(chan string, 64)
	go func() {
		defer resp.Body.Close()
		defer close(out)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			out <- sc.Text()
		}
	}()
	return out, cancel
}

func TestLiveMeldetNeueEreignisse(t *testing.T) {
	s, root := liveServer(t)
	ch, _ := lines(t, s.URL)
	select {
	case l := <-ch:
		if l != ": verbunden" {
			t.Fatalf("erste Zeile %q", l)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("keine Begrüßung")
	}
	p, err := engine.Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Events.Append("x", nil, nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case l, ok := <-ch:
			if !ok {
				t.Fatal("Strom zu Ende")
			}
			if l == "event: log" {
				return
			}
		case <-deadline:
			t.Fatal("kein event: log")
		}
	}
}

func TestLiveSchweigtOhneAenderung(t *testing.T) {
	s, _ := liveServer(t)
	ch, _ := lines(t, s.URL)
	deadline := time.After(200 * time.Millisecond)
	for {
		select {
		case l := <-ch:
			if strings.HasPrefix(l, "event:") {
				t.Fatalf("unerwartet: %q", l)
			}
		case <-deadline:
			return
		}
	}
}

type flushRecorder struct{ *httptest.ResponseRecorder }

func (flushRecorder) Flush() {}

func TestLiveEndetMitDemClient(t *testing.T) {
	_, root := liveServer(t)
	h := (&Server{Root: root, Poll: 20 * time.Millisecond}).Handler()
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/events", nil).WithContext(ctx)
	done := make(chan struct{})
	rec := httptest.NewRecorder()
	go func() {
		h.ServeHTTP(flushRecorder{rec}, req)
		close(done)
	}()
	time.Sleep(60 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Handler kehrt nicht zurück")
	}
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ": verbunden") {
		t.Fatalf("keine Begrüßung: %d %q", rec.Code, rec.Body.String())
	}
}

// waitLog wartet auf "event: log" und gibt die folgende id-Zeile zurück.
func waitLog(t *testing.T, ch <-chan string) string {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case l, ok := <-ch:
			if !ok {
				t.Fatal("Strom zu Ende")
			}
			if l == "event: log" {
				select {
				case id := <-ch:
					return id
				case <-deadline:
					t.Fatal("keine id")
				}
			}
		case <-deadline:
			t.Fatal("kein event: log")
		}
	}
}

func schreibe(t *testing.T, root string) {
	t.Helper()
	p, err := engine.Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Events.Append("x", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestLiveMeldetSchreibenSeitDerSeite(t *testing.T) {
	s, root := liveServer(t)
	schreibe(t, root)
	ch, _ := linesAt(t, s.URL, "/events?seit=0", nil)
	id := waitLog(t, ch)
	if !strings.HasPrefix(id, "id: ") || id == "id: 0" {
		t.Fatalf("id-Zeile %q", id)
	}
}

func TestLiveLastEventIDGewinntVorSeit(t *testing.T) {
	s, root := liveServer(t)
	schreibe(t, root)
	p, _ := engine.Open(root, nil)
	cur, _ := p.Events.Stamp()
	// Last-Event-ID ist aktuell, ?seit veraltet: nichts zu melden.
	ch, _ := linesAt(t, s.URL, "/events?seit=0", map[string]string{"Last-Event-ID": strconv.FormatInt(cur, 10)})
	deadline := time.After(200 * time.Millisecond)
	for {
		select {
		case l := <-ch:
			if strings.HasPrefix(l, "event:") {
				t.Fatalf("unerwartet: %q", l)
			}
		case <-deadline:
			return
		}
	}
}

func TestLiveSeitenmarkeStehtImMarkup(t *testing.T) {
	s, root := liveServer(t)
	schreibe(t, root)
	resp, err := http.Get(s.URL + "/board")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if !regexp.MustCompile(`sse-connect="/events\?seit=[1-9][0-9]*"`).Match(raw) {
		t.Fatal("sse-connect ohne Stand im Markup")
	}
}
