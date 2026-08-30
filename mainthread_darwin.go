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

import "sync"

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

// onMainThread runs f on the main thread, which is the only thread AppKit will
// let anyone build a status bar item from. Wails runs OnStartup on a goroutine
// of its own, so without this the tray icon would go up from the wrong one and
// the failure would be a crash somewhere else entirely.
//
// The queue exists because the block below carries no Go pointer with it: cgo
// will not let one cross into C, so the work is left here and the callback
// comes back for it.
func onMainThread(f func()) {
	mainThreadMu.Lock()
	mainThreadWork = append(mainThreadWork, f)
	mainThreadMu.Unlock()

	C.dispatchToMainThread()
}
