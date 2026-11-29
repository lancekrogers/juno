package tidy

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRecycleOnWindows sends one small file to the real Recycle Bin and
// takes it back out through Undo. It uses a folder under the home folder so
// that the file and the bin are on the same drive.
func TestRecycleOnWindows(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	dir, err := os.MkdirTemp(home, "juno-recycle-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	os.MkdirAll(filepath.Join(dir, Duplicates), 0o755)
	file := filepath.Join(dir, Duplicates, "juno test (1).txt")
	os.WriteFile(file, []byte("recycle me"), 0o644)

	result, err := TrashDuplicates(dir)
	if err != nil || result.Moved != 1 {
		t.Fatalf("TrashDuplicates = %+v, %v", result, err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("file should have left the folder, got %v", err)
	}
	done, err := readJournal(filepath.Join(dir, JournalName))
	if err != nil || len(done.Trashed) != 1 {
		t.Fatalf("journal = %+v, %v", done, err)
	}
	if got, _ := os.ReadFile(done.Trashed[0].To); string(got) != "recycle me" {
		t.Fatalf("file is not intact in the Recycle Bin at %s: %q", done.Trashed[0].To, got)
	}
	t.Logf("in the bin as %s", done.Trashed[0].To)

	result, err = Undo(dir)
	if err != nil || result.Moved != 1 || !result.FromTrash {
		t.Fatalf("Undo = %+v, %v", result, err)
	}
	if got, _ := os.ReadFile(file); string(got) != "recycle me" {
		t.Errorf("file did not come back intact: %q", got)
	}
	for _, left := range []string{done.Trashed[0].To, done.Trashed[0].Info} {
		if _, err := os.Stat(left); !os.IsNotExist(err) {
			t.Errorf("%s should be gone from the Recycle Bin", left)
		}
	}
}
