// @vitest-environment happy-dom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, it, vi } from "vitest";
import { BriefChanged, briefUndone } from "../src/BriefChanged";

const brief = { id: "p", name: "Forno", before: "prima", after: "dopo" };
afterEach(() => vi.unstubAllGlobals());

// show renders it over a server whose project says what now holds.
async function show(now: { brief: string }, shown = brief) {
  (globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;
  vi.stubGlobal("fetch", async (_: string, init?: RequestInit) => {
    if (init?.method === "PATCH")
      Object.assign(now, JSON.parse(`${init.body}`));
    return new Response(JSON.stringify(now), {
      headers: { "Content-Type": "application/json" },
    });
  });
  const at = document.createElement("div");
  await act(async () => createRoot(at).render(<BriefChanged brief={shown} />));
  return at;
}

it("puts back what was there, and shows only that", async () => {
  const now = { brief: "dopo" };
  const at = await show(now);
  expect(at.textContent).toContain("prima");
  await act(async () => at.querySelector("button")!.click());
  expect(now.brief).toBe("prima");
  expect(at.textContent).not.toContain("dopo");
  expect(at.querySelector("button")).toBeNull();
});

it("has no undo once the person wrote their own", async () => {
  const at = await show({ brief: "dopo" });
  expect(at.querySelector("button")).not.toBeNull();
  const theirs = await show({ brief: "mie" });
  expect(theirs.querySelector("button")).toBeNull();
  // written while the row was open: theirs stays
  const now = { brief: "dopo" };
  const open = await show(now);
  now.brief = "mie";
  await act(async () => open.querySelector("button")!.click());
  expect(now.brief).toBe("mie");
});

it("does not put a key's mark back as the key", async () => {
  const before = "Chiave: [hidden-key:api-key:abcdef]";
  const at = await show({ brief: "dopo" }, { ...brief, before });
  expect(at.querySelector("button")).toBeNull();
});

it("preserves dollar signs in project name and dispatches briefUndone on undo", async () => {
  const now = { brief: "dopo" };
  const listener = vi.fn();
  window.addEventListener(briefUndone, listener);
  try {
    const at = await show(now, { ...brief, name: "A$$B$&C" });
    expect(at.textContent).toContain("A$$B$&C");
    await act(async () => at.querySelector("button")!.click());
    expect(listener).toHaveBeenCalledTimes(1);
  } finally {
    window.removeEventListener(briefUndone, listener);
  }
});
