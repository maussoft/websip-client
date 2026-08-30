# websocket-audio-client

A desktop application for Windows, Linux and macOS that wraps
<https://ws.belfabriek.app/>, built with [Wails](https://wails.io) v2.

The window has no chrome of its own. It loads the site into the platform's
own webview, so the page runs on its real origin over its real TLS
connection. That matters: `getUserMedia` and the `wss://` call leg
both refuse to work from anywhere else, which rules out proxying the site
through the app or embedding it in a frame.

What the app adds over a browser tab is the part a browser already does for
you and an embedded webview does not: it hands the page a microphone.

## Building

You need Go 1.25 or newer and the Wails CLI:

    go install github.com/wailsapp/wails/v2/cmd/wails@v2.15.0

### Linux

Install the build dependencies. On Ubuntu 24.04, Debian 13, Fedora 40 and
their derivatives that is the 4.1 series:

    sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev

On Ubuntu 22.04 and older it is `libwebkit2gtk-4.0-dev` instead. The two are
different sonames, so a binary built against one will not start on a machine
that only has the other. `make build` picks the right build tag for the
machine it is running on:

    make build

Or by hand, on a 4.1 machine:

    wails build -tags webkit2_41

### Windows

    wails build

Add `-nsis` to get an installer that pulls in the WebView2 runtime for
machines that do not already have it.

### macOS

    wails build -platform darwin/universal

The result is `build/bin/belfabriek.app`. An unsigned build runs locally but
Gatekeeper will stop it on anyone else's machine. To distribute it, sign with
the hardened runtime and the entitlements in `build/darwin/entitlements.plist`,
then notarise:

    codesign --deep --force --options runtime \
      --entitlements build/darwin/entitlements.plist \
      --sign "Developer ID Application: ..." build/bin/belfabriek.app

`com.apple.security.device.audio-input` is not optional there. Under the
hardened runtime the microphone stays silent without it, with no error the
page can see.

## Microphone permissions

This is the only interesting part of the app, and it is different on all three
platforms.

**Windows.** Wails already puts WebView2 into `PermissionStateAllow`, so
`getUserMedia` is answered without a prompt. Windows' own microphone privacy
setting still applies.

**Linux.** WebKitGTK ships with `enable-media-stream` off, and while it is off
`navigator.mediaDevices` is not empty but undefined. It also denies every
permission request that nothing has connected a handler to, and Wails connects
none. `webview_linux.go` finds the `WebKitWebView` by walking down from the
GTK toplevels, turns the setting on and answers `permission-request` itself.

**macOS.** `WKWebView` asks its `WKUIDelegate` before opening a capture
device and refuses outright when the delegate has no answer for it, which is
the state Wails leaves it in. `webview_darwin.go` adds the missing method to
Wails' own delegate class at runtime. macOS then puts its usual system prompt
in front of the user, which is what `NSMicrophoneUsageDescription` in
`build/darwin/Info.plist` is for. macOS 12 or newer is required; earlier
versions have no delegate method to add.

In all three cases the microphone is handed only to `https://ws.belfabriek.app`
and only for audio. A request for a camera, or from any other origin, is
refused.

## The menu bar

There is no menu on Windows or Linux. The page is a phone and has its own
buttons, and the site reconnects a dropped websocket by itself, so there was
nothing left for a menu to do.

macOS is the exception. Left without a menu Wails hands the app an empty one,
and an empty menu bar there means no Cmd+Q, and no Cmd+C or Cmd+V inside the
WKWebView, on a page with a SIP password field. `menu.go` puts back the three
standard system roles and nothing else.

## Known limits

These come from the webviews, not from the app, and the page degrades on its
own where they bite:

- `setSinkId`, which the page uses to choose an earpiece, is not implemented
  in WKWebView, so output device selection does nothing on macOS.
- The Screen Wake Lock API is not implemented in WKWebView or WebKitGTK. On a
  desktop this mostly does not matter; a machine may still sleep mid-call if
  its own power settings say so.

## Layout

    main.go             window, options, and the site's address
    app.go              the reachability probe the loading page waits on
    menu.go             the macOS menu bar, and nothing on the other two
    webview_linux.go    WebKitGTK: media-stream setting and permission handler
    webview_darwin.go   WKWebView: the media capture delegate method
    webview_windows.go  nothing to do, plus the autoplay flag
    frontend/dist/      the loading page, and only the loading page
