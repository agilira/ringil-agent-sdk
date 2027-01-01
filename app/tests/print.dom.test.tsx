// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { documentSheet } from "../src/docprint";
import { notify } from "../src/notify";
import { PrintButton } from "../src/PrintButton";
import type { Sheet } from "../src/printing";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;
vi.mock("../src/notify", async (real) => {
  const notify = vi.fn();
  return {
    ...(await real<object>()),
    notify,
    useErrorNote: () => ["", (text: string) => notify("error", text)],
  };
});

let box: HTMLElement;
let root: Root;
// dialog is the system's: it says when it opens, as an engine does, and
// how the button was then
const dialog = vi.fn();
beforeEach(() => {
  vi.useFakeTimers();
  dialog.mockReset().mockImplementation(() => {
    window.dispatchEvent(new Event("beforeprint"));
    return look();
  });
  vi.stubGlobal("print", dialog);
  window.print = dialog;
  vi.spyOn(console, "warn").mockImplementation(() => {});
  vi.mocked(notify).mockClear();
  box = document.body.appendChild(document.createElement("div"));
  root = createRoot(box);
});
afterEach(async () => {
  await pass(2000); // no print left going for the next
  act(() => root.unmount());
  document.body.replaceChildren();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const pass = (ms: number) =>
  act(async () => void (await vi.advanceTimersByTimeAsync(ms)));
const button = () => box.querySelector("button")!;
const look = () =>
  (button().classList.contains("printing") ? "turning" : "still") +
  (button().ariaBusy === "true" || button().getAttribute("aria-busy") === "true"
    ? " busy"
    : "");
const ctrlP = (repeat = false) =>
  act(
    () =>
      void window.dispatchEvent(
        new KeyboardEvent("keydown", { key: "p", ctrlKey: true, repeat }),
      ),
  );
const shows = (
  sheet: () => Sheet | undefined | Promise<Sheet | undefined>,
  ready = true,
) =>
  act(() =>
    root.render(
      <PrintButton className="bar" size={16} sheet={sheet} ready={ready} />,
    ),
  );
const paper = (): Sheet => ({
  el: document.createElement("div"),
  page: "@page { size: A4; }",
});
const after = (ms: number) =>
  vi.fn(
    () => new Promise<Sheet>((done) => setTimeout(() => done(paper()), ms)),
  );

describe("the one Print button", () => {
  it("turns as it works, and no more once the dialog opens", async () => {
    shows(after(1000));
    const printer = button().innerHTML;
    act(() => button().click());
    expect(look()).toBe("still busy");
    await pass(300);
    expect(look()).toBe("turning busy");
    expect(button().innerHTML).not.toBe(printer);
    await pass(900);
    expect(dialog).toHaveBeenCalledTimes(1);
    expect(dialog).toHaveReturnedWith("still");
    expect(button().innerHTML).toBe(printer);
  });

  it("does not flash when the dialog opens at once", async () => {
    shows(after(150));
    const looks = new Set<string>();
    act(() => button().click());
    for (let i = 0; i < 100; i++) {
      looks.add(look());
      await pass(10);
    }
    expect([...looks]).toEqual(["still busy", "still"]);
    expect(dialog).toHaveBeenCalledTimes(1);
  });

  it("opens one dialog, whatever the clicks and the keys", async () => {
    const sheet = after(600);
    shows(sheet);
    act(() => button().click());
    act(() => button().click());
    ctrlP();
    await pass(300);
    act(() => button().click());
    ctrlP(true);
    await pass(2000);
    expect(sheet).toHaveBeenCalledTimes(1);
    expect(dialog).toHaveBeenCalledTimes(1);
    ctrlP(); // and again, when asked again
    await pass(2000);
    expect(dialog).toHaveBeenCalledTimes(2);
  });

  it("stops and says so when nothing could be printed", async () => {
    shows(async () => {
      await new Promise((r) => setTimeout(r, 500));
      throw new Error("x");
    });
    act(() => button().click());
    await pass(300);
    expect(look()).toBe("turning busy");
    await pass(300);
    expect(look()).toBe("still");
    expect(dialog).not.toHaveBeenCalled();
    expect(notify).toHaveBeenCalledTimes(1);
  });

  it("is off, and its keys too, with nothing to print yet", async () => {
    const sheet = after(0);
    shows(sheet, false);
    expect(button().disabled).toBe(true);
    expect(look()).toBe("still");
    ctrlP();
    await pass(500);
    expect(sheet).not.toHaveBeenCalled();
  });

  it("prints a document as it is, on an A4, with no sign", async () => {
    const page = document.createElement("div");
    page.innerHTML =
      '<div class="doc-sheet" style="--doc-zoom: 2"><div class="doc-page" contenteditable="true"><p>Ciao</p></div></div>';
    document.body.append(page);
    shows(documentSheet);
    const looks = new Set<string>();
    act(() => button().click());
    for (let i = 0; i < 60; i++) {
      looks.add(look());
      await pass(10);
    }
    expect(looks).not.toContain("turning busy");
    expect(dialog).toHaveBeenCalledTimes(1);
    expect(dialog).toHaveReturnedWith("still");
    const sheet = document.querySelector<HTMLElement>("[data-print]")!;
    expect(sheet.id).toBe("print-sheet");
    expect(sheet.querySelector(".doc-page")?.outerHTML).toBe(
      '<div class="doc-page"><p>Ciao</p></div>',
    );
    expect(sheet.style.getPropertyValue("--doc-zoom")).toBe("1");
    expect(sheet.querySelector("style")?.textContent).toBe(
      "@page { size: A4; margin: 20mm; }",
    );
  });
});
