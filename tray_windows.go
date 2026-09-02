//go:build windows

package main

import (
	"runtime"

	"fyne.io/systray"
)

// runTray puts the icon up on a thread of its own and comes straight back.
//
// The Windows tray is a hidden window with a notification icon pointed at it,
// and Win32 delivers a window's messages to the queue of the thread that
// created it. The external-loop form splits those two apart: registering
// creates the window on whichever goroutine asks for it, and the start it
// hands back reads the queue from a goroutine of systray's own, which Go is
// free to run on any thread it likes. When the two land on different threads,
// and they nearly always do, every click on the icon sits in a queue nobody is
// reading. The icon still appears and its tooltip still changes, because those
// are Shell_NotifyIcon calls that work from anywhere, so what it looks like is
// a tray icon that ignores the mouse.
//
// So Windows gets systray.Run after all, on a goroutine pinned to one OS
// thread, where the window and the loop that reads for it are the same thread
// by construction. Run owns that loop and blocks on it until Quit, which is
// why it is a goroutine and not the loop Wails is running.
func runTray(onReady func()) (stop func()) {
	ready := make(chan struct{})

	go func() {
		runtime.LockOSThread()
		systray.Run(func() {
			close(ready)
			onReady()
		}, func() {})
	}()

	// Quit posts to that window and runs the exit hook, neither of which
	// exists until registration has been through. A tray that never came up
	// has nothing to take down.
	return func() {
		select {
		case <-ready:
			systray.Quit()
		default:
		}
	}
}
