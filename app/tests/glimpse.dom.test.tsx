// @vitest-environment happy-dom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Glimpse, resetSeenPages } from "../src/Glimpse";
import type { Artifact } from "../src/types";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

function webArtifact(id: string, version: string): Artifact {
  return {
    id,
    kind: "html",
    title: "Site",
    path: "index.html",
    media_type: "text/html",
    scope: "c1",
    sha256: "abc",
    size: 100,
    version,
    state: "present",
    conversation_title: "Chat",
    updated: "2026-12-21T10:00:00Z",
  };
}

describe("PageGlimpse caching and visibility", () => {
  let resizeCb: ResizeObserverCallback | null = null;
  let intersectCb: IntersectionObserverCallback | null = null;
  let width = 320;

  function mount(a: Artifact) {
    const el = document.createElement("div");
    document.body.appendChild(el);
    const root = createRoot(el);
    act(() => {
      root.render(<Glimpse a={a} />);
    });
    return {
      el,
      rerender: (next: Artifact) => {
        act(() => {
          root.render(<Glimpse a={next} />);
        });
      },
      unmount: () => {
        act(() => root.unmount());
        el.remove();
      },
    };
  }

  beforeEach(() => {
    vi.useFakeTimers();
    resetSeenPages();
    resizeCb = null;
    intersectCb = null;
    width = 320;
    Object.defineProperty(HTMLElement.prototype, "clientWidth", {
      configurable: true,
      get() {
        return width;
      },
    });
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(cb: ResizeObserverCallback) {
          resizeCb = cb;
        }
        observe() {}
        disconnect() {}
      },
    );
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        constructor(cb: IntersectionObserverCallback) {
          intersectCb = cb;
        }
        observe() {
          intersectCb?.(
            [{ isIntersecting: true } as IntersectionObserverEntry],
            this as unknown as IntersectionObserver,
          );
        }
        disconnect() {}
      },
    );
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("shows skeleton, settles, fades on first load, and skips all of it on remount with same version", () => {
    const a = webArtifact("a1", "v1");
    const first = mount(a);
    expect(first.el.querySelector(".glimpse-loading")).not.toBeNull();
    const frame1 = first.el.querySelector("iframe")!;
    expect(frame1).not.toBeNull();
    expect(frame1.classList.contains("instant")).toBe(false);
    expect(frame1.classList.contains("loaded")).toBe(false);

    act(() => {
      frame1.dispatchEvent(new Event("load"));
    });
    expect(frame1.classList.contains("loaded")).toBe(false);

    act(() => {
      vi.advanceTimersByTime(120);
    });
    expect(frame1.classList.contains("loaded")).toBe(true);
    expect(first.el.querySelector(".glimpse-loading")).not.toBeNull();

    act(() => {
      vi.advanceTimersByTime(400);
    });
    expect(first.el.querySelector(".glimpse-loading")).toBeNull();
    first.unmount();

    // Remount with same id and version: the skeleton only until it is in
    // (never an empty box), then shown at once, no settle, no fade.
    const second = mount(a);
    expect(second.el.querySelector(".glimpse-loading")).not.toBeNull();
    const frame2 = second.el.querySelector("iframe")!;
    expect(frame2.classList.contains("instant")).toBe(true);
    act(() => {
      frame2.dispatchEvent(new Event("load"));
    });
    expect(frame2.classList.contains("loaded")).toBe(true);
    expect(second.el.querySelector(".glimpse-loading")).toBeNull();
    second.unmount();
  });

  it("shows skeleton and fades again when the artifact version changes", () => {
    const h = mount(webArtifact("a1", "v1"));
    const frame1 = h.el.querySelector("iframe")!;
    act(() => {
      frame1.dispatchEvent(new Event("load"));
      vi.advanceTimersByTime(520);
    });
    expect(h.el.querySelector(".glimpse-loading")).toBeNull();

    h.rerender(webArtifact("a1", "v2"));
    expect(h.el.querySelector(".glimpse-loading")).not.toBeNull();
    const frame2 = h.el.querySelector("iframe")!;
    expect(frame2.classList.contains("instant")).toBe(false);
    expect(frame2.classList.contains("loaded")).toBe(false);
    h.unmount();
  });

  it("keeps the iframe mounted when ResizeObserver reports zero width while hidden", () => {
    const h = mount(webArtifact("a1", "v1"));
    expect(h.el.querySelector("iframe")).not.toBeNull();
    width = 0;
    act(() => {
      resizeCb?.([], {} as ResizeObserver);
    });
    expect(h.el.querySelector("iframe")).not.toBeNull();
    h.unmount();
  });
});
