//go:build windows

package main

import "os"

func init() {
	// The page rings for an incoming call, which on a window nobody has
	// touched yet is autoplay as far as Chromium is concerned. This has to be
	// set before Wails creates the WebView2 environment, so it goes here
	// rather than in startup.
	const flag = "--autoplay-policy=no-user-gesture-required"
	if existing := os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS"); existing != "" {
		os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", existing+" "+flag)
	} else {
		os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", flag)
	}
}

// grantMicrophoneAccess has nothing to do on Windows: Wails already puts
// WebView2 into CoreWebView2PermissionStateAllow, so getUserMedia is answered
// without a prompt. Windows' own microphone privacy setting still applies.
func grantMicrophoneAccess(host string) {}

// rememberPosition and restorePosition have nothing to do on Windows, which
// shows a window where it was hidden.
func rememberPosition() {}
func restorePosition()  {}
