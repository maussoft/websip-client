// Command websip-client is a desktop wrapper around the websip messenger.
//
// The window shows nothing of its own: it loads
// https://ws.belfabriek.app/ straight into the platform's webview, so the page runs on its real origin
// over its real TLS connection, which is what getUserMedia and the wss://
// call leg both need. Everything in this program exists to make a system
// webview behave like a browser would for that one site, and to get out of
// the way afterwards.
package main

import (
	"embed"
	"net/url"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

// siteURL is the messenger this app is a window onto. Its origin is the only one
// the microphone is ever handed to; see webview_linux.go and webview_darwin.go.
const siteURL = "https://ws.belfabriek.app/"

// appName is what the window, the tray and the desktop entry all call this.
const appName = "websip-client"

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

func main() {
	site, err := url.Parse(siteURL)
	if err != nil {
		panic(err)
	}

	minimized := startMinimized(os.Args[1:])
	app := NewApp(site, minimized)

	err = wails.Run(&options.App{
		Title: appName,

		// The tray is where this app lives, but it opens showing the window:
		// a phone put away before it has been used once is a phone nobody
		// knows is running. From then on the close button only puts it away
		// again, and quitting is done from the tray menu. Started on login it
		// goes straight to the tray, nobody having asked for a window.
		StartHidden:   minimized,
		OnBeforeClose: app.closeToTray,

		// The size the page was drawn at for a desktop: contacts, the chat, and
		// its files and calls beside it. Made narrower it turns into what it is
		// on a phone, so it can be a small window too.
		Width:     1280,
		Height:    800,
		MinWidth:  360,
		MinHeight: 480,

		// The same grey the page paints, so a slow first frame or a resize does
		// not flash.
		BackgroundColour: &options.RGBA{R: 243, G: 244, B: 246, A: 255},

		// The phone is served from an origin of its own, and Wails drops IPC
		// from any origin but the asset server's. The ring arrives that way, so
		// the one site this app is a window onto is named here, and nothing
		// else is: the same rule the microphone is handed out under.
		BindingsAllowedOrigins: site.Scheme + "://" + site.Host,

		AssetServer: &assetserver.Options{Assets: assets},
		Menu:        appMenu(),
		Bind:        []interface{}{app},

		OnStartup:  app.startup,
		OnShutdown: app.shutdown,

		// A second copy of a phone would register a second time and fight the
		// first over incoming calls, so raise the window that already exists.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "io.github.mevdschee.websip-client",
			OnSecondInstanceLaunch: app.secondInstanceLaunch,
		},

		Linux: &linux.Options{
			Icon:        icon,
			ProgramName: appName,
		},
		Mac: &mac.Options{
			About: &mac.AboutInfo{
				Title:   appName,
				Message: "Calls, messages and files over a websocket.",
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
