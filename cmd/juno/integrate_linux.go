package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The entry is a KDE service menu, which Dolphin reads. Other Linux file
// managers are not covered.
func menuFile() (string, error) {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "kio", "servicemenus", "juno.desktop"), nil
}

func addMenu(exe string) (where, hint string, err error) {
	file, err := menuFile()
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return "", "", err
	}
	// Desktop files quote an argument with double quotes and escape these
	// four characters inside them.
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(exe) + `"`
	entry := fmt.Sprintf(`[Desktop Entry]
Type=Service
ServiceTypes=KonqPopupMenu/Plugin
MimeType=inode/directory;
Actions=tidy
X-KDE-Priority=TopLevel

[Desktop Action tidy]
Name=%s
Icon=edit-clear-all
Exec=%s open %%f
`, menuName, quoted)
	// Dolphin ignores a service menu that is not marked executable.
	if err := os.WriteFile(file, []byte(entry), 0o755); err != nil {
		return "", "", err
	}
	if err := os.Chmod(file, 0o755); err != nil {
		return "", "", err
	}
	return " in Dolphin (" + file + ")", "Other Linux file managers are not set up. If the entry does not show, restart Dolphin.", nil
}

func removeMenu() (string, error) {
	file, err := menuFile()
	if err != nil {
		return "", err
	}
	if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return " from Dolphin", nil
}
