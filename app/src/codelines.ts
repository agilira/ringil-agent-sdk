// codelines.ts: a rehype plugin that puts each line of a block of code in
// a span.line of its own (after highlighting: a token's spans cut at the
// line's end and opened again on the next), so that the code view numbers
// its lines and wraps a long one under its own number.
import type { Element, ElementContent, Root, Text } from "hast";

type Line = ElementContent[];

// split is children as lines: a text cut at each newline, an element (a
// highlighted token) copied on every line it spans.
export function split(children: ElementContent[]): Line[] {
  const lines: Line[] = [[]];
  for (const child of children) {
    if (child.type === "text") {
      child.value.split("\n").forEach((part, i) => {
        if (i > 0) lines.push([]);
        if (part)
          lines[lines.length - 1].push({ type: "text", value: part } as Text);
      });
    } else if (child.type === "element") {
      split(child.children).forEach((sub, i) => {
        if (i > 0) lines.push([]);
        if (sub.length)
          lines[lines.length - 1].push({ ...child, children: sub } as Element);
      });
    } else {
      lines[lines.length - 1].push(child);
    }
  }
  return lines;
}

// codeLines is the plugin: each pre > code's lines in span.line (the
// newline that ends the code makes no empty line of its own).
export default function codeLines() {
  return (tree: Root) => {
    const visit = (node: Root | Element) => {
      for (const child of node.children) {
        if (child.type !== "element") continue;
        if (child.tagName === "pre") {
          for (const code of child.children) {
            if (code.type === "element" && code.tagName === "code") {
              const lines = split(code.children);
              if (lines.length > 1 && lines[lines.length - 1].length === 0)
                lines.pop();
              code.children = lines.map((line): Element => ({
                type: "element",
                tagName: "span",
                properties: { className: ["line"] },
                // its newline kept: a copy keeps the empty lines
                children: [...line, { type: "text", value: "\n" }],
              }));
            }
          }
        } else visit(child);
      }
    };
    visit(tree);
  };
}
