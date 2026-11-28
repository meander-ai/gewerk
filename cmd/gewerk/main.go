// Command gewerk ist die CLI.
//
// HANDOVER.md §2, Invariante 3: "Nur die CLI schreibt Zustand. UI und MCP sind
// Clients derselben Command-Registry, niemals eigene Schreibpfade."
package main

import (
	"os"
	"time"

	"github.com/meander-ai/gewerk/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, time.Now))
}
