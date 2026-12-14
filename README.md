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

The installer is made on Linux, see below. Windows 11 comes with the WebView2
runtime; on a machine without it the app offers to download it when it starts.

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

## Packages

    make deb     # dist/websip-client_<v>_amd64.deb
    make msi     # dist/websip-client_<v>_amd64.msi

Both are made on Linux. They need `dpkg-dev`, `wixl` and `msitools`.

The `.deb` has a menu entry and icons, and reads what it depends on from the
binary. Built on Ubuntu 24.04 it installs there, on Debian 13 and on anything
newer.

The `.msi` installs for one user, without admin rights, into
`%LOCALAPPDATA%\Programs\websip-client`. A newer one replaces an older one, and
ends the app first if it is running. Up to 1.0.7 the installer was an `.exe`
that installed for all users in `Program Files`. The `.msi` does not replace
that one, so remove it first under Installed apps.

`make msi SIGN=1` signs the binary and the installer with
[ssctl](https://github.com/mevdschee/simplysign-go) and the Certum certificate
of Maussoft B.V. The key stays in the Certum cloud, so run `ssctl login` first,
with a token from the SimplySign mobile app. The release script always signs,
and stops before it changes anything when `ssctl` is not logged in.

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
    websip-client_<v>_amd64.deb
    websip-client-<v>-windows-amd64.zip
    websip-client_<v>_amd64.msi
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

"Start on login" in the menu has a checkmark when it is on. The app is then
started with `--minimized`, which puts it in the tray without showing the
window. The setting is kept nowhere but in the login entry itself:

- Linux: `~/.config/autostart/websip-client.desktop`
- Windows: the value `websip-client` under
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`. Switched off in Task
  Manager, it shows as off in the menu too.
- macOS: `~/Library/LaunchAgents/io.github.mevdschee.websip-client.plist`

The entry has the path of the program in it, so after moving the program, turn
it off and on again. At login the network is often not up yet, so the loading
page tries again every ten seconds until the site answers.

The window comes back where it was put away. Windows and macOS see to that
themselves, an X11 window manager does not, so `webview_linux.go` remembers it.
Wayland does not let a program place its window.

The menu has a Restart too, because a window that is only ever put away keeps the
page it opened with, for days if need be. It loads that page again and ends a
call that is going on.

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

The page cannot ask for any of that. In a browser it announces a call by web
push, and a webview has no `PushManager` for that to go through. So
`bridge.js`, which the client puts into the page, passes on two things over the
webview's postMessage bridge:

- While a call is coming in, the page has who it is in `data-ringing` on its
  body, and `data-ringing-on` if it came in on the outside line. That becomes
  `phone:ring`.
- When a message or a missed call comes in that nobody is looking at, the page
  sends itself a `websip-notice` event. That becomes `phone:notice`, and a
  notification that says who it was and not what they wrote. Cancelling the
  event tells the page not to show a notification of its own.

Wails drops those messages unless the origin is named in
`BindingsAllowedOrigins`, which `main.go` sets to the one site and nothing else,
the same rule the microphone is handed out under.

The script goes in through `WindowExecJS`, and `bridge.go` offers it again
every second rather than once: the window navigates from the loading page to
the site and can reload after that, and Wails reports neither. It stops at its
first line when it is already in, which is what makes repeating it cost
nothing.

It also takes down the page's warning that calls only ring while it is open, and
its setting for push notifications. Both are right for a browser tab, but here
the close button puts the window in the tray and the page goes on running behind
it.

Wails asks `OnBeforeClose` before it will quit as well as before it will close a
window, and takes a refusal from either as "leave everything alone". Closing to
the tray is exactly such a refusal, so on its own it wedges the program shut:
neither the tray's Quit nor Ctrl-C can get out. `app.go` keeps a `quitting` flag
for that, and catches the interrupt itself so that Ctrl-C means what it says.

## When there is no microphone

`getUserMedia` rejects inside the click that answered the call, and the page
says so in its own window for a few seconds. That is easily missed in a window
that spends its life in the tray.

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
it stops what it had started and says what is wrong, and a call that is still
ringing can be answered on the next try.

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
  open, and `bridge.js` passes on what comes in.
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
    autostart.go        the --minimized flag, and what the login entries share
    autostart_*.go      the login entry of each platform
    menu.go             the macOS menu bar, and nothing on the other two
    webview_linux.go    WebKitGTK: the settings it ships off, permissions, position
    webview_darwin.go   WKWebView: the media capture delegate method
    webview_windows.go  nothing to do, plus the autoplay flag
    frontend/dist/      the loading page, and only the loading page
    build/tray/         the two tray icons, idle and ringing
    installer/          the Windows installer
    packaging/debian/   the Debian package
    scripts/release.sh  bump, build, tag, and publish to github
