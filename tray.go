package main

import (
	_ "embed"
	"runtime"

	"fyne.io/systray"
)

// The tray icon is where this app actually lives. The window is its guest: it
// starts hidden, its close button only puts it away again, and quitting is a
// decision made here rather than there. A phone that has been closed still has
// to be able to ring.
//
// Wails v2 has no tray of its own. pkg/menu carries a TrayMenu type left over
// from v1 but no option ever reads it, so this is fyne.io/systray, which is
// pure Go on Windows and Linux (Win32 syscalls and a DBus StatusNotifierItem
// respectively) and so costs the Windows cross-build nothing.

//go:embed build/tray/idle.png
var trayIdlePNG []byte

//go:embed build/tray/ringing.png
var trayRingingPNG []byte

//go:embed build/tray/idle.ico
var trayIdleICO []byte

//go:embed build/tray/ringing.ico
var trayRingingICO []byte

// trayIcon picks the encoding the platform's tray will take: Windows reads an
// ICO and the other two read a PNG, and there is none all three accept.
func trayIcon(ringing bool) []byte {
	if runtime.GOOS == "windows" {
		if ringing {
			return trayRingingICO
		}
		return trayIdleICO
	}
	if ringing {
		return trayRingingPNG
	}
	return trayIdlePNG
}

// startTray puts the icon up.
//
// systray.Run would take the main loop for itself and Wails already owns that,
// so this is the external-loop form, where the returned start only registers
// the icon and comes straight back. On macOS that registration is AppKit and
// has to happen on the main thread, which OnStartup is not: see onMainThread.
func (a *App) startTray() {
	start, stop := systray.RunWithExternalLoop(a.trayReady, func() {})

	a.mu.Lock()
	a.trayStop = stop
	a.mu.Unlock()

	onMainThread(start)
}

func (a *App) stopTray() {
	a.mu.Lock()
	stop := a.trayStop
	a.trayStop = nil
	a.mu.Unlock()

	if stop != nil {
		stop()
	}
}

// trayReady runs once the tray has somewhere to put the icon. Nothing may touch
// systray before this, which is why the ringing icon is only ever set from
// setTrayRinging and only after the flag below is up.
func (a *App) trayReady() {
	systray.SetIcon(trayIcon(false))
	systray.SetTooltip(appName)

	// A left click is the shortest way back to a window that is put away. The
	// desktops that have no notion of one lose nothing by this being here.
	systray.SetOnTapped(a.toggleWindow)

	show := systray.AddMenuItem("Show", "Bring the phone back up")
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "Close the phone")

	a.mu.Lock()
	a.trayUp = true
	ringing, label := a.ringing, a.ringLabel
	a.mu.Unlock()

	// A call that arrived while the icon was still going up would otherwise
	// have painted nothing.
	if ringing {
		a.setTrayRinging(ringing, label)
	}

	go func() {
		for {
			select {
			case <-show.ClickedCh:
				a.showWindow()
			case <-quit.ClickedCh:
				a.quit()
				return
			}
		}
	}()
}

// setTrayRinging puts the call in the tray itself, so a notice that was missed
// or that the desktop declined to show is not the only sign a phone is ringing.
func (a *App) setTrayRinging(ringing bool, label string) {
	a.mu.Lock()
	up := a.trayUp
	a.mu.Unlock()
	if !up {
		return
	}

	systray.SetIcon(trayIcon(ringing))
	if ringing {
		systray.SetTooltip("Incoming call from " + label)
		return
	}
	systray.SetTooltip(appName)
}
