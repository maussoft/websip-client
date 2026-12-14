package main

import (
	"os"
	"path/filepath"
	"slices"
)

// minimizedFlag starts the app put away in the tray, without showing the window
// first. It is what the login entry passes, and can be given by hand as well.
const minimizedFlag = "--minimized"

// startMinimized looks for the flag and leaves everything else alone. The flag
// package would end the program over an argument it does not know, and desktops
// do add their own.
func startMinimized(args []string) bool {
	return slices.Contains(args, minimizedFlag)
}

// The login entry itself is the only record of the setting, so it cannot
// disagree with what the system is going to do. Where it lives is different on
// every platform, see autostartEnabled and setAutostart in autostart_*.go.

// writeEntry writes a login entry that is a file, making its directory when
// this is the first program to want one.
func writeEntry(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// removeEntry takes it away again. One that is already gone is fine.
func removeEntry(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
