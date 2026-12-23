package ui

import (
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeADRPageFixture(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "docs", "adr")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"0001-runtime.md": `# ADR 0001 — Laufzeit

- Status: akzeptiert
- Datum: 2026-08-24

## Kontext

Die Laufzeit ist Go. <script>alert(1)</script>
`,
		"0002-config.md": `# ADR 0002 — Config

- Status: akzeptiert
- Datum: 2026-08-25
- Folgt aus: [ADR 0001](0001-runtime.md)

## Entscheidung

Die Config folgt ADR 0001.
`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestADRSeiteListetZeitverlaufUndVerlinktDetail(t *testing.T) {
	s, root := server(t)
	writeADRPageFixture(t, root)

	list := seite(t, s, "/adr/")
	for _, want := range []string{"Architekturentscheidungen", "Zeitverlauf", "ADR 0001", "ADR 0002", `href="/adr/0001"`, `href="/adr/0002"`} {
		if !strings.Contains(list, want) {
			t.Errorf("ADR-Liste kennt %q nicht:\n%s", want, list)
		}
	}

	detail := seite(t, s, "/adr/0002")
	for _, want := range []string{"ADR 0002", "Folgt aus", `href="/adr/0001"`, "Diese ADR verweist auf", "Änderungsverlauf", "Keine Git-Historie"} {
		if !strings.Contains(detail, want) {
			t.Errorf("ADR-Detail kennt %q nicht:\n%s", want, detail)
		}
	}
	if !strings.Contains(seite(t, s, "/adr/0001"), "Verweist von") {
		t.Error("eingehende Verweise fehlen auf dem Ziel")
	}
	alias := seite(t, s, "/adr/0002-config.md")
	if !strings.Contains(alias, `class="adr-eintrag on"`) {
		t.Error("Dateiname löst die ADR auf, markiert aber den Listeneintrag nicht")
	}
}

func TestADRSeiteMaskiertRohesHTML(t *testing.T) {
	s, root := server(t)
	writeADRPageFixture(t, root)
	html := seite(t, s, "/adr/0001")
	if strings.Contains(html, "<script>alert(1)</script>") || !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("ADR-HTML ist nicht maskiert:\n%s", html)
	}
}

func TestADRSeiteUnbekannteKennungMeldetFehler(t *testing.T) {
	s, root := server(t)
	writeADRPageFixture(t, root)
	html := seite(t, s, "/adr/9999")
	if !strings.Contains(html, "keine ADR") {
		t.Fatalf("Fehlermeldung fehlt:\n%s", html)
	}
}

func TestADRNavigationIstImGemeinsamenGeruest(t *testing.T) {
	s, _ := server(t)
	for _, path := range []string{"/board", "/adr/"} {
		html := seite(t, s, path)
		if !strings.Contains(html, `href="/adr/"`) || !strings.Contains(html, `aria-label="ADR"`) {
			t.Errorf("%s: ADR-Navigation fehlt", path)
		}
	}
}

func TestADRDetailZeigtTatsaechlicheGitHistorie(t *testing.T) {
	s, root := server(t)
	writeADRPageFixture(t, root)
	adrGit(t, root, "init")
	adrGit(t, root, "config", "user.email", "adr-ui@example.test")
	adrGit(t, root, "config", "user.name", "ADR UI Test")
	adrGit(t, root, "add", "docs/adr/0001-runtime.md")
	adrGit(t, root, "commit", "-m", "ADR anlegen")
	path := filepath.Join(root, "docs", "adr", "0001-runtime.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(string(raw)+"\nEine spätere Präzisierung.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	adrGit(t, root, "add", "docs/adr/0001-runtime.md")
	adrGit(t, root, "commit", "-m", "ADR präzisieren")

	html := seite(t, s, "/adr/0001")
	for _, want := range []string{"Änderungsverlauf", "ADR anlegen", "ADR präzisieren"} {
		if !strings.Contains(html, want) {
			t.Errorf("Git-Historie in UI kennt %q nicht", want)
		}
	}
}

func TestADRSchreibvorgängeÜberHTTP(t *testing.T) {
	s, root := server(t)
	writeADRPageFixture(t, root)

	list := seite(t, s, "/adr/")
	if !strings.Contains(list, "createADR(event)") || !strings.Contains(list, "/api/adr/create") {
		t.Error("das Anlegeformular fehlt in der Übersicht")
	}
	detail := seite(t, s, "/adr/0002")
	for _, want := range []string{"editADR(event)", "replaceADR(event)", "/api/adr/edit", "/api/adr/replace"} {
		if !strings.Contains(detail, want) {
			t.Errorf("Detailformular kennt %q nicht", want)
		}
	}

	code, env := post(t, s, Route("adr.create"), map[string]any{
		"title": "Neue ADR", "body": "## Kontext\n\nNeu.", "follows": "0001",
	})
	if code != 200 || env.Error != nil {
		t.Fatalf("adr.create: %d %+v", code, env.Error)
	}
	createdPath := filepath.Join(root, "docs", "adr", "0003-neue-adr.md")
	if _, err := os.Stat(createdPath); err != nil {
		t.Fatalf("neue ADR-Datei fehlt: %v", err)
	}

	code, env = post(t, s, Route("adr.edit"), map[string]any{
		"adr": "0003", "title": "Bearbeitet", "append": "Eine Ergänzung.",
	})
	if code != 200 || env.Error != nil {
		t.Fatalf("adr.edit: %d %+v", code, env.Error)
	}
	raw, err := os.ReadFile(createdPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "# ADR 0003 — Bearbeitet") || !strings.Contains(string(raw), "## Nachtrag") || !strings.Contains(string(raw), "Eine Ergänzung.") {
		t.Fatalf("Änderung oder Nachtrag fehlt:\n%s", raw)
	}

	code, env = post(t, s, Route("adr.replace"), map[string]any{
		"adr": "0003", "title": "Ersatz", "body": "## Entscheidung\n\nErsatz.",
	})
	if code != 200 || env.Error != nil {
		t.Fatalf("adr.replace: %d %+v", code, env.Error)
	}
	oldRaw, err := os.ReadFile(createdPath)
	if err != nil {
		t.Fatal(err)
	}
	newRaw, err := os.ReadFile(filepath.Join(root, "docs", "adr", "0004-ersatz.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(oldRaw), "- Status: ersetzt") || !strings.Contains(string(oldRaw), "- Ersetzt durch: [ADR 0004](0004-ersatz.md)") {
		t.Fatalf("bisherige ADR nicht korrekt markiert:\n%s", oldRaw)
	}
	if !strings.Contains(string(newRaw), "- Ersetzt: [ADR 0003](0003-neue-adr.md)") {
		t.Fatalf("Ersatz nicht verknüpft:\n%s", newRaw)
	}
	oldPage := seite(t, s, "/adr/0003")
	if !strings.Contains(oldPage, "Ersetzt durch") || strings.Contains(oldPage, "<summary>ADR ersetzen</summary>") {
		t.Error("nach der Ersetzung ist der Ersatz-Dialog noch angeboten")
	}

	code, env = post(t, s, Route("adr.create"), map[string]any{"id": "0001", "title": "Duplikat"})
	if code == 200 || env.Error == nil || env.Error.Code != "ADR_EXISTS" {
		t.Fatalf("Duplikat nicht abgelehnt: %d %+v", code, env.Error)
	}
}

func TestADRFilterNachStatusThemaVolltextUndDatum(t *testing.T) {
	s, root := server(t)
	writeADRPageFixture(t, root)
	extra := `# ADR 0003 — Vorschlag

- Status: vorgeschlagen
- Datum: 2026-09-01
- Betrifft: Config und Berechtigungen

## Entscheidung

Spezifischer Volltext.
`
	if err := os.WriteFile(filepath.Join(root, "docs", "adr", "0003-vorschlag.md"), []byte(extra), 0o644); err != nil {
		t.Fatal(err)
	}

	unfiltered := seite(t, s, "/adr/")
	for _, want := range []string{`name="q"`, `name="status"`, `name="topic"`, `name="from"`, `name="to"`, `method="get"`} {
		if !strings.Contains(unfiltered, want) {
			t.Errorf("Filterformular kennt %q nicht", want)
		}
	}
	tests := []struct {
		query string
		want  string
	}{
		{query: "?status=vorgeschlagen", want: "0003"},
		{query: "?q=spezifischer", want: "0003"},
		{query: "?q=laufzeit+go", want: "0001"},
		{query: "?topic=Berechtigungen", want: "0003"},
		{query: "?from=2026-08-24&to=2026-08-24", want: "0001"},
		{query: "?from=2026-09-01", want: "0003"},
	}
	for _, tc := range tests {
		html := seite(t, s, "/adr/"+tc.query)
		if !strings.Contains(html, `href="/adr/`+tc.want+`"`) {
			t.Errorf("%s: erwartete ADR %s fehlt", tc.query, tc.want)
		}
		for _, id := range []string{"0001", "0002", "0003"} {
			if id != tc.want && strings.Contains(html, `href="/adr/`+id+`"`) {
				t.Errorf("%s: ADR %s ist trotz Filter noch verlinkt", tc.query, id)
			}
		}
	}
	if html := seite(t, s, "/adr/?q=nicht-vorhanden"); !strings.Contains(html, "Keine ADRs passen zum Filter") || !strings.Contains(html, "Filter zurücksetzen") {
		t.Error("leerer Filterzustand oder Reset-Link fehlt")
	}
	if html := seite(t, s, "/adr/?from=24.08.2026"); !strings.Contains(html, "Datum von") {
		t.Error("ungültiger Datumsfilter wird nicht gemeldet")
	}
}

func TestADRBeziehungsgraphZeigtRichtungenUndFehlendeZiele(t *testing.T) {
	s, root := server(t)
	writeADRPageFixture(t, root)

	outgoing := seite(t, s, "/adr/0002")
	for _, want := range []string{"<svg class=\"adr-graph\"", "Beziehungsgraph", `class="adr-graph-edge outgoing"`, `class="adr-graph-node central"`, `href="/adr/0001"`} {
		if !strings.Contains(outgoing, want) {
			t.Errorf("ausgehender Graph kennt %q nicht", want)
		}
	}
	incoming := seite(t, s, "/adr/0001")
	if !strings.Contains(incoming, `class="adr-graph-edge incoming"`) || !strings.Contains(incoming, "ADR 0002") {
		t.Error("eingehender Graph oder Quelle fehlt")
	}

	missing := `# ADR 0003 — Fehlender Verweis

- Status: vorgeschlagen
- Datum: 2026-09-01
- Folgt aus: [ADR 9999](9999-fehlt.md)

## Kontext

Ein Verweis auf eine nicht vorhandene ADR.
`
	if err := os.WriteFile(filepath.Join(root, "docs", "adr", "0003-fehlender-verweis.md"), []byte(missing), 0o644); err != nil {
		t.Fatal(err)
	}
	html := seite(t, s, "/adr/0003")
	if !strings.Contains(html, `class="adr-graph-node missing"`) || !strings.Contains(html, "ADR nicht vorhanden") {
		t.Error("fehlendes Graphziel wird nicht als solches dargestellt")
	}
}

func adrGit(t *testing.T, root string, args ...string) {
	t.Helper()
	all := append([]string{"-C", root}, args...)
	cmd := osexec.Command("git", all...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}
