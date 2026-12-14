package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ringEvent is a call coming in, and noticeEvent a message or a missed call that
// nobody was looking at. A page announces those by web push, which needs a push
// service behind the browser and so can never fire in a webview. The script the
// client puts in the page sends these instead; see bridge.js.
const (
	ringEvent   = "phone:ring"
	noticeEvent = "phone:notice"
)

// noticeNotificationID makes the latest of those take the place of the one
// before it.
const noticeNotificationID = "notice"

// ringNotificationID names the notice so that a call which stops ringing can
// take its own notice back down again.
const ringNotificationID = "incoming-call"

// ring is the state of the ringer, who is calling and, for a call from the
// telephone network, that it came in on the outside line. Both are in the words
// of the page, so that the notification and the window cannot disagree.
type ring struct {
	Ringing bool   `json:"ringing"`
	From    string `json:"from"`
	To      string `json:"to"`
}

// App holds the little that this program keeps for itself: the window it is
// driving, the address of the phone it is driving it to, and whether that phone
// is ringing at somebody who cannot currently see it.
type App struct {
	ctx    context.Context
	site   *url.URL
	client *http.Client
	audio  *audio

	// Closed once, by shutdown, to stop the goroutines that outlive a call.
	done     chan struct{}
	doneOnce sync.Once

	mu       sync.Mutex
	visible  bool // whether the window is up, as far as we have put it there
	lastRing ring // the last thing the page said about the ringer
	quitting bool // set once, by the tray's Quit, and never cleared
	trayUp   bool
	trayStop func()
}

func NewApp(site *url.URL, minimized bool) *App {
	app := &App{
		site: site,
		// The tray's toggle starts from a window that is up, unless the app
		// was started with the window put away.
		visible: !minimized,
		// A phone that cannot be reached should say so quickly rather than
		// leave the user staring at a spinner.
		client: &http.Client{Timeout: 8 * time.Second},
		done:   make(chan struct{}),
	}
	app.audio = newAudio()
	return app
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// A system webview hands out no microphone unless it is asked to. This
	// is per-platform and is the whole reason this app is not a bookmark.
	grantMicrophoneAccess(a.site.Hostname())

	wruntime.EventsOn(ctx, ringEvent, a.onRing)
	wruntime.EventsOn(ctx, noticeEvent, a.onNotice)

	if err := wruntime.InitializeNotifications(ctx); err != nil {
		wruntime.LogWarning(ctx, "notifications are unavailable: "+err.Error())
	}
	// Whatever it was about and whichever part of it was clicked, the answer is
	// the same: put the window in front of them.
	wruntime.OnNotificationResponse(ctx, func(wruntime.NotificationResult) {
		a.showWindow()
	})

	a.startTray()
	// Everything the page has to say arrives through the script the client puts
	// there, and it has to be put there again after every navigation.
	a.audio.listen(ctx)
	startBridge(ctx, a.done)
	a.catchInterrupt()
}

func (a *App) shutdown(ctx context.Context) {
	a.doneOnce.Do(func() { close(a.done) })
	a.stopTray()
	// Mostly for the Linux side, which is holding a DBus connection open.
	wruntime.CleanupNotifications(ctx)
}

// secondInstanceLaunch raises the phone that is already running instead of
// starting a second one that would register alongside it. With the window put
// away this is also how a second launch is meant to be used: as a way of asking
// for the window back. A launch that asks for no window does not get one.
func (a *App) secondInstanceLaunch(data options.SecondInstanceData) {
	if startMinimized(data.Args) {
		return
	}
	a.showWindow()
}

// closeToTray is what the window's close button does instead of ending the
// program. A phone that has been put away still has to be able to ring, so
// quitting lives in the tray menu now and nowhere else.
//
// Wails asks this before it will quit as well as before it will close a window,
// and takes true for "leave everything alone", so a plain refusal here would
// wedge the program shut: see quit.
func (a *App) closeToTray(_ context.Context) bool {
	a.mu.Lock()
	quitting := a.quitting
	a.mu.Unlock()

	if quitting {
		return false
	}

	a.hideWindow()
	return true
}

// showWindow brings the phone up from wherever it is: put away in the tray,
// minimised, or simply behind something else.
func (a *App) showWindow() {
	a.mu.Lock()
	a.visible = true
	a.mu.Unlock()

	restorePosition()
	wruntime.Show(a.ctx)
	// On macOS the line above brings back an application that was hidden, and
	// not a window that has never been shown.
	wruntime.WindowShow(a.ctx)
	wruntime.WindowUnminimise(a.ctx)
}

func (a *App) hideWindow() {
	a.mu.Lock()
	a.visible = false
	a.mu.Unlock()

	rememberPosition()
	wruntime.Hide(a.ctx)
}

// reload gets the page from the server again, which a window that is only ever
// put away would otherwise never do. It ends a call that is going on.
//
// It is WindowReloadApp and not WindowReload, because the latter calls a script
// of Wails that the site does not have. This goes by way of the loading page,
// which also says so when the site cannot be reached.
func (a *App) reload() {
	wruntime.WindowReloadApp(a.ctx)
	a.showWindow()
}

// toggleWindow is what clicking the tray icon does. Every hiding and showing in
// this program goes through the two above, so the flag they keep is a good
// enough answer to a question Wails will not answer itself.
func (a *App) toggleWindow() {
	a.mu.Lock()
	visible := a.visible
	a.mu.Unlock()

	if visible {
		a.hideWindow()
		return
	}
	a.showWindow()
}

// catchInterrupt makes Ctrl-C mean what it says.
//
// Wails hooks the interrupt itself and answers it by asking OnBeforeClose,
// which is the one thing standing between this program and the exit, so on its
// own it only puts the window away. Listening here as well is what marks the
// signal as a real request to go. Go delivers a signal to every listener, so
// both run: if Wails wins the race its refusal costs nothing, because this
// follows it with a quit that is no longer refused.
func (a *App) catchInterrupt() {
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-interrupt
		a.quit()
	}()
}

// quit is the tray's Quit, and the only way out of the program now that the
// window's own close button no longer is one. It has to say so first, because
// Quit is refused by the very OnBeforeClose that keeps the window alive.
func (a *App) quit() {
	a.mu.Lock()
	a.quitting = true
	a.mu.Unlock()

	wruntime.Quit(a.ctx)
}

// onRing is the page telling us its ringer changed.
func (a *App) onRing(data ...interface{}) {
	var r ring
	if !decodeEvent(data, &r) {
		return
	}

	a.mu.Lock()
	changed := r != a.lastRing
	wasRinging := a.lastRing.Ringing
	a.lastRing = r
	a.mu.Unlock()
	if !changed {
		return
	}

	a.setTrayRinging(r.Ringing, r.From)

	// A phone ringing where nobody can see it is the thing this all exists to
	// avoid, so the window comes up with the call. Only on the way into
	// ringing: a caller id that lands late must not tear the window back in
	// front of whatever the user has since put over it. Show is
	// gtk_window_present on Linux, which raises and focuses; a window manager
	// that refuses to hand over focus still leaves the notice to click.
	if r.Ringing && !wasRinging {
		a.showWindow()
	}

	if !r.Ringing {
		wruntime.RemoveNotification(a.ctx, ringNotificationID)
		return
	}

	// A caller id that lands after the ring has already been announced replaces
	// the notice rather than standing a second one next to it. The page holds
	// the event back for a moment to make this rare, but a network that sends
	// the name late can still get here.
	if wasRinging {
		wruntime.RemoveNotification(a.ctx, ringNotificationID)
	}

	// The caller id is the whole point of the notice. A window that is put away
	// in the tray shows none of the page's own ringing, so this is all the user
	// gets to decide whether to come and answer it.
	body := ringBody(r)

	// And if there is nothing to answer it with, that is worth knowing before
	// the button is pressed rather than after. All the page can say once the
	// press has failed is that audio would not start.
	if a.audio.missingMicrophone() {
		body += "\nNo microphone found, so this call cannot be answered."
	}

	if err := wruntime.SendNotification(a.ctx, wruntime.NotificationOptions{
		ID:    ringNotificationID,
		Title: "Incoming phone call",
		Body:  body,
	}); err != nil {
		wruntime.LogWarning(a.ctx, "could not announce the call: "+err.Error())
	}
}

// notice is something to tell that is not a call: who, and not what they said,
// because the system may keep its notifications.
type notice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (a *App) onNotice(data ...interface{}) {
	var n notice
	if !decodeEvent(data, &n) || n.Title == "" {
		return
	}
	wruntime.RemoveNotification(a.ctx, noticeNotificationID)
	if err := wruntime.SendNotification(a.ctx, wruntime.NotificationOptions{
		ID: noticeNotificationID, Title: n.Title, Body: n.Body,
	}); err != nil {
		wruntime.LogWarning(a.ctx, "could not announce a message: "+err.Error())
	}
}

// decodeEvent unpacks what a page sent over the bridge. Wails hands the payload
// back as whatever JSON.parse made of it, so it goes back through JSON rather
// than being picked apart by hand.
func decodeEvent(data []interface{}, into interface{}) bool {
	if len(data) == 0 {
		return false
	}
	raw, err := json.Marshal(data[0])
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, into) == nil
}

// ringBody is who is calling and where they rang, laid out so that the two can
// be told apart at a glance on a notice that is read in a hurry.
func ringBody(r ring) string {
	from := r.From
	if from == "" {
		from = "unknown"
	}
	body := "from: " + from
	if r.To != "" {
		body += "\nto: " + r.To
	}
	return body
}

// SiteStatus is the answer the loading page waits for.
type SiteStatus struct {
	URL   string `json:"url"`
	Error string `json:"error"`
}

// CheckSite reports whether the phone is answering, and is bound so that the
// loading page can ask before it hands the window over to it. The probe runs
// here rather than in the page because a fetch from the app's own scheme is
// opaque to it: it would learn that something failed but never what, and the
// webview's own error page is the thing this is meant to replace.
func (a *App) CheckSite() SiteStatus {
	status := SiteStatus{URL: a.site.String()}

	req, err := http.NewRequestWithContext(a.ctx, http.MethodGet, a.site.String(), nil)
	if err != nil {
		status.Error = err.Error()
		return status
	}

	res, err := a.client.Do(req)
	if err != nil {
		status.Error = fmt.Sprintf("Could not reach %s.", a.site.Host)
		return status
	}
	defer res.Body.Close()

	if res.StatusCode >= 400 {
		status.Error = fmt.Sprintf("%s answered %s.", a.site.Host, res.Status)
	}
	return status
}

// retryDelay is how long the loading page leaves between two tries.
const retryDelay = 10 * time.Second

// WaitToRetry comes back when the loading page should try the site again.
func (a *App) WaitToRetry() {
	select {
	case <-time.After(retryDelay):
	case <-a.done:
	}
}
