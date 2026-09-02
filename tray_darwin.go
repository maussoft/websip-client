//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation

#import <Foundation/Foundation.h>

void mainThreadCallback(void);

static void dispatchToMainThread(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        mainThreadCallback();
    });
}
*/
import "C"

import (
	"sync"

	"fyne.io/systray"
)

// runTray puts the icon up and comes straight back.
//
// The macOS tray is an NSStatusItem, and under an external loop systray builds
// it in start rather than in the registration before it: registering takes
// ownership of the application, which is Wails's to hold, so it does nothing
// at all here. That leaves start as the only part that touches AppKit, and
// AppKit will only be touched from the main thread. Wails runs OnStartup on a
// goroutine of its own, so without the queue below the status item would go up
// from the wrong one and the failure would surface as a crash somewhere else
// entirely.
func runTray(onReady func()) (stop func()) {
	start, end := systray.RunWithExternalLoop(onReady, func() {})
	onMainThread(start)
	return end
}

var (
	mainThreadMu   sync.Mutex
	mainThreadWork []func()
)

//export mainThreadCallback
func mainThreadCallback() {
	mainThreadMu.Lock()
	work := mainThreadWork
	mainThreadWork = nil
	mainThreadMu.Unlock()

	for _, f := range work {
		f()
	}
}

// onMainThread runs f on the main thread.
//
// The queue exists because the block above carries no Go pointer with it: cgo
// will not let one cross into C, so the work is left here and the callback
// comes back for it.
func onMainThread(f func()) {
	mainThreadMu.Lock()
	mainThreadWork = append(mainThreadWork, f)
	mainThreadMu.Unlock()

	C.dispatchToMainThread()
}
