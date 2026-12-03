import { describe, it, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { Providers } from "../src/Providers";
// 02/12: a provider's screen has its own title in the page, while the
// catalog and the list are still on their way too (the page hides its own)
const h1s = (path: string[]) =>
  renderToStaticMarkup(<Providers path={path} onPath={() => {}} />).split("<h1")
    .length - 1;
describe("providers' screens", () => {
  it("keep one title while loading", () => {
    expect(h1s(["openai"])).toBe(1);
    expect(h1s(["~new"])).toBe(1);
  });
  it("leave the list's title to the page", () => {
    expect(h1s([])).toBe(0);
  });
});

// 03/12: a provider at a glance, dots everywhere. A row: green it works,
// red it cannot answer (key refused or missing, server off), grey a key
// not tried yet. The manage pages: a key missing is hollow, not red.
import { dotSaid } from "../src/Providers";
describe("a provider at a glance", () => {
  const cls = (k: Parameters<typeof dotSaid>[0], row = false) =>
    dotSaid(k, row)?.cls;
  it("dots a row by what it can do", () => {
    expect(cls({ set: true, check: "ok" }, true)).toBe("ok");
    expect(cls({ set: true, check: "refused" }, true)).toBe("bad");
    expect(cls({ set: false }, true)).toBe("bad");
    expect(cls({ set: true }, true)).toBe("unchecked");
  });
  it("dots a server on this machine by whether it answers", () => {
    expect(cls({ set: true, local: true, reach: "up" }, true)).toBe("ok");
    expect(cls({ set: true, local: true, reach: "down" }, true)).toBe("bad");
    expect(dotSaid({ set: true, local: true })).toBeNull();
  });
  it("leaves a key missing hollow in the manage pages", () => {
    expect(cls({ set: false })).toBe("none");
    expect(dotSaid({ set: false, local: true, reach: "down" })?.label).toBe(
      "serverDown",
    );
  });
});
