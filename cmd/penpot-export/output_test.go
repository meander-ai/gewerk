package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteOutputProtectsSourceAndExistingTarget(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "design.penpot")
	if err := os.WriteFile(source, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeOutput(source, source, []byte("neu"), true); err == nil {
		t.Fatal("Identisches Quell- und Zielarchiv wurde akzeptiert")
	}
	assertFileContent(t, source, "original")

	target := filepath.Join(dir, "report.json")
	if err := os.WriteFile(target, []byte("alt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeOutput(source, target, []byte("neu"), false); err == nil {
		t.Fatal("Vorhandenes Ziel wurde ohne -force akzeptiert")
	}
	assertFileContent(t, target, "alt")
	if err := writeOutput(source, target, []byte("neu"), true); err != nil {
		t.Fatal(err)
	}
	assertFileContent(t, target, "neu")
}

func TestWriteOutputRejectsLinkToSource(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "design.penpot")
	if err := os.WriteFile(source, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "alias.json")
	if err := os.Symlink(source, target); err != nil {
		t.Skip(err)
	}
	if err := writeOutput(source, target, []byte("neu"), true); err == nil {
		t.Fatal("Symlink auf das Quellarchiv wurde akzeptiert")
	}
	assertFileContent(t, source, "original")

	hardTarget := filepath.Join(dir, "hardlink.json")
	if err := os.Link(source, hardTarget); err != nil {
		t.Skip(err)
	}
	if err := writeOutput(source, hardTarget, []byte("neu"), true); err == nil {
		t.Fatal("Hardlink auf das Quellarchiv wurde akzeptiert")
	}
	assertFileContent(t, source, "original")
	assertFileContent(t, hardTarget, "original")
}

func TestWriteOutputKeepsDanglingSymlink(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "design.penpot")
	if err := os.WriteFile(source, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "dangling.json")
	if err := os.Symlink(filepath.Join(dir, "fehlt.penpot"), target); err != nil {
		t.Skip(err)
	}
	if err := writeOutput(source, target, []byte("neu"), false); err == nil {
		t.Fatal("Dangling Symlink wurde unerwartet überschrieben")
	}
	if _, err := os.Lstat(target); err != nil {
		t.Fatalf("Dangling Symlink wurde beim Fehlschlag entfernt: %v", err)
	}
	assertFileContent(t, source, "original")
}

func TestRunReadsArchiveToStdout(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "empty.penpot")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	part, err := writer.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(`{"version":1,"type":"penpot/export-files","files":[],"relations":[]}`)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-file", archive}, &stdout, &stderr); code != 0 {
		t.Fatalf("Exit %d: %s", code, stderr.String())
	}
	var report struct {
		Format           string `json:"format"`
		ContainerVersion int    `json:"containerVersion"`
		Files            []any  `json:"files"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Format != "gewerk/penpot-export-spike-v1" || report.ContainerVersion != 3 || len(report.Files) != 0 {
		t.Fatalf("Unerwarteter CLI-Report: %+v", report)
	}
}

func TestRunRequiresInput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("Exit %d statt 2", code)
	}
}

func assertFileContent(t *testing.T, name, expected string) {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != expected {
		t.Fatalf("%s: Inhalt %q statt %q", name, data, expected)
	}
}
