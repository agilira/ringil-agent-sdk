import { describe, it, expect } from "vitest";
import { readFileSync } from "node:fs";
import { renderToStaticMarkup } from "react-dom/server";
import { Markdown } from "../src/ui";

// tests/specimen.md holds every element an answer can hold (Markdown with
// GFM: raw HTML is never drawn); each one has its own style, or is named
// here as one that takes its parent's (screens 23: a table head drawn
// black because nothing styled it)
const specimen = readFileSync(
  new URL("./specimen.md", import.meta.url),
  "utf8",
);
const css = readFileSync(new URL("../src/style.css", import.meta.url), "utf8");
const inherits = [
  "em",
  "br",
  "thead",
  "tbody",
  "tr",
  "span",
  "div",
  "button",
  "section",
  // an icon's (Copy's): the icons' own rules (.ico)
  "svg",
  "path",
  "rect",
  "circle",
];
const drawn = [
  "a",
  "blockquote",
  "code",
  "del",
  "em",
  "h1",
  "h2",
  "h3",
  "h4",
  "h5",
  "h6",
  "hr",
  "input",
  "li",
  "ol",
  "p",
  "pre",
  "section",
  "strong",
  "sup",
  "table",
  "td",
  "th",
  "thead",
  "ul",
];

describe("every element of an answer has a style", () => {
  const html = renderToStaticMarkup(<Markdown text={specimen} />);
  const tags = new Set(
    [...html.matchAll(/<([a-z0-9]+)[\s>/]/g)].map((m) => m[1]),
  );
  it("the specimen draws them all", () => {
    for (const t of drawn) expect(tags, t).toContain(t);
  });
  // the selectors whose element is the tag itself (".markdown sup a" is
  // a link's, not a sup's), in a rule of an answer's
  const subjects = new Set(
    [...css.replace(/\/\*[\s\S]*?\*\//g, "").matchAll(/([^{}]+)\{/g)]
      .flatMap((m) => m[1].split(","))
      .map((sel) => sel.trim())
      .filter((sel) => /^(\.turn )?\.(markdown|code-block)\b/.test(sel))
      .map((sel) => /([a-z][a-z0-9]*)[^\s>+~]*$/.exec(sel)?.[1]),
  );
  it("each is styled, or takes its parent's style on purpose", () => {
    const unstyled = [...tags].filter(
      (t) => !inherits.includes(t) && !subjects.has(t),
    );
    expect(unstyled).toEqual([]);
  });
});
