// Package main provides the entry point for the markata-go CLI.
package main

import (
	"fmt"
	"os"

	"github.com/WaylonWalker/markata/cmd/markata-go/cmd"
	"github.com/WaylonWalker/markata/pkg/runtimeenv"
)

func main() {
	// Builds allocate heavily; collect less often unless GOGC or GOMEMLIMIT
	// is set. See runtimeenv.ConfigureGC for the memory-limit guard.
	runtimeenv.ConfigureGC()
	if err := cmd.Execute(); err != nil {
		exitCode := cmd.ExitCodeForError(err)
		if message := cmd.FormatError(err); message != "" {
			fmt.Fprintln(os.Stderr, message)
		}
		os.Exit(exitCode)
	}
}
