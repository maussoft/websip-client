// Command belfabriek is a desktop wrapper around the belfabriek web phone.
//
// The window shows nothing of its own: it loads https://ws.belfabriek.app/
// straight into the platform's webview, so the page runs on its real origin
// over its real TLS connection, which is what getUserMedia and the wss://
// call leg both need. Everything in this program exists to make a system
// webview behave like a browser would for that one site, and to get out of
// the way afterwards.
package main

import (
	"embed"
	"net/url"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

// siteURL is the phone this app is a window onto. It is also the only origin
// the microphone is ever handed to; see webview_linux.go and webview_darwin.go.
const siteURL = "https://ws.belfabriek.app/"

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

func main() {
	site, err := url.Parse(siteURL)
	if err != nil {
		panic(err)
	}

	app := NewApp(site)

	err = wails.Run(&options.App{
		Title: "websocket-audio-client",

		// The page draws a 390px phone up to 760px tall inside 16px of
		// padding, so this is that card with a little air around it.
		Width:     440,
		Height:    820,
		MinWidth:  360,
		MinHeight: 480,

		// The same near-black the page paints, so a slow first frame or a
		// resize does not flash white.
		BackgroundColour: &options.RGBA{R: 10, G: 12, B: 15, A: 255},

		AssetServer: &assetserver.Options{Assets: assets},
		Menu:        appMenu(),
		Bind:        []interface{}{app},

		OnStartup:  app.startup,
		OnShutdown: app.shutdown,

		// A second copy of a phone would register a second time and fight the
		// first over incoming calls, so raise the window that already exists.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "app.belfabriek.desktop",
			OnSecondInstanceLaunch: app.secondInstanceLaunch,
		},

		Linux: &linux.Options{
			Icon:        icon,
			ProgramName: "belfabriek",
		},
		Mac: &mac.Options{
			About: &mac.AboutInfo{
				Title:   "belfabriek",
				Message: "Two party opus calls over a websocket.",
				Icon:    icon,
			},
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
		},
	})
	if err != nil {
		panic(err)
	}
}
