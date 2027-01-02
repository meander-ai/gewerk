// Command penpot-export liest Tokens und Library-Komponenten aus .penpot v3.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/meander-ai/gewerk/internal/penpot"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("penpot-export", flag.ContinueOnError)
	flags.SetOutput(stderr)
	input := flags.String("file", "", ".penpot-v3-Quellarchiv (Pflicht)")
	output := flags.String("out", "", "JSON-Zieldatei; Standard ist stdout")
	force := flags.Bool("force", false, "vorhandene JSON-Zieldatei ersetzen (niemals das Quellarchiv)")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Aufruf: penpot-export -file design.penpot [-out report.json] [-force]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *input == "" || flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	report, err := penpot.ExportFile(*input)
	if err != nil {
		fmt.Fprintln(stderr, "penpot-export:", err)
		return 1
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, "penpot-export: JSONkodierung:", err)
		return 1
	}
	data = append(data, '\n')
	if *output == "" {
		if _, err := stdout.Write(data); err != nil {
			fmt.Fprintln(stderr, "penpot-export: stdout:", err)
			return 1
		}
		return 0
	}
	if err := writeOutput(*input, *output, data, *force); err != nil {
		fmt.Fprintln(stderr, "penpot-export:", err)
		return 1
	}
	fmt.Fprintln(stdout, "Export geschrieben:", *output)
	return 0
}
