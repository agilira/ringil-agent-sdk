import { describe, it, expect, beforeAll } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { Markdown, cssColor } from "../src/ui";
import { split } from "../src/codelines";
const lines = (html: string) =>
  [
    ...html.matchAll(
      /<span class="line">(.*?)<\/span>(?=<span class="line">|<\/code>)/gs,
    ),
  ].map((m) => m[1].replace(/<[^>]+>/g, "").replace(/\n$/, "")); // each ends in its newline
beforeAll(() => {
  // the browser's: a colour it knows (node has no CSS)
  (globalThis as { CSS?: unknown }).CSS = {
    supports: (_: string, v: string) => !/nonsense/.test(v),
  };
});
describe("code lines", () => {
  it("numbers each line, a token over several lines cut on each", () => {
    const html = renderToStaticMarkup(
      <Markdown
        lines
        text={"```js\nconst a = `one\ntwo`;\n\nlet b = 2;\n```"}
      />,
    );
    expect(lines(html)).toEqual(["const a = `one", "two`;", "", "let b = 2;"]);
    // the string's colour on both its lines
    expect(html.match(/hljs-string/g)?.length).toBe(2);
  });
  it("leaves the chat's blocks as they are", () => {
    const html = renderToStaticMarkup(<Markdown text={"```\na\nb\n```"} />);
    expect(html).not.toContain('class="line"');
  });
  it("splits text and elements alike", () => {
    const got = split([
      { type: "text", value: "x\n" },
      {
        type: "element",
        tagName: "span",
        properties: {},
        children: [{ type: "text", value: "y\nz" }],
      },
    ]);
    expect(got.length).toBe(3); // x | y | z
    expect(JSON.stringify(got[2])).toContain('"z"');
  });
});
describe("colour swatches", () => {
  it("knows a colour written alone", () => {
    for (const c of [
      "#0F0E0D",
      "#fff",
      "#e0a45880",
      "rgb(245, 242, 236)",
      "rgba(245,242,236,.62)",
      "hsl(30 50% 40%)",
      "oklch(70% 0.1 60)",
    ])
      expect(cssColor(c)).toBe(c);
    for (const c of [
      "#ggg",
      "#12345",
      "red",
      "rgb(1,2,3); x",
      "url(x)",
      "rgb(nonsense)",
      "#fff and more",
    ])
      expect(cssColor(c)).toBe("");
  });
  it("shows a swatch beside a colour in inline code, not in a block", () => {
    const html = renderToStaticMarkup(
      <Markdown
        text={
          "Accent `#E0A458` and `fmt`.\n\n```css\n#E0A458\n```\n\n```\n#E0A458\n```"
        }
      />,
    );
    expect(html.match(/class="swatch"/g)?.length).toBe(1);
    expect(html).toContain("background:#E0A458");
  });
});
describe("colour swatches inside code", () => {
  it("puts one before each colour of a longer piece of inline code", () => {
    const html = renderToStaticMarkup(
      <Markdown
        text={
          "Now `background: linear-gradient(135deg, #f5f7fa 0%, rgb(195 207 226) 100%);` here."
        }
      />,
    );
    expect(html.match(/class="swatch"/g)?.length).toBe(2);
    expect(html).toContain("background:#f5f7fa");
    // each swatch kept with its colour: they never wrap apart
    expect(html).toMatch(
      /<span class="color"><span class="swatch"[^>]*><\/span>#f5f7fa<\/span>/,
    );
    // the text itself whole
    expect(html.replace(/<[^>]+>/g, "")).toContain(
      "background: linear-gradient(135deg, #f5f7fa 0%, rgb(195 207 226) 100%);",
    );
  });
  it("leaves alone what only looks like one", () => {
    const html = renderToStaticMarkup(
      <Markdown
        text={
          "`issue#123`, `#12345`, `&#123;`, `collab(x)`, `#fffz`, `#1234`, `#20261130`"
        }
      />,
    );
    expect(html).not.toContain("swatch");
  });
});
