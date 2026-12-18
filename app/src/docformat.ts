// docformat.ts: what the bar of a document reads and does on its page
//
// What is where the person writes (DocAt: the paragraph's style, the
// text's marks, its colour, its link, the list it is in) and what the bar
// does there, each only where the Markdown keeps it (F3, 17/12): no
// heading in a table's cell, no alignment in a list, no bold in code.

import {
  $createParagraphNode,
  $createTextNode,
  $findMatchingParent,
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
} from "lexical";
import {
  $createHeadingNode,
  $createQuoteNode,
  $isHeadingNode,
  $isQuoteNode,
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
  list: DocList;
  quote: boolean;
  codeBlock: boolean;
  inTable: boolean;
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
  list: "",
  quote: false,
  codeBlock: false,
  inTable: false,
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
    style: there && !at.inTable,
    marks: prose,
    link: prose,
    // alignment is the page's own paragraphs', headings', quotes'
    align: prose && !at.inTable && at.list === "",
    list: there && !at.inTable,
    block: there && !at.inTable,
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
    list: list ? (list.getListType() as DocList) : "",
    quote: $isQuoteNode(block),
    codeBlock: $isCodeNode(block),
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
  const sel = $range();
  if (!sel) return;
  $addUpdateTag(barTag);
  $setBlocksType(sel, () =>
    style === "normal" ? $createParagraphNode() : $createHeadingNode(style),
  );
}

// $setList makes the chosen blocks a list of kind, or, already one, text
// again (as Docs' list buttons).
export function $setList(kind: Exclude<DocList, "">, now: DocList) {
  $addUpdateTag(barTag);
  if (kind === now) $removeList();
  else $insertList(kind as ListType);
}

// $setQuote makes the chosen blocks a quote, or a quote text again.
export function $setQuote(now: boolean) {
  const sel = $range();
  if (!sel) return;
  $addUpdateTag(barTag);
  $setBlocksType(sel, () =>
    now ? $createParagraphNode() : $createQuoteNode(),
  );
}

// $setCodeBlock makes the chosen text a block of code (its lines kept),
// or a block of code text again, a paragraph a line, the person's place
// kept on its line.
export function $setCodeBlock(now: boolean) {
  const sel = $range();
  if (!sel) return;
  $addUpdateTag(barTag);
  if (now) {
    const code = $findMatchingParent(sel.anchor.getNode(), $isCodeNode);
    if (code) $uncode(code as CodeNode, sel);
    return;
  }
  // within one block, the whole block, as Docs' (audit 17/12: a word
  // chosen took the rest of its line into the code)
  const one = $block(sel.anchor.getNode()).is($block(sel.focus.getNode()));
  if (sel.isCollapsed() || one) {
    $setBlocksType(sel, () => $createCodeNode());
    return;
  }
  const text = sel.getTextContent();
  const code = $createCodeNode();
  sel.insertNodes([code]);
  $range()?.insertRawText(text);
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
  code.insertBefore(paragraphs[0]);
  for (let i = 1; i < paragraphs.length; i++)
    paragraphs[i - 1].insertAfter(paragraphs[i]);
  code.remove();
  const p = paragraphs[line];
  const t = p.getFirstChild();
  if ($isTextNode(t)) t.select(column, column);
  else p.selectStart();
}

// $insertRule puts a divider after the block the person is in.
export function $insertRule() {
  if (!$range()) return;
  $addUpdateTag(barTag);
  $insertNodeToNearestRoot($createHorizontalRuleNode());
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

// $headings are the page's titles with words, in their order.
export function $headings(): Heading[] {
  return headingsOf(
    $getRoot()
      .getChildren()
      .filter($isHeadingNode)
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
