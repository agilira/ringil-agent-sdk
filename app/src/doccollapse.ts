// doccollapse.ts: a collapsible section of a document (18/12, Antonio:
// collapse.png, as Docs' collapsible list): a chevron and a title, the
// section under it open or closed. In the file it is HTML's own
// <details>, which GitHub and a browser open and close, and an agent
// reads and writes:
//
//	<details open>
//	<summary>Title</summary>
//
//	The section, in Markdown.
//
//	</details>
//
// Printed, and in a PDF or a DOCX, it is always open (style.css).
import {
  $createParagraphNode,
  $createTextNode,
  $getNearestNodeFromDOMNode,
  $getSelection,
  $isElementNode,
  $isParagraphNode,
  $isRangeSelection,
  $isTextNode,
  $isRootNode,
  $findMatchingParent,
  defineExtension,
  configExtension,
  COMMAND_PRIORITY_EDITOR,
  KEY_BACKSPACE_COMMAND,
  mergeRegister,
  ElementNode,
  IS_BOLD,
  IS_CODE,
  IS_ITALIC,
  IS_STRIKETHROUGH,
  IS_SUBSCRIPT,
  IS_SUPERSCRIPT,
  IS_UNDERLINE,
  type TextFormatType,
  type EditorConfig,
  type LexicalNode,
  type NodeKey,
  type RangeSelection,
  type SerializedElementNode,
  type Spread,
} from "lexical";
import {
  MdastExtension,
  type MdastExportContext,
  type MdastImportContext,
  type MdastNode,
} from "@lexical/mdast";

type SerializedCollapsible = Spread<{ open: boolean }, SerializedElementNode>;

// CollapsibleNode is the section whole: its title, then its content.
export class CollapsibleNode extends ElementNode {
  __open: boolean;

  static getType(): string {
    return "ringil-collapsible";
  }
  static clone(node: CollapsibleNode): CollapsibleNode {
    return new CollapsibleNode(node.__open, node.__key);
  }
  constructor(open = true, key?: NodeKey) {
    super(key);
    this.__open = open;
  }
  static importJSON(json: SerializedCollapsible): CollapsibleNode {
    return $createCollapsibleNode(json.open).updateFromJSON(json);
  }
  exportJSON(): SerializedCollapsible {
    return { ...super.exportJSON(), open: this.__open };
  }
  createDOM(): HTMLElement {
    const el = document.createElement("div");
    el.className = "doc-collapse";
    el.dataset.open = String(this.__open);
    return el;
  }
  updateDOM(prev: CollapsibleNode, el: HTMLElement): boolean {
    if (prev.__open !== this.__open) el.dataset.open = String(this.__open);
    return false;
  }
  isOpen(): boolean {
    return this.getLatest().__open;
  }
  setOpen(open: boolean): this {
    const self = this.getWritable();
    self.__open = open;
    return self;
  }
  canIndent(): false {
    return false;
  }
}

// CollapsibleTitleNode is the title's line, after its chevron (a button
// of the page's own, not of the text).
export class CollapsibleTitleNode extends ElementNode {
  static getType(): string {
    return "ringil-collapsible-title";
  }
  static clone(node: CollapsibleTitleNode): CollapsibleTitleNode {
    return new CollapsibleTitleNode(node.__key);
  }
  static importJSON(json: SerializedElementNode): CollapsibleTitleNode {
    return $createCollapsibleTitleNode().updateFromJSON(json);
  }
  createDOM(_config: EditorConfig): HTMLElement {
    const el = document.createElement("div");
    el.className = "doc-collapse-title";
    const chevron = document.createElement("span");
    chevron.className = "doc-collapse-toggle";
    chevron.contentEditable = "false";
    chevron.setAttribute("aria-hidden", "true");
    el.append(chevron);
    return el;
  }
  getDOMSlot(el: HTMLElement): ReturnType<ElementNode["getDOMSlot"]> {
    const chevron = el.querySelector(":scope > .doc-collapse-toggle");
    return super.getDOMSlot(el).withAfter(chevron) as ReturnType<
      ElementNode["getDOMSlot"]
    >;
  }
  updateDOM(): boolean {
    return false;
  }
  canIndent(): false {
    return false;
  }
  // Enter in the title: into the section, opened (as Docs')
  // the section's text plain, not the title's bold (18/12)
  insertNewAfter(sel: RangeSelection, restore = true): ElementNode {
    const box = this.getParent();
    if (!$isCollapsibleNode(box)) return this;
    const content = box.getChildren()[1];
    if (!$isCollapsibleContentNode(content)) return this;
    box.setOpen(true);
    sel.setFormat(0);
    sel.setStyle("");
    const first = content.getFirstChild();
    if ($isParagraphNode(first) && first.isEmpty())
      return first.setTextFormat(0).setTextStyle("");
    const p = $createParagraphNode();
    if (first) first.insertBefore(p, restore);
    else content.append(p);
    return p;
  }
  // Backspace at the title's start: the section undone, its title and
  // its content paragraphs of the page again
  collapseAtStart(): boolean {
    const box = this.getParent();
    if ($isCollapsibleNode(box)) $unwrap(box);
    return true;
  }
}

// CollapsibleContentNode is the section under the title: blocks, a root
// of its own (a heading, a list, a table in it).
export class CollapsibleContentNode extends ElementNode {
  static getType(): string {
    return "ringil-collapsible-content";
  }
  static clone(node: CollapsibleContentNode): CollapsibleContentNode {
    return new CollapsibleContentNode(node.__key);
  }
  static importJSON(json: SerializedElementNode): CollapsibleContentNode {
    return $createCollapsibleContentNode().updateFromJSON(json);
  }
  createDOM(): HTMLElement {
    const el = document.createElement("div");
    el.className = "doc-collapse-body";
    return el;
  }
  updateDOM(): boolean {
    return false;
  }
  isShadowRoot(): boolean {
    return true;
  }
  canIndent(): false {
    return false;
  }
}

export function $createCollapsibleNode(open = true): CollapsibleNode {
  return new CollapsibleNode(open);
}
export function $createCollapsibleTitleNode(): CollapsibleTitleNode {
  return new CollapsibleTitleNode();
}
export function $createCollapsibleContentNode(): CollapsibleContentNode {
  return new CollapsibleContentNode();
}
export const $isCollapsibleNode = (n: unknown): n is CollapsibleNode =>
  n instanceof CollapsibleNode;
export const $isCollapsibleTitleNode = (
  n: unknown,
): n is CollapsibleTitleNode => n instanceof CollapsibleTitleNode;
export const $isCollapsibleContentNode = (
  n: unknown,
): n is CollapsibleContentNode => n instanceof CollapsibleContentNode;

// $holdsBlocks: n holds the page's own blocks, as the page does (the
// root, a section's content): an alignment, a spacing, a divider there
export function $holdsBlocks(n: LexicalNode | null): boolean {
  return $isRootNode(n) || $isCollapsibleContentNode(n);
}

// A title's words and their marks (bold, italic…), as the file's
// <summary> keeps them in HTML: <b>, <i>, <u>, <s>, <code>.
type Run = { text: string; format: number };
const marks: [TextFormatType, string, RegExp][] = [
  ["bold", "b", /^(b|strong)$/],
  ["italic", "i", /^(i|em)$/],
  ["underline", "u", /^u$/],
  ["strikethrough", "s", /^(s|del|strike)$/],
  ["superscript", "sup", /^sup$/],
  ["subscript", "sub", /^sub$/],
  ["code", "code", /^code$/],
];
const flag: Record<string, number> = {
  bold: IS_BOLD,
  italic: IS_ITALIC,
  underline: IS_UNDERLINE,
  strikethrough: IS_STRIKETHROUGH,
  superscript: IS_SUPERSCRIPT,
  subscript: IS_SUBSCRIPT,
  code: IS_CODE,
};

// runsOf reads a <summary>'s HTML: its words, the marks on them; any
// other tag left out, its words kept
export function runsOf(html: string): Run[] {
  const on = new Map<string, number>();
  const runs: Run[] = [];
  for (const m of html.matchAll(/<(\/?)([a-z0-9]+)\b[^>]*>|([^<]+)/gi)) {
    if (m[3] !== undefined) {
      const text = unescape(m[3]).replace(/\s+/g, " ");
      let format = 0;
      for (const [name, n] of on) if (n > 0) format |= flag[name];
      if (text) runs.push({ text, format });
      continue;
    }
    const mark = marks.find(([, , re]) => re.test(m[2].toLowerCase()));
    if (!mark) continue;
    on.set(mark[0], Math.max(0, (on.get(mark[0]) ?? 0) + (m[1] ? -1 : 1)));
  }
  // the title's ends trimmed
  if (runs.length) {
    runs[0].text = runs[0].text.replace(/^ +/, "");
    const last = runs[runs.length - 1];
    last.text = last.text.replace(/ +$/, "");
  }
  return runs.filter((r) => r.text);
}

// summaryOf writes a title's words and marks as a <summary>'s HTML
function summaryOf(head: LexicalNode | undefined): string {
  if (!$isElementNode(head)) return "";
  let out = "";
  for (const n of head.getAllTextNodes()) {
    let text = escape(n.getTextContent().replace(/\s+/g, " "));
    for (const [name, tag] of [...marks].reverse())
      if (n.hasFormat(name)) text = `<${tag}>${text}</${tag}>`;
    out += text;
  }
  return out.trim().replace(/(<\/(b|i|u|s|sup|sub|code)>)(<\2>)/g, "");
}

// $collapsible makes a section of title (its words and marks) and
// blocks, a new paragraph when there are none
export function $collapsible(
  title: Run[],
  blocks: LexicalNode[],
  open = true,
): CollapsibleNode {
  const head = $createCollapsibleTitleNode();
  for (const r of title)
    head.append($createTextNode(r.text).setFormat(r.format));
  const content = $createCollapsibleContentNode();
  content.append(...(blocks.length ? blocks : [$createParagraphNode()]));
  return $createCollapsibleNode(open).append(head, content);
}

// $insertCollapsible puts a section after the block the place is in (in
// place of an empty paragraph), its title the words given, chosen to be
// written over, as Docs'; in a list or a table, after the whole of it.
// A paragraph after it when it ends the page, to go on writing.
export function $insertCollapsible(title: string) {
  const sel = $getSelection();
  if (!$isRangeSelection(sel)) return;
  const block = $findMatchingParent(sel.anchor.getNode(), (x) =>
    $holdsBlocks(x.getParent()),
  );
  if (!block) return;
  // its title bold, as Docs' (18/12, Antonio): Ctrl+B takes it off
  const box = $collapsible([{ text: title, format: IS_BOLD }], []);
  if ($isParagraphNode(block) && block.isEmpty()) block.replace(box);
  else block.insertAfter(box);
  if (!box.getNextSibling()) box.insertAfter($createParagraphNode());
  const head = box.getFirstChild();
  const words = $isElementNode(head) ? head.getFirstChild() : null;
  if ($isTextNode(words)) words.select(0, title.length);
  else if ($isElementNode(head)) head.select();
}

// $unwrap undoes a section: its title a paragraph, its blocks the page's
function $unwrap(box: CollapsibleNode) {
  const [head, content] = box.getChildren();
  const p = $createParagraphNode();
  if ($isElementNode(head)) p.append(...head.getChildren());
  box.insertBefore(p);
  if ($isElementNode(content))
    for (const b of content.getChildren()) box.insertBefore(b);
  box.remove();
  p.selectStart();
}

// $toggle opens or closes a section; closed with the place in it, the
// place goes to its title's end
function $toggle(box: CollapsibleNode) {
  const open = !box.isOpen();
  box.setOpen(open);
  if (open) return;
  const sel = $getSelection();
  const content = box.getChildren()[1];
  if (
    $isRangeSelection(sel) &&
    $isElementNode(content) &&
    (content.isParentOf(sel.anchor.getNode()) ||
      content.isParentOf(sel.focus.getNode()))
  )
    box.getFirstChild()?.selectEnd();
}

// The file. A <details> read: an HTML piece that opens it (its summary in
// it or the next piece), the blocks, the piece that closes it.
type Piece = {
  type: string;
  value?: string;
  children?: Piece[];
  position?: MdastNode["position"];
  data?: { open?: boolean; title?: string };
};
const detailsOpen =
  /^<details(\s+open(?:="[^"]*")?)?\s*>\s*(?:<summary>([\s\S]*?)<\/summary>)?$/i;
const summaryOnly = /^<summary>([\s\S]*?)<\/summary>$/i;
const detailsClose = /^<\/details>$/i;
const html = (k: Piece) => (k.type === "html" ? (k.value ?? "").trim() : "");

// splitDetails splits an HTML block of back-to-back </details>/<details>
// pieces (no blank line between them in CommonMark) into separate pieces
function splitDetails(kids: Piece[]) {
  for (let i = 0; i < kids.length; i++) {
    const k = kids[i];
    if (k.type !== "html") continue;
    const lines = (k.value ?? "").split("\n").map((l) => l.trim());
    if (lines.length < 2) continue;
    const parts: string[] = [];
    let cur: string[] = [];
    const flush = () => {
      const s = cur.filter(Boolean).join("\n");
      if (s) parts.push(s);
      cur = [];
    };
    for (const line of lines) {
      if (/^<\/?details\b/i.test(line)) flush();
      cur.push(line);
      if (detailsClose.test(line)) flush();
    }
    flush();
    if (
      parts.length < 2 ||
      !parts.every(
        (p) =>
          detailsOpen.test(p) || summaryOnly.test(p) || detailsClose.test(p),
      )
    )
      continue;
    kids.splice(i, 1, ...parts.map((value) => ({ type: "html", value })));
    i += parts.length - 1;
  }
}

export function readDetails(tree: Piece) {
  const kids = tree.children;
  if (!kids) return;
  splitDetails(kids);
  for (let i = 0; i < kids.length; i++) {
    const m = detailsOpen.exec(html(kids[i]));
    if (!m) continue;
    let end = -1;
    let depth = 0;
    for (let j = i + 1; j < kids.length; j++) {
      if (detailsOpen.test(html(kids[j]))) depth++;
      else if (detailsClose.test(html(kids[j]))) {
        if (depth === 0) {
          end = j;
          break;
        }
        depth--;
      }
    }
    if (end < 0) continue;
    let title = m[2];
    let from = i + 1;
    const next = summaryOnly.exec(html(kids[from] ?? { type: "" }));
    if (title === undefined && next && from < end) {
      title = next[1];
      from++;
    }
    const node: Piece = {
      type: "ringilDetails",
      // its words (a <b> in it the page's HTML, its words kept: audit 18/12)
      data: {
        open: !!m[1],
        title: title ?? "",
      },
      children: kids.slice(from, end),
      position:
        kids[i].position && kids[end].position
          ? { start: kids[i].position!.start, end: kids[end].position!.end }
          : undefined,
    };
    kids.splice(i, end - i + 1, node);
  }
  for (const k of kids) readDetails(k);
}

const unescape = (s: string) =>
  s
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&amp;/g, "&");
const escape = (s: string) =>
  s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

function $exportCollapsible(
  node: LexicalNode,
  ctx: MdastExportContext,
): MdastNode[] {
  if (!$isCollapsibleNode(node)) return ctx.next();
  const [head, content] = node.getChildren();
  const title = summaryOf(head);
  return [
    {
      type: "html",
      value: `<details${node.isOpen() ? " open" : ""}>\n<summary>${title}</summary>`,
    },
    // its empty paragraphs at the end left out (a new one to write in,
    // after a divider: audit 18/12), an empty section nothing
    ...ctx.exportChildren(kept(content)),
    { type: "html", value: "</details>" },
  ] as MdastNode[];
}

function kept(content: LexicalNode | undefined): LexicalNode[] {
  if (!$isElementNode(content)) return [];
  const kids = content.getChildren();
  let end = kids.length;
  while (end > 0) {
    const k = kids[end - 1];
    if (!$isParagraphNode(k) || !k.isEmpty()) break;
    end--;
  }
  return kids.slice(0, end);
}

function $importDetails(node: MdastNode, ctx: MdastImportContext) {
  const piece = node as Piece;
  const blocks = ctx.importChildren(
    node as Parameters<MdastImportContext["importChildren"]>[0],
  );
  return [
    $collapsible(
      runsOf(piece.data?.title ?? ""),
      blocks,
      piece.data?.open ?? false,
    ),
  ];
}

// $mend keeps a section whole: a title, then a content with a block; a
// title or a content out of a section are text again
function $mendBox(box: CollapsibleNode) {
  const kids = box.getChildren();
  const head = kids.find($isCollapsibleTitleNode);
  const content = kids.find($isCollapsibleContentNode);
  if (kids.length === 2 && kids[0] === head && kids[1] === content) return;
  const title = head ?? $createCollapsibleTitleNode();
  const body =
    content ?? $createCollapsibleContentNode().append($createParagraphNode());
  if (!head || kids[0] !== head) box.splice(0, 0, [title]);
  if (!content) box.append(body);
  for (const k of box.getChildren()) {
    if (k === title || k === body) continue;
    if ($isCollapsibleContentNode(k)) {
      for (const child of k.getChildren()) body.append(child);
      k.remove();
    } else if ($isCollapsibleTitleNode(k)) {
      body.append($createParagraphNode().append(...k.getChildren()));
      k.remove();
    } else {
      body.append(k);
    }
  }
  if (box.getChildren()[1] !== body) title.insertAfter(body);
}

export const CollapsibleExtension = defineExtension({
  name: "ringil/collapsible",
  nodes: [CollapsibleNode, CollapsibleTitleNode, CollapsibleContentNode],
  register: (editor) => {
    // the chevron: a press opens or closes, the text's place kept
    const down = (e: MouseEvent) => {
      if (e.button !== 0) return;
      const chevron = (e.target as Element).closest?.(".doc-collapse-toggle");
      const parent = chevron?.parentElement;
      if (!parent) return;
      e.preventDefault();
      editor.update(() => {
        const head = $getNearestNodeFromDOMNode(parent);
        const box = head?.getParent();
        if ($isCollapsibleNode(box)) $toggle(box);
      });
    };
    return mergeRegister(
      // Backspace at the title's very start undoes the section (audit
      // 18/12: the title went into the paragraph above)
      editor.registerCommand(
        KEY_BACKSPACE_COMMAND,
        (e) => {
          const sel = $getSelection();
          if (!$isRangeSelection(sel) || !sel.isCollapsed()) return false;
          const head = $findMatchingParent(
            sel.anchor.getNode(),
            $isCollapsibleTitleNode,
          );
          if (!head) return false;
          const first = head.getFirstDescendant();
          const atStart =
            sel.anchor.offset === 0 &&
            (sel.anchor.getNode().is(head) || sel.anchor.getNode().is(first));
          if (!atStart) return false;
          e?.preventDefault();
          head.collapseAtStart();
          return true;
        },
        COMMAND_PRIORITY_EDITOR,
      ),
      editor.registerRootListener((root, prev) => {
        prev?.removeEventListener("mousedown", down);
        root?.addEventListener("mousedown", down);
      }),
      editor.registerNodeTransform(CollapsibleNode, $mendBox),
      editor.registerNodeTransform(CollapsibleContentNode, (c) => {
        if (!$isCollapsibleNode(c.getParent())) {
          for (const k of c.getChildren()) c.insertBefore(k);
          c.remove();
        } else if (c.isEmpty()) c.append($createParagraphNode());
      }),
      editor.registerNodeTransform(CollapsibleTitleNode, (h) => {
        if ($isCollapsibleNode(h.getParent())) return;
        h.replace($createParagraphNode().append(...h.getChildren()));
      }),
      () => editor.getRootElement()?.removeEventListener("mousedown", down),
    );
  },
  dependencies: [
    configExtension(MdastExtension, {
      mdastExtensions: [{ transforms: [(tree) => readDetails(tree as Piece)] }],
      importRules: [{ type: "ringilDetails", $import: $importDetails }],
      exportRules: [{ type: CollapsibleNode, $export: $exportCollapsible }],
    }),
  ],
});
