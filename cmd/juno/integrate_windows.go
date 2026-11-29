package main

import (
	"golang.org/x/sys/windows/registry"
)

// The entry is two keys under the user's own classes: one for a right-click
// on a folder, one for a right-click on the empty space inside a folder.
var menuKeys = map[string]string{
	`Software\Classes\Directory\shell\Juno`:            "%1",
	`Software\Classes\Directory\Background\shell\Juno`: "%V",
}

func addMenu(exe string) (where, hint string, err error) {
	for key, folder := range menuKeys {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.SET_VALUE)
		if err != nil {
			return "", "", err
		}
		k.SetStringValue("", menuName)
		k.SetStringValue("Icon", exe)
		k.Close()
		c, _, err := registry.CreateKey(registry.CURRENT_USER, key+`\command`, registry.SET_VALUE)
		if err != nil {
			return "", "", err
		}
		// conhost --headless runs a console program without showing a console
		// window, which Explorer would otherwise open.
		err = c.SetStringValue("", `conhost.exe --headless "`+exe+`" open "`+folder+`"`)
		c.Close()
		if err != nil {
			return "", "", err
		}
	}
	return " in Explorer", `On Windows 11 it is under "Show more options".`, nil
}

func removeMenu() (string, error) {
	for key := range menuKeys {
		registry.DeleteKey(registry.CURRENT_USER, key+`\command`)
		if err := registry.DeleteKey(registry.CURRENT_USER, key); err != nil && err != registry.ErrNotExist {
			return "", err
		}
	}
	return " from Explorer", nil
}
