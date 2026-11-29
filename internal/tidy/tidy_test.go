package tidy

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// fakeModel answers every look with a fixed description and every naming
// request with the next queued name.
type fakeModel struct{ names []string }

func (f *fakeModel) Chat(_ context.Context, system, _ string, _ []byte, _ any, _ float64, out any) error {
	if system == lookPrompt {
		return json.Unmarshal([]byte(`{"description":"a thing"}`), out)
	}
	name := "Some File"
	if len(f.names) > 0 {
		name, f.names = f.names[0], f.names[1:]
	}
	data, _ := json.Marshal(map[string]string{"name": name})
	return json.Unmarshal(data, out)
}

func (f *fakeModel) Transcribe(context.Context, []byte) (string, error) {
	return "call the dentist", nil
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, path)
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func TestFolderFor(t *testing.T) {
	cases := map[string]string{
		"IMG_1.jpg": Photos, "Screenshot (41).png": Screenshots, "Screen Shot 2026-10-29 at 8.14.07 PM.png": Screenshots,
		"scan.PDF": Documents, "New Recording 7.m4a": VoiceMemos, "zoom_amd64.deb": Installers,
		"Slack-4.41.105-x86_64.AppImage": Installers, "archive(2).zip": Archives, "mystery.xyz": Other, "notes.txt": Documents,
	}
	for name, want := range cases {
		if got := folderFor(name); got != want {
			t.Errorf("folderFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestCleanName(t *testing.T) {
	cases := map[string]string{
		"Dentist receipt.pdf": "Dentist receipt",
		`a/b\c: "d"?`:         "a b c d",
		"Front Range Power — Monthly statement": "Front Range Power Monthly statement",
		"  ..hidden.. ":    "hidden",
		"../../etc/passwd": "etc passwd",
	}
	for in, want := range cases {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBuildApplyUndoRoundTrip(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"notes.txt": "gift ideas", "untitled.txt": "more ideas", "invoice.txt": "same bytes", "invoice (1).txt": "same bytes",
		"zoom_amd64.deb": "bin", "Unconfirmed 1.crdownload": "partial", ".hidden": "x",
	})
	os.Mkdir(filepath.Join(dir, "Documents"), 0o755)
	write(t, filepath.Join(dir, "Documents"), map[string]string{"Gift Ideas.txt": "already here"})
	before := tree(t, dir)

	// invoice.txt, notes.txt and untitled.txt are named in that order; two get the same name.
	model := &fakeModel{names: []string{"Plumber Invoice", "Gift Ideas", "gift ideas"}}
	plan, err := Build(context.Background(), dir, model, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, m := range plan.Moves {
		got[m.From] = m.To
	}
	want := map[string]string{
		"invoice (1).txt": "Duplicates/invoice (1).txt", // the copy is set aside, the clean name is kept
		"invoice.txt":     "Documents/Plumber Invoice.txt",
		"notes.txt":       "Documents/Gift Ideas 2.txt", // Gift Ideas.txt already exists on disk
		"untitled.txt":    "Documents/gift ideas 3.txt", // and collides case-insensitively with both
		"zoom_amd64.deb":  "Installers/zoom_amd64.deb",
	}
	for from, to := range want {
		if filepath.ToSlash(got[from]) != to {
			t.Errorf("%s → %q, want %q", from, got[from], to)
		}
	}
	if len(got) != len(want) {
		t.Errorf("planned %d moves, want %d: %v", len(got), len(want), got)
	}
	if len(plan.Left) != 1 || !strings.HasPrefix(plan.Left[0], "Unconfirmed 1.crdownload") {
		t.Errorf("Left = %v", plan.Left)
	}
	if plan.Renamed != 3 {
		t.Errorf("Renamed = %d, want 3", plan.Renamed)
	}

	result, err := Apply(dir, plan)
	if err != nil || result.Moved != 5 || len(result.Skipped) != 0 {
		t.Fatalf("Apply = %+v, %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Documents", "Plumber Invoice.txt")); err != nil {
		t.Error("renamed file missing after apply")
	}
	if _, err := Apply(dir, plan); err == nil {
		t.Error("second Apply should refuse while an undo log exists")
	}

	undo, err := Undo(dir)
	if err != nil || undo.Moved != 5 {
		t.Fatalf("Undo = %+v, %v", undo, err)
	}
	if after := tree(t, dir); strings.Join(after, "|") != strings.Join(before, "|") {
		t.Errorf("folder differs after undo:\n got %v\nwant %v", after, before)
	}
	if _, err := os.Stat(filepath.Join(dir, "Installers")); err == nil {
		t.Error("empty folder created by tidy should be removed on undo")
	}
	if _, err := Undo(dir); err == nil {
		t.Error("second Undo should report nothing to undo")
	}
}

func TestGenericNamesAreRejected(t *testing.T) {
	for name, want := range map[string]bool{"voice recording": true, "Image": true, "a scanned document": true,
		"dentist reminder": false, "voice recording of call results": false, "Golden Gate Bridge photograph": false} {
		if got := generic(name); got != want {
			t.Errorf("generic(%q) = %v, want %v", name, got, want)
		}
	}
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.txt": "x"})
	plan, err := Build(context.Background(), dir, &fakeModel{names: []string{"text file", "Document"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.ToSlash(plan.Moves[0].To) != "Documents/a.txt" || plan.Renamed != 0 {
		t.Errorf("generic name used: %+v renamed=%d", plan.Moves[0], plan.Renamed)
	}
}

func TestUndoKeepsFoldersThatWereAlreadyThere(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.txt": "x", "b.deb": "y"})
	os.Mkdir(filepath.Join(dir, "Documents"), 0o755) // empty before the tidy
	plan := &Plan{Moves: []Move{{From: "a.txt", To: "Documents/a.txt"}, {From: "b.deb", To: "Installers/b.deb"}}}
	if _, err := Apply(dir, plan); err != nil {
		t.Fatal(err)
	}
	if _, err := Undo(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Documents")); err != nil {
		t.Error("a folder that existed before the tidy was removed by undo")
	}
	if _, err := os.Stat(filepath.Join(dir, "Installers")); err == nil {
		t.Error("a folder the tidy created was left behind by undo")
	}
}

func TestApplyNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.txt": "mine"})
	os.Mkdir(filepath.Join(dir, "Documents"), 0o755)
	write(t, filepath.Join(dir, "Documents"), map[string]string{"A.txt": "theirs"})
	plan := &Plan{Moves: []Move{{From: "a.txt", To: "Documents/A.txt"}, {From: "a.txt", To: "../escape.txt"}}}
	result, err := Apply(dir, plan)
	if err != nil || result.Moved != 0 || len(result.Skipped) != 2 {
		t.Fatalf("Apply = %+v, %v", result, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "Documents", "A.txt")); string(data) != "theirs" {
		t.Error("existing file was overwritten")
	}
}

func TestLongNameIsRetriedThenTruncated(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"a.txt": "x", "b.txt": "y"})
	long := "one two three four five showing the eight nine"
	model := &fakeModel{names: []string{long, "Short Name", long, long}}
	plan, err := Build(context.Background(), dir, model, nil)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.ToSlash(plan.Moves[0].To) != "Documents/Short Name.txt" {
		t.Errorf("retry not used: %q", plan.Moves[0].To)
	}
	if filepath.ToSlash(plan.Moves[1].To) != "Documents/one two three four five.txt" {
		t.Errorf("not truncated: %q", plan.Moves[1].To)
	}
}
