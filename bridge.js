// The page's half of this client, put there by the client rather than served
// with the page.
//
// The site is a telephone that runs in a browser, and it says what a browser
// lets it say. A call arrives as a web push that a service worker turns into a
// notification, and a microphone that will not start is a line in the page's
// own console pane. Neither of those reaches anybody here: a webview has no
// push service behind it, so that notification can never fire, and a window
// that spends its life in the tray has no console pane anyone is looking at.
// The page knows about the first of the two and says so in its own window,
// which is all a page can do about it.
//
// So the client watches instead. Nothing below asks the page for anything: the
// ring is read off what the page has already painted, and the microphone is
// watched by wrapping the call the page was going to make anyway. The site is
// served from somewhere else and knows nothing about any of this, which is the
// point.
(() => {
  'use strict';

  // The client offers this script again every second, because a window that has
  // navigated or reloaded has thrown the last copy away and nothing in Wails
  // says when that happened. Every offer after the first stops here, having
  // first said again what it knows, so a client that restarted its own half
  // still gets an answer.
  if (window.__wacBridge) {
    window.__wacBridge.report();
    return;
  }

  // Wails' IPC is the webview's own postMessage bridge, and 'EE' is its
  // emit-an-event opcode. It is a platform API rather than anything the page
  // was served with, which is the only reason it is reachable from this origin
  // at all. Without it there is no client to talk to.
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
      // over: the telephone in front of the user works perfectly well without.
    }
  };

  // --------------------------------------------------------------- the ring --

  // What a ringing telephone looks like from the outside: the call key wears a
  // 'ring' class while a call is coming in and at no other time, and the status
  // line says who it is. Both are the page's own doing and neither is there for
  // this, which is what makes them safe to read. There is nothing to keep in
  // step with a page that has never heard of this client.
  let ringing = false;
  let ringFrom = '';
  let ringTo = '';
  let ringTimer = null;

  // whoIsCalling pulls the two halves of a call out of the status line, which
  // reads 'incoming on <line>: <caller>'. A handset can be more than one
  // telephone at once, so which line was rung is half of knowing whether to go
  // and answer it.
  //
  // callLabel is the page's own rendering of a caller id out of a name and a
  // number, and a plain function declaration in a plain script, so it is
  // reachable from here. It is worth having: the status line ends with exactly
  // that string, which makes it an anchor to split on rather than a guess about
  // where a name stops and a number starts.
  function whoIsCalling() {
    const said = document.getElementById('status-text');
    const text = said ? said.textContent : '';

    let from = '';
    if (typeof window.callLabel === 'function') {
      try {
        from = String(window.callLabel());
      } catch (e) {
        // Then the line itself has to be split, below.
      }
    }

    let head = '';
    if (from && text.endsWith(': ' + from)) {
      head = text.slice(0, -(from.length + 2));
    } else {
      const colon = text.indexOf(': ');
      from = colon === -1 ? '' : text.slice(colon + 2);
      head = colon === -1 ? '' : text.slice(0, colon);
    }

    // What is left of the line is 'incoming on <line>', and only the line is
    // wanted. The first ' on ' is the page's, any later one belongs to a line
    // that has been given a name with ' on ' in it.
    const on = head.indexOf(' on ');
    return { from, to: on === -1 ? '' : head.slice(on + 4) };
  }

  function readRing() {
    const key = document.getElementById('call');
    const now = !!key && key.classList.contains('ring');
    const who = now ? whoIsCalling() : { from: '', to: '' };
    if (now === ringing && who.from === ringFrom && who.to === ringTo) return;

    ringing = now;
    ringFrom = who.from;
    ringTo = who.to;

    // A telephone call is painted as a ringing key a moment before its caller
    // id arrives, so this waits for the name to catch up rather than announcing
    // nobody and correcting itself.
    if (ringTimer) clearTimeout(ringTimer);
    ringTimer = setTimeout(sendRing, 120);
  }

  function sendRing() {
    ringTimer = null;
    emit('phone:ring', { ringing, from: ringFrom, to: ringTo });
  }

  // Both elements are in the page as it is served, so this arms on the first
  // turn in practice. The retry is for the one case where it would not: an
  // offer of this script that lands while the page is still parsing.
  function watchRing(attempts) {
    const key = document.getElementById('call');
    const said = document.getElementById('status-text');
    if (!key || !said) {
      if (attempts > 0) setTimeout(() => watchRing(attempts - 1), 250);
      return;
    }
    const watcher = new MutationObserver(readRing);
    watcher.observe(key, { attributes: true, attributeFilter: ['class'] });
    watcher.observe(said, { childList: true, characterData: true, subtree: true });
    readRing();
  }

  // ------------------------------------------------------- the push warning --

  // The page warns that closing it stops the phone ringing, and for a browser
  // tab that is true. What it is missing is PushManager: the webview has the
  // service worker and it has the Notification constructor, so the one piece
  // absent is the one that reaches a page which is not running.
  //
  // Which is the piece this client does not need. Its close button puts the
  // window in the tray and leaves the page running behind it with its socket
  // up, and the ring leaves as a notification the client sends itself. So the
  // warning comes down rather than being left to worry somebody about
  // something that cannot happen here.
  //
  // A stylesheet rather than the hidden attribute, because the page sets that
  // one on every render and this is not an argument worth having.
  function hidePushWarning() {
    const style = document.createElement('style');
    style.textContent = '#push-warn { display: none !important; }';
    document.head.appendChild(style);
  }

  // --------------------------------------------------------- the microphone --

  const media = navigator.mediaDevices;

  // How many microphones the webview will admit to. Not which ones: until
  // capture has been allowed once a webview names none of them and offers a
  // single unnamed stand-in for the lot, which is a fine answer to the only
  // question being asked here.
  let microphones = 0;

  function report() {
    emit('audio:state', { microphones });
    emit('phone:ring', { ringing, from: ringFrom, to: ringTo });
  }

  async function scan() {
    if (!media) return;
    try {
      const found = await media.enumerateDevices();
      microphones = found.filter((d) => d.kind === 'audioinput').length;
    } catch (e) {
      microphones = 0;
    }
    report();
  }

  if (media && media.getUserMedia) {
    const nativeGetUserMedia = media.getUserMedia.bind(media);
    media.getUserMedia = async function (constraints) {
      try {
        return await nativeGetUserMedia(constraints);
      } catch (e) {
        // Only the microphone is this client's business, and only a request
        // that asked for one can have failed for want of one. The page puts
        // itself back on the line afterwards, so there is nothing to undo.
        if (constraints && constraints.audio) {
          emit('audio:trouble', {
            name: (e && e.name) || 'Error',
            message: (e && e.message) || String(e),
          });
          // The list is usually the reason, and it is the answer to whether the
          // next call should be announced as one that cannot be answered.
          scan();
        }
        throw e;
      }
    };
  }

  if (media && media.addEventListener) media.addEventListener('devicechange', scan);

  window.__wacBridge = { report, rescan: () => { scan(); } };

  hidePushWarning();
  watchRing(40);
  scan();
})();
