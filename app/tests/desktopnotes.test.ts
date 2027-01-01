// The window's notifications: the page says its language, and a click
// on one opens the app's page it is about.
import { afterEach, beforeEach, expect, test, vi } from "vitest";

const sent: string[] = [];
let path = "/";

beforeEach(() => {
  vi.resetModules();
  sent.length = 0;
  path = "/";
  const target = new EventTarget();
  vi.stubGlobal("window", {
    webkit: {
      messageHandlers: {
        external: { postMessage: (m: string) => sent.push(m) },
      },
    },
    addEventListener: target.addEventListener.bind(target),
    removeEventListener: target.removeEventListener.bind(target),
    dispatchEvent: target.dispatchEvent.bind(target),
    location: {
      get pathname() {
        return path;
      },
    },
  });
});
afterEach(() => vi.unstubAllGlobals());

const open = (detail: unknown) =>
  window.dispatchEvent(new CustomEvent("ringil:open", { detail }));

test("the page says its language to the window", async () => {
  const { sayLanguage } = await import("../src/desktop");
  sayLanguage("it");
  expect(sent.filter((m) => m.startsWith("ringil:"))).toEqual([
    "ringil:lang:it",
  ]);
});

test("the page says its theme to the window", async () => {
  const { sayTheme } = await import("../src/desktop");
  sayTheme("dark");
  expect(sent.filter((m) => m.startsWith("ringil:"))).toEqual([
    "ringil:theme:dark",
  ]);
});

test("a note clicked opens its page", async () => {
  const { followNotes } = await import("../src/desktop");
  const went: string[] = [];
  const stop = followNotes((p) => went.push(p));
  open("/chat/c-1");
  expect(went).toEqual(["/chat/c-1"]);
  path = "/chat/c-1";
  open("/chat/c-1"); // there already
  expect(went).toHaveLength(1);
  stop();
  open("/automations");
  expect(went).toHaveLength(1);
});

test("only a path of the app's own", async () => {
  const { followNotes } = await import("../src/desktop");
  const went: string[] = [];
  followNotes((p) => went.push(p));
  for (const bad of ["https://x.test/", "//x.test/a", "chat/c", 7, undefined])
    open(bad);
  expect(went).toHaveLength(0);
});
