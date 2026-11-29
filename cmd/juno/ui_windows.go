package main

import (
	"os"

	"github.com/muesli/termenv"
)

// Older Windows consoles print colour codes as text unless this is switched on.
func init() {
	termenv.EnableVirtualTerminalProcessing(termenv.NewOutput(os.Stdout))
	termenv.EnableVirtualTerminalProcessing(termenv.NewOutput(os.Stderr))
}
