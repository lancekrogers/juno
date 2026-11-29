package tidy

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// recycle sends one file to the Recycle Bin and finds where Windows put it,
// so that Undo can move it straight back. The Recycle Bin keeps the file as
// "$Rxxxxxx.ext" beside an "$Ixxxxxx.ext" record of where it came from; those
// two paths are what gets written to the undo log.
func recycle(from string) (Trashed, error) {
	bin := filepath.Join(filepath.VolumeName(from)+`\`, "$Recycle.Bin")
	// On a drive with no Recycle Bin (most network and some removable
	// drives) Windows would erase the file instead. Refuse rather than do that.
	if _, err := os.Stat(bin); err != nil {
		return Trashed{}, errors.New("this drive has no Recycle Bin, so the file would be erased")
	}
	started := time.Now().Add(-2 * time.Second)
	// The path travels in the environment so that no quoting is needed.
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Add-Type -AssemblyName Microsoft.VisualBasic; "+
			"[Microsoft.VisualBasic.FileIO.FileSystem]::DeleteFile($env:JUNO_FILE, 'OnlyErrorDialogs', 'SendToRecycleBin')")
	cmd.Env = append(os.Environ(), "JUNO_FILE="+from)
	if out, err := cmd.CombinedOutput(); err != nil {
		return Trashed{}, fmt.Errorf("could not be moved to the Recycle Bin: %s", strings.TrimSpace(string(out)))
	}
	if _, err := os.Lstat(from); err == nil {
		return Trashed{}, errors.New("could not be moved to the Recycle Bin")
	}
	// Other users' bins are unreadable and are skipped by the glob.
	records, _ := filepath.Glob(filepath.Join(bin, "*", "$I*"))
	var found Trashed
	var newest time.Time
	for _, record := range records {
		st, err := os.Stat(record)
		if err != nil || st.ModTime().Before(started) || !st.ModTime().After(newest) {
			continue
		}
		data, err := os.ReadFile(record)
		if err != nil {
			continue
		}
		if origin, ok := recycleInfo(data); ok && strings.EqualFold(origin, from) {
			kept := filepath.Join(filepath.Dir(record), "$R"+filepath.Base(record)[2:])
			if _, err := os.Lstat(kept); err == nil {
				found, newest = Trashed{To: kept, Info: record}, st.ModTime()
			}
		}
	}
	if found.To == "" {
		// The file is in the Recycle Bin and can be restored by hand, but
		// Juno cannot undo this one.
		return Trashed{}, errors.New("is in the Recycle Bin, but I lost track of it there and cannot undo it")
	}
	return found, nil
}
