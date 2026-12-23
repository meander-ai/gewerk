package sprint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSprintNameWirdGeprueft(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"../x", "Gross", "", "a/b", "-a", strings.Repeat("a", 65)} {
		if _, err := Path(root, name); err == nil {
			t.Errorf("Path(%q): kein Fehler", name)
		}
		if _, err := LockPath(root, name); err == nil {
			t.Errorf("LockPath(%q): kein Fehler", name)
		}
		if _, err := Load(root, name); err == nil {
			t.Errorf("Load(%q): kein Fehler", name)
		}
	}
	p, err := Path(root, "s-1")
	if err != nil || p != filepath.Join(Dir(root), "s-1.json") {
		t.Fatalf("Path = %q, %v", p, err)
	}
	for suffix, fn := range map[string]func(string, string) (string, error){".lock": LockPath, ".stop": StopPath, ".log": LogPath} {
		got, err := fn(root, "s-1")
		if err != nil || got != filepath.Join(Dir(root), "s-1"+suffix) {
			t.Errorf("%s: %q, %v", suffix, got, err)
		}
	}
}

func TestSprintSpeichernIstStabil(t *testing.T) {
	root := t.TempDir()
	r, b := 2, 12.5
	s := &Sprint{Name: "s1", Tasks: []string{"3", "1"}, Retries: &r, Budget: &b, Note: "ä"}
	if err := s.Save(root); err != nil {
		t.Fatal(err)
	}
	p, _ := Path(root, "s1")
	first, _ := os.ReadFile(p)
	got, err := Load(root, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if err := got.Save(root); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(p)
	if string(first) != string(second) {
		t.Fatalf("nicht byte-gleich:\n%s\n%s", first, second)
	}
	if !strings.HasSuffix(string(first), "\n") {
		t.Error("kein Zeilenende")
	}
	// Kein Rest der temporären Datei.
	es, _ := os.ReadDir(Dir(root))
	if len(es) != 1 {
		t.Fatalf("Verzeichnis enthält %d Einträge", len(es))
	}
}

func TestSprintLadenPrueftWerte(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(Dir(root), 0o755)
	os.WriteFile(filepath.Join(Dir(root), "s1.json"), []byte(`{"name":"s1","tasks":[],"retries":0}`), 0o644)
	if _, err := Load(root, "s1"); err == nil {
		t.Fatal("retries 0 wurde geladen")
	}
	os.WriteFile(filepath.Join(Dir(root), "s2.json"), []byte(`{"name":"anders","tasks":[]}`), 0o644)
	if _, err := Load(root, "s2"); err == nil {
		t.Fatal("abweichender Name wurde geladen")
	}
}

func TestSprintListeSortiert(t *testing.T) {
	root := t.TempDir()
	if got, err := List(root); err != nil || len(got) != 0 {
		t.Fatalf("leer: %v %v", got, err)
	}
	for _, n := range []string{"b", "a", "c"} {
		if err := (&Sprint{Name: n}).Save(root); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(Dir(root), "a.lock"), nil, 0o644)
	got, err := List(root)
	if err != nil || len(got) != 3 || got[0].Name != "a" || got[2].Name != "c" {
		t.Fatalf("%v %v", got, err)
	}
}

func TestSprintSpeichernLehntDuplikateAb(t *testing.T) {
	root := t.TempDir()
	s := &Sprint{Name: "s1", Tasks: []string{"1", "1"}}
	if err := s.Save(root); err == nil || !strings.Contains(err.Error(), "doppelt") {
		t.Fatalf("Save hat Duplikate geschrieben: %v", err)
	}
}

func TestSprintLadenLehntDuplikateAb(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(Dir(root), 0o755)
	raw := `{"name":"s1","tasks":["1","2","1"]}` + "\n"
	if err := os.WriteFile(filepath.Join(Dir(root), "s1.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root, "s1"); err == nil || !strings.Contains(err.Error(), "doppelt") {
		t.Fatalf("Duplikat nicht abgelehnt: %v", err)
	}
}

func TestSprintListeToleriertKaputteDatei(t *testing.T) {
	root := t.TempDir()
	if err := (&Sprint{Name: "gut"}).Save(root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(Dir(root), "kaputt.json"), []byte("{kein json"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := ListEntries(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name != "gut" || entries[1].Name != "kaputt" {
		t.Fatalf("Einträge: %+v", entries)
	}
	if entries[0].Err != nil || entries[0].Sprint == nil {
		t.Fatalf("guter Sprint: %+v", entries[0])
	}
	if entries[1].Err == nil || entries[1].Sprint != nil {
		t.Fatalf("kaputter Sprint ohne Fehler: %+v", entries[1])
	}
	// List selbst bleibt streng.
	if _, err := List(root); err == nil {
		t.Fatal("List hat die kaputte Datei nicht gemeldet")
	}
}
