import {
  $getState,
  $setState,
  createState,
  ParagraphNode,
  type ElementNode,
  type LexicalNode,
} from "lexical";
import { HeadingNode, QuoteNode } from "@lexical/rich-text";
import { ListNode } from "@lexical/list";
import { TableNode } from "@lexical/table";
import { CodeNode } from "@lexical/code-core";

// spacedBlocks are the root-level document blocks that carry their own
// spacing (docmd.ts alignment/style serialization and docformat.ts's
// $setChosenSpace share this list so neither drifts).
export const spacedBlocks = [
  ParagraphNode,
  HeadingNode,
  QuoteNode,
  ListNode,
  TableNode,
  CodeNode,
];
export const isSpacedBlock = (n: unknown): n is ElementNode =>
  spacedBlocks.some((type) => n instanceof type);

// A block's own spacing (18/12, Antonio: with text chosen, the lines
// and the space before and after are the chosen paragraphs' own; with
// none, the document's): its lines as a multiple of the size, a space
// before it and after it (three quarters of a line, or none). Kept on
// the block as CSS (spaceState: line-height, margin-top, margin-bottom,
// in that order, "" none), and in the file as the style of the <div>
// that aligns it: <div style="line-height: 1.15; margin-bottom: 0">.
export type BlockSpace = { line?: number; before?: boolean; after?: boolean };
export const spaceState = createState("ringilSpace", {
  parse: (v) => (typeof v === "string" ? cssOfSpace(spaceOfCss(v)) : ""),
});
const spaceGap = "0.75em";

// spaceOfCss reads a block's spacing from CSS; what is not its own (a
// colour, a line height out of 1 to 2) left out.
export function spaceOfCss(css: string): BlockSpace {
  const out: BlockSpace = {};
  for (const part of css.split(";")) {
    const [k, v = ""] = part.split(":").map((x) => x.trim().toLowerCase());
    const n = parseFloat(v);
    if (k === "line-height" && /^[\d.]+$/.test(v) && n >= 1 && n <= 2)
      out.line = Math.round(n * 100) / 100;
    else if (
      (k === "margin-top" || k === "margin-bottom") &&
      /^(0|0\.75em)$/.test(v)
    )
      out[k === "margin-top" ? "before" : "after"] = n !== 0;
  }
  return out;
}

// cssOfSpace is a block's spacing as CSS, the same for the same spacing.
export function cssOfSpace(s: BlockSpace): string {
  const parts: string[] = [];
  if (s.line) parts.push(`line-height: ${s.line}`);
  if (s.before !== undefined)
    parts.push(`margin-top: ${s.before ? spaceGap : "0"}`);
  if (s.after !== undefined)
    parts.push(`margin-bottom: ${s.after ? spaceGap : "0"}`);
  return parts.join("; ");
}

// $spaceOf, $setSpace: a block's own spacing (a paragraph, a heading, a
// quote), each unsaid the document's
export function $spaceOf(n: LexicalNode): BlockSpace {
  return spaceOfCss($getState(n, spaceState));
}
export function $setSpace(n: LexicalNode, s: BlockSpace) {
  $setState(n, spaceState, cssOfSpace(s));
}

// drawSpace puts a block's own spacing on its element, or takes it off
export function drawSpace(el: HTMLElement, s: BlockSpace) {
  const put = (k: string, v: string | undefined) =>
    v === undefined ? el.style.removeProperty(k) : el.style.setProperty(k, v);
  put("line-height", s.line ? String(s.line) : undefined);
  const gap = (on: boolean | undefined) =>
    on === undefined ? undefined : on ? spaceGap : "0";
  put("--doc-before", gap(s.before));
  put("--doc-after", gap(s.after));
}
