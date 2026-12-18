import { afterEach, describe, expect, it, vi } from "vitest";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.resetModules();
});

describe("the typefaces a document may take (18/12)", () => {
  it("lists Ringil's own first, the computer's, then Google's not on it", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              system: [
                { name: "DejaVu Sans", source: "system" },
                { name: "Google Sans", source: "system" },
                { name: "Lato", kind: "", source: "system" },
              ],
              google: [
                { name: "Roboto", kind: "sans", source: "google" },
                { name: "Lato", kind: "sans", source: "google" },
              ],
            }),
          ),
      ),
    );
    const { fontList, find } = await import("../src/docfonts");
    const l = await fontList();
    expect(l.system.map((f) => f.name)).toEqual([
      "Google Sans",
      "Google Sans Code",
      "Atkinson Hyperlegible Next",
      "OpenDyslexic",
      "DejaVu Sans",
      "Lato",
    ]);
    expect(l.google.map((f) => f.name)).toEqual(["Roboto"]);
    expect(find(l, "Lato")?.source).toBe("system");
    expect(find(l, "Google Sans Code")?.source).toBe("app");
  });

  it("stands a close one in for a family while it loads or where it is missing", async () => {
    const { stack } = await import("../src/docfonts");
    expect(stack("Inter")).toMatch(/^"Inter", "Google Sans"/);
    expect(stack("Fira Code", "mono")).toMatch(
      /^"Fira Code", "Google Sans Code".*monospace$/,
    );
    expect(stack("Lora", "serif")).toMatch(/serif$/);
    expect(stack('Bad"Name')).toMatch(/^"BadName"/);
  });
});
