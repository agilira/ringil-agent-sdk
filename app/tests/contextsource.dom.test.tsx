// @vitest-environment happy-dom
// 23/12, Antonio: the library and the gallery beside a context's paperclip,
// the projects' own list: it searches the server, stays open, links.
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, expect, it, vi } from "vitest";

let go = () => {};
const asked: string[] = [];
vi.mock("../src/api", () => ({
  enc: encodeURIComponent,
  message: String,
  api: vi.fn(async (path: string) => {
    asked.push(path);
    if (path.endsWith("q=lento")) await new Promise<void>((r) => (go = r));
    if (path.endsWith("q=rotto")) throw new Error("spento");
    const file = (id: string, path: string, title: string) => ({
      id,
      path,
      title,
      kind: "markdown",
    });
    return {
      artifacts: [
        file("a", "/w/me.md", "Questo"),
        file("b", "/w/l.md", "Listino"),
        file("c", "/w/x.zip", "Pacco"),
      ],
      items: [{ id: "g1", title: "Forno", name: "f.png", kind: "image" }],
    };
  }),
}));

import { ContextSource, LinkChip } from "../src/ContextSource";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

let root: Root;
let host: HTMLDivElement;
async function show(el: React.ReactNode) {
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
  await act(async () => root.render(el));
}
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  asked.length = 0;
});
const opened = async (of: "library" | "gallery", linked: string[]) => {
  const onLink = vi.fn();
  await show(
    <ContextSource
      of={of}
      self="/w/me.md"
      linked={linked}
      disabled={false}
      onLink={onLink}
    />,
  );
  await act(async () => host.querySelector("button")!.click());
  const rows = () =>
    Array.from(host.querySelectorAll<HTMLElement>("[role=menuitemcheckbox]"));
  return { onLink, rows };
};

it("lists the library but the document itself and what is not read", async () => {
  const { onLink, rows } = await opened("library", []);
  expect(rows().map((r) => r.textContent)).toEqual(["Listino"]);
  await act(async () => rows()[0].click());
  expect(onLink).toHaveBeenCalledWith({
    key: "/w/l.md",
    name: "Listino",
    artifact: "b",
  });
  expect(rows()).toHaveLength(1); // still open
});

it("marks what is linked, and closes at Esc alone", async () => {
  const { rows } = await opened("gallery", ["g1"]);
  expect(rows()[0].getAttribute("aria-checked")).toBe("true");
  const outer = vi.fn();
  document.addEventListener("keydown", outer);
  await act(async () => {
    rows()[0].dispatchEvent(
      new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
    );
  });
  document.removeEventListener("keydown", outer);
  expect(rows()).toHaveLength(0);
  expect(asked).toEqual(["/v1/gallery?sort=opened&offset=0&limit=50&q="]);
});

const write = async (words: string) => {
  const field = host.querySelector("input")!;
  await act(async () => {
    Object.getOwnPropertyDescriptor(
      HTMLInputElement.prototype,
      "value",
    )!.set!.call(field, words);
    field.dispatchEvent(new Event("input", { bubbles: true }));
  });
  return field;
};
const press = (el: Element, key: string) =>
  act(async () => {
    el.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
  });

// audit 23/12: Enter before the answer took the first of the list before
it("chooses at Enter the first of what the words find, once found", async () => {
  const { onLink } = await opened("library", []);
  const field = await write("lento");
  field.focus();
  await press(field, "Enter");
  expect(onLink).not.toHaveBeenCalled();
  await act(async () => go());
  expect(onLink).toHaveBeenCalledTimes(1);
});

it("says what went wrong, never that nothing was found", async () => {
  await opened("library", []);
  await write("rotto");
  expect(host.querySelector(".place-none")?.textContent).toContain("spento");
});

// audit 23/12: a click on its words sent the focus, and Esc, to the window
it("takes the focus itself, for Esc to close it alone", async () => {
  await opened("library", []);
  expect(host.querySelector<HTMLElement>("[role=menu]")?.tabIndex).toBe(-1);
});

it("says a link there no more", async () => {
  await show(
    <LinkChip
      link={{
        id: "k",
        name: "Listino",
        size: 0,
        artifact: "/x",
        missing: true,
      }}
      disabled={false}
      onDrop={() => {}}
    />,
  );
  expect(host.querySelector(".chip.gone")?.textContent).toMatch(/Listino.+/);
});
