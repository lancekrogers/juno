package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/lancekrogers/juno/internal/omni"
	"github.com/lancekrogers/juno/internal/web"
)

// findTools adds the usual install places to the search path. A program
// started from a file manager gets a short search path, without the folders
// a terminal adds (Homebrew, Scoop, a user's own bin), so ffmpeg and pdftoppm
// would not be found there.
func findTools() {
	home, _ := os.UserHomeDir()
	var extra []string
	switch runtime.GOOS {
	case "darwin":
		extra = []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}
	case "windows":
		local := os.Getenv("LOCALAPPDATA")
		extra = []string{filepath.Join(home, "scoop", "shims"), filepath.Join(local, "Microsoft", "WinGet", "Links"),
			filepath.Join(local, "Programs", "Ollama"), `C:\ProgramData\chocolatey\bin`}
	default:
		extra = []string{"/usr/local/bin", filepath.Join(home, ".local", "bin"), "/home/linuxbrew/.linuxbrew/bin"}
	}
	path := os.Getenv("PATH")
	have := map[string]bool{}
	for _, p := range filepath.SplitList(path) {
		have[p] = true
	}
	for _, p := range extra {
		if st, err := os.Stat(p); err == nil && st.IsDir() && !have[p] {
			path += string(os.PathListSeparator) + p
		}
	}
	os.Setenv("PATH", path)
}

// missingTools names the helper programs that cannot be found.
func missingTools() error {
	var missing []string
	for _, tool := range []string{"ffmpeg", "pdftoppm"} {
		if _, err := exec.LookPath(tool); err != nil {
			missing = append(missing, tool)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("%s not found. Juno needs ffmpeg and poppler (pdftoppm) installed to read recordings and PDFs", strings.Join(missing, " and "))
}

// logFile is where a run without a terminal writes what happened.
func logFile() (*os.File, string) {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "juno")
	os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "open.log")
	f, _ := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	return f, path
}

// browse opens an address in the default browser.
func browse(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

// open shows the folder's plan in a browser page and stays until the page is
// closed. With quiet set it only prints the address, for tests.
func open(ctx context.Context, dir string, client *omni.Client, quiet bool) error {
	out, path := logFile()
	logger := log.New(os.Stderr, "", log.LstdFlags)
	if out != nil {
		defer out.Close()
		logger = log.New(out, "", log.LstdFlags)
	}
	logger.Printf("open %q", dir)
	if url, ok := web.Running(dir); ok {
		logger.Printf("already open at %s", strings.SplitN(url, "?", 2)[0])
		if quiet {
			fmt.Println(url)
			return nil
		}
		return browse(url)
	}
	server, err := web.New(dir, client, func(ctx context.Context) error {
		if err := missingTools(); err != nil {
			return err
		}
		return client.Ready(ctx)
	})
	if err != nil {
		return err
	}
	server.Logf = logger.Printf
	err = server.Serve(ctx, func(url string) {
		logger.Printf("serving %s", strings.SplitN(url, "?", 2)[0])
		if quiet {
			fmt.Println(url)
			return
		}
		fmt.Println("Juno is open in your browser. Log: " + path)
		if err := browse(url); err != nil {
			logger.Printf("could not open the browser: %v", err)
			fmt.Println("Could not open the browser. Open this address yourself:\n" + url)
		}
	})
	logger.Printf("stopped: %v", err)
	return err
}
