// @vitest-environment happy-dom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Glimpse } from "../src/Glimpse";
import type { Artifact } from "../src/types";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

function page(id: string, more: Partial<Artifact> = {}): Artifact {
  return {
    id,
    kind: "html",
    title: "Site",
    path: "index.html",
    media_type: "text/html",
    scope: "c1",
    sha256: "abc",
    size: 100,
    version: "v1",
    state: "present",
    conversation_title: "Chat",
    updated: "2026-12-21T10:00:00Z",
    look: { heading: "Pane fresco" },
    ...more,
  };
}

// the server's answers to the pictures asked, given by hand
let asks: { path: string; answer: (preview: string | null) => Promise<void> }[];

function mount(...list: Artifact[]) {
  const el = document.createElement("div");
  document.body.appendChild(el);
  const root = createRoot(el);
  const show = (list: Artifact[]) =>
    act(async () => {
      root.render(
        <>
          {list.map((a) => (
            <Glimpse key={a.id} a={a} />
          ))}
        </>,
      );
    });
  return {
    el,
    img: () => el.querySelector("img"),
    show,
    first: () => show(list),
    unmount: () => act(async () => root.unmount()),
  };
}

const event = (el: Element, name: string) =>
  act(async () => {
    el.dispatchEvent(new Event(name));
  });

describe("a card's picture", () => {
  beforeEach(() => {
    asks = [];
    vi.stubGlobal("fetch", (path: string, init: RequestInit) => {
      return new Promise<Response>((done, failed) => {
        init.signal?.addEventListener("abort", () =>
          failed(new DOMException("gone", "AbortError")),
        );
        asks.push({
          path,
          answer: (preview) =>
            act(async () => {
              done(
                preview
                  ? new Response(JSON.stringify({ preview }))
                  : new Response("{}", { status: 422 }),
              );
              await new Promise((r) => setTimeout(r, 0));
            }),
        });
      });
    });
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    document.body.replaceChildren();
  });

  it("is the one kept, nothing asked, no page opened", async () => {
    const h = mount(page("a", { preview: "p1" }));
    await h.first();
    expect(h.img()!.getAttribute("src")).toBe("/v1/artifacts/a/preview?v=p1");
    expect(h.el.querySelector(".glimpse-loading")).not.toBeNull();
    await event(h.img()!, "load");
    expect(h.el.querySelector(".glimpse-loading")).toBeNull();
    expect(h.el.querySelector("iframe")).toBeNull();
    expect(asks).toHaveLength(0);
    await h.unmount();
  });

  it("is the one before until the new one is drawn", async () => {
    const h = mount(page("a", { preview: "p1", preview_due: true }));
    await h.first();
    expect(h.img()!.getAttribute("src")).toContain("v=p1");
    await asks[0].answer("p2");
    expect(h.img()!.getAttribute("src")).toContain("v=p2");
    expect(asks).toHaveLength(1);
    await h.unmount();
  });

  it("is drawn again when its style alone changed", async () => {
    const was = page("a", { preview: "p1", preview_due: true });
    const h = mount(was);
    await h.first();
    await asks[0].answer("p2");
    // the file is the same, another picture is due
    await h.show([page("a", { preview: "p2", preview_due: true })]);
    expect(asks).toHaveLength(2);
    expect(h.img()!.getAttribute("src")).toContain("v=p2");
    await asks[1].answer("p3");
    expect(h.img()!.getAttribute("src")).toContain("v=p3");
    await h.show([page("a", { preview: "p3" })]);
    expect(h.img()!.getAttribute("src")).toContain("v=p3");
    expect(asks).toHaveLength(2);
    await h.unmount();
  });

  it("is asked one at a time, and no more for a card gone", async () => {
    const h = mount(
      page("a", { preview_due: true }),
      page("b", { preview_due: true }),
      page("c", { preview_due: true }),
    );
    await h.first();
    expect(asks.map((x) => x.path)).toEqual(["/v1/artifacts/a/preview"]);
    await h.show([
      page("a", { preview_due: true }),
      page("c", { preview_due: true }),
    ]);
    await asks[0].answer("p1");
    expect(asks.map((x) => x.path)).toEqual([
      "/v1/artifacts/a/preview",
      "/v1/artifacts/c/preview",
    ]);
    await h.unmount();
  });

  it("is its look where it cannot be drawn, or nothing draws", async () => {
    const h = mount(page("a", { preview_due: true }), page("b"));
    await h.first();
    expect(h.el.textContent).toBe("Pane fresco");
    await asks[0].answer(null);
    expect(h.el.textContent).toBe("Pane frescoPane fresco");
    expect(h.img()).toBeNull();
    // drawn after all, in the background: shown
    await h.show([page("a", { preview: "p1" }), page("b")]);
    expect(h.img()!.getAttribute("src")).toContain("v=p1");
    await h.unmount();
  });

  it("keeps the one before when the new one is not drawn", async () => {
    const h = mount(page("a", { preview: "p1", preview_due: true }));
    await h.first();
    await asks[0].answer(null);
    expect(h.img()!.getAttribute("src")).toContain("v=p1");
    await h.unmount();
  });

  it("is drawn again when the one kept is gone", async () => {
    const h = mount(page("a", { preview: "p1" }));
    await h.first();
    await event(h.img()!, "error");
    await asks[0].answer("p1");
    expect(h.img()!.getAttribute("src")).toContain("v=p1");
    await h.unmount();
  });

  it("shows the skeleton again if a loaded picture changes to none yet", async () => {
    const h = mount(page("a", { preview: "p1" }));
    await h.first();
    await event(h.img()!, "load");
    expect(h.el.querySelector(".glimpse-loading")).toBeNull();
    await h.show([page("a", { preview: undefined, preview_due: true })]);
    expect(h.img()).toBeNull();
    expect(h.el.querySelector(".glimpse-loading")).not.toBeNull();
    await h.unmount();
  });
});
