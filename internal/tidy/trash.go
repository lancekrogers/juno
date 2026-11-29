package tidy

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"
	"unicode/utf16"
)

// Trashed is one file moved to the system Trash: where it was, relative to
// the tidied folder, and where it is now.
type Trashed struct {
	From string `json:"from"`
	To   string `json:"to"`
	Info string `json:"info,omitempty"` // Linux: the Trash's record of the file
}

// TrashName is what this system calls the place deleted files go.
var TrashName = map[bool]string{true: "Recycle Bin", false: "Trash"}[runtime.GOOS == "windows"]

// trashDirs returns where trashed files go and, on Linux, where the Trash
// keeps its record of each one (the freedesktop.org Trash layout, which file
// managers read to offer "restore").
func trashDirs() (files, info string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, ".Trash"), "", nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "Trash", "files"), filepath.Join(data, "Trash", "info"), nil
}

// Trashable lists the files that TrashDuplicates would move: the regular
// files directly inside the Duplicates folder.
func Trashable(dir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dir, Duplicates))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// TrashDuplicates moves everything in the Duplicates folder to the system
// Trash. Nothing is erased: each file is recorded in the undo log, and Undo
// takes it back out as long as the Trash has not been emptied.
func TrashDuplicates(dir string) (Result, error) {
	names, err := Trashable(dir)
	if err != nil {
		return Result{}, err
	}
	files, info := "", ""
	if runtime.GOOS != "windows" { // Windows has the Recycle Bin instead; see recycle
		if files, info, err = trashDirs(); err != nil {
			return Result{}, err
		}
		for _, d := range []string{files, info} {
			if d != "" {
				if err := os.MkdirAll(d, 0o700); err != nil {
					return Result{}, err
				}
			}
		}
	}
	journal := filepath.Join(dir, JournalName)
	done, err := readJournal(journal)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Result{}, err
	}
	var result Result
	for _, name := range names {
		from := filepath.Join(dir, Duplicates, name)
		t, err := toTrash(from, files, info)
		if err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s (%v)", name, err))
			continue
		}
		t.From = filepath.Join(Duplicates, name)
		done.Trashed = append(done.Trashed, t)
		if err := writeJournal(journal, done); err != nil {
			return result, fmt.Errorf("moved %s to the %s but could not record it: %w", name, TrashName, err)
		}
		result.Moved++
	}
	os.Remove(filepath.Join(dir, Duplicates)) // only succeeds when empty
	return result, nil
}

// toTrash moves one file into the Trash under a name that is free there.
func toTrash(from, files, info string) (Trashed, error) {
	if runtime.GOOS == "windows" {
		return recycle(from)
	}
	base := filepath.Base(from)
	ext := filepath.Ext(base)
	stem := base[:len(base)-len(ext)]
	for n := 1; n < 1000; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s %d%s", stem, n, ext)
		}
		t := Trashed{To: filepath.Join(files, name)}
		if _, err := os.Lstat(t.To); err == nil {
			continue
		}
		if info != "" {
			// The record is created first and exclusively, which also claims
			// the name against anything else trashing at the same moment.
			t.Info = filepath.Join(info, name+".trashinfo")
			record := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: from}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
			f, err := os.OpenFile(t.Info, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if errors.Is(err, os.ErrExist) {
				continue
			} else if err != nil {
				return Trashed{}, err
			}
			_, err = f.WriteString(record)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				os.Remove(t.Info)
				return Trashed{}, err
			}
		}
		if err := os.Rename(from, t.To); err != nil {
			if t.Info != "" {
				os.Remove(t.Info)
			}
			return Trashed{}, fmt.Errorf("could not be moved to the Trash: %w", err)
		}
		return t, nil
	}
	return Trashed{}, errors.New("no free name in the Trash")
}

var gone = "no longer in the " + TrashName

// restore takes trashed files back out of the Trash, newest first, and
// returns the ones it could not bring back.
func restore(dir string, trashed []Trashed, result *Result) (remaining []Trashed) {
	for i := len(trashed) - 1; i >= 0; i-- {
		t := trashed[i]
		to := filepath.Join(dir, t.From)
		reason := ""
		if !filepath.IsLocal(t.From) {
			reason = "path leaves the folder"
		} else if _, err := os.Lstat(to); err == nil {
			reason = "its old name is taken"
		} else if _, err := os.Lstat(t.To); err != nil {
			reason = gone
		} else if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			reason = err.Error()
		} else if err := os.Rename(t.To, to); err != nil {
			reason = err.Error()
		}
		if reason != "" {
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s (%s)", filepath.Base(t.From), reason))
			if reason != gone { // a file the Trash no longer holds can never come back
				remaining = append([]Trashed{t}, remaining...)
			}
			continue
		}
		if t.Info != "" {
			os.Remove(t.Info)
		}
		result.Moved++
	}
	return remaining
}

// recycleInfo reads one of the Recycle Bin's "$I" records and returns the
// path the file was deleted from. Windows keeps a deleted file as "$Rxxxxxx"
// next to an "$Ixxxxxx" record: a version (1 or 2), the size, the time, then
// the original path in UTF-16, fixed-length in version 1 and length-prefixed
// in version 2.
func recycleInfo(data []byte) (path string, ok bool) {
	if len(data) < 28 {
		return "", false
	}
	var text []byte
	switch binary.LittleEndian.Uint64(data) {
	case 1:
		text = data[24:]
	case 2:
		n := int(binary.LittleEndian.Uint32(data[24:])) * 2
		if n <= 0 || 28+n > len(data) {
			return "", false
		}
		text = data[28 : 28+n]
	default:
		return "", false
	}
	units := make([]uint16, 0, len(text)/2)
	for i := 0; i+1 < len(text); i += 2 {
		u := binary.LittleEndian.Uint16(text[i:])
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return string(utf16.Decode(units)), len(units) > 0
}

// recycleRecord builds the "$I" record for a file being moved into the
// Recycle Bin (version 2, Windows 10 and later): where it came from, its
// size and when it was deleted.
func recycleRecord(from string, size int64, when time.Time) []byte {
	units := append(utf16.Encode([]rune(from)), 0)
	out := make([]byte, 28, 28+2*len(units))
	binary.LittleEndian.PutUint64(out[0:], 2)
	binary.LittleEndian.PutUint64(out[8:], uint64(size))
	// Windows time: 100 ns steps since 1601.
	binary.LittleEndian.PutUint64(out[16:], uint64(when.UnixNano()/100+116444736000000000))
	binary.LittleEndian.PutUint32(out[24:], uint32(len(units)))
	for _, u := range units {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}
