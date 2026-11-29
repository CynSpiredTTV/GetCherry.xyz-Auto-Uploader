// Package autostart sets "Start with Windows" for the current user. No admin rights are needed.
package autostart

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// RunKey is where Windows looks at sign-in. Tests point it elsewhere.
var RunKey = `Software\Microsoft\Windows\CurrentVersion\Run`

const valueName = "Cherry"

// Set writes or removes the value that starts the app minimised.
func Set(on bool, exe string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, RunKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetStringValue(valueName, `"`+exe+`" --minimized`)
	}
	if err := k.DeleteValue(valueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
