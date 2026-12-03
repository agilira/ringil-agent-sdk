import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { join } from "node:path";

// 03/12: a key written twice in a locale file is one the parser keeps
// silently (the Search Providers tab came out as "Filter"); and both
// languages have the same keys.
describe("locales", () => {
  const keysOf = (lang: string) =>
    [
      ...readFileSync(
        join(__dirname, `../src/locales/${lang}.json`),
        "utf8",
      ).matchAll(/^ {2}"([^"]+)":/gm),
    ].map((m) => m[1]);
  for (const lang of ["it", "en"])
    it(`${lang} has each key once`, () => {
      const keys = keysOf(lang);
      expect(keys.filter((k, i) => keys.indexOf(k) !== i)).toEqual([]);
    });
  it("it and en have the same keys", () => {
    expect([...keysOf("it")].sort()).toEqual([...keysOf("en")].sort());
  });
});
