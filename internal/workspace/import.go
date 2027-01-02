package workspace

// Projekt-Import: Ein bestehendes Repo-Projekt wird in die zentrale Ablage
// überführt (ADR 0036). Semantik ist Verschieben mit Archiv, nicht Kopieren:
// Danach gibt es genau eine Wahrheit, und die liegt zentral.
//
// Ablauf und warum die Reihenfolge so ist:
//  1. Alles prüfen, bevor irgendetwas geschrieben wird.
//  2. Das Repo-.gewerk wird ZUERST zu .gewerk.archiv umbenannt. Das ist ein
//     atomarer Rename im selben Verzeichnis und entschärft die Doppelung
//     sofort: FindRoot findet im Repo kein Projekt mehr. Schlägt das
//     Kopieren danach fehl, ist nichts verloren — das Archiv enthält alles.
//  3. Der Bestand wandert aus dem Archiv in die zentrale Ablage, inklusive
//     Event-Log: die Historie bleibt erhalten, nicht nur die Task-Dateien.
//  4. Registry-Eintrag mit Workspace auf das Repo, das importierte Projekt
//     wird aktiv gesetzt. Das ist bei Verschieben kein Komfort, sondern
//     Sicherheitsrelevant: Sondenfalls würde ein Aufruf im Repo still auf
//     ein anderes aktives Projekt fallen.
//
// Das Archiv bleibt als Sicherung liegen und muss vom Nutzer aufgeräumt
// werden; im Git des Repos erscheint die Umbenennung als Änderung.

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// ImportResult berichtet, was der Import getan hat.
type ImportResult struct {
	Name     string `json:"name"`
	Root     string `json:"root"`
	Workspace string `json:"workspace"`
	Archiv   string `json:"archiv"`
	Aktiv    bool   `json:"aktiv"`
}

// Import überführt das Repo-Projekt unter repoPath in die zentrale Ablage.
// Der Projektname ist standardmäßig der Verzeichnisname des Repos und kann
// über name überschrieben werden (leer heißt Standard).
func Import(repoPath, name string, now func() time.Time) (*ImportResult, error) {
	if now == nil {
		now = time.Now
	}
	repo, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, err
	}
	quelle := filepath.Join(repo, ".gewerk")
	if st, err := os.Stat(filepath.Join(quelle, "config.json")); err != nil || st.IsDir() {
		return nil, fmt.Errorf("unter %s liegt kein gewerk-projekt (.gewerk/config.json fehlt)", repo)
	}
	if name == "" {
		name = filepath.Base(repo)
	}
	if err := validName(name); err != nil {
		return nil, err
	}

	home, err := Home()
	if err != nil {
		return nil, err
	}
	reg, err := Load(home)
	if err != nil {
		return nil, err
	}
	if _, exists := reg.Projects[name]; exists {
		return nil, fmt.Errorf("projekt %q existiert bereits in der registry", name)
	}
	ziel := filepath.Join(ProjectsDir(home), name)
	if _, err := os.Stat(ziel); err == nil {
		return nil, fmt.Errorf("ziel %s existiert schon — nichts überschrieben", ziel)
	}
	archiv := filepath.Join(repo, ".gewerk.archiv")
	if _, err := os.Stat(archiv); err == nil {
		return nil, fmt.Errorf("archiv %s existiert schon — bitte zuerst aufräumen", archiv)
	}

	// 2. Repo entschärfen, bevor kopiert wird (siehe Paketkommentar).
	if err := os.Rename(quelle, archiv); err != nil {
		return nil, fmt.Errorf("repo-.gewerk archivieren: %w", err)
	}
	// 3. Bestand aus dem Archiv übernehmen.
	if err := kopiereVerzeichnis(archiv, filepath.Join(ziel, ".gewerk")); err != nil {
		return nil, fmt.Errorf("bestand übernehmen (archiv %s bleibt erhalten): %w", archiv, err)
	}
	// 4. Registry und Aktivierung.
	entry := &Entry{Root: ziel, Workspace: repo, Created: now().UTC().Format(time.RFC3339)}
	reg.Projects[name] = entry
	if err := Save(home, reg); err != nil {
		return nil, err
	}
	if err := SetActive(home, reg, name); err != nil {
		return nil, err
	}
	return &ImportResult{Name: name, Root: ziel, Workspace: repo, Archiv: archiv, Aktiv: true}, nil
}

// kopiereVerzeichnis kopiert einen Baum rekursiv. Symlinks werden abgelehnt
// statt still anders behandelt: Ein Import darf nichts unbemerkt verändern.
// Dateimodi bleiben erhalten, damit Runner- und Gate-Skripte ausführbar
// bleiben.
func kopiereVerzeichnis(quelle, ziel string) error {
	return filepath.WalkDir(quelle, func(pfad string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(quelle, pfad)
		if err != nil {
			return err
		}
		zielPfad := filepath.Join(ziel, rel)
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink %s wird nicht importiert", pfad)
		}
		if d.IsDir() {
			return os.MkdirAll(zielPfad, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		quelleDatei, err := os.Open(pfad)
		if err != nil {
			return err
		}
		defer quelleDatei.Close()
		zielDatei, err := os.OpenFile(zielPfad, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode())
		if err != nil {
			return err
		}
		if _, err := io.Copy(zielDatei, quelleDatei); err != nil {
			zielDatei.Close()
			return err
		}
		return zielDatei.Close()
	})
}
