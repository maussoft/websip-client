package main

import (
	"context"
	_ "embed"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// bridge is the page's half of this client. It is put into the page from here
// rather than served with it, because the site knows nothing about this app and
// should not have to.
//
//go:embed bridge.js
var bridge string

// bridgeInterval is how often the page is offered the script. The window
// navigates from the loading page to the site and can reload after that, and
// Wails reports neither, so the offer is repeated instead of made once. The
// script stops at its first line when it is already in, which is what makes
// repeating it cost nothing.
const bridgeInterval = time.Second

// startBridge keeps the offer going until stop is closed.
func startBridge(ctx context.Context, stop <-chan struct{}) {
	go func() {
		tick := time.NewTicker(bridgeInterval)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				wruntime.WindowExecJS(ctx, bridge)
			}
		}
	}()
}
