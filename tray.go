package main

import (
	_ "embed"
	"runtime"

	"fyne.io/systray"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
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
// Wails owns the main loop, so the tray has to go up beside a loop this
// program does not run, and what that costs differs enough by platform to be
// worth a file each: see runTray in tray_windows.go, tray_linux.go and
// tray_darwin.go.
func (a *App) startTray() {
	stop := runTray(a.trayReady)

	a.mu.Lock()
	a.trayStop = stop
	a.mu.Unlock()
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

	// A left click is the shortest way back to a window that is put away, and
	// the menu belongs on the right button, which is where Windows puts it and
	// where the two desktops that draw one of their own put it too. Taking the
	// left button here is what stops Windows from opening the menu with it as
	// well; the platforms with no notion of a left click lose nothing.
	systray.SetOnTapped(a.toggleWindow)

	show := systray.AddMenuItem("Show", "Bring the phone back up")
	restart := systray.AddMenuItem("Restart", "Start again with the newest page")
	systray.AddSeparator()
	login := systray.AddMenuItemCheckbox("Start on login", "Start in the tray when you log in", autostartEnabled())
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "Close the phone")

	a.mu.Lock()
	a.trayUp = true
	last := a.lastRing
	a.mu.Unlock()

	// A call that arrived while the icon was still going up would otherwise
	// have painted nothing.
	if last.Ringing {
		a.setTrayRinging(last.Ringing, last.From)
	}

	go func() {
		for {
			select {
			case <-show.ClickedCh:
				a.showWindow()
			case <-restart.ClickedCh:
				a.reload()
			case <-login.ClickedCh:
				a.toggleAutostart(login)
			case <-quit.ClickedCh:
				a.quit()
				return
			}
		}
	}()
}

// toggleAutostart turns starting on login on or off. The checkmark then shows
// what the system has, so it does not move when the change did not work.
func (a *App) toggleAutostart(item *systray.MenuItem) {
	if err := setAutostart(!item.Checked()); err != nil {
		wruntime.LogError(a.ctx, "could not change starting on login: "+err.Error())
	}
	if autostartEnabled() {
		item.Check()
	} else {
		item.Uncheck()
	}
}

// setTrayRinging puts the call in the tray itself, so a notice that was missed
// or that the desktop declined to show is not the only sign a phone is ringing.
func (a *App) setTrayRinging(ringing bool, from string) {
	a.mu.Lock()
	up := a.trayUp
	a.mu.Unlock()
	if !up {
		return
	}

	systray.SetIcon(trayIcon(ringing))
	if ringing {
		systray.SetTooltip("Incoming phone call from " + from)
		return
	}
	systray.SetTooltip(appName)
}
