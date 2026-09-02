//go:build linux

package main

import "fyne.io/systray"

// runTray puts the icon up and comes straight back.
//
// The Linux tray is a StatusNotifierItem: an object exported onto the session
// bus, with no thread of its own and no attachment to the one that exported
// it. Nothing here has to be arranged around a loop, so the external-loop form
// is the whole of it, and start returns as soon as the name is claimed.
func runTray(onReady func()) (stop func()) {
	start, end := systray.RunWithExternalLoop(onReady, func() {})
	start()
	return end
}
