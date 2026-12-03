import { describe, expect, it } from "vitest";
import { searcher } from "../src/TopTools";
import type { Provider } from "../src/types";

const tavily = { name: "tavily", title: "Tavily" };
const brave = { name: "brave", title: "Brave Search" };
const providers = [
  {
    name: "google",
    native: true,
    models: [{ id: "gemini-3.5-flash", title: "Gemini 3.5 Flash" }],
  },
] as unknown as Provider[];

// 03/12: the globe says only who searches now: the model when it has its
// own search, else the first search provider with a key, else nobody.
describe("the search globe", () => {
  it("names the model with its own search, its provider's logo", () => {
    expect(
      searcher(
        { own: true, list: [tavily] },
        "google:gemini-3.5-flash",
        providers,
      ),
    ).toEqual({
      logo: "google",
      title: "Gemini 3.5 Flash",
    });
  });
  it("names the first provider with a key for a model without", () => {
    expect(
      searcher(
        { own: false, list: [tavily, brave] },
        "ollama:qwen3:8b",
        providers,
      ),
    ).toEqual({
      logo: "tavily",
      title: "Tavily",
    });
  });
  it("names nobody when nothing can search", () => {
    expect(
      searcher({ own: false, list: [] }, "ollama:qwen3:8b", providers),
    ).toBeUndefined();
  });
});
