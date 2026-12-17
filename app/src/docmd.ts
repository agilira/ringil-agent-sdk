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
  type MdastExportContext,
  type MdastImportContext,
  type MdastImportRule,
  type MdastNode,
} from "@lexical/mdast";
import { gfmFootnote } from "micromark-extension-gfm-footnote";
import { frontmatter } from "micromark-extension-frontmatter";
import { frontmatterFromMarkdown } from "mdast-util-frontmatter";
import { gfmFootnoteFromMarkdown } from "mdast-util-gfm-footnote";
import {
  $createListNode,
  $isListItemNode,
  $isListNode,
  ListItemNode,
  ListNode,
} from "@lexical/list";
import { LinkNode } from "@lexical/link";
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
  $isRangeSelection,
  $isElementNode,
  configExtension,
  DecoratorNode,
  defineExtension,
  type EditorConfig,
  type LexicalNode,
  type NodeKey,
  type SerializedLexicalNode,
  type Spread,
} from "lexical";
import type { ReactNode } from "react";
import { matches } from "./docmerge";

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
      // took character references: audit 17/12)
      toMarkdownExtensions: [{ emphasis: "*" }],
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
// person's Ctrl+U, 17/12; DOCX makes it a real one), superscript and
// subscript (x², H₂O pasted in). <u>…</u> in a paragraph is read as
// underlined text; a tag with no end after it stays as it is.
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
  data?: { tag?: string };
};

const tagOf = (k: Phrasing, end: boolean) =>
  k.type === "html"
    ? (new RegExp(`^<${end ? "/" : ""}(u|sup|sub)>$`, "i")
        .exec(k.value ?? "")?.[1]
        ?.toLowerCase() ?? null)
    : null;

function readTags(tree: Phrasing) {
  const kids = tree.children;
  if (!kids) return;
  kids.forEach(readTags);
  for (let i = 0; i < kids.length; i++) {
    const tag = tagOf(kids[i], false);
    if (!tag) continue;
    const end = kids.findIndex((k, j) => j > i && tagOf(k, true) === tag);
    if (end < 0) continue;
    const open = kids[i];
    const close = kids[end];
    kids.splice(i, end - i + 1, {
      type: "ringilTag",
      data: { tag },
      children: kids.slice(i + 1, end),
      position:
        open.position && close.position
          ? { start: open.position.start, end: close.position.end }
          : undefined,
    });
    readTags(kids[i]);
  }
}

// $exportTagged writes a text's tags inside its other marks (~~a <u>b</u>~~,
// never ~~a&#x20;~~<u>~~b~~</u>: audit 17/12)
function $exportTagged(node: TextNode, ctx: MdastExportContext): MdastNode[] {
  const out = ctx.next();
  const tags = Object.keys(tagged).filter((t) => node.getFormat() & tagged[t]);
  if (!tags.length) return out;
  const wrap = (ns: Phrasing[]): Phrasing[] =>
    ns.flatMap((n) =>
      n.children && n.type !== "link"
        ? [{ ...n, children: wrap(n.children) }]
        : [
            ...tags.map((t) => ({ type: "html", value: `<${t}>` })),
            n,
            ...[...tags]
              .reverse()
              .map((t) => ({ type: "html", value: `</${t}>` })),
          ],
    );
  return wrap(out as Phrasing[]) as MdastNode[];
}

// joined: marks next to each other made one (**a** **b** → **a b**, a
// tag closed and opened again dropped): a block's text written as one
const marks = new Set(["strong", "emphasis", "delete"]);
function joined(ns: Phrasing[]): Phrasing[] {
  const out: Phrasing[] = [];
  for (const n of ns) {
    const m = n.children ? { ...n, children: joined(n.children) } : n;
    const prev = out[out.length - 1];
    if (prev && marks.has(m.type) && prev.type === m.type && prev.children) {
      prev.children = joined([...prev.children, ...(m.children ?? [])]);
      continue;
    }
    const close = prev && tagOf(prev, true);
    if (close && tagOf(m, false) === close) {
      out.pop();
      continue;
    }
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
          $import: (node: MdastNode, ctx: MdastImportContext) =>
            ctx.importChildren(
              node as Parameters<MdastImportContext["importChildren"]>[0],
              tagged[(node as Phrasing).data?.tag ?? ""] ?? 0,
            ),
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

// kept are the text's formats the Markdown holds: the others (a colour,
// a size, a highlight pasted in) never show, as the file would not keep
// them (17/12, Antonio: what is seen is what is saved; the look of the
// whole document is its style, never a word's)
const kept_formats =
  IS_BOLD |
  IS_ITALIC |
  IS_STRIKETHROUGH |
  IS_CODE |
  IS_UNDERLINE |
  IS_SUPERSCRIPT |
  IS_SUBSCRIPT;

function $plainText(node: TextNode) {
  if (node.getStyle()) node.setStyle("");
  const f = node.getFormat();
  if (f & ~kept_formats) node.setFormat(f & kept_formats);
}

// $plainBlock: a block with no alignment or indent of its own (the
// document's style aligns; Markdown has neither)
function $plainBlock(node: ElementNode) {
  if (node.getFormatType() !== "") node.setFormat("");
  if (node.getIndent() !== 0) node.setIndent(0);
}

const PlainExtension = defineExtension({
  name: "ringil/plain",
  register: (editor) =>
    mergeRegister(
      editor.registerNodeTransform(TextNode, $plainText),
      editor.registerNodeTransform(ParagraphNode, $plainBlock),
      editor.registerNodeTransform(HeadingNode, $plainBlock),
      editor.registerNodeTransform(QuoteNode, $plainBlock),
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
  TaskExtension,
  PlainExtension,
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
