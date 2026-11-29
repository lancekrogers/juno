package tidy

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// recycle moves one file into the Recycle Bin by hand: the file becomes
// "$Rxxxxxx.ext" in the user's bin on the same drive, beside an "$Ixxxxxx.ext"
// record of where it came from. That is the layout Explorer reads, so the
// file shows up there and can be restored from there too.
//
// The usual shell call is not used because it can erase instead of recycle
// (it did so when run from a remote session, and it does on drives without a
// bin). Here the only thing that happens to the file is a rename, so it is
// either in the bin or still where it was.
func recycle(from string) (Trashed, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return Trashed{}, err
	}
	bin := filepath.Join(filepath.VolumeName(from)+`\`, "$Recycle.Bin", user.User.Sid.String())
	if st, err := os.Stat(bin); err != nil || !st.IsDir() {
		return Trashed{}, errors.New("this drive has no Recycle Bin for you")
	}
	st, err := os.Lstat(from)
	if err != nil {
		return Trashed{}, err
	}
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	for try := 0; try < 20; try++ {
		id := make([]byte, 6)
		if _, err := rand.Read(id); err != nil {
			return Trashed{}, err
		}
		for i := range id {
			id[i] = letters[int(id[i])%len(letters)]
		}
		name := string(id) + filepath.Ext(from)
		t := Trashed{To: filepath.Join(bin, "$R"+name), Info: filepath.Join(bin, "$I"+name)}
		if _, err := os.Lstat(t.To); err == nil {
			continue
		}
		// The record is created first and exclusively, which claims the name.
		f, err := os.OpenFile(t.Info, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		} else if err != nil {
			return Trashed{}, err
		}
		_, err = f.Write(recycleRecord(from, st.Size(), time.Now()))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(from, t.To)
		}
		if err != nil {
			os.Remove(t.Info)
			return Trashed{}, fmt.Errorf("could not be moved to the Recycle Bin: %w", err)
		}
		return t, nil
	}
	return Trashed{}, errors.New("no free name in the Recycle Bin")
}
