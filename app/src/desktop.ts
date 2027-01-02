// desktop.ts: the app in Ringil's own window (the desktop build, Wails):
// the window has no system frame, and the app draws its title bar.
//
// The window's native channel is there only in that window: it tells the
// app it is the desktop app, and carries its gestures (drag, resize) to
// Wails, which takes them from the page's main frame only.

import { api } from "./api";
import { nativeDragEvent, nativeDropEvent } from "./nativeDrop";
import { writtenLanguage } from "./writtenLanguage";

type Post = (message: string) => void;

// post is the window's native channel, when the app is in the window.
function nativePost(): Post | undefined {
  if (typeof window === "undefined") return undefined; // a test, no page
  const w = window as unknown as {
    chrome?: { webview?: { postMessage?: (m: string) => void } };
    webkit?: {
      messageHandlers?: { external?: { postMessage?: (m: string) => void } };
    };
  };
  const win = w.chrome?.webview;
  if (win?.postMessage) return (m) => win.postMessage!(m);
  const ext = w.webkit?.messageHandlers?.external;
  if (ext?.postMessage) return (m) => ext.postMessage!(m);
  return undefined;
}

const post = nativePost();

// windows: WebView2's channel; there the frameless window has no borders
// of its own (GTK's frame and the Mac's resize the window themselves).
const windows =
  typeof window !== "undefined" &&
  (window as unknown as { chrome?: { webview?: unknown } }).chrome?.webview !==
    undefined;

// preview: the title bar drawn in a browser too, to see it while
// developing (localStorage "ringil.desktopPreview" = "1"); its buttons
// do nothing there.
export const preview =
  typeof localStorage !== "undefined" &&
  localStorage.getItem("ringil.desktopPreview") === "1";

// native: the page is the desktop window's, whose host gives the system's
// dialogs (a folder chosen there: the window gives the page none, 08/12).
export const native = post !== undefined;

// desktop: the app draws the window's title bar.
export const desktop = post !== undefined || preview;

// mac: the system is the Mac (its keys).
export const mac =
  typeof navigator !== "undefined" && /Mac/.test(navigator.platform);

// devLook: the developer mode of the app's menu (16/12, Antonio): the
// Mac's window seen from any system, its three buttons drawn where the
// Mac puts them, to see the spaces as they are there; the keys stay the
// system's. Kept in this browser (localStorage "ringil.devLook").
export const devLook =
  !mac &&
  typeof localStorage !== "undefined" &&
  localStorage.getItem("ringil.devLook") === "mac";

// setDevLook changes it: the page starts again, as the frame is read once
export function setDevLook(look: string) {
  if (look === "mac") localStorage.setItem("ringil.devLook", "mac");
  else localStorage.removeItem("ringil.devLook");
  location.reload();
}

// macFrame: the Mac's window: its own three buttons stay, at the top left;
// elsewhere the app draws minimise, maximise and close at the top right.
export const macFrame = mac || devLook;

function send(message: string) {
  post?.(message);
}

// key: the window's, which its address carries in once (ringil puts it
// on the sign-in link, with the page to open where one fallen was): with it
// the page asks to be signed in again when its session ends; kept for the
// tab's reloads, gone from the address.
// An artifact's frame reaches the channel too, but never reads it.
const keyName = "ringil.desktopKey";
// started: the window opens the app for the first time, with nothing to
// come back to
export let started = false;
const key = (() => {
  if (typeof location === "undefined" || !post) return "";
  const m = /^#ringil-desktop=([A-Za-z0-9]+)(?:&to=(%2F.*))?$/.exec(
    location.hash,
  );
  if (m) {
    sessionStorage.setItem(keyName, m[1]);
    started = !m[2];
    const fallback = location.pathname + location.search;
    let to = fallback;
    if (m[2]) {
      try {
        const decoded = decodeURIComponent(m[2]);
        if (decoded.startsWith("/") && !decoded.startsWith("//")) to = decoded;
      } catch {
        // malformed percent-encoding: stay on the current path
      }
    }
    try {
      history.replaceState(history.state, "", to);
    } catch {
      try {
        history.replaceState(history.state, "", fallback);
      } catch {
        // leave the URL as it is
      }
    }
  }
  return sessionStorage.getItem(keyName) ?? "";
})();

// inWindow: the app is in Ringil's own window, signed in by it (no
// session of its own to end).
export const inWindow = key !== "";

// signInAgain asks the window for a new session (it reloads, signed in);
// false outside the window, or when asked a moment ago (refused again at
// once: the signed-out page then, never a loop; ringil bounds it too).
// This page asked already: the other requests refused with it wait for
// the same reload (audit 11/12: the second one showed the signed-out
// page meanwhile); none in waitReload, the page says what to do.
const askedName = "ringil.desktopSignInAsked";
const waitReload = 5_000;
let asking = false;
export function signInAgain() {
  if (!key) return false;
  if (asking) return true;
  const was = Number(sessionStorage.getItem(askedName) ?? 0);
  if (Date.now() - was < 60_000) return false;
  sessionStorage.setItem(askedName, String(Date.now()));
  asking = true;
  send("ringil:signin:" + key);
  setTimeout(() => {
    window.dispatchEvent(new CustomEvent("signedout", { detail: "stuck" }));
  }, waitReload);
  return true;
}

// printPage prints the page with the system's own dialog (a Canvas's
// Print, 18/12, Antonio): asked of the window, which the Mac's needs
// (its web view prints nothing by itself); in a browser, the browser's.
export function printPage() {
  if (key && post) send("ringil:print:" + key);
  else window.print();
}

// signInStuck: the reload asked never came (ringil could not make a
// link): the signed-out page now.
export function signInStuck(e: Event) {
  return (e as CustomEvent).detail === "stuck";
}

// windowAction: the title bar's buttons, through Ringil's API (the
// session's, from the app's own page: never from an artifact's frame,
// which the window's channel would let through).
const act = (action: string) => () => {
  api(`/v1/window/${action}`, "POST").catch(() => {}); // a window gone: nothing to do
};
// hasWindowButtons: the serve the window shows has its buttons (one in
// this process); another process's leaves the system's title bar.
export function hasWindowButtons() {
  if (preview) return Promise.resolve(true);
  return api("/v1/window").then(
    () => true,
    () => false,
  );
}

export const windowAction = {
  minimise: act("minimise"),
  maximise: act("maximise"),
  close: act("close"),
};

// interactive: the press is on a control, which keeps it (never a drag).
function interactive(target: EventTarget | null) {
  return (
    target instanceof Element &&
    target.closest(
      "button, a, input, textarea, select, summary, [role=menu], [contenteditable=true], .no-drag",
    ) !== null
  );
}

// dragFrom makes a bar the window's: pressed on its empty part it moves
// the window, and twice it maximises or restores it (as a system frame).
export function dragFrom(e: React.MouseEvent) {
  if (e.button !== 0 || interactive(e.target)) return;
  // the drag takes the press, and the click that closed an open menu with
  // it: closed here (13/12, the title's menu stayed open on the bar)
  document
    .querySelectorAll<HTMLDetailsElement>(".conversation-menu[open]")
    .forEach((d) => (d.open = false));
  if (e.detail === 2) send("wails:drag:doubleclick");
  else send("wails:drag");
}

// edge: how near the window's border a press resizes it, in pixels.
const edge = 6;

// edgeAt is the border under the pointer ("n", "se", ...), or "".
function edgeAt(x: number, y: number) {
  const v = y < edge ? "n" : y > innerHeight - edge ? "s" : "";
  const h = x < edge ? "w" : x > innerWidth - edge ? "e" : "";
  return v + h;
}

const cursors: Record<string, string> = {
  n: "ns-resize",
  s: "ns-resize",
  e: "ew-resize",
  w: "ew-resize",
  ne: "nesw-resize",
  sw: "nesw-resize",
  nw: "nwse-resize",
  se: "nwse-resize",
};

// onScrollbar: the pointer is on a scrollbar, which keeps the press (the
// main column's sits at the window's right border).
function onScrollbar(e: MouseEvent) {
  for (
    let el = e.target instanceof Element ? e.target : null;
    el;
    el = el.parentElement
  ) {
    const r = el.getBoundingClientRect();
    if (
      el.scrollHeight > el.clientHeight &&
      e.clientX >= r.left + el.clientLeft + el.clientWidth
    )
      return true;
  }
  return false;
}

// maximised: the window fills the screen, and has no border to pull.
const maximised = () =>
  outerWidth >= screen.availWidth && outerHeight >= screen.availHeight;

// resizable gives the frameless window its borders back, on Windows: the
// cursor says where it resizes, and a press there resizes it.
export function resizable() {
  if (!post || !windows) return () => {};
  let shown = "";
  const at = (e: MouseEvent) =>
    maximised() || onScrollbar(e) ? "" : edgeAt(e.clientX, e.clientY);
  const move = (e: MouseEvent) => {
    const at_ = at(e);
    if (at_ === shown) return;
    shown = at_;
    document.documentElement.style.cursor = at_ ? cursors[at_] : "";
  };
  const down = (e: MouseEvent) => {
    const edge = at(e);
    if (!edge || e.button !== 0) return;
    e.preventDefault();
    send("wails:resize:" + edge + "-resize"); // as Wails names the borders
  };
  window.addEventListener("mousemove", move);
  window.addEventListener("mousedown", down, true);
  return () => {
    window.removeEventListener("mousemove", move);
    window.removeEventListener("mousedown", down, true);
  };
}

// The window's drop (Linux, desktop.go): WebKitGTK gives the page no
// folder dropped, so the window takes every drop of files and hands over
// their paths, through the Wails runtime it puts in the page. Its own
// handlers send them on to Go, which this page (served by Ringil, not by
// Wails) never answers: the app's take their place, kept against the
// runtime's, which comes after. On Linux only (desktop.go): elsewhere
// the page takes folders itself.

if (post && /Linux/.test(navigator.platform)) {
  const w = window as unknown as { _wails?: Record<string, unknown> };
  const host = (w._wails ??= {});
  const fire = (type: string, detail: unknown) =>
    window.dispatchEvent(new CustomEvent(type, { detail }));
  const own: Record<string, (...a: never[]) => void> = {
    handleDragEnter: () => {},
    handleDragOver: (x: number, y: number) => fire(nativeDragEvent, { x, y }),
    handleDragLeave: () => fire(nativeDragEvent, null),
    handlePlatformFileDrop: (paths: string[], x: number, y: number) => {
      fire(nativeDragEvent, null);
      fire(nativeDropEvent, { paths, x, y });
    },
  };
  for (const [name, fn] of Object.entries(own))
    Object.defineProperty(host, name, {
      get: () => fn,
      set: () => {}, // the runtime's: never in place of the app's
      configurable: false,
    });
  // Wails holds what it would run in the page (the drop above) until its
  // runtime says it is there: the runtime's own message, which this page,
  // with Wails's core only, never sends otherwise
  send("wails:runtime:ready");
} else if (post) {
  // elsewhere no drop of the window's waits: the page is ready as it
  // loads, and what Wails runs in it (a notification's page, desktop
  // notes) runs at once
  send("wails:runtime:ready");
}

// sayLanguage tells the window the app's language: its notifications
// say it.
export function sayLanguage(language: string) {
  send("ringil:lang:" + language);
}

// sayTheme tells the window the theme chosen: it opens in its colour.
export function sayTheme(theme: string) {
  send("ringil:theme:" + theme);
}

// next numbers this page's messages: the window may take them in another
// order.
const page = Math.random().toString(36).slice(2);
let count = 0;
const next = () => page + "." + ++count;

// sayPlace tells the window where the page is, its address and the file
// open in it ("" none): fallen, the page is opened there again.
// kind is the file's extension.
export function sayPlace(path: string, file: string, kind: string) {
  if (key)
    send(
      "ringil:here:" + key + JSON.stringify({ path, file, kind, said: next() }),
    );
}

// stayThere has the page, once the app is drawn, say it is there each second
// while it is seen: silent, it is ended and opened again (desktop_watch.go).
// Out of sight the browser slows it, and a print dialog may hold it: it says
// so first. Until it speaks the window gives it the time to open.
export function stayThere() {
  if (!key) return () => {};
  const say = (what: string) => send(`ringil:${what}:` + key + next());
  const there = () => {
    if (!document.hidden) say("alive");
  };
  const quiet = () => say("quiet");
  const turned = () => (document.hidden ? quiet() : there());
  const leaves = () => say("opening");
  if (document.hidden) quiet();
  const beat = setInterval(there, 1000);
  document.addEventListener("visibilitychange", turned);
  window.addEventListener("ringil:there", turned); // the window asks
  window.addEventListener("beforeprint", quiet);
  window.addEventListener("pagehide", leaves);
  return () => {
    clearInterval(beat);
    document.removeEventListener("visibilitychange", turned);
    window.removeEventListener("ringil:there", turned);
    window.removeEventListener("beforeprint", quiet);
    window.removeEventListener("pagehide", leaves);
  };
}

// followNotes: a notification clicked brings the window in front and
// asks for the app's page it is about ("ringil:open", a path): go opens
// it, a step of history as a link of the app would be. Only a path of
// the app's own, and not the one open.
export function followNotes(go: (path: string) => void) {
  const open = (e: Event) => {
    const path = (e as CustomEvent).detail;
    if (
      typeof path !== "string" ||
      !path.startsWith("/") ||
      path.startsWith("//") ||
      path === window.location.pathname
    )
      return;
    go(path);
  };
  window.addEventListener("ringil:open", open);
  return () => window.removeEventListener("ringil:open", open);
}

// the language the person writes in, for the window's spell checker
// ("ringil:spell:<lang>"), said when it changes; a password never read.
// Read as the person writes, and as a place to write gets the focus: a
// document opened is already in its language before a word is typed
// (18/12, Antonio: «già», «mondi» marked wrong in an Italian note, the
// window just started, only the app's English dictionary on)
if (post && typeof document !== "undefined") {
  let said = "";
  let timer = 0;
  const heard = (e: Event) => {
    const el = e.target;
    if (!(el instanceof HTMLElement)) return;
    if (el instanceof HTMLInputElement && el.type === "password") return;
    // only where one writes: a focus elsewhere leaves a reading on its
    // way as it is (audit 18/12)
    if (
      !(el instanceof HTMLTextAreaElement) &&
      !(el instanceof HTMLInputElement) &&
      !el.isContentEditable
    )
      return;
    // a page's own place inside an editor: the editor's whole text
    const box = el.isContentEditable
      ? (el.closest<HTMLElement>("[contenteditable=true]") ?? el)
      : el;
    clearTimeout(timer);
    timer = window.setTimeout(() => {
      const text =
        box instanceof HTMLTextAreaElement || box instanceof HTMLInputElement
          ? box.value
          : box.isContentEditable
            ? box.innerText // its paragraphs apart
            : "";
      const lang = writtenLanguage(text.slice(-600));
      if (lang && lang !== said) {
        said = lang;
        send("ringil:spell:" + lang);
      }
    }, 400);
  };
  document.addEventListener("input", heard, true);
  document.addEventListener("focusin", heard, true);
}
