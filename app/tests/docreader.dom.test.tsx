// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DocReader } from "../src/DocEditor";
import { DocStyle, type DocStyleStore } from "../src/docstylestore";
import { defaultStyle, type Style } from "../src/docstyle.gen";
import type { Artifact } from "../src/types";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const doc = {
  id: "d",
  kind: "markdown",
  path: "/w/nota.md",
  title: "Nota",
  updated: "1",
} as Artifact;

const text = [
  "# Titolo",
  "",
  'Testo <span style="color: #c00000">rosso</span>.',
  "",
  '<div align="center">',
  "",
  "Al centro",
  "",
  "</div>",
  "",
  "[fuori](https://example.com) [su](#titolo) [accanto](altro.md) [script](javascript:alert(1))",
  "",
  "<details open>",
  "<summary>Ingredienti</summary>",
  "",
  "- farina",
  "",
  "</details>",
  "",
].join("\n");

// store is a document's style as the server would give it
const store = (style: Style): DocStyleStore => ({
  style: () => style,
  set: async () => {},
  reload: async () => {},
  hook: () => {},
  subscribe: () => () => {},
});

let root: Root | null = null;
let host: HTMLDivElement | null = null;

async function mount(
  style: Style,
  body = text,
  onLink?: (href: string) => void,
) {
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
  await act(async () => {
    root!.render(
      <DocStyle.Provider value={store(style)}>
        <DocReader a={doc} text={body} onLink={onLink} />
      </DocStyle.Provider>,
    );
  });
  return host.querySelector<HTMLElement>(".doc-page")!;
}

beforeEach(() => {
  // the typefaces' list: none from a server here
  vi.spyOn(globalThis, "fetch").mockRejectedValue(new Error("offline"));
});

afterEach(() => {
  if (root) {
    act(() => {
      root!.unmount();
    });
    root = null;
  }
  host?.remove();
  host = null;
  document.body.innerHTML = "";
  vi.restoreAllMocks();
});

// S (20/12, Antonio): a document read keeps its styles, never its sheet
describe("a document read", () => {
  it("is the editor's page, nothing to write on, never the sheet", async () => {
    const page = await mount(defaultStyle);
    expect(page.getAttribute("contenteditable")).toBe("false");
    expect(page.classList.contains("doc-read")).toBe(true);
    expect(page.closest(".doc-sheet")).toBeNull();
    expect(page.closest(".doc-reading")).not.toBeNull();
    expect(page.getAttribute("aria-label")).toBe("Nota");
  });

  it("keeps the document's colours, alignment and titles", async () => {
    const page = await mount(defaultStyle);
    expect(page.querySelector("h1")?.textContent).toBe("Titolo");
    const red = [...page.querySelectorAll<HTMLElement>("span")].find(
      (s) => s.textContent === "rosso",
    );
    expect(red?.getAttribute("style")).toContain("color");
    const centred = [...page.querySelectorAll<HTMLElement>("p")].find(
      (p) => p.textContent === "Al centro",
    );
    expect(centred?.style.textAlign).toBe("center");
  });

  it("is laid out with the document's style", async () => {
    const page = await mount({
      ...defaultStyle,
      fonts: { ...defaultStyle.fonts, size: 14, line_height: 2 },
    });
    const laid = page.closest<HTMLElement>(".doc-reading")!.style;
    expect(laid.getPropertyValue("--doc-size")).toBe("14pt");
    expect(laid.getPropertyValue("--doc-line")).toBe("2");
  });

  it("opens a link in the browser, a relative one via onLink, a title's in the page", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    const onLink = vi.fn();
    const page = await mount(defaultStyle, text, onLink);
    const link = (name: string) =>
      [...page.querySelectorAll("a")].find((a) => a.textContent === name)!;
    const click = (a: Element) => {
      const e = new MouseEvent("click", { bubbles: true, cancelable: true });
      a.dispatchEvent(e);
      return e.defaultPrevented;
    };
    // never the app's window taken to the site
    expect(click(link("fuori"))).toBe(true);
    expect(open).toHaveBeenCalledWith(
      "https://example.com",
      "_blank",
      "noreferrer",
    );
    // a file's name goes through onLink, never window.open; a script goes nowhere
    expect(click(link("accanto"))).toBe(true);
    expect(onLink).toHaveBeenCalledWith("altro.md");
    expect(click(link("script"))).toBe(true);
    expect(onLink).toHaveBeenCalledTimes(1);
    expect(open).toHaveBeenCalledTimes(1);
    // middle-click on script or relative link is blocked
    const mid = (a: Element) => {
      const e = new MouseEvent("auxclick", {
        bubbles: true,
        cancelable: true,
        button: 1,
      });
      a.dispatchEvent(e);
      return e.defaultPrevented;
    };
    expect(mid(link("script"))).toBe(true);
    expect(mid(link("accanto"))).toBe(true);
    expect(open).toHaveBeenCalledTimes(1);
    // a title's stays in the page, followed with a click alone
    const scroll = vi.fn();
    const title = page.querySelector<HTMLElement>("h1")!;
    title.scrollIntoView = scroll;
    expect(click(link("su"))).toBe(true);
    expect(open).toHaveBeenCalledTimes(1);
    expect(scroll).toHaveBeenCalled();
  });

  it("updates text in place without remounting the page node", async () => {
    const page = await mount(defaultStyle, "# Primo\n\nCorpo\n");
    expect(page.querySelector("h1")?.textContent).toBe("Primo");
    await act(async () => {
      root!.render(
        <DocStyle.Provider value={store(defaultStyle)}>
          <DocReader a={doc} text={"# Secondo\n\nCorpo\n"} />
        </DocStyle.Provider>,
      );
    });
    const after = host!.querySelector<HTMLElement>(".doc-page")!;
    expect(after).toBe(page);
    expect(after.querySelector("h1")?.textContent).toBe("Secondo");
    expect(after.querySelector("p")?.textContent).toBe("Corpo");
  });

  it("opens and closes its collapsible sections, as edited", async () => {
    const page = await mount(defaultStyle);
    const box = page.querySelector<HTMLElement>(".doc-collapse")!;
    expect(box.dataset.open).toBe("true");
    const chevron = box.querySelector(".doc-collapse-toggle")!;
    await act(async () => {
      chevron.dispatchEvent(
        new MouseEvent("mousedown", { bubbles: true, button: 0 }),
      );
    });
    expect(box.dataset.open).toBe("false");
  });
});
