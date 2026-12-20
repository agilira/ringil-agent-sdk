// docformat.ts: what the bar of a document reads and does on its page
//
// What is where the person writes (DocAt: the paragraph's style, the
// text's marks, its colour, its link, the list it is in) and what the bar
// does there, each only where the Markdown keeps it (F3, 17/12): no
// heading in a table's cell, no alignment in a list, no bold in code.

import {
  $holdsBlocks,
  $isCollapsibleContentNode,
  $isCollapsibleNode,
  $isCollapsibleTitleNode,
} from "./doccollapse";
import {
  $setSpace,
  $spaceOf,
  isSpacedBlock,
  spaceState,
  type BlockSpace,
} from "./docspace";
import {
  $createParagraphNode,
  $createTextNode,
  $findMatchingParent,
  $isParagraphNode,
  type ParagraphNode,
  $getRoot,
  $getSelection,
  $isElementNode,
  $isLineBreakNode,
  $isRangeSelection,
  $isRootOrShadowRoot,
  $isTabNode,
  $isTextNode,
  $addUpdateTag,
  type LexicalNode,
  type RangeSelection,
  type TextNode,
  type TextFormatType,
  type LexicalEditor,
  $getState,
  type ElementNode,
} from "lexical";
import {
  $createHeadingNode,
  $createQuoteNode,
  $isHeadingNode,
  $isQuoteNode,
  type HeadingNode,
  type QuoteNode,
  type HeadingTagType,
} from "@lexical/rich-text";
import {
  $createCodeNode,
  $isCodeNode,
  type CodeNode,
} from "@lexical/code-core";
import {
  $insertList,
  $isListItemNode,
  $isListNode,
  $removeList,
  type ListType,
} from "@lexical/list";
import {
  $createLinkNode,
  $isLinkNode,
  $toggleLink,
  type LinkNode,
} from "@lexical/link";
import { $isTableCellNode, $isTableSelection } from "@lexical/table";
import { $createHorizontalRuleNode } from "@lexical/extension";
import { $insertNodeToNearestRoot } from "@lexical/utils";
import {
  $getSelectionStyleValueForProperty,
  $patchStyleText,
  $copyBlockFormatIndent,
  $setBlocksType,
  createDOMRange,
} from "@lexical/selection";

// barTag marks a page changed from the bar (a task list made from it is
// the list's, not the item's alone as when "[ ] " is typed: docmd.ts)
export const barTag = "ringil-bar";

export type DocStyle = "normal" | HeadingTagType;
export type DocAlign = "" | "center" | "right" | "justify";
export type DocList = "" | "bullet" | "number" | "check";

// DocAt is what is at the person's place on the page.
export type DocAt = {
  // there: the page has a place to act on (a range of text)
  there: boolean;
  style: DocStyle;
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  // sup, sub: raised or lowered (x², H₂O)
  sup: boolean;
  sub: boolean;
  code: boolean;
  // color, highlight: the text's, "" when none, mixed when not one for
  // all of it
  color: string;
  highlight: string;
  // link: the address of the one link the text is in, "" none
  link: string;
  // text: the text chosen (a link's own when the place is in one)
  text: string;
  align: DocAlign;
  // space: the block's own spacing (docspace.ts), chosen: text is chosen
  // (the spacing then the chosen blocks', else the document's)
  space: BlockSpace;
  chosen: boolean;
  list: DocList;
  quote: boolean;
  codeBlock: boolean;
  inTable: boolean;
  // inTitle: in a collapsible section's title (doccollapse.ts): a line
  // of text, no heading, list or block made of it
  inTitle: boolean;
  // canUndo, canRedo: the person's writing to undo or redo, or a step of
  // the document's (the agent's turn) to go to (DocEditor.tsx)
  canUndo: boolean;
  canRedo: boolean;
  // words: the page's, as a counter says them; chosenWords, the chosen
  // text's (0 with nothing chosen)
  words: number;
  chosenWords: number;
};

export const emptyAt: DocAt = {
  there: false,
  style: "normal",
  bold: false,
  italic: false,
  underline: false,
  strike: false,
  sup: false,
  sub: false,
  code: false,
  color: "",
  highlight: "",
  link: "",
  text: "",
  align: "",
  space: {},
  chosen: false,
  list: "",
  quote: false,
  codeBlock: false,
  inTable: false,
  inTitle: false,
  canUndo: false,
  canRedo: false,
  words: 0,
  chosenWords: 0,
};

// countWords is how many words a text has, as Docs counts them: letters
// and digits, one word across an apostrophe or a hyphen (l'agente,
// e-mail)
export function countWords(text: string): number {
  return (text.match(/[\p{L}\p{N}]+(?:['’-][\p{L}\p{N}]+)*/gu) ?? []).length;
}

// Can is what the bar may do at a place: each tool off where the
// Markdown would not keep what it does.
export type Can = {
  style: boolean;
  marks: boolean;
  link: boolean;
  align: boolean;
  list: boolean;
  block: boolean;
};

export function can(at: DocAt): Can {
  const there = at.there;
  const prose = there && !at.codeBlock;
  return {
    // a cell holds a line of text, no heading, list or block
    style: there && !at.inTable && !at.inTitle,
    marks: prose,
    link: prose && !at.inTitle,
    // alignment is the page's own paragraphs', headings', quotes'
    align: prose && !at.inTable && !at.inTitle && at.list === "",
    list: there && !at.inTable && !at.inTitle,
    block: there && !at.inTable && !at.inTitle,
  };
}

// $block is the block the point is in: its top one on the page or in a
// table's cell, a list's item for a list
function $block(node: LexicalNode): LexicalNode {
  const item = $findMatchingParent(node, $isListItemNode);
  if (item) return item;
  return (
    $findMatchingParent(node, (n) => {
      const p = n.getParent();
      return p !== null && $isRootOrShadowRoot(p);
    }) ?? node
  );
}

// $linkOf is the link the node is in, if any
const $linkOf = (n: LexicalNode) =>
  $findMatchingParent(n, $isLinkNode) as LinkNode | null;

// $inLink is the link the selection is in, excluding its collapsed start/end
// edges where newly typed text would go outside the link
function $inLink(sel: RangeSelection): LinkNode | null {
  const anchor = sel.anchor.getNode();
  const linkA = $linkOf(anchor);
  const linkF = $linkOf(sel.focus.getNode());
  if (!linkA || !linkF || !linkA.is(linkF)) return null;
  if (
    sel.isCollapsed() &&
    (sel.anchor.offset === 0
      ? $isTextNode(anchor) && anchor.is(linkA.getFirstDescendant())
      : $isTextNode(anchor) &&
        sel.anchor.offset === anchor.getTextContentSize() &&
        anchor.is(linkA.getLastDescendant()))
  )
    return null;
  return linkA;
}

// $chosenTexts are the text nodes the range chooses some of (one it only
// touches at its edge is not chosen)
function $chosenTexts(sel: RangeSelection): TextNode[] {
  const [start, end] = sel.isBackward()
    ? [sel.focus, sel.anchor]
    : [sel.anchor, sel.focus];
  return sel.getNodes().filter((n): n is TextNode => {
    if (!$isTextNode(n)) return false;
    if (n.is(start.getNode()) && start.offset === n.getTextContentSize())
      return false;
    if (n.is(end.getNode()) && end.offset === 0) return false;
    return true;
  });
}

// $marked: the chosen text all has the mark (as Docs' B lit only when all
// of it is bold); nothing chosen, the mark the next letter takes
function $marked(sel: RangeSelection, format: TextFormatType): boolean {
  if (sel.isCollapsed()) return sel.hasFormat(format);
  const texts = $chosenTexts(sel);
  return texts.length > 0 && texts.every((t) => t.hasFormat(format));
}

// mixed: the chosen text has more than one colour (none among them)
export const mixed = "mixed";

// $colourOf is the chosen text's colour (or highlight): "" none, mixed
// when not one for all of it
function $colourOf(
  sel: RangeSelection,
  what: "color" | "background-color",
): string {
  if (sel.isCollapsed())
    return $getSelectionStyleValueForProperty(sel, what, "");
  const of = (t: TextNode) =>
    new RegExp(`(?:^|;)\\s*${what}\\s*:\\s*([^;]+)`)
      .exec(t.getStyle())?.[1]
      ?.trim() ?? "";
  const all = new Set($chosenTexts(sel).map(of));
  return all.size === 1 ? [...all][0] : all.size === 0 ? "" : mixed;
}

// $readAt is DocAt of the page now (in a read or an update).
export function $readAt(): Omit<DocAt, "canUndo" | "canRedo"> {
  const sel = $getSelection();
  const words = countWords($getRoot().getTextContent());
  if ($isTableSelection(sel))
    return {
      ...emptyAt,
      inTable: true,
      words,
      chosenWords: countWords(sel.getTextContent()),
    };
  if (!$isRangeSelection(sel)) return { ...emptyAt, words };
  const anchor = sel.anchor.getNode();
  const block = $block(anchor);
  const list = $findMatchingParent(anchor, $isListNode);
  const link = $inLink(sel);
  const align = $isElementNode(block) ? block.getFormatType() : "";
  return {
    there: true,
    style: $isHeadingNode(block) ? block.getTag() : "normal",
    bold: $marked(sel, "bold"),
    italic: $marked(sel, "italic"),
    underline: $marked(sel, "underline"),
    strike: $marked(sel, "strikethrough"),
    sup: $marked(sel, "superscript"),
    sub: $marked(sel, "subscript"),
    code: $marked(sel, "code"),
    color: $colourOf(sel, "color"),
    highlight: $colourOf(sel, "background-color"),
    link: link?.getURL() ?? "",
    text:
      link && sel.isCollapsed() ? link.getTextContent() : sel.getTextContent(),
    align:
      align === "center" || align === "right" || align === "justify"
        ? align
        : "",
    space: $spaceOf($pageBlock(anchor) ?? $getRoot()),
    chosen: !sel.isCollapsed(),
    list: list ? (list.getListType() as DocList) : "",
    quote: $isQuoteNode(block),
    codeBlock: $isCodeNode(block),
    inTitle:
      !!$findMatchingParent(anchor, $isCollapsibleTitleNode) ||
      !!$findMatchingParent(sel.focus.getNode(), $isCollapsibleTitleNode),
    inTable:
      !!$findMatchingParent(anchor, $isTableCellNode) ||
      !!$findMatchingParent(sel.focus.getNode(), $isTableCellNode),
    words,
    chosenWords: sel.isCollapsed() ? 0 : countWords(sel.getTextContent()),
  };
}

// $range is the selection when it is a range of text, else null
function $range(): RangeSelection | null {
  const sel = $getSelection();
  return $isRangeSelection(sel) ? sel : null;
}

// $setStyle makes the chosen blocks normal text or a heading.
export function $setStyle(style: DocStyle) {
  if (!$range()) return;
  $addUpdateTag(barTag);
  // the lines chosen alone (18/12, Antonio: the whole paragraph went)
  $isolateLines(false);
  const sel = $range();
  if (!sel) return;
  $setBlocksType(
    sel,
    () =>
      style === "normal" ? $createParagraphNode() : $createHeadingNode(style),
    $keepSpace,
  );
}

// $setList makes the chosen blocks a list of kind, or, already one, text
// again (as Docs' list buttons).
export function $setList(kind: Exclude<DocList, "">, now: DocList) {
  $addUpdateTag(barTag);
  const at = $range()?.anchor.getNode();
  const top = at && $pageBlock(at);
  if (!top) return;
  const space = $spaceOf(top);
  // the blocks it is made of, between the ones before and after it
  const before = top.getPreviousSibling();
  const after = top.getNextSibling();
  if (kind === now) $removeList();
  else {
    $isolateLines(false);
    $insertList(kind as ListType);
  }
  // the list's spacing on the paragraphs it gives back, a paragraph's on
  // the list made of it (audit 18/12: lost)
  if (!Object.keys(space).length) return;
  let n = before ? before.getNextSibling() : $getRoot().getFirstChild();
  for (; n && !n.is(after); n = n.getNextSibling())
    if (!$getState(n, spaceState)) $setSpace(n, space);
}

// $setQuote makes the chosen blocks a quote, or a quote text again.
export function $setQuote(now: boolean) {
  if (!$range()) return;
  $addUpdateTag(barTag);
  if (!now) $isolateLines(false);
  const sel = $range();
  if (!sel) return;
  $setBlocksType(
    sel,
    () => (now ? $createParagraphNode() : $createQuoteNode()),
    $keepSpace,
  );
}

// $setCodeBlock makes the chosen text a block of code (its lines kept),
// or a block of code text again, a paragraph a line, the person's place
// kept on its line.
export function $setCodeBlock(now: boolean) {
  if (!$range()) return;
  $addUpdateTag(barTag);
  if (!now) $isolateLines(false);
  const sel = $range();
  if (!sel) return;
  if (now) {
    const code = $findMatchingParent(sel.anchor.getNode(), $isCodeNode);
    if (code) $uncode(code as CodeNode, sel);
    return;
  }
  // within one block, the whole block, as Docs' (audit 17/12: a word
  // chosen took the rest of its line into the code)
  const one = $block(sel.anchor.getNode()).is($block(sel.focus.getNode()));
  if (sel.isCollapsed() || one) {
    $setBlocksType(sel, () => $createCodeNode(), $keepSpace);
    return;
  }
  // several blocks: the first one's spacing (18/12, Antonio: no debt)
  const first = $pageBlock(
    sel.isBackward() ? sel.focus.getNode() : sel.anchor.getNode(),
  );
  const space = first ? $spaceOf(first) : {};
  const text = sel.getTextContent();
  const code = $createCodeNode();
  sel.insertNodes([code]);
  $range()?.insertRawText(text);
  $setSpace(code, space);
}

function $uncode(code: CodeNode, sel: RangeSelection) {
  // where the place is in the code's text, as a line and a column
  let at = 0;
  let offset = -1;
  for (const n of code.getChildren()) {
    if (n.is(sel.anchor.getNode())) {
      offset = at + sel.anchor.offset;
      break;
    }
    at += $isLineBreakNode(n) ? 1 : n.getTextContentSize();
  }
  if (offset < 0) offset = sel.anchor.type === "element" ? at : 0;
  const text = code.getTextContent();
  const before = text.slice(0, offset);
  const line = before.split("\n").length - 1;
  const column = offset - (before.lastIndexOf("\n") + 1);
  const paragraphs = text.split("\n").map((l) => {
    const p = $createParagraphNode();
    if (l) p.append($createTextNode(l));
    return p;
  });
  // the code's own spacing on each paragraph it gives back
  for (const p of paragraphs) $keepSpace(code, p);
  code.insertBefore(paragraphs[0]);
  for (let i = 1; i < paragraphs.length; i++)
    paragraphs[i - 1].insertAfter(paragraphs[i]);
  code.remove();
  const p = paragraphs[line];
  const t = p.getFirstChild();
  if ($isTextNode(t)) t.select(column, column);
  else p.selectStart();
}

// $isolateLines makes the lines chosen a paragraph of their own when
// their paragraph has more lines (a line break, Shift+Enter, or an
// agent's text with one line under another), so that an alignment moves
// them alone (18/12, Antonio: «Nasce una libreria…» chosen, the whole
// note moved). The caret's line alone with nothing chosen. close: the
// lines kept as close as they were (an alignment, a spacing), not for a
// block made of them (a heading, a list: its own space, 18/12).
export function $isolateLines(close = true) {
  const sel = $range();
  if (!sel) return;
  const [start, end] = sel.isBackward()
    ? [sel.focus, sel.anchor]
    : [sel.anchor, sel.focus];
  const first = lined(start.getNode());
  const last = lined(end.getNode());
  // a choice ending at a line's very start leaves that line out (a drag
  // to the next line's start, as Docs reads it)
  const endLine = (b: Lined) =>
    lineOf(b, end) - (!sel.isCollapsed() && atLineStart(end) ? 1 : 0);
  const short = !sel.isCollapsed() && atLineStart(end);
  if (first && first.is(last)) {
    const from = lineOf(first, start);
    $splitLines(first, from, Math.max(from, endLine(first)), close);
  } else {
    if (first) $splitLines(first, lineOf(first, start), Infinity, close);
    if (last) $splitLines(last, 0, Math.max(0, endLine(last)), close);
  }
  // the line left out is a paragraph now: the choice ends before it, so
  // that what follows aligns the lines chosen alone
  if (short) {
    const before = $findMatchingParent(
      end.getNode(),
      (x) => $isElementNode(x) && !x.isInline(),
    )?.getPreviousSibling();
    if ($isElementNode(before)) {
      const tail = before.getLastDescendant();
      if ($isTextNode(tail))
        end.set(tail.getKey(), tail.getTextContentSize(), "text");
      else end.set(before.getKey(), before.getChildrenSize(), "element");
    }
  }
}

// atLineStart: the point is at the start of a line after a break
function atLineStart(point: RangeSelection["anchor"]): boolean {
  if (point.offset !== 0) return false;
  let n: LexicalNode | null = point.getNode();
  while (n.getIndexWithinParent() === 0 && n.getParent()?.isInline()) {
    n = n.getParent();
    if (!n) return false;
  }
  return $isLineBreakNode(n.getPreviousSibling());
}

type Lined = ParagraphNode | HeadingNode | QuoteNode;

// lined is the block-holder's paragraph, heading or quote n is in, when
// it has lines (table cells or list items are never split into blocks)
function lined(n: LexicalNode): Lined | null {
  const b = $findMatchingParent(
    n,
    (x) => $isParagraphNode(x) || $isHeadingNode(x) || $isQuoteNode(x),
  ) as Lined | null;
  return b &&
    $holdsBlocks(b.getParent()) &&
    b.getChildren().some($isLineBreakNode)
    ? b
    : null;
}

// lineOf is the line of block a point is on, counted from 0
function lineOf(block: Lined, point: RangeSelection["anchor"]): number {
  const kids = block.getChildren();
  let at: number;
  if (point.getNode().is(block)) at = Math.min(point.offset, kids.length - 1);
  else {
    const top = $findMatchingParent(point.getNode(), (x) =>
      block.is(x.getParent()),
    );
    at = top ? top.getIndexWithinParent() : 0;
  }
  // a point on a line break is at its line's end
  return kids.slice(0, Math.max(at, 0)).filter($isLineBreakNode).length;
}

// $splitLines makes lines from..to (counted from 0, to Infinity for the
// last) of block one paragraph, the lines before and after theirs; the
// breaks between them go, the blocks keep block's kind and look.
function $splitLines(block: Lined, from: number, to: number, close: boolean) {
  const lines: LexicalNode[][] = [[]];
  for (const k of block.getChildren()) {
    if ($isLineBreakNode(k)) lines.push([k]);
    else lines[lines.length - 1].push(k);
  }
  const last = Math.min(to, lines.length - 1);
  if (from <= 0 && last >= lines.length - 1) return;
  $addUpdateTag(barTag);
  const was = $spaceOf(block);
  const like = (): Lined => {
    const b = $isHeadingNode(block)
      ? $createHeadingNode(block.getTag())
      : $isQuoteNode(block)
        ? $createQuoteNode()
        : $createParagraphNode();
    b.setFormat(block.getFormatType());
    b.setIndent(block.getIndent());
    $setSpace(b, was);
    return b;
  };
  // the lines stay as close as they were: no space at a cut (18/12,
  // Antonio: the line aligned came apart from its neighbours)
  const cut = (above: Lined, below: Lined) => {
    if (!close) return;
    $setSpace(above, { ...$spaceOf(above), after: false });
    $setSpace(below, { ...$spaceOf(below), before: false });
  };
  // each line after the first starts with its break: dropped at a cut
  const take = (b: Lined, part: LexicalNode[][]) =>
    part.forEach((line, i) => {
      for (const [j, n] of line.entries()) {
        if (i === 0 && j === 0 && $isLineBreakNode(n)) n.remove();
        else b.append(n);
      }
    });
  let after: Lined = block;
  if (from > 0) {
    const mid = like();
    take(mid, lines.slice(from, last + 1));
    block.insertAfter(mid);
    cut(block, mid);
    after = mid;
  }
  if (last < lines.length - 1) {
    const rest = like();
    take(rest, lines.slice(last + 1));
    after.insertAfter(rest);
    cut(after, rest);
  }
}

// $setChosenSpace gives the blocks the choice runs over (paragraphs,
// headings, quotes on the page) their own spacing, change over what they
// have; what comes out as the document's (doc) is left unsaid. The lines
// chosen apart first, as for an alignment.
export function $setChosenSpace(change: BlockSpace, doc: BlockSpace) {
  const sel = $range();
  if (!sel || sel.isCollapsed()) return;
  $isolateLines();
  const now = $range();
  if (!now) return;
  $addUpdateTag(barTag);
  // a list or a table: the whole of it (audit 18/12: nothing happened)
  const blocks = new Map<string, ElementNode>();
  for (const n of [now.anchor.getNode(), ...now.getNodes()]) {
    // the page's own block (a table's cell is a root of its own to
    // getTopLevelElement)
    const top = $pageBlock(n);
    if (isSpacedBlock(top)) blocks.set(top.getKey(), top);
  }
  for (const b of blocks.values()) {
    const next: BlockSpace = { ...$spaceOf(b), ...change };
    for (const k of ["line", "before", "after"] as const)
      if (next[k] === doc[k]) delete next[k];
    $setSpace(b, next);
  }
}

// $insertRule puts a divider after the block the person is in.
export function $insertRule() {
  if (!$range()) return;
  $addUpdateTag(barTag);
  // after the caret's line (18/12: in a paragraph of lines it was put in
  // the middle, a bare break left at the next line's start)
  const at = $range()?.focus;
  const block = at && lined(at.getNode());
  if (at && block && $holdsBlocks(block.getParent()))
    $splitLines(block, 0, lineOf(block, at), false);
  // in a list or a table, after the whole of it (audit 18/12: in a cell
  // a bare break was left behind)
  const focus = $range()?.focus.getNode();
  const top = focus && $pageBlock(focus);
  if (!top) {
    $insertNodeToNearestRoot($createHorizontalRuleNode());
    return;
  }
  const rule = $createHorizontalRuleNode();
  top.insertAfter(rule);
  // the place in the text after it, a new paragraph when there is none
  // (text, not a table's first cell: audit 18/12)
  const next = rule.getNextSibling();
  if ($isParagraphNode(next) || $isHeadingNode(next) || $isQuoteNode(next))
    next.selectStart();
  else {
    const p = $createParagraphNode();
    rule.insertAfter(p);
    p.select();
  }
}

// $pageBlock is the page's own block n is in (a table's cell is a root of
// its own to getTopLevelElement)
function $pageBlock(n: LexicalNode): LexicalNode | null {
  return $findMatchingParent(n, (x) => $holdsBlocks(x.getParent()));
}

// $keepSpace: a block made anew of another (a heading of a paragraph…)
// keeps its alignment, indent and own spacing (audit 18/12: the spacing
// was lost)
function $keepSpace(from: ElementNode, to: ElementNode) {
  $copyBlockFormatIndent(from, to);
  $setSpace(to, $spaceOf(from));
}

// $setFormat sets or clears one mark of the text (bold, a strike…), as
// Lexical's own keys do.
export function $setFormat(format: TextFormatType) {
  const sel = $range();
  if (!sel) return;
  $addUpdateTag(barTag);
  sel.formatText(format);
}

// $setColour gives the chosen text a colour (or its highlight), none
// with "": PlainExtension (docmd.ts) keeps it as the file will.
export function $setColour(what: "color" | "background-color", colour: string) {
  const sel = $range();
  if (!sel) return;
  $addUpdateTag(barTag);
  $patchStyleText(sel, { [what]: colour || null });
}

// linkHref is an address as written in the link's field, as a link
// keeps it: a web address without its https://, an e-mail, a phone;
// null when it is no address a page may open (a script's).
export function linkHref(input: string): string | null {
  const v = input.trim();
  // a phone: with its +, or digits and spaces alone (an address of
  // numbers, 192.168.1.1, or a date is none: audit 17/12)
  if (
    (/^\+[\d ()-]{6,}$/.test(v) || /^[\d ]{6,}$/.test(v)) &&
    /\d{6}/.test(v.replace(/\D/g, ""))
  )
    return "tel:" + v.replace(/[ ()-]/g, "");
  if (!v || /\s/.test(v)) return null;
  const scheme = /^([a-z][a-z0-9+.-]*):/i.exec(v)?.[1]?.toLowerCase();
  if (scheme) {
    if (!["http", "https", "mailto", "tel"].includes(scheme)) {
      // "localhost:8080" is a host and its port, not a scheme
      if (!/^[a-z0-9.-]+:\d+(\/|$)/i.test(v)) return null;
      return "http://" + v;
    }
    return v;
  }
  if (v.startsWith("#") || v.startsWith("/")) return v;
  if (/^[^@/]+@[^@/]+\.[^@/]+$/.test(v)) return "mailto:" + v;
  return "https://" + v;
}

// opensOut says whether a link of a page read opens, out of the app: a
// site's, a mail's, a phone's; never a script's, nor a file's name (no
// site to take it to).
export function opensOut(url: string): boolean {
  return /^(https?:\/\/|mailto:|tel:)/i.test(url.trim());
}

// $placeRect is where the person's place is on the page (in a read), for
// a box to open under it, as Docs': the link the place is in, else the
// chosen text, else the caret. Read from the editor's selection, not the
// window's: opened from the ⋯ the focus has left the page (audit 18/12).
export function $placeRect(editor: LexicalEditor): DOMRect | undefined {
  const sel = $range();
  if (!sel) return undefined;
  const link = $inLink(sel);
  const el = link ? editor.getElementByKey(link.getKey()) : null;
  const r = el
    ? el.getBoundingClientRect()
    : (() => {
        const range = createDOMRange(
          editor,
          sel.anchor.getNode(),
          sel.anchor.offset,
          sel.focus.getNode(),
          sel.focus.offset,
        );
        if (!range) return undefined;
        return range.collapsed
          ? (range.getClientRects()[0] ?? range.getBoundingClientRect())
          : range.getBoundingClientRect();
      })();
  return r && r.height > 0 ? r : undefined;
}

// addressOf is the link written when it is one, put right as linkHref
// does; null when it is words (a heading looked for, 18/12, Antonio: «a
// link pasted or a heading searched», one field). An address has its
// scheme, an anchor or a path, a mail, a phone, or a host with its dot.
export function addressOf(input: string): string | null {
  const v = input.trim();
  const looks =
    /^[a-z][a-z0-9+.-]*:/i.test(v) ||
    /^[#/]/.test(v) ||
    /^[^@\s/]+@[^@\s/]+\.[^@\s/]+$/.test(v) ||
    /^\+?[\d ()-]{6,}$/.test(v) ||
    /^[^\s/?#]+\.[a-z]{2,}([/:?#]|$)/i.test(v) ||
    /^localhost(:\d+)?([/?#]|$)/i.test(v);
  return looks ? linkHref(v) : null;
}

// slugOf is a heading's anchor, as GitHub and most Markdown's renderers
// make it: low case, its words joined by dashes, no marks of punctuation.
export function slugOf(text: string): string {
  return text
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{M}\p{N}\s_-]/gu, "")
    .replace(/\s/g, "-");
}

// decodeAnchor reads an #anchor link's slug, safely handling malformed %
// sequences (18/12: Ctrl+click on #100% threw URIError).
export function decodeAnchor(href: string): string {
  const raw = href.startsWith("#") ? href.slice(1) : href;
  try {
    return decodeURIComponent(raw);
  } catch {
    return raw;
  }
}

// Heading is one of a document's titles: its words, its level and its
// anchor (#slug), one of a kind (a second of the same words "-1" on).
export type Heading = { text: string; level: number; slug: string };

// headingsOf are titles given their anchors, in their order.
export function headingsOf(titles: { text: string; level: number }[]) {
  const used = new Set<string>();
  return titles.flatMap(({ text, level }): Heading[] => {
    const base = slugOf(text);
    if (!base) return [];
    let slug = base;
    let n = 1;
    while (used.has(slug)) slug = `${base}-${n++}`;
    used.add(slug);
    return [{ text: text.trim(), level, slug }];
  });
}

// $headingNodes are the page's headings in document order, including
// those inside collapsible sections.
export function $headingNodes(): HeadingNode[] {
  const out: HeadingNode[] = [];
  const walk = (nodes: LexicalNode[]) => {
    for (const n of nodes) {
      if ($isHeadingNode(n)) out.push(n);
      else if ($isCollapsibleNode(n)) {
        const body = n.getChildren().find($isCollapsibleContentNode);
        if (body) walk(body.getChildren());
      }
    }
  };
  walk($getRoot().getChildren());
  return out;
}

// $headings are the page's titles with words, in their order.
export function $headings(): Heading[] {
  return headingsOf(
    $headingNodes()
      .map((h) => ({
        text: h.getTextContent(),
        level: Number(h.getTag().slice(1)),
      }))
      .filter((h) => slugOf(h.text)),
  );
}

// $setLink makes the chosen text a link to href, its text text (the
// chosen one when the same); with nothing chosen, text put there as a
// link; in a link, that link changed. The place goes after it, as Docs'.
export function $setLink(href: string, text: string) {
  const sel = $range();
  if (!sel) return;
  $addUpdateTag(barTag);
  const link = sel.isCollapsed() ? $inLink(sel) : null;
  if (link) {
    link.setURL(href);
    if (text && text !== link.getTextContent()) {
      const first = link.getFirstDescendant();
      const t = $createTextNode(text);
      if ($isTextNode(first)) {
        t.setFormat(first.getFormat());
        t.setStyle(first.getStyle());
      }
      // the new text in first: a link left empty goes (Lexical)
      const old = link.getChildren();
      link.append(t);
      for (const o of old) o.remove();
    }
    link.selectNext(0, 0);
    return;
  }
  const chosen = sel.getTextContent();
  if (!sel.isCollapsed() && (!text || text === chosen)) {
    // a piece of a link: taken out of it first, so that the rest keeps
    // its own address (audit 17/12: the whole link went to the new one)
    const a = $linkOf(sel.anchor.getNode());
    if (
      a &&
      a.is($linkOf(sel.focus.getNode())) &&
      chosen !== a.getTextContent()
    )
      $toggleLink(null);
    $toggleLink(href);
    const in_ = $range()?.focus.getNode();
    const made = in_ ? $linkOf(in_) : null;
    if (made) made.selectNext(0, 0);
    return;
  }
  const t = $createTextNode(text || href);
  t.setFormat(sel.format);
  t.setStyle(sel.style);
  const a = $createLinkNode(href);
  a.append(t);
  const edgeLink = sel.isCollapsed() ? $linkOf(sel.anchor.getNode()) : null;
  if (edgeLink) {
    if (sel.anchor.offset === 0) edgeLink.insertBefore(a);
    else edgeLink.insertAfter(a);
  } else sel.insertNodes([a]);
  a.selectNext(0, 0);
}

// $removeLink takes the link away: the whole link the place or the chosen
// text is in, else the links of the chosen text; the text stays.
export function $removeLink() {
  const sel = $range();
  if (!sel) return;
  $addUpdateTag(barTag);
  // within one link, the whole link, as Docs'
  const link = $inLink(sel);
  if (!link) {
    $toggleLink(null);
    return;
  }
  const kids = link.getChildren();
  for (const k of kids) link.insertBefore(k);
  link.remove();
  const last = kids[kids.length - 1];
  if (last && ($isTextNode(last) || $isTabNode(last))) last.selectEnd();
}
