package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func writeOutput(source, target string, data []byte, force bool) error {
	sourceAbs, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if sourceAbs == targetAbs {
		return fmt.Errorf("Quellarchiv und JSON-Ziel dürfen nicht identisch sein")
	}
	if sourceInfo, err := os.Stat(sourceAbs); err == nil {
		if targetInfo, statErr := os.Stat(targetAbs); statErr == nil && os.SameFile(sourceInfo, targetInfo) {
			return fmt.Errorf("Quellarchiv und JSON-Ziel bezeichnen dieselbe Datei")
		}
	}
	if !force {
		if _, err := os.Stat(targetAbs); err == nil {
			return fmt.Errorf("JSON-Ziel %s existiert bereits (mit -force ausdrücklich ersetzen)", target)
		} else if !os.IsNotExist(err) {
			return err
		}
		return writeNewFile(targetAbs, data)
	}
	return writeAtomic(targetAbs, data)
}

func writeNewFile(name string, data []byte) error {
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(name)
		}
	}()
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}

func writeAtomic(name string, data []byte) error {
	dir := filepath.Dir(name)
	file, err := os.CreateTemp(dir, ".penpot-export-*.json")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer func() { _ = os.Remove(temporary) }()
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temporary, 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, name)
}
