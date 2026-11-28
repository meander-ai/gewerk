// Package proc startet externe Prozesse nach einem einheitlichen Muster.
//
// HANDOVER.md §4.3 legt dieses Muster für Gates fest: JSON auf stdin, Urteil
// auf stdout, und ein Exitcode, der zwischen "hat entschieden" und "ist selbst
// kaputt" unterscheidet. §7 verlangt dasselbe für Runner ("Runner-Adapter
// halten: Claude Code und andere müssen später ohne Kernumbau anschließbar
// sein").
//
// Beide über denselben Code laufen zu lassen ist kein Aufräumen, sondern eine
// Notwendigkeit: zwei fast gleiche Prozessstarter driften auseinander, und der
// abdriftende ist der mit der Zeitbegrenzung.
package proc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Call beschreibt einen Prozessaufruf.
type Call struct {
	// Name taucht in Fehlermeldungen auf.
	Name string
	// Command ist eine Shell-Zeile.
	Command string
	// Dir ist das Arbeitsverzeichnis, üblicherweise die Projektwurzel.
	Dir string
	// Stdin wird als JSON übergeben. Ein Prozess, der es nicht braucht,
	// ignoriert es folgenlos.
	Stdin any
	// Env ergänzt die Umgebung, damit ein Shell-Skript den Bezug ohne
	// JSON-Parsing greifen kann.
	Env     map[string]string
	Timeout time.Duration
}

// Outcome ist das Ergebnis eines Aufrufs.
//
// Ein Exitcode ungleich null ist *kein* Fehler dieses Pakets — was er
// bedeutet, entscheidet der Aufrufer. Für ein `cmd`-Gate ist er ein Urteil,
// für einen Runner ein Defekt.
type Outcome struct {
	ExitCode int
	Stdout   []byte
	Stderr   []byte
}

// OK sagt, ob der Prozess mit null geendet hat.
func (o Outcome) OK() bool { return o.ExitCode == 0 }

// Tail liefert die letzten n nicht-leeren Zeilen aus beiden Strömen — die
// Fehlermeldung, ohne die ganze Ausgabe ins Event-Log zu schreiben.
func (o Outcome) Tail(n int) string {
	var keep []string
	for _, chunk := range [][]byte{o.Stdout, o.Stderr} {
		for _, l := range strings.Split(strings.TrimRight(string(chunk), "\n"), "\n") {
			if strings.TrimSpace(l) != "" {
				keep = append(keep, l)
			}
		}
	}
	if len(keep) > n {
		keep = keep[len(keep)-n:]
	}
	return strings.Join(keep, "\n")
}

// Run führt den Aufruf aus.
//
// Der zurückgegebene Fehler bedeutet immer: der Prozess konnte nicht laufen
// (nicht startbar, Zeitüberschreitung). Ist er nil, hat der Prozess geantwortet
// — was die Antwort bedeutet, steht in Outcome.
func Run(c Call) (Outcome, error) {
	stdin, err := json.Marshal(c.Stdin)
	if err != nil {
		return Outcome{}, fmt.Errorf("%s: eingabe serialisieren: %w", c.Name, err)
	}

	timeout := c.Timeout
	if timeout <= 0 {
		timeout = time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", c.Command)
	cmd.Dir = c.Dir

	// Eigene Prozessgruppe, und beim Abbruch wird die *Gruppe* getötet.
	//
	// Ohne das endet nur die Shell: ein Gate oder Runner, der selbst
	// Prozesse startet, hinterlässt sie als Waisen, die weiterlaufen und die
	// Ausgabekanäle offen halten. Die Zeitbegrenzung wäre dann eine Zusage,
	// die nicht eingelöst wird — und ausgerechnet die ist
	// sicherheitsrelevant, weil sonst ein hängender Lauf das Board blockiert.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	// Falls doch jemand die Kanäle festhält: nach dieser Frist werden sie
	// zwangsweise geschlossen, statt unbegrenzt zu warten.
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = bytes.NewReader(stdin)
	// Sortiert, damit die Umgebung über Läufe hinweg gleich aussieht.
	keys := make([]string, 0, len(c.Env))
	for k := range c.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	env := os.Environ()
	for _, k := range keys {
		env = append(env, k+"="+c.Env[k])
	}

	// Verschachtelte Prozessgruppen (ADR 0024): ein Richter startet aus dem
	// Lauf eines Agenten heraus, in seiner eigenen Gruppe. Wird der äußere
	// Lauf abgebrochen, trifft der Kill nur dessen Gruppe — der Richter liefe
	// ohne Zeitgrenze weiter. Deshalb meldet jeder Start seine Gruppe bei
	// dem Start, unter dem er läuft, und der räumt am Ende ab, was übrig ist.
	parentReg := os.Getenv(EnvGroups)
	// Unter dem Verzeichnis des Äußeren angelegt, nicht daneben: wird dieser
	// Start hart beendet, läuft sein `defer` nicht — der Äußere räumt es mit
	// seinem eigenen weg.
	base := ""
	if st, err := os.Stat(parentReg); parentReg != "" && err == nil && st.IsDir() {
		base = parentReg
	}
	ownReg, regErr := os.MkdirTemp(base, "gewerk-pgroups-*")
	if regErr == nil {
		defer os.RemoveAll(ownReg)
		env = append(env, EnvGroups+"="+ownReg)
	}
	cmd.Env = env

	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb

	runErr := cmd.Start()
	if runErr == nil {
		entry := register(parentReg, cmd.Process.Pid)
		runErr = cmd.Wait()
		// Normal oder durch Zeitgrenze beendet: die eigene Gruppe ist
		// abgeräumt, der Eintrag beim Äußeren kann weg.
		if entry != "" {
			os.Remove(entry)
		}
	}
	if regErr == nil {
		reap(ownReg)
	}
	res := Outcome{Stdout: out.Bytes(), Stderr: errb.Bytes()}

	if ctx.Err() == context.DeadlineExceeded {
		return Outcome{}, fmt.Errorf("%s: nach %s abgebrochen", c.Name, timeout)
	}
	if runErr == nil {
		return res, nil
	}
	var ee *exec.ExitError
	if !errors.As(runErr, &ee) {
		// Konnte gar nicht starten (Shell fehlt, Verzeichnis weg).
		return Outcome{}, fmt.Errorf("%s: %w", c.Name, runErr)
	}
	res.ExitCode = ee.ExitCode()
	return res, nil
}

// EnvGroups nennt das Verzeichnis, in dem verschachtelte Starts ihre
// Prozessgruppe melden.
const EnvGroups = "GEWERK_PGROUPS"

// register meldet eine Prozessgruppe beim umgebenden Start. Eine Datei je
// Gruppe statt einer gemeinsamen Liste: so gibt es keinen Wettlauf beim
// Schreiben, und wer normal endet, nimmt seinen Eintrag wieder weg — eine
// alte PID, die das System längst neu vergeben hat, bleibt nicht liegen.
func register(dir string, pgid int) string {
	if dir == "" {
		return ""
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ""
	}
	path := filepath.Join(dir, strconv.Itoa(pgid))
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		return ""
	}
	return path
}

// reap beendet jede Gruppe, die noch gemeldet ist. Ihr Starter ist dann
// selbst nicht mehr da — sonst hätte er den Eintrag entfernt.
func reap(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		pgid, err := strconv.Atoi(e.Name())
		if err != nil || pgid <= 1 {
			continue
		}
		syscall.Kill(-pgid, syscall.SIGKILL)
	}
}
