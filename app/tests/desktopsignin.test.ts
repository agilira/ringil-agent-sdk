// The page in Ringil's window: the key its address carries in, and the
// sign-in asked with it, once a minute at most.
import { afterEach, beforeEach, expect, test, vi } from "vitest";

const sent: string[] = [];
let store: Map<string, string>;
let url: URL;

// page stands in for the window's page: its address, its tab's storage,
// and the window's channel when inWindow.
function page(address: string, inWindow = true) {
  url = new URL(address, "http://127.0.0.1:8765");
  const webkit = inWindow
    ? {
        messageHandlers: {
          external: {
            postMessage: (m: string) => {
              if (m.startsWith("ringil:")) sent.push(m); // Wails's own aside
            },
          },
        },
      }
    : undefined;
  vi.stubGlobal("window", { webkit, dispatchEvent: () => true });
  vi.stubGlobal("location", {
    get hash() {
      return url.hash;
    },
    get pathname() {
      return url.pathname;
    },
    get search() {
      return url.search;
    },
  });
  vi.stubGlobal("history", {
    state: null,
    replaceState: (_: unknown, __: string, to: string) => {
      url = new URL(to, url);
    },
  });
  vi.stubGlobal("sessionStorage", {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => store.set(k, v),
  });
  return import("../src/desktop");
}

beforeEach(() => {
  vi.resetModules();
  sent.length = 0;
  store = new Map();
  vi.useFakeTimers(); // the wait for a reload never outlives its test
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

test("the key is taken off the address and asks once a minute", async () => {
  const d = await page("/chats?x=1#ringil-desktop=K3Y");
  expect(url.hash).toBe("");
  expect(url.pathname + url.search).toBe("/chats?x=1");
  expect(d.inWindow).toBe(true);
  expect(d.signInAgain()).toBe(true);
  expect(sent).toEqual(["ringil:signin:K3Y"]);
  vi.resetModules(); // reloaded, and refused again at once: the page
  const again = await page("/");
  expect(again.signInAgain()).toBe(false);
  expect(sent).toHaveLength(1);
});

test("a reload keeps the key", async () => {
  store.set("ringil.desktopKey", "K3Y");
  const d = await page("/");
  expect(d.signInAgain()).toBe(true);
});

test("a bad key, or outside the window: the signed-out page", async () => {
  let d = await page("/#ringil-desktop=bad%20key");
  expect(d.inWindow).toBe(false);
  expect(d.signInAgain()).toBe(false);
  vi.resetModules();
  d = await page("/#ringil-desktop=K3Y", false);
  expect(d.inWindow).toBe(false);
  expect(d.signInAgain()).toBe(false);
  expect(sent).toEqual([]);
});

test("the requests refused together wait for one reload", async () => {
  const d = await page("/#ringil-desktop=K3Y");
  const events: string[] = [];
  (window as unknown as { dispatchEvent: (e: Event) => void }).dispatchEvent = (
    e,
  ) => events.push((e as CustomEvent).detail);
  expect(d.signInAgain()).toBe(true);
  expect(d.signInAgain()).toBe(true); // the second 401: no page meanwhile
  expect(sent).toEqual(["ringil:signin:K3Y"]);
  vi.advanceTimersByTime(5_000); // no reload came: the page says so
  expect(events).toEqual(["stuck"]);
});
