//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework WebKit

#import <Foundation/Foundation.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <string.h>

// WKPermissionDecision and WKMediaCaptureType only exist in the macOS 12 SDK
// and later. Spelling their values out keeps this compiling against an older
// one; the delegate method is looked up by name at runtime either way.
enum { decisionPrompt = 0, decisionGrant = 1, decisionDeny = 2 };
enum { captureCamera = 0, captureMicrophone = 1, captureCameraAndMicrophone = 2 };

static char allowedHost[256];

// WKWebView asks its UI delegate before it opens a capture device, and
// refuses outright when the delegate has no answer, which is the state Wails
// leaves it in. WKSecurityOrigin names the page doing the asking, so unlike
// the GTK side this can be checked exactly.
static void grantMediaCapture(id self, SEL _cmd, WKWebView *webView, WKSecurityOrigin *origin,
                              WKFrameInfo *frame, NSInteger type, void (^decisionHandler)(NSInteger)) {
    BOOL ours = NO;
    if (origin != nil) {
        const char *protocol = [[origin protocol] UTF8String];
        const char *host = [[origin host] UTF8String];
        ours = protocol != NULL && host != NULL &&
               strcmp(protocol, "https") == 0 &&
               strcmp(host, allowedHost) == 0;
    }
    // A phone has no camera, so a request for one is refused even from the
    // site itself.
    decisionHandler(ours && type == captureMicrophone ? decisionGrant : decisionDeny);
}

static void grant_microphone_access(const char *host) {
    strlcpy(allowedHost, host, sizeof(allowedHost));

    // WailsContext is the WKUIDelegate Wails installs. Adding the method to
    // it is the only seam available: replacing the delegate would take the
    // rest of the app's behaviour with it.
    Class context = objc_getClass("WailsContext");
    if (context == NULL) {
        return;
    }
    SEL selector = NSSelectorFromString(
        @"webView:requestMediaCapturePermissionForOrigin:initiatedByFrame:type:decisionHandler:");
    if (class_getInstanceMethod(context, selector) != NULL) {
        return; // a later Wails answers for itself; leave it alone
    }
    // v@:@@@q@? - returns void, takes self, _cmd, the view, the origin, the
    // frame, an NSInteger and a block.
    class_addMethod(context, selector, (IMP)grantMediaCapture, "v@:@@@q@?");
}
*/
import "C"

import "unsafe"

// grantMicrophoneAccess teaches the WKWebView to answer a getUserMedia call
// from host. macOS will still put its own microphone prompt in front of the
// user the first time, which is what NSMicrophoneUsageDescription is for.
func grantMicrophoneAccess(host string) {
	cHost := C.CString(host)
	defer C.free(unsafe.Pointer(cHost))
	C.grant_microphone_access(cHost)
}

// rememberPosition and restorePosition have nothing to do on macOS, which
// shows a window where it was hidden.
func rememberPosition() {}
func restorePosition()  {}
