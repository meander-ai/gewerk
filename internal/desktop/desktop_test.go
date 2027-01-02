package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/ui"
	"github.com/meander-ai/gewerk/internal/workspace"
)

// umgebung isoliert die zentrale Ablage und die globalen Overrides je Test.
// Ohne das würde die Hülle in die echte Ablage schreiben oder ein geerbtes
// GEWERK_ROOT die Projektwahl korrumpieren — genau die Fälle, die
// NeutralisiereUmgebung zur Laufzeit abfängt.
func umgebung(t *testing.T) *App {
	t.Helper()
	home := t.TempDir()
	t.Setenv(brand.EnvHome, home)
	t.Setenv(brand.EnvRoot, "")
	t.Setenv("GEWERK_WORKSPACE", "")
	return New(home, func() time.Time {
		return time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	})
}

func anlegen(t *testing.T, name string) {
	t.Helper()
	if _, err := workspace.Create(name, "", func() time.Time {
		return time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	}); err != nil {
		t.Fatal(err)
	}
}

// api ruft ein Registry-Kommando über die Hülle auf — derselbe Weg, den
// das Fenster nimmt.
func api(t *testing.T, app *App, route string, body map[string]any, projekt string) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(string(raw)))
	if projekt != "" {
		req.AddCookie(&http.Cookie{Name: cookieProjekt, Value: projekt})
	}
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, req)
	return rec
}

func TestUebersichtListetProjekte(t *testing.T) {
	app := umgebung(t)
	anlegen(t, "demo")
	anlegen(t, "zweites")
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/projekte", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"demo", "zweites", "Board öffnen"} {
		if !strings.Contains(body, want) {
			t.Errorf("übersicht enthält %q nicht", want)
		}
	}
}

func TestUebersichtOhneProjekteErklaertDenErstenSchritt(t *testing.T) {
	app := umgebung(t)
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/projekte", nil))
	if !strings.Contains(rec.Body.String(), "project create") {
		t.Errorf("leerzustand ohne anlege-hinweis:\n%s", rec.Body.String())
	}
}

func TestOpenSetztCookieUndLeitetZumBoard(t *testing.T) {
	app := umgebung(t)
	anlegen(t, "demo")
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/open?name=demo", nil))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, erwartet 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/board" {
		t.Errorf("location = %q", loc)
	}
	gefunden := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == cookieProjekt && c.Value == "demo" {
			gefunden = true
		}
	}
	if !gefunden {
		t.Errorf("projekt-cookie fehlt: %v", rec.Result().Cookies())
	}
	// Ein unbekannter Name wird abgewiesen, statt still aufs erste Projekt
	// zu fallen: Die Wahl soll sichtbar scheitern, nicht unbemerkt eine
	// andere Aufgabe zeigen.
	rec = httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/open?name=gibt-es-nicht", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unbekanntes projekt: status = %d", rec.Code)
	}
}

func TestEinstiegOhneWahlGehtZurUebersicht(t *testing.T) {
	app := umgebung(t)
	anlegen(t, "demo")
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/projekte" {
		t.Errorf("einstieg = %d %q, erwartet 303 /projekte", rec.Code, rec.Header().Get("Location"))
	}
}

// TestDelegationTrenntDieProjekte ist der entscheidende Test der Hülle:
// Dieselbe Route, dasselbe Kommando, zwei Cookies — und jede Antwort zeigt
// das Board des eigenen Projekts. Ein Handler, der heimlich überall
// GEWERK_ROOT oder den ersten Registry-Eintrag läse, wäre hier sofort
// enttarnt.
func TestDelegationTrenntDieProjekte(t *testing.T) {
	app := umgebung(t)
	anlegen(t, "alpha")
	anlegen(t, "beta")
	for projekt, id := range map[string]string{"alpha": "101", "beta": "202"} {
		rec := api(t, app, "/api/task/create", map[string]any{
			"task": id, "title": "Aufgabe aus " + projekt,
		}, projekt)
		if rec.Code != http.StatusOK {
			t.Fatalf("task.create in %s: %d %s", projekt, rec.Code, rec.Body.String())
		}
	}
	for projekt, want := range map[string]string{
		"alpha": "Aufgabe aus alpha", "beta": "Aufgabe aus beta",
	} {
		rec := api(t, app, "/api/board/show", map[string]any{}, projekt)
		if rec.Code != http.StatusOK {
			t.Fatalf("board.show in %s: %d %s", projekt, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, want) {
			t.Errorf("board in %s enthält %q nicht:\n%s", projekt, want, body)
		}
		fremd := "Aufgabe aus beta"
		if projekt == "beta" {
			fremd = "Aufgabe aus alpha"
		}
		if strings.Contains(body, fremd) {
			t.Errorf("board in %s zeigt fremde aufgabe %q", projekt, fremd)
		}
	}
}

// TestBoardVerlinktZurUebersicht prüft den Projektwechsel aus der
// Navigation (ADR 0036): Über die Hülle getragene Boards zeigen den Link
// auf /projekte, ein direkt betriebener ui.Server ohne UebersichtURL
// zeigt ihn nicht — `gewerk ui` im Repo bleibt damit unverändert.
func TestBoardVerlinktZurUebersicht(t *testing.T) {
	app := umgebung(t)
	anlegen(t, "demo")

	req := httptest.NewRequest(http.MethodGet, "/board", nil)
	req.AddCookie(&http.Cookie{Name: cookieProjekt, Value: "demo"})
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("board über hülle: %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `href="/projekte"`) {
		t.Errorf("board über hülle ohne übersichts-link")
	}

	// Gegenprobe Repo-Modus: derselbe Board-Handler ohne das Feld.
	names, reg, err := workspace.List(app.Home)
	if err != nil || len(names) == 0 {
		t.Fatal("projekt fehlt für gegenprobe")
	}
	direkt := (&ui.Server{Root: reg.Projects[names[0]].Root, Now: app.Now}).Handler()
	rec = httptest.NewRecorder()
	direkt.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/board", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("board direkt: %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "Projektübersicht") {
		t.Errorf("repo-modus zeigt übersichts-link, obwohl kein feld gesetzt ist")
	}
}

func TestNeutralisiereUmgebungRaemtGlobaleOverridesAb(t *testing.T) {
	t.Setenv(brand.EnvRoot, "/irgend/ein/repo")
	t.Setenv("GEWERK_WORKSPACE", "/irgend/ein/code")
	NeutralisiereUmgebung()
	if got := os.Getenv(brand.EnvRoot); got != "" {
		t.Errorf("GEWERK_ROOT = %q", got)
	}
	if got := os.Getenv("GEWERK_WORKSPACE"); got != "" {
		t.Errorf("GEWERK_WORKSPACE = %q", got)
	}
}
