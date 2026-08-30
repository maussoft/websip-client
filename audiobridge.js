// The page's half of what the client knows about audio, put there by the client
// rather than served with the page.
//
// The page is a phone that runs in a browser and it fails the way a page has to
// fail: inside the click that asked for the microphone, in a line of its own
// console. This app is not a browser tab, and a phone that is ringing in the
// tray with nobody looking at it needs somebody to say out loud that there is
// nothing to answer it with. So getUserMedia is wrapped here to report why it
// would not start, the device list is counted so that a call can be announced
// honestly, and the button the page turned off on its way into an error state
// is put back, because a phone you have to restart to try again is not one.
//
// Everything here wraps what the page already calls. The page is served from
// somewhere else and knows nothing about any of this, which is the point.
(() => {
  'use strict';

  // The client offers this script again every second, because a window that has
  // navigated or reloaded has thrown the last copy away and nothing in Wails
  // says when that happened. Every offer after the first stops here, having
  // first said again what it knows, so a client that restarted its own half
  // still gets an answer.
  if (window.__wacAudio) {
    window.__wacAudio.report();
    return;
  }

  // Wails' IPC is the webview's own postMessage bridge, and 'EE' is its
  // emit-an-event opcode: the same road the page's own ring notice travels.
  // Without it there is no client to talk to and nothing here is worth doing.
  const post = (() => {
    const chromeWebview = window.chrome && window.chrome.webview;
    if (chromeWebview && chromeWebview.postMessage) {
      return (m) => chromeWebview.postMessage(m);
    }
    const webkitHandler = window.webkit && window.webkit.messageHandlers &&
      window.webkit.messageHandlers.external;
    if (webkitHandler) return (m) => webkitHandler.postMessage(m);
    return null;
  })();
  if (!post) return;

  const emit = (name, payload) => {
    try {
      post('EE' + JSON.stringify({ name, data: [payload] }));
    } catch (e) {
      // A webview that will not take the message is not worth breaking the page
      // over: the phone in front of the user works perfectly well without it.
    }
  };

  const media = navigator.mediaDevices;
  if (!media || !media.getUserMedia) {
    emit('audio:state', { microphones: 0 });
    return;
  }

  // How many microphones the webview will admit to. Not which ones: until
  // capture has been allowed once a webview names none of them and offers a
  // single unnamed stand-in for the lot, which is a fine answer to the only
  // question being asked here.
  let microphones = 0;

  const report = () => emit('audio:state', { microphones });

  async function scan() {
    try {
      const found = await media.enumerateDevices();
      microphones = found.filter((d) => d.kind === 'audioinput').length;
    } catch (e) {
      microphones = 0;
    }
    report();
  }

  if (media.addEventListener) media.addEventListener('devicechange', scan);

  // revive puts the phone back on the line after audio would not start.
  //
  // The page turns its call button off while it starts, and when starting fails
  // it lands in an error state that only a reload leaves: the button stays off
  // and a call that is still ringing can no longer be answered. Its own state
  // machine is the way back, and the button underneath is the way back if some
  // later version of the page keeps that machine to itself.
  //
  // Deferred, because at the point the failure is seen the page has not handled
  // it yet, and the state it is about to move to is the one being undone.
  function revive() {
    setTimeout(() => {
      if (typeof window.setState === 'function') {
        window.setState('idle');
        return;
      }
      const button = document.getElementById('call');
      if (button) button.disabled = false;
    }, 0);
  }

  const nativeGetUserMedia = media.getUserMedia.bind(media);
  media.getUserMedia = async function (constraints) {
    try {
      return await nativeGetUserMedia(constraints);
    } catch (e) {
      // Only the microphone is this app's business, and only a request that
      // asked for one can have failed for want of one.
      if (constraints && constraints.audio) {
        emit('audio:trouble', {
          name: (e && e.name) || 'Error',
          message: (e && e.message) || String(e),
        });
        // The list is usually the reason, and it is the answer to whether the
        // next call should be announced as one that cannot be answered.
        scan();
        revive();
      }
      throw e;
    }
  };

  window.__wacAudio = { report, rescan: () => { scan(); } };

  scan();
})();
