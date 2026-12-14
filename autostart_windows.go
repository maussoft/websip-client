//go:build windows

package main

import (
	"errors"
	"os"

	"golang.org/x/sys/windows/registry"
)

// runKey holds what Windows starts on login for this user. approvedKey is where
// Task Manager and Settings keep which of those have been switched off.
const (
	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

func autostartEnabled() bool {
	run, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer run.Close()
	if _, _, err := run.GetStringValue(appName); err != nil {
		return false
	}

	approved, err := registry.OpenKey(registry.CURRENT_USER, approvedKey, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer approved.Close()
	// An odd first byte means switched off. No value means nobody touched it.
	state, _, err := approved.GetBinaryValue(appName)
	return err != nil || len(state) == 0 || state[0]&1 == 0
}

func setAutostart(on bool) error {
	run, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer run.Close()

	if !on {
		return deleteValue(run)
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := run.SetStringValue(appName, `"`+exe+`" `+minimizedFlag); err != nil {
		return err
	}

	// Having been switched off in Task Manager would outlive the entry.
	approved, err := registry.OpenKey(registry.CURRENT_USER, approvedKey, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer approved.Close()
	return deleteValue(approved)
}

func deleteValue(key registry.Key) error {
	if err := key.DeleteValue(appName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
