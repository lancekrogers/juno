package tidy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// JournalName is the undo log kept inside the tidied folder.
const JournalName = ".juno-undo.json"

// Result reports what actually happened, taken from the journal and not from
// the plan.
type Result struct {
	Moved   int
	Skipped []string
}

// Apply carries out the plan. It never overwrites or deletes: a move whose
// target already exists is skipped. The journal is rewritten after every move
// so an interrupted run can still be undone.
func Apply(dir string, plan *Plan) (Result, error) {
	journal := filepath.Join(dir, JournalName)
	if _, err := os.Stat(journal); err == nil {
		return Result{}, errors.New("this folder has an earlier tidy that can still be undone; undo it first or delete " + JournalName)
	}
	var done journalFile
	var result Result
	for _, m := range plan.Moves {
		from, to := filepath.Join(dir, m.From), filepath.Join(dir, m.To)
		if !filepath.IsLocal(m.From) || !filepath.IsLocal(m.To) {
			result.Skipped = append(result.Skipped, m.From+" (path leaves the folder)")
			continue
		}
		if _, err := os.Lstat(to); err == nil {
			result.Skipped = append(result.Skipped, m.From+" (target exists)")
			continue
		}
		if folder := filepath.Dir(m.To); folder != "." {
			if _, err := os.Stat(filepath.Dir(to)); errors.Is(err, os.ErrNotExist) {
				done.Created = append(done.Created, folder)
			}
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return result, err
			}
		}
		if err := os.Rename(from, to); err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s (%v)", m.From, err))
			continue
		}
		done.Moves = append(done.Moves, Move{From: m.From, To: m.To})
		if err := writeJournal(journal, done); err != nil {
			return result, fmt.Errorf("moved %s but could not record it: %w", m.From, err)
		}
		result.Moved++
	}
	return result, nil
}

// journalFile is the undo log: the moves made, and the folders that did not
// exist before the tidy.
type journalFile struct {
	Moves   []Move   `json:"moves"`
	Created []string `json:"created"`
}

// Undo puts every journaled file back where it was, removes folders the tidy
// created if they are now empty, and deletes the journal once everything is
// back. Folders that existed before the tidy are never removed.
func Undo(dir string) (Result, error) {
	journal := filepath.Join(dir, JournalName)
	data, err := os.ReadFile(journal)
	if errors.Is(err, os.ErrNotExist) {
		return Result{}, errors.New("there is nothing to undo in this folder")
	} else if err != nil {
		return Result{}, err
	}
	var done journalFile
	if err := json.Unmarshal(data, &done); err != nil {
		return Result{}, fmt.Errorf("undo log is damaged: %w", err)
	}
	var result Result
	var remaining []Move
	for i := len(done.Moves) - 1; i >= 0; i-- {
		m := done.Moves[i]
		from, to := filepath.Join(dir, m.To), filepath.Join(dir, m.From)
		if _, err := os.Lstat(to); err == nil {
			result.Skipped = append(result.Skipped, m.To+" (its old name is taken)")
			remaining = append([]Move{m}, remaining...)
			continue
		}
		if err := os.Rename(from, to); err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s (%v)", m.To, err))
			remaining = append([]Move{m}, remaining...)
			continue
		}
		result.Moved++
	}
	for i := len(done.Created) - 1; i >= 0; i-- {
		if filepath.IsLocal(done.Created[i]) {
			os.Remove(filepath.Join(dir, done.Created[i])) // only succeeds when empty
		}
	}
	if len(remaining) > 0 {
		return result, writeJournal(journal, journalFile{Moves: remaining, Created: done.Created})
	}
	return result, os.Remove(journal)
}

func writeJournal(path string, done journalFile) error {
	data, err := json.MarshalIndent(done, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
