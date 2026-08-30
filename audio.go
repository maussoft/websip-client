package main

import (
	"context"
	_ "embed"
	"sync"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// The client's half of what it knows about audio. The other half is
// audiobridge.js, which runs inside the page and is the only thing that can see
// a microphone at all: nothing out here is allowed near the webview's devices.
//
//go:embed audiobridge.js
var audioBridge string

const (
	// What the bridge says: how many microphones it can see, and separately the
	// times one would not start.
	audioStateEvent   = "audio:state"
	audioTroubleEvent = "audio:trouble"

	// One notice, replaced rather than stacked up, for whatever is wrong with
	// the audio at the moment.
	audioNotificationID = "audio-trouble"

	// How often the bridge is offered to the page. The window navigates from the
	// loading page to the site and can reload afterwards, and Wails reports
	// neither, so the offer is repeated instead. The script itself stops at its
	// first line once it is in, which is what makes that cheap.
	bridgeInterval = time.Second

	// The one thing worth saying twice, so that it reads the same wherever it
	// turns up.
	noMicrophone = "This computer has no microphone for the phone to use. " +
		"Plug one in, then try again."
)

// audioState is the whole of what the bridge reports. A count and not a list:
// until capture has been allowed once a webview names no devices and offers a
// single unnamed stand-in for all of them, so the only question it can answer
// honestly is whether there is anything there at all.
type audioState struct {
	Microphones int `json:"microphones"`
}

// audioTrouble is the microphone refusing, in the terms the web platform reports
// such things.
type audioTrouble struct {
	Name    string `json:"name"` // the DOMException name
	Message string `json:"message"`
}

type audio struct {
	ctx context.Context

	mu    sync.Mutex
	state audioState
	heard bool // whether the bridge has ever reported

	stop     chan struct{}
	stopOnce sync.Once
}

func newAudio() *audio {
	return &audio{stop: make(chan struct{})}
}

// start listens for the bridge and starts offering it the script.
func (a *audio) start(ctx context.Context) {
	a.ctx = ctx

	wruntime.EventsOn(ctx, audioStateEvent, a.onState)
	wruntime.EventsOn(ctx, audioTroubleEvent, a.onTrouble)

	go func() {
		tick := time.NewTicker(bridgeInterval)
		defer tick.Stop()
		for {
			select {
			case <-a.stop:
				return
			case <-tick.C:
				wruntime.WindowExecJS(a.ctx, audioBridge)
			}
		}
	}()
}

func (a *audio) shutdown() {
	a.stopOnce.Do(func() { close(a.stop) })
}

func (a *audio) onState(data ...interface{}) {
	var next audioState
	if !decodeEvent(data, &next) {
		return
	}

	a.mu.Lock()
	a.state, a.heard = next, true
	a.mu.Unlock()
}

// onTrouble is the microphone failing, which on a phone means failing inside the
// press of the answer button. All the page can say there is that audio would not
// start; this is where it is said why, and somewhere that a window put away in
// the tray does not hide.
func (a *audio) onTrouble(data ...interface{}) {
	var t audioTrouble
	if !decodeEvent(data, &t) {
		return
	}

	a.mu.Lock()
	state := a.state
	a.mu.Unlock()

	title, body := troubleWords(t, state)
	if err := wruntime.SendNotification(a.ctx, wruntime.NotificationOptions{
		ID:    audioNotificationID,
		Title: title,
		Body:  body,
	}); err != nil {
		wruntime.LogWarning(a.ctx, "could not report an audio problem: "+err.Error())
	}
}

// troubleWords turns a DOMException into something worth putting in front of
// somebody holding a phone that will not work. The names are the ones
// getUserMedia is specified to use; anything else falls through to what the
// webview said, which is at least true.
//
// The count is consulted because one of those names covers two problems: there
// is nothing to record with, and there is something but it will not record what
// a call needs. Only one of them is fixed by plugging something in.
func troubleWords(t audioTrouble, state audioState) (title, body string) {
	switch t.Name {
	case "NotFoundError", "DevicesNotFoundError":
		return "No microphone", noMicrophone
	case "OverconstrainedError":
		if state.Microphones == 0 {
			return "No microphone", noMicrophone
		}
		return "The microphone will not do",
			"The microphone this computer offers cannot record what a call needs."
	case "NotAllowedError", "PermissionDeniedError", "SecurityError":
		return "No access to the microphone",
			"The system is not letting the phone use the microphone. " +
				"Check its privacy settings."
	case "NotReadableError", "TrackStartError":
		return "The microphone is busy",
			"Something else on this computer is holding the microphone. " +
				"Close it, then try again."
	}
	return "Audio trouble", "The microphone could not be started: " + t.Message
}

// missingMicrophone reports that the page has looked and found nothing to record
// with. Only ever true once the bridge has spoken: before that the answer is
// that nobody has looked yet, which is not the same thing.
func (a *audio) missingMicrophone() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.heard && a.state.Microphones == 0
}
