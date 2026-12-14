//go:build darwin

package main

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
)

// launchAgent is the bundle identifier, which is what an agent is named after.
const launchAgent = "io.github.mevdschee.websip-client"

func autostartPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", launchAgent+".plist"), nil
}

func autostartEnabled() bool {
	path, err := autostartPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// setAutostart only writes or removes the file, which launchd reads at the next
// login. Loading the agent right away would start a second copy, and unloading
// it would end this one if launchd had started it.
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
	var escaped strings.Builder
	if err := xml.EscapeText(&escaped, []byte(exe)); err != nil {
		return err
	}
	return writeEntry(path, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>`+launchAgent+`</string>
	<key>ProgramArguments</key>
	<array>
		<string>`+escaped.String()+`</string>
		<string>`+minimizedFlag+`</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>ProcessType</key>
	<string>Interactive</string>
</dict>
</plist>
`)
}
