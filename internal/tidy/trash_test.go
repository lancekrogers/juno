package tidy

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// trashHome points the system Trash at a temporary place on every platform.
func trashHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
}

func TestTrashDuplicatesThenUndoTwice(t *testing.T) {
	trashHome(t)
	dir := t.TempDir()
	write(t, dir, map[string]string{"invoice.pdf": "same", "invoice (1).pdf": "same", "notes.txt": "hello"})
	before := tree(t, dir)
	plan, err := Build(t.Context(), dir, &fakeModel{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(dir, plan); err != nil {
		t.Fatal(err)
	}
	tidied := tree(t, dir)

	result, err := TrashDuplicates(dir)
	if err != nil || result.Moved != 1 || len(result.Skipped) != 0 {
		t.Fatalf("TrashDuplicates = %+v, %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(dir, Duplicates)); !os.IsNotExist(err) {
		t.Errorf("empty Duplicates folder should be gone, got %v", err)
	}
	files, _, _ := trashDirs()
	if got, _ := os.ReadFile(filepath.Join(files, "invoice (1).pdf")); string(got) != "same" {
		t.Errorf("file is not in the Trash intact: %q", got)
	}

	// First undo: back out of the Trash, tidy still in place.
	result, err = Undo(dir)
	if err != nil || result.Moved != 1 || !result.FromTrash {
		t.Fatalf("first Undo = %+v, %v", result, err)
	}
	if got := tree(t, dir); !reflect.DeepEqual(got, tidied) {
		t.Errorf("after first undo:\n got %v\nwant %v", got, tidied)
	}
	if left, _ := os.ReadDir(files); len(left) != 0 {
		t.Errorf("Trash should be empty again, has %d entries", len(left))
	}
	// Second undo: the tidy itself.
	if result, err = Undo(dir); err != nil || result.FromTrash {
		t.Fatalf("second Undo = %+v, %v", result, err)
	}
	if got := tree(t, dir); !reflect.DeepEqual(got, before) {
		t.Errorf("after second undo:\n got %v\nwant %v", got, before)
	}
}

func TestTrashNeverReplacesWhatIsAlreadyInTheTrash(t *testing.T) {
	trashHome(t)
	dir := t.TempDir()
	files, info, _ := trashDirs()
	for _, d := range []string{files, info, filepath.Join(dir, Duplicates)} {
		if d != "" {
			os.MkdirAll(d, 0o755)
		}
	}
	os.WriteFile(filepath.Join(files, "a.txt"), []byte("older"), 0o644)
	os.WriteFile(filepath.Join(dir, Duplicates, "a.txt"), []byte("newer"), 0o644)
	if result, err := TrashDuplicates(dir); err != nil || result.Moved != 1 {
		t.Fatalf("TrashDuplicates = %+v, %v", result, err)
	}
	if got, _ := os.ReadFile(filepath.Join(files, "a.txt")); string(got) != "older" {
		t.Errorf("file already in the Trash was replaced: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(files, "a 2.txt")); string(got) != "newer" {
		t.Errorf("trashed file not under a free name: %q", got)
	}
}

func TestUndoAfterTheTrashWasEmptied(t *testing.T) {
	trashHome(t)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, Duplicates), 0o755)
	os.WriteFile(filepath.Join(dir, Duplicates, "a.txt"), []byte("x"), 0o644)
	if _, err := TrashDuplicates(dir); err != nil {
		t.Fatal(err)
	}
	files, _, _ := trashDirs()
	os.Remove(filepath.Join(files, "a.txt"))
	result, err := Undo(dir)
	if err == nil || result.Moved != 0 || len(result.Skipped) != 1 {
		t.Fatalf("Undo = %+v, %v; want an error and one skipped file", result, err)
	}
	// The lost file must not block later undos.
	if _, err := os.Stat(filepath.Join(dir, JournalName)); !os.IsNotExist(err) {
		t.Errorf("undo log should be gone, got %v", err)
	}
}
