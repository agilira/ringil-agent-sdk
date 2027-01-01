// @vitest-environment happy-dom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  arranged,
  type Component,
  ComponentsNote,
  Extensions,
  settled,
} from "../src/Components";
import { resetNotifications, Toaster } from "../src/notify";

(
  globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

const at = (state: Component["state"], done = 0): Component[] => [
  {
    name: "ffmpeg",
    version: "9.1",
    categories: ["required"],
    state,
    size: 16 * 1024 * 1024,
    done,
  },
];

let answers: (Component[] | "down")[] = [];
let asked = 0;
let root: Root;
let box: HTMLElement;

beforeEach(() => {
  vi.useFakeTimers();
  resetNotifications();
  asked = 0;
  vi.stubGlobal("fetch", async () => {
    asked++;
    const now = answers.length > 1 ? answers.shift()! : answers[0];
    if (now === "down") throw new TypeError("Failed to fetch");
    return new Response(JSON.stringify(now), {
      headers: { "Content-Type": "application/json" },
    });
  });
  box = document.createElement("div");
  document.body.append(box);
  root = createRoot(box);
});
afterEach(async () => {
  await act(async () => root.unmount());
  box.remove();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const pass = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });

describe("the basic components", () => {
  it("are told once, when they are in, and asked no more after", async () => {
    answers = [
      at("checking"),
      at("fetching", 1),
      at("fetching", 9),
      at("installed"),
    ];
    await act(async () =>
      root.render(
        <>
          <ComponentsNote />
          <Toaster />
        </>,
      ),
    );
    await pass(3000);
    expect(box.querySelector(".toast")).toBeNull();
    await pass(1500);
    const told = box.querySelectorAll(".toast-success");
    expect([...told].map((x) => x.textContent)).toEqual(["Update successful"]);
    await pass(8000);
    expect(box.querySelectorAll(".toast").length).toBe(0);
    const then = asked;
    await pass(20000);
    expect(asked).toBe(then);
  });

  it("are told when a later try is done, the first one failed", async () => {
    answers = [
      at("fetching", 1),
      at("waiting"),
      at("fetching", 1),
      at("installed"),
    ];
    await act(async () =>
      root.render(
        <>
          <ComponentsNote />
          <Toaster />
        </>,
      ),
    );
    await pass(1500);
    await pass(4000);
    expect(asked).toBe(2); // nothing moves: not asked every moment
    await pass(1000);
    expect(box.querySelector(".toast")).toBeNull(); // on its way: silence
    await pass(1500);
    expect(box.querySelectorAll(".toast-success").length).toBe(1);
  });

  it("not to be had here are not said to be in", async () => {
    answers = [at("fetching", 1), at("missing")];
    await act(async () =>
      root.render(
        <>
          <ComponentsNote />
          <Toaster />
        </>,
      ),
    );
    await pass(3000);
    expect(box.querySelector(".toast")).toBeNull();
  });

  it("already there are not told", async () => {
    answers = [at("installed")];
    await act(async () =>
      root.render(
        <>
          <ComponentsNote />
          <Toaster />
        </>,
      ),
    );
    await pass(5000);
    expect(box.querySelectorAll(".toast").length).toBe(0);
  });

  it("turn until they are there, through a server down and a failed try", async () => {
    answers = ["down", at("fetching", 1), at("waiting"), at("installed")];
    await act(async () =>
      root.render(<Extensions path={[]} onPath={() => {}} />),
    );
    expect(box.querySelector(".extension-card")).toBeNull();
    const mark = () => box.querySelector(".extension-mark")!;
    await pass(1500);
    expect(mark().className).not.toContain("there");
    await pass(1500);
    expect(mark().className).not.toContain("there");
    await pass(5000);
    expect(mark().className).toContain("there");
    expect(box.querySelector("strong")!.textContent).toBe("FFmpeg");
  });

  it("asked once for the notice and the page, and shown as they are", async () => {
    answers = [at("fetching", 1), at("installed")];
    const page = (open: boolean) => (
      <>
        <ComponentsNote />
        {open && <Extensions path={[]} onPath={() => {}} />}
      </>
    );
    await act(async () => root.render(page(false)));
    await act(async () => root.render(page(true)));
    expect(asked).toBe(1);
    await pass(1500);
    expect(asked).toBe(2);
    // the last answer has come: a page opened after it still has it
    await act(async () => root.render(page(false)));
    await act(async () => root.render(page(true)));
    expect(box.querySelector(".extension-mark")!.className).toContain("there");
  });

  it("not made for this computer say so, with no sign", async () => {
    answers = [at("missing")];
    await act(async () =>
      root.render(<Extensions path={[]} onPath={() => {}} />),
    );
    expect(box.querySelector(".extension-mark")).toBeNull();
    expect(box.querySelector(".extension-card .muted")!.textContent).toMatch(
      /computer/,
    );
  });

  it("are sorted by name or category, and shown by category", () => {
    const list = [
      {
        name: "python",
        categories: ["web", "design"],
        state: "installed" as const,
      },
      { name: "zeta", categories: ["web"], state: "missing" as const },
      { name: "ffmpeg", categories: ["required"], state: "installed" as const },
      {
        name: "alpha",
        categories: ["new to this app"],
        state: "fetching" as const,
      },
    ];
    const got = (
      ...how: ["name" | "category", "all" | "design" | "installed"]
    ) => arranged(list, ...how).map((c) => c.name);
    expect(got("name", "all")).toEqual(["alpha", "ffmpeg", "python", "zeta"]);
    expect(got("category", "all")).toEqual([
      "ffmpeg",
      "python",
      "zeta",
      "alpha",
    ]);
    expect(got("name", "installed")).toEqual(["ffmpeg", "python"]);
    expect(got("name", "design")).toEqual(["python"]);
  });

  it("are settled when nothing moves", () => {
    expect(settled(at("fetching"))).toBe(false);
    expect(settled(at("waiting"))).toBe(true);
  });

  it("one opened shows its README, then its changelog, and closes", async () => {
    const page = { readme: "# The readme", changelog: "# What changed" };
    vi.stubGlobal(
      "fetch",
      async (url: string) =>
        new Response(
          JSON.stringify(
            url.endsWith("/ffmpeg")
              ? {
                  author: "Ringil Technologies",
                  verified: true,
                  project: "https://ffmpeg.org",
                  source: "https://github.com/a/b",
                  license: "LGPL",
                  ...page,
                }
              : at("installed"),
          ),
          { headers: { "Content-Type": "application/json" } },
        ),
    );
    const went: string[][] = [];
    const show = (path: string[]) =>
      act(async () =>
        root.render(<Extensions path={path} onPath={(p) => went.push(p)} />),
      );
    await show([]);
    await act(async () =>
      box.querySelector<HTMLElement>(".extension-card")!.click(),
    );
    expect(went).toEqual([["ffmpeg"]]);
    await show(["ffmpeg"]);
    const panel = () => box.querySelector(".extension-panel")!;
    expect(panel().textContent).toContain("9.1");
    expect(document.activeElement).toBe(panel());
    expect(panel().querySelector(".artifact-bar a")!.getAttribute("href")).toBe(
      "https://github.com/a/b",
    );
    expect(panel().textContent).toContain("The readme");
    expect(panel().querySelector(".extension-author [role=img]")).toBeTruthy();
    await act(async () =>
      box.querySelectorAll<HTMLElement>("[role=tab]")[1].click(),
    );
    expect(panel().textContent).toContain("What changed");
    expect(panel().textContent).not.toContain("The readme");
    await act(async () =>
      panel().dispatchEvent(
        new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
      ),
    );
    expect(went.at(-1)).toEqual([]);
    await show(["~first"]);
    expect(went.at(-1)).toEqual(["ffmpeg"]);
    await show(["gone"]);
    expect(went.at(-1)).toEqual([]);
    expect(box.querySelector(".extension-panel")).toBeNull();
  });

  it("never renders non-https URLs as clickable links", async () => {
    vi.stubGlobal(
      "fetch",
      async (url: string) =>
        new Response(
          JSON.stringify(
            url.endsWith("/ffmpeg")
              ? {
                  author: "Untrusted",
                  verified: false,
                  project: "javascript:alert(1)",
                  source: "javascript:alert(2)",
                  license: "LGPL",
                  readme: "# Hi",
                  changelog: "# Log",
                }
              : at("installed"),
          ),
          { headers: { "Content-Type": "application/json" } },
        ),
    );
    await act(async () =>
      root.render(<Extensions path={["ffmpeg"]} onPath={() => {}} />),
    );
    const links = Array.from(box.querySelectorAll("a"));
    expect(
      links.some((a) => /^javascript:/i.test(a.getAttribute("href") ?? "")),
    ).toBe(false);
    expect(box.querySelector(".artifact-bar a")).toBeNull();
  });
});
