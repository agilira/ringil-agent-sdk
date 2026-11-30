import { describe, it, expect } from "vitest";
import { cite, onCite, withCites, citeLabel, type Cite } from "../src/cites";
const c = (o: Partial<Cite> = {}): Cite => ({
  path: "/home/a/site/404.html",
  name: "404.html",
  from: 8,
  to: 12,
  text: "<meta>\n<title>x</title>",
  language: "html",
  ...o,
});
describe("cites", () => {
  it("labels a chip by file and lines", () => {
    expect(citeLabel(c(), "lines", "line")).toBe("404.html · lines 8–12");
    expect(citeLabel(c({ to: 8 }), "righe", "riga")).toBe("404.html · riga 8");
  });
  it("sends the path, the lines and their text after the message", () => {
    expect(withCites("use green here", [c()])).toBe(
      "use green here\n\n/home/a/site/404.html, lines 8-12:\n```html\n<meta>\n<title>x</title>\n```",
    );
    expect(withCites("only text", [])).toBe("only text");
    // the lines alone, with nothing written
    expect(withCites("  ", [c({ to: 8 })])).toMatch(
      /^\/home\/a\/site\/404.html, line 8:/,
    );
  });
  it("fences lines that hold backticks of their own", () => {
    const sent = withCites("", [c({ text: "```js\nx\n```", language: "md" })]);
    expect(sent).toContain("````md\n```js\nx\n```\n````");
  });
  it("keeps a cite for the composer shown next, then hands new ones at once", () => {
    cite(c({ from: 1, to: 1 }));
    const got: Cite[] = [];
    const stop = onCite((x) => got.push(x));
    expect(got.map((x) => x.from)).toEqual([1]);
    cite(c({ from: 2, to: 2 }));
    expect(got.map((x) => x.from)).toEqual([1, 2]);
    stop();
    cite(c({ from: 3, to: 3 })); // none on screen: waits
    const later: Cite[] = [];
    onCite((x) => later.push(x))();
    expect(later.map((x) => x.from)).toEqual([3]);
  });
});
