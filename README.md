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

The result is `build/bin/websocket-audio-client.app`. An unsigned build runs locally but
Gatekeeper will stop it on anyone else's machine. To distribute it, sign with
the hardened runtime and the entitlements in `build/darwin/entitlements.plist`,
then notarise:

    codesign --deep --force --options runtime \
      --entitlements build/darwin/entitlements.plist \
      --sign "Developer ID Application: ..." build/bin/websocket-audio-client.app

`com.apple.security.device.audio-input` is not optional there. Under the
hardened runtime the microphone stays silent without it, with no error the
page can see.

## Releasing

    scripts/release.sh [major|minor|build|X.Y.Z] [--dry-run]

`build` is the default and bumps the patch number. The version comes from the
latest `v*` tag, or from `wails.json` when there are no tags yet, and is written
back into `wails.json` before the build so the Windows binary and its installer
carry the version they were released under. The script insists on `main` and a
clean tree, then builds, packages, commits the bump, tags, pushes and creates
the github release.

What it attaches, and what it cannot:

    websocket-audio-client-<v>-linux-amd64-webkit4.1.tar.gz
    websocket-audio-client-<v>-windows-amd64.zip
    websocket-audio-client-<v>-windows-amd64-installer.exe
    SHA256SUMS

Windows cross-compiles from Linux, binary and installer both, because Wails'
Windows backend is pure Go. macOS does not: Wails refuses to cross-compile it
and `webview_darwin.go` is Objective-C against the macOS SDK, so a macOS build
has to come from a Mac. The Linux archive is named for the webkit2gtk series it
was built against, since the 4.0 and 4.1 sonames are not interchangeable and one
machine can only produce one of them.

The github workflow builds all four targets on every push and keeps them as
workflow artifacts. It no longer cuts releases, that being this script's job,
but it is where a macOS build can be picked up from.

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

## The tray, and being told about a call

The app lives in the system tray. It opens showing the window, because a phone
put away before it has ever been used is a phone nobody knows is running. From
then on the close button only puts it away again, quitting is done from the tray
menu, and clicking the icon toggles the window. A phone that has been closed
still has to be able to ring, which is the whole reason for the arrangement.

Wails v2 has no tray of its own, so that part is `fyne.io/systray`. It is pure
Go on Windows and Linux, a Win32 notification icon and a DBus
StatusNotifierItem respectively, so it costs the Windows cross-build nothing.
Only macOS needs cgo there, and a Mac build is native anyway. On Linux the icon
needs a StatusNotifierItem host: KDE and XFCE have one, and GNOME needs the
AppIndicator extension.

When a call arrives the window is raised, a notification goes up carrying the
caller id, and the tray icon and its tooltip turn amber. The notification is
clickable and brings the window up too, for the window managers that will not
let an application take focus for itself.

The page has to say so for any of that to happen, and it is served from another
origin, so it cannot use the bindings: those are injected on the app's own
origin only. It emits a `phone:ring` event over the webview's own postMessage
bridge instead, which is a platform API and so is reachable from any page the
webview has loaded. Wails drops that message unless the origin is named in
`BindingsAllowedOrigins`, which `main.go` sets to the one site and nothing else,
the same rule the microphone is handed out under. The other half lives in the
server's `web/app.js`, in `sendDesktopRing`.

The caller id travels with the event, because the app cannot read it out of the
page. A telephone call arrives as an active peer one frame before its caller id
does, the server sending `state` and then `info`, so the page holds the event
back for a moment and lets the name catch up rather than announcing nobody.

Wails asks `OnBeforeClose` before it will quit as well as before it will close a
window, and takes a refusal from either as "leave everything alone". Closing to
the tray is exactly such a refusal, so on its own it wedges the program shut:
neither the tray's Quit nor Ctrl-C can get out. `app.go` keeps a `quitting` flag
for that, and catches the interrupt itself so that Ctrl-C means what it says.

## When there is no microphone

Left to itself the page fails the way a page has to. `getUserMedia` rejects
inside the click that answered the call, the console pane gets a line saying
audio would not start, and the phone lands in an error state whose only exit is
a reload: the call button is disabled there, so a call that is still ringing
can no longer be answered. In a browser tab that is survivable. In a window
that spends its life in the tray it is not.

`audiobridge.js` is the app's answer, and the client puts it into the page
rather than the server serving it. It wraps `getUserMedia`, counts what
`enumerateDevices` will admit to, and does three things with that:

- A capture that fails becomes a notification in plain words. `NotFoundError`
  is nothing to record with, `NotReadableError` is another program holding the
  microphone, `NotAllowedError` is the system refusing. That notice is the only
  sign of the failure when the window is put away.
- An incoming call announced while the device list is empty says so in the
  notice itself, so the caller id is not the only thing you know before
  deciding whether to go and answer.
- The phone is put back on the line afterwards, through the page's own
  `setState`, so the button can be pressed again once the microphone is there.

The script goes in through `WindowExecJS` and is offered again every second,
because the window navigates from the loading page to the site and can reload
after that, and Wails reports neither. It stops at its first line once it is
in, so repeating the offer costs a guard. What it has to say comes back over
the same postMessage bridge the ring uses, and under the same origin rule.

There is no device picker, and adding one would be offering a choice the
webviews do not have; see below.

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

- `setSinkId`, which the page uses to choose an earpiece, is implemented in
  neither WKWebView nor WebKitGTK, so the page's output picker does nothing on
  macOS or Linux and both follow the system's own default. WebKitGTK offers no
  `audiooutput` devices from `enumerateDevices` either, so there is nothing to
  pick from in the first place.
- WebKitGTK names no capture device until capture has been allowed once, and
  offers a single unnamed stand-in for however many are plugged in. The app
  reads that as "there is at least one", which is all it needs, and leaves the
  choice of which one to the system.
- The Screen Wake Lock API is not implemented in WKWebView or WebKitGTK. On a
  desktop this mostly does not matter; a machine may still sleep mid-call if
  its own power settings say so.

## Layout

    main.go             window, options, and the site's address
    app.go              the reachability probe, the ring, and the notification
    audio.go            what to say when the microphone will not start
    audiobridge.js      the page's half of that, injected into the site
    tray.go             the tray icon, its menu, and the ringing icon
    menu.go             the macOS menu bar, and nothing on the other two
    mainthread_*.go     getting onto the main thread, which only macOS needs
    webview_linux.go    WebKitGTK: media-stream setting and permission handler
    webview_darwin.go   WKWebView: the media capture delegate method
    webview_windows.go  nothing to do, plus the autoplay flag
    frontend/dist/      the loading page, and only the loading page
    build/tray/         the two tray icons, idle and ringing
    scripts/release.sh  bump, build, tag, and publish to github
