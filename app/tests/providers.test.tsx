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
