// Command buildutil runs juno's build, test and clean recipes through the
// shared Obedience Corp build dashboard. The justfile calls it with
// `go run ./internal/buildutil <build|test|lint|coverage|clean>`.
package main

import (
	"os"
	"runtime"

	buildutil "github.com/Obedience-Corp/build-util"
)

func main() {
	buildutil.Run(os.Args[1:], projectConfig(runtime.GOOS))
}

func projectConfig(goos string) buildutil.BuildConfig {
	return buildutil.BuildConfig{
		BinaryName:  binaryName(goos),
		MainPath:    "./cmd/juno",
		SectionName: "Juno",
		// Only what juno's own recipes write. The tool's default list also
		// removes *.exe, *.old, *.bak and *.tmp from the project root.
		CleanPatterns: []string{"bin/", "coverage/", "coverage.out"},
		// juno has no container tests, so clean must not call docker.
		SkipDockerCleanup: true,
	}
}

// binaryName is the file written under bin/. The tool uses the name as given,
// so Windows needs the extension spelled out.
func binaryName(goos string) string {
	if goos == "windows" {
		return "juno.exe"
	}
	return "juno"
}
