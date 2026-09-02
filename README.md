# websip-client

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

The result is `build/bin/websip-client.app`. An unsigned build runs locally but
Gatekeeper will stop it on anyone else's machine. To distribute it, sign with
the hardened runtime and the entitlements in `build/darwin/entitlements.plist`,
then notarise:

    codesign --deep --force --options runtime \
      --entitlements build/darwin/entitlements.plist \
      --sign "Developer ID Application: ..." build/bin/websip-client.app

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

    websip-client-<v>-linux-amd64-webkit4.1.tar.gz
    websip-client-<v>-windows-amd64.zip
    websip-client-<v>-windows-amd64-installer.exe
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
then on the close button only puts it away again, a left click on the icon
toggles the window, and the right button opens the menu, which is where quitting
lives. A phone that has been closed still has to be able to ring, which is the
whole reason for the arrangement.

Wails v2 has no tray of its own, so that part is `fyne.io/systray`. It is pure
Go on Windows and Linux, a Win32 notification icon and a DBus
StatusNotifierItem respectively, so it costs the Windows cross-build nothing.
Only macOS needs cgo there, and a Mac build is native anyway. On Linux the icon
needs a StatusNotifierItem host: KDE and XFCE have one, and GNOME needs the
AppIndicator extension.

Wails is already running the main loop, and none of the three trays go up
beside one the same way, so there is a `tray_*.go` each. Linux is a DBus object
and cares about none of this. macOS builds its status item in AppKit, which
only the main thread may touch. Windows is a hidden window with an icon
pointed at it, and Win32 hands a window's messages to the thread that made it,
so the window and the loop reading for it have to be one pinned thread: split
across two, as the external-loop form leaves them, the icon appears and updates
but no click on it is ever read.

When a call arrives the window is raised, a notification goes up carrying the
caller id, and the tray icon and its tooltip turn amber. The notification is
clickable and brings the window up too, for the window managers that will not
let an application take focus for itself.

The page cannot ask for any of that. It announces a call the way a web page
does, as a push its service worker turns into a notification, and a webview has
no `PushManager` for that to go through. It has the service worker and it has
the `Notification` constructor; the one piece missing is the one that reaches a
page which is not running. The page knows, and says so in its own window, which
is all a page can do about it.

So the client reads the ring off what the page has already painted. The call
key wears a `ring` class while a call is coming in and at no other time, and
the status line reads `incoming on <line>: <caller>`; `bridge.js` watches both
and raises a `phone:ring` event of its own over the webview's postMessage
bridge, which is a platform API and so is reachable from any page the webview
has loaded. Wails drops that message unless the origin is named in
`BindingsAllowedOrigins`, which `main.go` sets to the one site and nothing
else, the same rule the microphone is handed out under.

The notice carries both halves of that line, as `from:` and `to:`. A handset
can be several telephones at once, so which line was rung is half of knowing
whether a call is worth getting up for. The caller id is split off the status
line using the page's own `callLabel` as the anchor, which is exact where
guessing where a name ends and a number begins would not be.

Reading rather than asking is the point. Nothing on the server knows this
client exists, and both halves are the page's own rendering, so the
notification and the window cannot disagree about a call they are both
describing. A call is painted as a ringing key a moment before its caller id
lands, so the event is held back for that moment rather than announcing nobody
and correcting itself.

The script goes in through `WindowExecJS`, and `bridge.go` offers it again
every second rather than once: the window navigates from the loading page to
the site and can reload after that, and Wails reports neither. It stops at its
first line when it is already in, which is what makes repeating it cost
nothing.

It also takes the page's warning about that down. "This phone will stop ringing
when you close it" is true of a browser tab and not of this window: the close
button puts it in the tray, the page goes on running behind it with its socket
up, and the ring still arrives. Leaving the notice up would be worrying
somebody about something that cannot happen here.

Wails asks `OnBeforeClose` before it will quit as well as before it will close a
window, and takes a refusal from either as "leave everything alone". Closing to
the tray is exactly such a refusal, so on its own it wedges the program shut:
neither the tray's Quit nor Ctrl-C can get out. `app.go` keeps a `quitting` flag
for that, and catches the interrupt itself so that Ctrl-C means what it says.

## When there is no microphone

`getUserMedia` rejects inside the click that answered the call, and all the
page can say about it is a line in its own console pane. That is fine in a
browser tab and no use at all in a window that spends its life in the tray,
where nobody is looking at the pane.

So `bridge.js` wraps `getUserMedia` too, and counts what `enumerateDevices`
will admit to. Two things come of that:

- A capture that fails becomes a notification in plain words. `NotFoundError`
  is nothing to record with, `NotReadableError` is another program holding the
  microphone, `NotAllowedError` is the system refusing. That notice is the only
  sign of the failure when the window is put away.
- An incoming call announced while the device list is empty says so in the
  notice itself, so the caller id is not the only thing you know before
  deciding whether to go and answer.

Putting the phone back afterwards is the page's own doing and needs no help:
`bringUpAudio` catches, stops what it started and renders again, so the call
key comes back and a call that is still ringing can be answered on the next
try.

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

## WebTransport

WebKitGTK compiles WebTransport in and leaves it switched off. The feature is
marked testable rather than stable, so nothing turns it on for you, and a
feature that is off is a global that is not there for a page to find. So
`webview_linux.go` turns it on, by walking the feature list and asking for it
by identifier, next to the two switches the microphone needs. The switch is
guarded on WebKitGTK 2.42, which is where that API arrives.

Whether the site uses it is the site's business; this only stops the webview
being the reason it cannot try. What has been shown is that `WebTransport`
goes from `undefined` to a constructor, on a view whose settings are changed
before it navigates, which is the arrangement here. No session has been made
against a real server. WebView2 is Chromium and has had WebTransport since
Chrome 97, so Windows needs nothing; WKWebView has not been checked.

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
- There is no `PushManager` in a webview, so the page's own way of hearing
  about a call it is not open for does not exist. It does not have to: the
  window closes to the tray rather than going away, so the page is always
  open, and `bridge.js` reads the ring off it.
- The Screen Wake Lock API is not implemented in WKWebView or WebKitGTK. On a
  desktop this mostly does not matter; a machine may still sleep mid-call if
  its own power settings say so.

## Layout

    main.go             window, options, and the site's address
    app.go              the reachability probe, the ring, and the notification
    audio.go            what to say when the microphone will not start
    bridge.go           keeping the page supplied with the script below
    bridge.js           the page's half of the client, injected into the site
    tray.go             the tray icon, its menu, and the ringing icon
    tray_*.go           putting that icon up beside a loop Wails is running
    menu.go             the macOS menu bar, and nothing on the other two
    webview_linux.go    WebKitGTK: the settings it ships off, and permissions
    webview_darwin.go   WKWebView: the media capture delegate method
    webview_windows.go  nothing to do, plus the autoplay flag
    frontend/dist/      the loading page, and only the loading page
    build/tray/         the two tray icons, idle and ringing
    scripts/release.sh  bump, build, tag, and publish to github
