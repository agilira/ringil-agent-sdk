// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { maxPages, samePlace } from "../src/pdf";
import { PdfView } from "../src/PdfView";
import { pdfSheet, usePrintable } from "../src/pdfprint";
import { PrintButton } from "../src/PrintButton";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

// the engine: a file of as many pages as said
const engine = vi.hoisted(() => ({ numPages: 1, getPage: vi.fn() }));
vi.mock("pdfjs-dist/legacy/build/pdf.mjs", () => ({
  GlobalWorkerOptions: {},
  TextLayer: class {
    render = () => Promise.resolve();
    cancel() {}
  },
  getDocument: () => ({
    promise: Promise.resolve({
      numPages: engine.numPages,
      getPage: engine.getPage,
      cleanup: () => Promise.resolve(),
    }),
    destroy: () => Promise.resolve(),
  }),
}));

const Print = () => (
  <PrintButton
    className="x"
    size={16}
    sheet={pdfSheet}
    ready={usePrintable()}
  />
);

let box: HTMLElement;
let root: Root;
beforeEach(() => {
  engine.getPage.mockReset().mockResolvedValue({
    getViewport: () => ({ width: 300, height: 400 }),
    render: () => ({ promise: Promise.resolve(), cancel() {} }),
    streamTextContent() {},
    getAnnotations: () => Promise.resolve([]),
    cleanup() {},
  });
  vi.stubGlobal(
    "fetch",
    vi.fn(() => Promise.resolve(new Response("%PDF-"))),
  );
  vi.spyOn(console, "warn").mockImplementation(() => {});
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(600);
  box = document.body.appendChild(document.createElement("div"));
  root = createRoot(box);
});
afterEach(() => {
  act(() => root.unmount());
  box.remove();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

async function open(id: string, numPages: number) {
  engine.numPages = numPages;
  act(() =>
    root.render(
      <>
        <PdfView key={id} id={id} src="/x" version="1" size={9} title="x" />
        <Print />
      </>,
    ),
  );
  await vi.waitFor(async () => {
    await act(async () => {});
    expect(box.querySelector(".pdf-page, .artifact-note")).not.toBeNull();
  });
  return box.querySelector<HTMLElement>(".pdf-view")!;
}
const print = () => box.querySelector("button")!;

describe("a PDF beside the chat", () => {
  it("has its copy open where the person was, and keeps its own place", async () => {
    const sent = await open("sent", 12);
    act(() => {
      sent.scrollTop = 4832;
      sent.dispatchEvent(new Event("scroll", { bubbles: true }));
    });
    samePlace("sent", "copy");
    const copy = await open("copy", 12);
    expect(copy.scrollTop).toBe(4832);
    act(() => {
      copy.scrollTop = 100;
      copy.dispatchEvent(new Event("scroll", { bubbles: true }));
    });
    expect((await open("sent", 12)).scrollTop).toBe(4832);
  });

  it("has in the page only those near the screen, whatever their number", async () => {
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(800);
    const view = await open("long", 10_000);
    const there = () =>
      [...box.querySelectorAll<HTMLElement>(".pdf-page")].map(
        (p) => p.dataset.page,
      );
    expect(there()).toEqual(["1", "2", "3"]);
    const whole = parseFloat(
      box.querySelector<HTMLElement>(".pdf-pages")!.style.height,
    );
    expect(whole).toBeGreaterThan(10_000 * 400);
    act(() => {
      view.scrollTop = whole - 800; // its end
      view.dispatchEvent(new Event("scroll", { bubbles: true }));
    });
    expect(there().at(-1)).toBe("10000");
    expect(there().length).toBeLessThan(6);
    expect(
      box.querySelector(".pdf-page:last-child")?.getAttribute("aria-label"),
    ).toMatch(/10000/);
  });

  it("with too many pages says so, and reads none", async () => {
    await open("many", maxPages + 1);
    expect(box.querySelector(".artifact-note")?.textContent).toMatch(
      /^(Too large|Troppo grande)/,
    );
    expect(engine.getPage).not.toHaveBeenCalled();
    expect(print().disabled).toBe(true);
  });

  it("with no pages is said damaged, and not printed", async () => {
    await open("none", 0);
    expect(box.querySelector(".artifact-note")?.textContent).toMatch(
      /damaged|danneggiato/,
    );
    expect(print().disabled).toBe(true);
    await open("one", 1);
    expect(print().disabled).toBe(false);
  });

  it("is printed once, however many clicks as its pages are drawn", async () => {
    await open("twice", 3);
    engine.getPage.mockReset().mockReturnValue(new Promise(() => {}));
    act(() => print().click());
    expect(print().disabled).toBe(false); // the button stays as it is
    act(() => print().click());
    expect(engine.getPage).toHaveBeenCalledTimes(1);
  });
});
