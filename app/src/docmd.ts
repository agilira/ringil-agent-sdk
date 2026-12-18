// docmd.ts: a document's Markdown in its editor, and back
//
// The Markdown is the document (16/12, Antonio: one source text, the
// look a style over it): the editor reads it with the parser the chat
// draws Markdown with (micromark, through @lexical/mdast) and writes it
// back as close to the source as it was. What the page cannot draw yet
// (a picture, HTML, a footnote) is kept as the very text it was, never
// lost: a RawNode, written back letter for letter.

import { buildEditorFromExtensions } from "@lexical/extension";
import {
  $convertFromMarkdownString,
  $convertToMarkdownString,
  $generateNodesFromMarkdownString,
  MdastCommonMarkExtension,
  MdastExtension,
  MdastGfmExtension,
  MdastShortcutsExtension,
  type MdastExportContext,
  type MdastImportContext,
  type MdastImportRule,
  type MdastNode,
} from "@lexical/mdast";
import type { Handle } from "mdast-util-to-markdown";
import type { Text } from "mdast";
import { gfmFootnote } from "micromark-extension-gfm-footnote";
import { frontmatter } from "micromark-extension-frontmatter";
import { frontmatterFromMarkdown } from "mdast-util-frontmatter";
import { gfmFootnoteFromMarkdown } from "mdast-util-gfm-footnote";
import {
  $createListNode,
  $isListItemNode,
  $isListNode,
  CheckListExtension,
  ListExtension,
  ListItemNode,
  ListNode,
} from "@lexical/list";
import { LinkExtension, LinkNode } from "@lexical/link";
import { RichTextExtension } from "@lexical/rich-text";
import { HistoryExtension } from "@lexical/history";
import { TableExtension } from "@lexical/table";
import { mergeRegister } from "@lexical/utils";
import { HeadingNode, QuoteNode } from "@lexical/rich-text";
import {
  $applyNodeReplacement,
  IS_BOLD,
  IS_CODE,
  IS_ITALIC,
  IS_STRIKETHROUGH,
  IS_SUBSCRIPT,
  IS_SUPERSCRIPT,
  IS_UNDERLINE,
  ParagraphNode,
  TextNode,
  type ElementNode,
  $findMatchingParent,
  $getEditor,
  $getNodeByKey,
  $getRoot,
  $getSelection,
  $hasUpdateTag,
  $isRangeSelection,
  $isElementNode,
  configExtension,
  DecoratorNode,
  defineExtension,
  type DOMConversion,
  type DOMConversionFn,
  type DOMConversionMap,
  type EditorConfig,
  type LexicalNode,
  type NodeKey,
  type SerializedLexicalNode,
  type Spread,
  $getState,
  $setState,
} from "lexical";
import type { ReactNode } from "react";
import { matches } from "./docmerge";
import { barTag } from "./docformat";
import { $holdsBlocks, CollapsibleExtension } from "./doccollapse";
import {
  $spaceOf,
  cssOfSpace,
  drawSpace,
  isSpacedBlock,
  spaceOfCss,
  spaceState,
  spacedBlocks,
} from "./docspace";

type SerializedRaw = Spread<
  { text: string; inline: boolean },
  SerializedLexicalNode
>;

// RawNode is Markdown the page does not draw yet, kept as it was written
// and shown as that text (a table, a picture's handles, come in F3's bar).
export class RawNode extends DecoratorNode<ReactNode> {
  __text: string;
  __inline: boolean;

  static getType(): string {
    return "ringil-raw";
  }

  static clone(node: RawNode): RawNode {
    return new RawNode(node.__text, node.__inline, node.__key);
  }

  static importJSON(json: SerializedRaw): RawNode {
    return $createRawNode(json.text, json.inline);
  }

  constructor(text: string, inline: boolean, key?: NodeKey) {
    super(key);
    this.__text = text;
    this.__inline = inline;
  }

  exportJSON(): SerializedRaw {
    return {
      ...super.exportJSON(),
      type: "ringil-raw",
      text: this.__text,
      inline: this.__inline,
    };
  }

  createDOM(_config: EditorConfig): HTMLElement {
    const el = document.createElement(this.__inline ? "span" : "div");
    el.className = this.__inline ? "doc-raw" : "doc-raw doc-raw-block";
    return el;
  }

  updateDOM(): false {
    return false;
  }

  isInline(): boolean {
    return this.__inline;
  }

  getTextContent(): string {
    return this.__text;
  }

  text(): string {
    return this.getLatest().__text;
  }

  decorate(): ReactNode {
    return this.__text;
  }
}

export function $createRawNode(text: string, inline: boolean): RawNode {
  return $applyNodeReplacement(new RawNode(text, inline));
}

export function $isRawNode(
  node: LexicalNode | null | undefined,
): node is RawNode {
  return node instanceof RawNode;
}

// source is node's own text in the Markdown read ("" when not known).
function source(node: MdastNode, ctx: MdastImportContext): string {
  const p = node.position;
  if (
    !ctx.source ||
    p?.start.offset === undefined ||
    p.end.offset === undefined
  )
    return "";
  return ctx.source.slice(p.start.offset, p.end.offset);
}

// kept reads a construct as a RawNode of its own text: inline in a
// paragraph, a block of its own else.
function kept(type: string, inline: boolean): MdastImportRule {
  return {
    type,
    $import: (node: MdastNode, ctx: MdastImportContext) => {
      const text = source(node, ctx);
      return text ? $createRawNode(text, inline) : ctx.next();
    },
  };
}

// RawExtension keeps what the page does not draw yet: pictures, HTML
// (the underline's <u> among it), footnotes (their syntax read, so that
// a reference is never escaped into text).
// plainText writes a text as mdast-util-to-markdown does, but for a #
// at a line's start: it escapes every one, where only a # before a space
// or the line's end makes a title (CommonMark: ATX heading). A post's
// #NataleBologna came back \#NataleBologna once the page was saved
// (18/12, Antonio: the file changed with nothing changed).
const plainText: Handle = (node, parent, state, info) => {
  const siblings = parent ? parent.children : [];
  const at = state.indexStack[state.indexStack.length - 1];
  return state
    .safe((node as Text).value, {
      ...info,
      afterNode: siblings[at + 1],
      beforeNode: siblings[at - 1],
    })
    .replace(
      /(^|\n)([ \t]*)\\(#+)(?=([^ \t\r\n#])|$)/g,
      // what follows the #s: this text's next character, or at its end
      // the next node's first (#**Natale**: audit 18/12); a title only
      // before a space, a tab or the line's end (not a no-break space)
      (whole, start, indent, hashes, next, offset, all: string) =>
        next || (offset + whole.length === all.length && untitled(info.after))
          ? start + indent + hashes
          : whole,
    );
};

// untitled: a character after a line's #s that makes them no title.
const untitled = (c: string) => c !== "" && !/[ \t\r\n#]/.test(c);

const RawExtension = defineExtension({
  name: "ringil/raw",
  nodes: () => [RawNode],
  dependencies: [
    configExtension(MdastExtension, {
      micromarkExtensions: [gfmFootnote(), frontmatter(["yaml", "toml"])],
      mdastExtensions: [
        gfmFootnoteFromMarkdown(),
        frontmatterFromMarkdown(["yaml", "toml"]),
      ],
      // emphasis as the models write it, *a* (with _a_ a word's inside
      // took character references: audit 17/12); text with no needless
      // escape at a line's start (plainText)
      toMarkdownExtensions: [{ emphasis: "*", handlers: { text: plainText } }],
      importRules: [
        // front matter, and a link's definition (an image by reference
        // needs it: audit 17/12, its address was lost)
        kept("yaml", false),
        kept("toml", false),
        kept("definition", false),
        // a table with more cells in a row than in its head: kept whole
        // (the editor's table drops them: audit 17/12)
        {
          type: "table",
          $import: (node: MdastNode, ctx: MdastImportContext) => {
            const rows = "children" in node ? node.children : [];
            const head =
              rows[0] && "children" in rows[0] ? rows[0].children.length : 0;
            const ragged = rows.some(
              (r) => "children" in r && r.children.length > head,
            );
            const text = ragged ? source(node, ctx) : "";
            return text ? $createRawNode(text, false) : ctx.next();
          },
        },
        kept("image", true),
        kept("imageReference", true),
        kept("footnoteReference", true),
        kept("footnoteDefinition", false),
        kept("html", true),
      ],
      exportRules: [
        {
          type: RawNode,
          // its text as it was: HTML is written as it is, never escaped
          $export: (node: RawNode) => ({ type: "html", value: node.text() }),
        },
      ],
    }),
  ],
});

// $ownTask keeps a task its own: "[ ] " typed in a bulleted list makes
// that item a task, never the bullets around it (the shortcut turns the
// whole list, 17/12): they go back to bulleted lists before and after.
function $ownTask(list: ListNode) {
  if (list.getListType() !== "check" || list.getChildrenSize() < 2) return;
  // the bar's Checklist: the whole list, as Docs' (docformat.ts)
  if ($hasUpdateTag(barTag)) return;
  const key = list.getKey();
  const was = $getEditor()
    .getEditorState()
    .read(() => {
      const n = $getNodeByKey(key);
      return $isListNode(n) ? n.getListType() : null;
    });
  if (was !== "bullet") return;
  const sel = $getSelection();
  if (!$isRangeSelection(sel)) return;
  const item = $findMatchingParent(
    sel.anchor.getNode(),
    (n) => $isListItemNode(n) && n.getParent()?.is(list) === true,
  ) as ListItemNode | null;
  if (!item) return;
  const bullets = (items: ListItemNode[]) => {
    const l = $createListNode("bullet");
    for (const it of items) it.setChecked(undefined);
    l.append(...items);
    return l;
  };
  const items = list.getChildren().filter($isListItemNode);
  const at = items.findIndex((it) => it.is(item));
  if (at > 0) list.insertBefore(bullets(items.slice(0, at)));
  if (at < items.length - 1) list.insertAfter(bullets(items.slice(at + 1)));
}

const TaskExtension = defineExtension({
  name: "ringil/task",
  register: (editor) => editor.registerNodeTransform(ListNode, $ownTask),
});

// tagged are the formats Markdown writes as HTML: the underline (the
// person's Ctrl+U, 17/12), superscript and subscript (x², H₂O pasted in).
// <u>…</u> in a paragraph is read as underlined text; a tag with no end
// after it stays as it is.
const tagged: Record<string, number> = {
  u: IS_UNDERLINE,
  sup: IS_SUPERSCRIPT,
  sub: IS_SUBSCRIPT,
};

type Phrasing = {
  type: string;
  value?: string;
  children?: Phrasing[];
  position?: MdastNode["position"];
  data?: { tag?: string; style?: string; align?: string };
};

// tagOf is the tag an HTML piece opens (or, end, closes): u, sup, sub,
// or a span of colour (17/12 night, Antonio: colours are kept)
const opens = /^<(u|sup|sub)>$|^<(span) style=(["'])([^"'<>]*)\3>$/i;
const closes = /^<\/(u|sup|sub|span)>$/i;
const tagOf = (k: Phrasing, end: boolean) => {
  if (k.type !== "html") return null;
  const m = (end ? closes : opens).exec(k.value ?? "");
  return m ? (m[1] ?? m[2]).toLowerCase() : null;
};

function readTags(tree: Phrasing) {
  const kids = tree.children;
  if (!kids) return;
  kids.forEach(readTags);
  for (let i = 0; i < kids.length; i++) {
    const tag = tagOf(kids[i], false);
    if (!tag) continue;
    const end = closing(
      kids,
      i,
      (k) => tagOf(k, false) === tag,
      (k) => tagOf(k, true) === tag,
    );
    if (end < 0) continue;
    const open = kids[i];
    const close = kids[end];
    const style =
      tag === "span" ? textStyle(opens.exec(open.value ?? "")?.[4] ?? "") : "";
    kids.splice(i, end - i + 1, {
      type: "ringilTag",
      data: { tag, style },
      children: kids.slice(i + 1, end),
      position:
        open.position && close.position
          ? { start: open.position.start, end: close.position.end }
          : undefined,
    });
    readTags(kids[i]);
  }
}

// $styled gives the text of nodes a colour (a span read)
function $styled(nodes: LexicalNode[], style: string) {
  for (const n of nodes) {
    if (n instanceof TextNode)
      n.setStyle(textStyle(`${style}; ${n.getStyle()}`));
    else if ($isElementNode(n)) $styled(n.getChildren(), style);
  }
}

// $exportTagged writes a text's tags inside its other marks (~~a <u>b</u>~~,
// never ~~a&#x20;~~<u>~~b~~</u>: audit 17/12), its colour around them
function $exportTagged(node: TextNode, ctx: MdastExportContext): MdastNode[] {
  const out = ctx.next();
  const style = textStyle(node.getStyle());
  const tags = [
    ...(style ? [{ open: `<span style="${style}">`, close: "</span>" }] : []),
    ...Object.keys(tagged)
      .filter((t) => node.getFormat() & tagged[t])
      .map((t) => ({ open: `<${t}>`, close: `</${t}>` })),
  ];
  if (!tags.length) return out;
  const wrap = (ns: Phrasing[]): Phrasing[] =>
    ns.flatMap((n) =>
      n.children && n.type !== "link"
        ? [{ ...n, children: wrap(n.children) }]
        : [
            ...tags.map((t) => ({ type: "html", value: t.open })),
            n,
            ...[...tags]
              .reverse()
              .map((t) => ({ type: "html", value: t.close })),
          ],
    );
  return wrap(out as Phrasing[]) as MdastNode[];
}

// joined: marks next to each other made one (**a** **b** → **a b**, a
// tag closed and opened again the same dropped): a block's text as one
const marks = new Set(["strong", "emphasis", "delete"]);
function joined(ns: Phrasing[]): Phrasing[] {
  const out: Phrasing[] = [];
  const stack: Record<string, string[]> = {};
  const closed: Record<string, string> = {};
  for (const n of ns) {
    const m = n.children ? { ...n, children: joined(n.children) } : n;
    const prev = out[out.length - 1];
    if (prev && marks.has(m.type) && prev.type === m.type && prev.children) {
      prev.children = joined([...prev.children, ...(m.children ?? [])]);
      continue;
    }
    const tag = tagOf(m, false);
    const prevClose = prev && tagOf(prev, true);
    if (tag && prevClose === tag && closed[tag] === m.value) {
      out.pop();
      (stack[tag] ??= []).push(m.value ?? "");
      continue;
    }
    if (tag) (stack[tag] ??= []).push(m.value ?? "");
    const end = tagOf(m, true);
    if (end) closed[end] = stack[end]?.pop() ?? "";
    out.push(m);
  }
  return out;
}

const $joinBlock = (_: LexicalNode, ctx: MdastExportContext) =>
  joined(ctx.next() as Phrasing[]) as MdastNode[];

const TagExtension = defineExtension({
  name: "ringil/tags",
  dependencies: [
    configExtension(MdastExtension, {
      mdastExtensions: [{ transforms: [(tree) => readTags(tree as Phrasing)] }],
      importRules: [
        {
          type: "ringilTag",
          $import: (node: MdastNode, ctx: MdastImportContext) => {
            const data = (node as Phrasing).data ?? {};
            const nodes = ctx.importChildren(
              node as Parameters<MdastImportContext["importChildren"]>[0],
              tagged[data.tag ?? ""] ?? 0,
            );
            if (data.style) $styled(nodes, data.style);
            return nodes;
          },
        },
      ],
      exportRules: [
        { type: TextNode, $export: $exportTagged },
        ...[ParagraphNode, HeadingNode, QuoteNode, ListItemNode, LinkNode].map(
          (type) => ({ type, $export: $joinBlock }),
        ),
      ],
    }),
  ],
});

// aligns are the alignments a block keeps (17/12 night, Antonio: they
// are kept, a page pasted in stays as it was): written as GitHub's
// <div align="…"> around the block, its Markdown read inside it
const aligns = new Set(["center", "right", "justify"]);

// divOpen reads a <div> that aligns or spaces the blocks in it: its
// align and its spacing; null for any other <div> (a class, an id: the
// page's own HTML, kept as it is).
function divOpen(html: string): { align: string; space: string } | null {
  const m = /^<div((?:\s+[a-z-]+="[^"]*")+)\s*>$/i.exec(html.trim());
  if (!m) return null;
  let align = "";
  let space = "";
  for (const [, k, v] of m[1].matchAll(/([a-z-]+)="([^"]*)"/gi)) {
    const key = k.toLowerCase();
    if (key === "align" && /^(left|center|right|justify)$/i.test(v))
      align = v.toLowerCase();
    // a style of the spacing alone (a colour in it: the page's own)
    else if (key === "style" && all(v)) space = cssOfSpace(spaceOfCss(v));
    else return null;
  }
  return align || space ? { align, space } : null;
}
const all = (css: string) => {
  const said = css.split(";").filter((d) => d.trim()).length;
  return said > 0 && Object.keys(spaceOfCss(css)).length === said;
};
const isDivOpen = (x: Phrasing) =>
  x.type === "html" && divOpen(x.value ?? "") !== null;

function readAligns(tree: Phrasing) {
  const kids = tree.children;
  if (!kids) return;
  split(kids);
  const isClose = (x: Phrasing) =>
    x.type === "html" && /^<\/div>$/i.test((x.value ?? "").trim());
  for (let i = 0; i < kids.length; i++) {
    const k = kids[i];
    const m = k.type === "html" ? divOpen(k.value ?? "") : null;
    if (!m) continue;
    const end = closing(kids, i, isDivOpen, isClose);
    if (end < 0) continue;
    const close = kids[end];
    const node: Phrasing = {
      type: "ringilAlign",
      data: { align: m.align, style: m.space },
      children: kids.slice(i + 1, end),
      position:
        k.position && close.position
          ? { start: k.position.start, end: close.position.end }
          : undefined,
    };
    readAligns(node);
    kids.splice(i, end - i + 1, node);
  }
  for (const k of kids)
    if (k.type === "ringilDetails") readAligns(k);
    else if (k.type !== "ringilAlign") unaligned(k);
}

// unaligned: a <div align> inside a list or a quote, where Markdown has
// no room for it, read as its blocks alone (audit 17/12 night: its tags
// were glued to the text)
function unaligned(tree: Phrasing) {
  const kids = tree.children;
  if (!kids || !["list", "listItem", "blockquote"].includes(tree.type)) return;
  split(kids);
  const isClose = (x: Phrasing) =>
    x.type === "html" && /^<\/div>$/i.test((x.value ?? "").trim());
  for (let i = 0; i < kids.length; i++) {
    if (!isDivOpen(kids[i])) continue;
    const end = closing(kids, i, isDivOpen, isClose);
    if (end < 0) continue;
    kids.splice(end, 1);
    kids.splice(i, 1);
    i--;
  }
  kids.forEach(unaligned);
}

// split: an HTML block of <div align> and </div> lines only (</div> and
// the next <div> with no blank line between: one block to CommonMark)
// made one piece a line
function split(kids: Phrasing[]) {
  for (let i = 0; i < kids.length; i++) {
    const k = kids[i];
    if (k.type !== "html") continue;
    const lines = (k.value ?? "").split("\n").map((l) => l.trim());
    if (lines.length < 2) continue;
    if (!lines.every((l) => divOpen(l) || /^<\/div>$/i.test(l))) continue;
    kids.splice(i, 1, ...lines.map((value) => ({ type: "html", value })));
    i += lines.length - 1;
  }
}

// closing is where the piece opened at i closes, the ones opened inside
// it counted; -1 when it never does
function closing(
  kids: Phrasing[],
  i: number,
  opens: (k: Phrasing) => boolean,
  closes: (k: Phrasing) => boolean,
): number {
  let depth = 0;
  for (let j = i + 1; j < kids.length; j++) {
    if (opens(kids[j])) depth++;
    else if (closes(kids[j])) {
      if (depth === 0) return j;
      depth--;
    }
  }
  return -1;
}

// aligned: the blocks an alignment is kept on; spacedBlocks (docspace.ts)
// adds lists, tables, and code blocks for block spacing (audit 18/12)
const aligned = [ParagraphNode, HeadingNode, QuoteNode];

// $exportAligned writes an aligned or spaced block inside its <div>:
// one <div> round blocks aligned and spaced the same one after another
function $exportAligned(
  node: ElementNode,
  ctx: MdastExportContext,
): MdastNode[] {
  const out = ctx.next();
  // on the page, or in a collapsible section (audit 18/12: lost there)
  if (!$holdsBlocks(node.getParent())) return out;
  const open = divOf(node);
  if (!open) return out;
  const same = (n: LexicalNode | null) => isSpacedBlock(n) && divOf(n) === open;
  return [
    ...(same(node.getPreviousSibling()) ? [] : [{ type: "html", value: open }]),
    ...out,
    ...(same(node.getNextSibling()) ? [] : [{ type: "html", value: "</div>" }]),
  ] as MdastNode[];
}

// divOf is the <div> a block is written in, "" none
function divOf(node: ElementNode): string {
  const align = aligned.some((type) => node instanceof type)
    ? node.getFormatType()
    : "";
  const space = $getState(node, spaceState);
  const attrs = [
    aligns.has(align) ? ` align="${align}"` : "",
    space ? ` style="${space}"` : "",
  ].join("");
  return attrs ? `<div${attrs}>` : "";
}

const AlignExtension = defineExtension({
  name: "ringil/align",
  // a block's own spacing drawn on it: its lines, and the space before
  // and after it as the sheet's own variables (style.css)
  register: (editor) =>
    mergeRegister(
      ...spacedBlocks.map((type) =>
        editor.registerMutationListener(type, (all) =>
          editor.getEditorState().read(() => {
            for (const [key, m] of all) {
              if (m === "destroyed") continue;
              const node = $getNodeByKey(key);
              const el = editor.getElementByKey(key);
              if (node && el) drawSpace(el, $spaceOf(node));
            }
          }),
        ),
      ),
    ),
  dependencies: [
    configExtension(MdastExtension, {
      mdastExtensions: [
        { transforms: [(tree) => readAligns(tree as Phrasing)] },
      ],
      importRules: [
        {
          type: "ringilAlign",
          $import: (node: MdastNode, ctx: MdastImportContext) => {
            const align = (node as Phrasing).data?.align ?? "";
            const style = (node as Phrasing).data?.style ?? "";
            const nodes = ctx.importChildren(
              node as Parameters<MdastImportContext["importChildren"]>[0],
            );
            for (const n of nodes) {
              if (!isSpacedBlock(n)) continue;
              const alignable = aligned.some((type) => n instanceof type);
              if (alignable && aligns.has(align) && n.getFormatType() === "")
                n.setFormat(align as "center" | "right" | "justify");
              if (style && !$getState(n, spaceState))
                $setState(n, spaceState, style);
            }
            return nodes;
          },
        },
      ],
      exportRules: [
        ...spacedBlocks.map((type) => ({
          type,
          $export: $exportAligned,
        })),
      ],
    }),
  ],
});

// textStyle is a text's style as the file keeps it: its colour and its
// highlight, nothing else (a size, a typeface: the document's style).
// Black ink and white paper, a pasted page's defaults, are no colour.
export function textStyle(style: string): string {
  const out: string[] = [];
  for (const prop of ["color", "background-color"]) {
    // the last said wins, as in CSS
    const all = [
      ...style.matchAll(new RegExp(`(?:^|;)\\s*${prop}\\s*:\\s*([^;]+)`, "gi")),
    ];
    const m = all[all.length - 1];
    const c = m ? cssColor(m[1]) : null;
    if (!c) continue;
    if (prop === "color" && inkLike(c)) continue;
    if (prop === "background-color" && paperLike(c)) continue;
    out.push(`${prop}: ${c}`);
  }
  // ink that would not read on its ground (a dark page's light text on
  // the white sheet, or dark ink on a dark highlight): dropped, and the
  // dark highlight gets white ink below (audit 17/12 night, 18/12)
  let ink = out.find((d) => d.startsWith("color: "))?.slice(7);
  const ground = out.find((d) => d.startsWith("background-color: "))?.slice(18);
  let kept = out;
  if (ink && contrast(ink, ground ?? "#ffffff") < 3) {
    kept = out.filter((d) => !d.startsWith("color: "));
    ink = undefined;
  }
  // a dark highlight under the page's ink: white ink on it, as it reads
  // (audit 18/12: black on a black highlight); gone with the highlight,
  // white on the white sheet is dropped above
  if (!ink && ground && contrast(pageInk, ground) < 3)
    return [`color: #ffffff`, ...kept].join("; ");
  return kept.join("; ");
}

// pageInk is the ink of highlighted text on the sheet (style.css)
const pageInk = "#1a1a1a";

// readableInk: a text's colour reads on its ground (the white sheet or
// an active highlight), as textStyle keeps it
export function readableInk(c: string, ground = "#ffffff"): boolean {
  return contrast(c, ground) >= 3;
}

// inkLike: black or a grey near it, a web page's ink (#212529, #333):
// the page's own ink, no colour; paperLike the same for white paper
const rgbOf = (c: string) =>
  /^#[0-9a-f]{6}$/.test(c)
    ? [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16))
    : c === "black"
      ? [0, 0, 0]
      : c === "white"
        ? [255, 255, 255]
        : null;
// contrast is WCAG's between two colours, 21 when one is unknown (a
// name: taken as readable)
function contrast(a: string, b: string): number {
  const lum = (c: string) => {
    const v = rgbOf(c);
    if (!v) return null;
    const [r, g, bl] = v.map((x) => {
      const s = x / 255;
      return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * r + 0.7152 * g + 0.0722 * bl;
  };
  const x = lum(a);
  const y = lum(b);
  if (x === null || y === null) return 21;
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}
const neutral = (v: number[]) => Math.max(...v) - Math.min(...v) <= 24;
const inkLike = (c: string) => {
  const v = rgbOf(c);
  return !!v && neutral(v) && Math.max(...v) <= 0x40;
};
const paperLike = (c: string) => {
  const v = rgbOf(c);
  return !!v && neutral(v) && Math.min(...v) >= 0xf0;
};

// cssColor is a colour as #rrggbb (or a CSS name), null when it is none
// (transparent, inherited, a variable of another page's)
export function cssColor(value: string): string | null {
  const v = value
    .trim()
    .toLowerCase()
    .replace(/\s*!important$/, "");
  const hex = /^#([0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$/.exec(
    v,
  )?.[1];
  if (hex) {
    const full = hex.length <= 4 ? [...hex].map((c) => c + c).join("") : hex;
    if (full.length === 8 && full.slice(6) === "00") return null;
    return `#${full.slice(0, 6)}`;
  }
  const rgb =
    /^rgba?\(\s*(\d+)[\s,]+(\d+)[\s,]+(\d+)(?:\s*[,/]\s*([\d.]+%?))?\s*\)$/.exec(
      v,
    );
  if (rgb) {
    if (rgb[4] !== undefined && parseFloat(rgb[4]) === 0) return null;
    return `#${rgb
      .slice(1, 4)
      .map((n) => Math.min(255, +n).toString(16).padStart(2, "0"))
      .join("")}`;
  }
  if (
    /^[a-z]+$/.test(v) &&
    ![
      "transparent",
      "inherit",
      "initial",
      "unset",
      "revert",
      "currentcolor",
      "none",
      "windowtext",
      "window",
      "canvastext",
      "canvas",
      "fieldtext",
      "field",
      "buttontext",
      "buttonface",
      "highlight",
      "highlighttext",
      "graytext",
      "linktext",
      "visitedtext",
      "activetext",
    ].includes(v)
  )
    return v === "black" ? "#000000" : v === "white" ? "#ffffff" : v;
  return null;
}

// pastedColour is the colour an element pasted in gives its text (its
// style, a <font color>, a <mark>'s yellow), "" when none
function pastedColour(el: HTMLElement): string {
  const css = [
    el.getAttribute("color") && `color: ${el.getAttribute("color")}`,
    el.style?.color && `color: ${el.style.color}`,
    el.style?.backgroundColor &&
      `background-color: ${el.style.backgroundColor}`,
    el.nodeName === "MARK" &&
      !el.style?.backgroundColor &&
      "background-color: #ffff00",
  ];
  return textStyle(css.filter(Boolean).join("; "));
}

// $coloured: what Lexical would make of el (its own reading, the best
// other than ours), its text given el's colour (17/12 night, Antonio: a
// page pasted in as context stays as it was; Lexical keeps no colour)
const ours = new Set<unknown>();
function $coloured(
  el: HTMLElement,
  style: string,
): ReturnType<DOMConversionFn> {
  const all =
    $getEditor()._htmlConversions.get(el.nodeName.toLowerCase()) ?? [];
  let base: DOMConversion | null = null;
  for (const f of all) {
    if (ours.has(f)) continue;
    const c = f(el);
    if (c && (!base || (base.priority ?? 0) <= (c.priority ?? 0))) base = c;
  }
  const out = base?.conversion(el) ?? { node: null };
  const inner = out.forChild;
  return {
    ...out,
    forChild: (node, parent) => {
      const n = inner ? inner(node, parent) : node;
      // Lexical calls these from the outermost element in: the one
      // called last is the nearest, its colour said last wins (unlike
      // $styled, which colours what is already read inside it)
      if (n instanceof TextNode)
        n.setStyle(textStyle(`${n.getStyle()}; ${style}`));
      return n;
    },
  };
}

const colourTags = [
  "span",
  "font",
  "mark",
  "code",
  "b",
  "strong",
  "i",
  "em",
  "u",
  "s",
  "a",
  "sup",
  "sub",
  "p",
  "h1",
  "h2",
  "h3",
  "h4",
  "h5",
  "h6",
  "li",
  "td",
  "th",
  "div",
  "blockquote",
];
const colourImport: DOMConversionMap = Object.fromEntries(
  colourTags.map((tag) => {
    const f = (el: HTMLElement): DOMConversion | null => {
      const style = pastedColour(el);
      return style
        ? { priority: 4, conversion: (e: HTMLElement) => $coloured(e, style) }
        : null;
    };
    ours.add(f);
    return [tag, f];
  }),
);

const PasteColourExtension = defineExtension({
  name: "ringil/paste-colour",
  html: { import: colourImport },
});

// kept are the text's formats the Markdown holds: the others (a size, a
// typeface pasted in) never show, as the file would not keep them (17/12,
// Antonio: what is seen is what is saved)
const kept_formats =
  IS_BOLD |
  IS_ITALIC |
  IS_STRIKETHROUGH |
  IS_CODE |
  IS_UNDERLINE |
  IS_SUPERSCRIPT |
  IS_SUBSCRIPT;

function $plainText(node: TextNode) {
  const style = textStyle(node.getStyle());
  if (node.getStyle() !== style) node.setStyle(style);
  const f = node.getFormat();
  if (f & ~kept_formats) node.setFormat(f & kept_formats);
}

// $plainBlock: a block keeps its alignment (left is none) but no indent
// of its own (Markdown has none)
function $plainBlock(node: ElementNode) {
  const f = node.getFormatType();
  // only the page's own blocks, a collapsible section's too: in a
  // table's cell or a quote Markdown has no room for it (audit 17/12
  // night: the tag showed in the cell)
  const top = $holdsBlocks(node.getParent());
  const to = !top ? "" : f === "end" ? "right" : aligns.has(f) ? f : "";
  if (f !== to) node.setFormat(to as "" | "center" | "right" | "justify");
  if (node.getIndent() !== 0) node.setIndent(0);
}

// $plainItem: a list's item has no alignment (its indent is its depth)
function $plainItem(node: ListItemNode) {
  if (node.getFormatType() !== "") node.setFormat("");
}

const PlainExtension = defineExtension({
  name: "ringil/plain",
  register: (editor) =>
    mergeRegister(
      editor.registerNodeTransform(TextNode, $plainText),
      editor.registerNodeTransform(ParagraphNode, $plainBlock),
      editor.registerNodeTransform(HeadingNode, $plainBlock),
      editor.registerNodeTransform(QuoteNode, $plainBlock),
      editor.registerNodeTransform(ListItemNode, $plainItem),
    ),
});

// docExtensions are what a document's editor knows of Markdown: GitHub's,
// as the models write it, and the rest kept.
export const docExtensions = [
  MdastCommonMarkExtension,
  MdastGfmExtension,
  MdastExtension,
  RawExtension,
  TagExtension,
  CollapsibleExtension,
  AlignExtension,
  TaskExtension,
  PlainExtension,
  PasteColourExtension,
];

// pageExtensions are a page's: the Markdown's, and how it is written on
// (the keys of a heading, a list, a table, a link; undo)
export const pageExtensions = [
  ...docExtensions,
  RichTextExtension,
  HistoryExtension,
  ListExtension,
  CheckListExtension,
  LinkExtension,
  TableExtension,
  MdastShortcutsExtension,
];

// $readMarkdown puts text in the editor in place of what it had (in an
// update).
export function $readMarkdown(text: string) {
  $convertFromMarkdownString(text);
}

// $showMarkdown makes the page text, changing only the blocks that
// differ: the others stay the very nodes they were, so the person's
// cursor, selection and place on the page stay where they were as the
// agent's writing comes in (17/12, Antonio: it must just work).
export function $showMarkdown(text: string) {
  const root = $getRoot();
  const was = root.getChildren();
  const now = $generateNodesFromMarkdownString(text);
  const at = matches(was.map(shape), now.map(shape));
  if (!at || now.length === 0) {
    $readMarkdown(text);
    return;
  }
  const kept = new Map<number, LexicalNode>();
  at.forEach((j, i) => (j < 0 ? was[i].remove() : kept.set(j, was[i])));
  let before: LexicalNode | null = null;
  now.forEach((node, j) => {
    const old = kept.get(j);
    if (old) before = old;
    else {
      if (before) before.insertAfter(node);
      else if (root.getFirstChild())
        root.getFirstChildOrThrow().insertBefore(node);
      else root.append(node);
      before = node;
    }
  });
}

// shape is a block as what it shows: its kind, its settings and its
// content, keys left out, and a list item's number (worked out by the
// list once it is on the page: a new one has none yet).
function shape(node: LexicalNode): string {
  const tree = (n: LexicalNode): unknown => {
    const json: Record<string, unknown> = { ...n.exportJSON() };
    if (json.type === "listitem") delete json.value;
    if ($isElementNode(n)) json.children = n.getChildren().map(tree);
    return json;
  };
  return JSON.stringify(tree(node));
}

// $writeMarkdown is the editor's document as Markdown (in a read): a
// text file's, its last line ended.
export function $writeMarkdown(): string {
  const text = $convertToMarkdownString();
  return text && !text.endsWith("\n") ? text + "\n" : text;
}

// normalized is text as the editor writes it back: what a save of it,
// untouched, would be. Saves are compared on it, so that the editor's
// own way of writing (a table's padding) is never taken for a change of
// the person's.
let headless: ReturnType<typeof buildEditorFromExtensions> | null = null;
export function normalized(text: string): string {
  headless ??= buildEditorFromExtensions(
    defineExtension({ name: "[root]", dependencies: docExtensions }),
  );
  headless.update(() => $readMarkdown(text), { discrete: true });
  return headless.read($writeMarkdown);
}
