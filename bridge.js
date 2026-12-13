// The page's half of this client, put there by the client rather than served
// with the page.
//
// The site is a messenger that runs in a browser, and it can do what a browser
// lets it. A call or a message that comes in while nobody is looking is shown
// by a service worker, on a web push. None of that reaches anybody here: a
// webview has no push service behind it, so the notification can never fire.
//
// So the client does the telling. The page says on its body who is calling, and
// sends an event for anything else it wants somebody to know. The microphone is
// watched by wrapping the call the page was going to make anyway.
(() => {
  'use strict';

  // The client offers this script again every second, because a window that has
  // navigated or reloaded has thrown the last copy away and nothing in Wails
  // says when that happened. Every offer after the first stops here, having
  // first said again what it knows, so a client that restarted its own half
  // still gets an answer.
  if (!document.body) return; // too early, and there will be another offer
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
      // over: the messenger in front of the user works perfectly well without.
    }
  };

  // --------------------------------------------------------------- the ring --

  // While a call is coming in the page has who it is in data-ringing on its body,
  // and what they called in data-ringing-on if that is the outside line.
  const ring = () => {
    const { ringing, ringingOn } = document.body.dataset;
    return { ringing: ringing !== undefined, from: ringing || '', to: ringingOn || '' };
  };
  const sendRing = () => emit('phone:ring', ring());

  function watchRing() {
    new MutationObserver(sendRing).observe(document.body, {
      attributes: true, attributeFilter: ['data-ringing', 'data-ringing-on'],
    });
  }

  // ------------------------------------------------- messages, missed calls --

  // The page sends this when something came in that nobody is looking at. Taking
  // it is what keeps the page from showing a notification as well, in a webview
  // that does have them.
  addEventListener('websip-notice', (e) => {
    e.preventDefault();
    emit('phone:notice', { title: e.detail.title, body: e.detail.body });
  });

  // ------------------------------------------------------- the push warning --

  // The page warns that calls only ring while it is open. For a browser tab that
  // is true, but the close button here puts the window in the tray and leaves
  // the page running behind it. So the warning comes down, and so does the
  // setting, which is about a push this client does not need.
  //
  // A stylesheet rather than the hidden attribute, because the page sets that
  // one on every render.
  function hidePushWarning() {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync('#push-banner, .row:has(> #set-push) { display: none !important; }');
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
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
    sendRing();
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
  watchRing();
  scan();
})();
