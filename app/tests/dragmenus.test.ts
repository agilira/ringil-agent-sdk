import { expect, it, vi } from "vitest";

// 13/12, Antonio: a press on the top bar's empty part moves the window,
// and the drag takes the click that closed an open menu: the press
// closes it (the work's title menu stayed open beside a single page)
it("a drag from the bar closes the open menus", async () => {
  const menus = [{ open: true }, { open: true }];
  vi.stubGlobal("window", globalThis);
  vi.stubGlobal("navigator", { platform: "test" });
  vi.stubGlobal("Element", class {});
  vi.stubGlobal("document", {
    querySelectorAll: (sel: string) =>
      sel === ".conversation-menu[open]" ? menus.filter((m) => m.open) : [],
  });
  const { dragFrom } = await import("../src/desktop");
  dragFrom({ button: 0, detail: 1, target: null } as never);
  expect(menus.every((m) => !m.open)).toBe(true);
  vi.unstubAllGlobals();
});
