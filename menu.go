package main

import (
	"runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
)

// appMenu returns the menu bar, which on Windows and Linux is nothing at all:
// the page is a phone and has its own buttons for everything.
//
// macOS is the exception, and not for decoration. Left without a menu Wails
// hands the app an empty one, and an empty menu bar on macOS means no Cmd+Q,
// and no Cmd+C or Cmd+V inside the WKWebView, on a page that asks for a SIP
// password. These three are the standard system roles rather than anything of
// this app's own.
func appMenu() *menu.Menu {
	if runtime.GOOS != "darwin" {
		return nil
	}

	bar := menu.NewMenu()
	bar.Append(menu.AppMenu())
	bar.Append(menu.EditMenu())
	bar.Append(menu.WindowMenu())
	return bar
}
