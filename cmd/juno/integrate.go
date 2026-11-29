package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// menuName is what the right-click entry is called.
const menuName = "Tidy with Juno"

// integrate adds a "Tidy with Juno" entry to the file manager's right-click
// menu for folders, for the current user only, or takes it out again. The
// entry runs this same program as "juno open <folder>".
func integrate(remove bool) error {
	if remove {
		where, err := removeMenu()
		if err != nil {
			return err
		}
		success("Removed the right-click entry" + where + ".")
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	where, hint, err := addMenu(exe)
	if err != nil {
		return err
	}
	success(fmt.Sprintf("Added %q to the right-click menu for folders%s.", menuName, where))
	note("It runs " + exe + ". If you move or rebuild Juno somewhere else, run this again.")
	if hint != "" {
		note(hint)
	}
	return nil
}
