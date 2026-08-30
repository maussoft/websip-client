package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App holds the little that this program keeps for itself: the window it is
// driving and the address of the phone it is driving it to.
type App struct {
	ctx    context.Context
	site   *url.URL
	client *http.Client
}

func NewApp(site *url.URL) *App {
	return &App{
		site: site,
		// A phone that cannot be reached should say so quickly rather than
		// leave the user staring at a spinner.
		client: &http.Client{Timeout: 8 * time.Second},
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// A system webview hands out no microphone unless it is asked to. This
	// is per-platform and is the whole reason this app is not a bookmark.
	grantMicrophoneAccess(a.site.Hostname())
}

func (a *App) shutdown(_ context.Context) {}

// secondInstanceLaunch raises the phone that is already running instead of
// starting a second one that would register alongside it.
func (a *App) secondInstanceLaunch(_ options.SecondInstanceData) {
	wruntime.WindowUnminimise(a.ctx)
	wruntime.Show(a.ctx)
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
