//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// autostartPath is where every desktop looks for what to start on login.
func autostartPath() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "autostart", appName+".desktop"), nil
}

// autostartEnabled also reads the two ways a desktop's own settings switch an
// entry off without removing it.
func autostartEnabled() bool {
	path, err := autostartPath()
	if err != nil {
		return false
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(content), "\n") {
		key, value, _ := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key == "Hidden" && value == "true" ||
			key == "X-GNOME-Autostart-enabled" && value == "false" {
			return false
		}
	}
	return true
}

func setAutostart(on bool) error {
	path, err := autostartPath()
	if err != nil {
		return err
	}
	if !on {
		return removeEntry(path)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return writeEntry(path, desktopEntry(exe))
}

// desktopEntry has a TryExec, which makes the desktop skip the entry without a
// word once the program has been removed.
func desktopEntry(exe string) string {
	// A value is unescaped once as a string, and Exec once more as a quoted
	// argument in which a percent sign is special too.
	value := strings.NewReplacer(`\`, `\\`)
	argument := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`)

	return `[Desktop Entry]
Type=Application
Name=` + appName + `
Comment=Calls, messages and files
TryExec=` + value.Replace(exe) + `
Exec=` + value.Replace(`"`+argument.Replace(exe)+`"`) + ` ` + minimizedFlag + `
Icon=` + appName + `
Terminal=false
`
}
