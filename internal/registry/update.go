package registry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/update"
	"github.com/meander-ai/gewerk/internal/version"
)

// UpdateResult ist die Antwort von `gewerk update`.
type UpdateResult struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Asset  string `json:"asset,omitempty"`
	Check  bool   `json:"check,omitempty"`
	// UpToDate: die installierte Version ist die neueste (oder neuer).
	UpToDate bool `json:"up_to_date"`
	// UpdateAvailable gilt nur bei --check: ein neueres Release liegt bereit.
	UpdateAvailable bool             `json:"update_available,omitempty"`
	Migration       *MigrationResult `json:"migration,omitempty"`
}

// MigrationResult beschreibt die Migrationsphase nach dem Update.
type MigrationResult struct {
	Root string `json:"root,omitempty"`
	// Report ist der Trockenlauf der neuen Binary: was sich ändern würde.
	Report []string `json:"report,omitempty"`
	Written bool     `json:"written,omitempty"`
	// Skipped nennt den Grund, warum nicht geschrieben wurde.
	Skipped string `json:"skipped,omitempty"`
	// Warning nennt einen fehlenden Rückweg, etwa kein Git-Baum.
	Warning string `json:"warning,omitempty"`
}

// executable liefert den Pfad der eigenen Binary. Es ist eine Variable,
// damit Tests ihn auf eine Faux-Binary im Temp-Verzeichnis zeigen lassen
// können — ein Test darf niemals die echte Test-Binary ersetzen.
var executable = os.Executable

// SetExecutable überschreibt die Pfadquelle (Tests; dasselbe Muster wie
// SetUIServer).
func SetExecutable(f func() (string, error)) { executable = f }

func init() {
	commands = append(commands, Command{
		Name:    "update",
		Summary: "aktualisiert die Binary auf das neueste Release und führt das Projekt nach",
		Args: []Arg{
			{Name: "check", Type: TypeFlag, Desc: "nur prüfen, ob ein neueres Release vorliegt; lädt nichts"},
		},
		// Wie `migrate` ohne Projekt, mit Absicht (ADR 0020): es aktualisiert
		// die global installierte Binary, nicht ein Projekt.
		NeedsProject: false,
		// Das Board (HTTP) darf niemals ein Selbst-Update auslösen.
		CLIOnly: true,
		// Wer das Werkzeug ersetzt, arbeitet nicht mehr unter ihm.
		AgentVisible: false,
		Effect:       doUpdate,
		Human:        updateHuman,
	})
}

// doUpdate ersetzt die eigene Binary durch die des neuesten Releases und
// lässt das aktuelle Projekt von der NEUEN Binary nachführen (ADR 0029).
func doUpdate(c *Ctx, a Args) (any, error) {
	// `permit` in der CLI läuft nur für Kommandos mit NeedsProject. Deshalb
	// steht die Frage hier: wer das Werkzeug ersetzt, arbeitet nicht mehr
	// unter ihm — dasselbe Argument wie bei `migrate`.
	if !c.Actor.IsHuman() {
		return nil, &engine.Error{
			Code:    engine.CodeCommandDenied,
			Message: fmt.Sprintf("%q darf %q nicht aufrufen", c.Actor.Name, "update"),
			Hint:    "ein Update ersetzt das Werkzeug, unter dem ein Lauf arbeitet — das entscheidet ein Mensch",
		}
	}
	if runtime.GOOS == "windows" {
		// Eine laufende .exe ist gesperrt; das Ersetzen würde scheitern.
		return nil, &engine.Error{
			Code:    engine.CodeUpdateFailed,
			Message: "unter Windows kann eine laufende Binary sich nicht selbst ersetzen",
			Hint:    "das neue Release von Hand installieren (install.sh bzw. das Asset des Releases)",
		}
	}
	base := os.Getenv(brand.EnvUpdateURL)
	if base == "" {
		base = brand.DefaultUpdateURL
	}
	rel, err := update.Latest(base)
	if err != nil {
		return nil, err
	}
	r := &UpdateResult{From: version.Number, To: rel.Version(), Check: a.Flag("check")}
	if update.Compare(version.Number, rel.Version()) >= 0 {
		r.UpToDate = true
		return r, nil
	}
	if r.Check {
		r.UpdateAvailable = true
		return r, nil
	}
	asset := rel.Asset(runtime.GOOS, runtime.GOARCH, rel.Version())
	if asset == nil {
		return nil, &engine.Error{
			Code:    engine.CodeUpdateFailed,
			Message: fmt.Sprintf("am Release %s liegt kein Asset für %s/%s", rel.Tag, runtime.GOOS, runtime.GOARCH),
			Hint:    "aus dem Quelltext bauen: go build -o gewerk ./cmd/gewerk",
		}
	}
	sums := rel.Checksums()
	if sums == nil {
		return nil, &engine.Error{
			Code:    engine.CodeUpdateFailed,
			Message: fmt.Sprintf("am Release %s fehlt checksums.txt", rel.Tag),
			Hint:    "das Release prüfen; ohne Prüfsummen wird nichts installiert",
		}
	}
	r.Asset = asset.Name

	tmp, err := os.MkdirTemp("", brand.Name+"-update-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	// Erst laden und prüfen, dann anfassen: In jedem Fehlerfall bis hierher
	// bleibt die installierte Binary unangetastet (R-G aus Plan 4).
	tarball := filepath.Join(tmp, asset.Name)
	if err := update.Fetch(asset.URL, tarball, update.MaxAssetBytes); err != nil {
		return nil, err
	}
	sumsPath := filepath.Join(tmp, "checksums.txt")
	if err := update.Fetch(sums.URL, sumsPath, 1<<20); err != nil {
		return nil, err
	}
	sumsBytes, err := os.ReadFile(sumsPath)
	if err != nil {
		return nil, err
	}
	if err := update.Verify(tarball, sumsBytes, asset.Name); err != nil {
		return nil, err
	}
	neu, err := update.Extract(tarball, tmp)
	if err != nil {
		return nil, err
	}
	exe, err := executable()
	if err != nil {
		return nil, &engine.Error{
			Code:    engine.CodeUpdateFailed,
			Message: fmt.Sprintf("der eigene Pfad ist nicht ermittelbar: %v", err),
			Hint:    "das Release von Hand installieren (install.sh)",
		}
	}
	// Symlinks auflösen: ersetzt wird die Datei, nicht der Link.
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if err := update.Replace(exe, neu); err != nil {
		return nil, err
	}
	// Die Migrationsphase läuft in der neuen Binary: Der alte Prozess darf
	// nicht auf eine Version migrieren, die er nicht lesen kann (ADR 0020).
	m, err := migriereNachUpdate(c, exe, rel.Version())
	if err != nil {
		return nil, err
	}
	r.Migration = m
	return r, nil
}

// migriereNachUpdate führt das aktuelle Projekt von der neuen Binary
// nach: erst der Bericht des Trockenlaufs, dann --write — aber nur auf
// sauberem Git-Baum, denn das Repo ist die Transaktion (ADR 0020).
func migriereNachUpdate(c *Ctx, exe, to string) (*MigrationResult, error) {
	root, err := engine.FindRoot(c.Root)
	if err != nil {
		// Kein Projekt: das Update selbst ist gelungen; der Hinweis genügt.
		return &MigrationResult{Skipped: fmt.Sprintf("kein %s-Projekt gefunden (von %s aufwärts gesucht)", brand.Dir, c.Root)}, nil
	}
	m := &MigrationResult{Root: root}
	trocken, err := kindStart(exe, root, "migrate", "--json")
	if err != nil {
		return nil, err
	}
	if trocken.OK {
		return m, nil // alles auf der aktuellen Schemaversion
	}
	if trocken.Error == nil {
		return nil, &engine.Error{Code: engine.CodeUpdateFailed,
			Message: "die neue Binary meldet einen Fehler ohne Angaben"}
	}
	if trocken.Error.Code != engine.CodeMigrationPending {
		return nil, migrationsFehler(trocken.Error, to)
	}
	m.Report = trocken.Error.Reasons
	dirty, repo := gitGuard(root)
	if !repo {
		m.Warning = "kein Git-Baum erkannt — der Rückweg über `git diff` entfällt"
	}
	if dirty {
		m.Skipped = fmt.Sprintf("uncommittete Änderungen unter %s/ — geschrieben wird erst auf sauberem Baum", brand.Dir)
		return m, nil
	}
	schrift, err := kindStart(exe, root, "migrate", "--write", "--json")
	if err != nil {
		return nil, err
	}
	if !schrift.OK {
		if schrift.Error != nil {
			return nil, migrationsFehler(schrift.Error, to)
		}
		return nil, &engine.Error{Code: engine.CodeUpdateFailed,
			Message: "die neue Binary meldet einen Fehler ohne Angaben"}
	}
	m.Written = true
	return m, nil
}

// migrationsFehler reicht den Fehler der neuen Binary weiter — mit Code,
// Hint und Reasons — und sagt dazu, dass die Binary bereits aktuell ist.
func migrationsFehler(kind *engine.Error, to string) *engine.Error {
	return &engine.Error{
		Code:    kind.Code,
		Message: fmt.Sprintf("die Binary ist auf %s, aber die Migration scheitert: %s", to, kind.Message),
		Hint:    kind.Hint,
		Reasons: kind.Reasons,
	}
}

// kindEnvelope ist die Antwortform der Kindprozesse. Daten braucht die
// Migrationsphase nicht — der Bericht steht in den Reasons des Fehlers.
type kindEnvelope struct {
	OK    bool          `json:"ok"`
	Error *engine.Error `json:"error"`
}

// kindStart startet die neue Binary mit den Argumenten im Projekt und liest
// ihren Envelope von stdout. Ein Exitcode ungleich null ist dabei kein
// Absturz: `migrate` ohne --write endet mit 1, wenn etwas aussteht — das
// Urteil steht im Envelope, nicht im Prozess.
func kindStart(exe, root string, args ...string) (*kindEnvelope, error) {
	cmd := exec.Command(exe, args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), brand.EnvRoot+"="+root)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if stdout.Len() == 0 {
		return nil, &engine.Error{
			Code:    engine.CodeUpdateFailed,
			Message: fmt.Sprintf("die neue Binary lässt sich nicht starten: %v", runErr),
			Hint:    "das Release prüfen; die Binary von Hand installieren (install.sh)",
			Reasons: []string{strings.TrimSpace(stderr.String())},
		}
	}
	var env kindEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		return nil, &engine.Error{
			Code:    engine.CodeUpdateFailed,
			Message: fmt.Sprintf("die neue Binary antwortet nicht im Envelope: %v", err),
			Hint:    "das Release prüfen",
			Reasons: []string{strings.TrimSpace(stderr.String())},
		}
	}
	return &env, nil
}

// gitGuard sagt, ob unter .gewerk/ uncommittete Änderungen liegen. Die
// zweite Rückgabe sagt, ob überhaupt ein Git-Baum erkannt wurde — ohne ihn
// entfällt der Rückweg über git diff, und das wird als Warning gemeldet.
func gitGuard(root string) (dirty, repo bool) {
	out, err := exec.Command("git", "-C", root, "status", "--porcelain", "--", brand.Dir).Output()
	if err != nil {
		// Kein Git, kein Repo oder ein kaputter Baum: kein Guard möglich.
		return false, false
	}
	return strings.TrimSpace(string(out)) != "", true
}

// updateHuman rendert den Bericht. Gerendert wird nur der gute Fall —
// scheitert etwas, geht die Ausgabe über den Fehlerpfad.
func updateHuman(v any) string {
	r := v.(*UpdateResult)
	var b strings.Builder
	switch {
	case r.UpToDate:
		fmt.Fprintf(&b, "%s %s ist aktuell (neuestes Release: %s).\n", brand.Name, r.From, r.To)
	case r.Check:
		fmt.Fprintf(&b, "%s %s → %s liegt bereit.\n", brand.Name, r.From, r.To)
		fmt.Fprintf(&b, "  `%s update` installiert es.\n", brand.Name)
	default:
		fmt.Fprintf(&b, "%s %s → %s installiert (%s).\n", brand.Name, r.From, r.To, r.Asset)
	}
	m := r.Migration
	if m == nil {
		return b.String()
	}
	if m.Root != "" {
		fmt.Fprintf(&b, "Projekt %s:\n", m.Root)
	}
	for _, line := range m.Report {
		fmt.Fprintf(&b, "  %s\n", line)
	}
	switch {
	case m.Written:
		b.WriteString("  nachgeführt — `git diff` zeigt genau die geänderten Zeilen.\n")
	case m.Skipped != "":
		fmt.Fprintf(&b, "  nicht geschrieben: %s\n", m.Skipped)
		if m.Root != "" {
			fmt.Fprintf(&b, "  später: `%s migrate --write` in %s\n", brand.Name, m.Root)
		} else {
			fmt.Fprintf(&b, "  in einem Projekt: `%s migrate --write`\n", brand.Name)
		}
	case m.Root != "":
		b.WriteString("  alles auf der aktuellen Schemaversion.\n")
	}
	if m.Warning != "" {
		fmt.Fprintf(&b, "  Achtung: %s\n", m.Warning)
	}
	return b.String()
}
