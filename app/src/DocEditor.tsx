// DocEditor.tsx: a document's page in its Canvas, written on
//
// The page is the Markdown file (docmd.ts), always saved (docsync.ts):
// the person writes, the agent writes in its turn, and each sees the
// other's writing as it comes.

import {
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type RefObject,
} from "react";
import {
  scaleOf,
  setZoom,
  sheetWidth,
  showZoom,
  useZoom,
  zoomBy,
} from "./doczoom";
import {
  $findMatchingParent,
  $getNearestNodeFromDOMNode,
  $getRoot,
  $getSelection,
  $isRangeSelection,
  CLEAR_HISTORY_COMMAND,
  COMMAND_PRIORITY_CRITICAL,
  COMMAND_PRIORITY_EDITOR,
  COMMAND_PRIORITY_HIGH,
  COMMAND_PRIORITY_LOW,
  defineExtension,
  FORMAT_TEXT_COMMAND,
  KEY_DOWN_COMMAND,
  $isParagraphNode,
  INDENT_CONTENT_COMMAND,
  INSERT_TAB_COMMAND,
  KEY_TAB_COMMAND,
  OUTDENT_CONTENT_COMMAND,
  REDO_COMMAND,
  UNDO_COMMAND,
  type EditorThemeClasses,
} from "lexical";
import { LexicalExtensionComposer } from "@lexical/react/LexicalExtensionComposer";
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext";
import { ContentEditable } from "@lexical/react/LexicalContentEditable";
import { HistoryExtension } from "@lexical/history";
import { getExtensionDependencyFromEditor } from "@lexical/extension";
import { $isListItemNode } from "@lexical/list";
import { $isLinkNode } from "@lexical/link";
import { $isCodeNode } from "@lexical/code-core";
import {
  $insertTableRowAtSelection,
  $isTableCellNode,
  $isTableRowNode,
} from "@lexical/table";
import { mergeRegister } from "@lexical/utils";
import { $isHeadingNode } from "@lexical/rich-text";
import { placeholdersOf, stillShown, type Block } from "./docfresh";
import { ApiError, api, artifactContent, enc, message, response } from "./api";
import {
  $readMarkdown,
  $showMarkdown,
  $writeMarkdown,
  normalized,
  pageExtensions,
} from "./docmd";
import { $isCollapsibleNode } from "./doccollapse";
import {
  $headingNodes,
  $readAt,
  $setStyle,
  can,
  decodeAnchor,
  headingsOf,
  opensOut,
  slugOf,
  type DocStyle as BlockStyle,
} from "./docformat";
import { DocBind } from "./docbind";
import { find, stack, useFontList, useLoadedFonts } from "./docfonts";
import { DocStyle, sizesOf, useDocStyle, spaceOf } from "./docstylestore";
import { adopt, leftOf, opened, said, useUnsaved } from "./docsaved";
import { Gone, sync, type Read, type Remote } from "./docsync";
import { useI18n } from "./i18n";
import type { Artifact } from "./types";
import { ErrorBox } from "./ui";

// delay is how long after the person stops their writing is saved: soon
// enough that leaving loses nothing, late enough to be one write a pause
const delay = 600;

// remoteTag marks the page written from the file, not by the person
const remoteTag = "ringil-file";

// theme: the page's blocks as the chat's Markdown draws them (.markdown),
// the rest named for style.css
const theme: EditorThemeClasses = {
  paragraph: "doc-p",
  quote: "doc-quote",
  code: "doc-code",
  link: "doc-link",
  list: {
    ul: "doc-ul",
    ol: "doc-ol",
    listitem: "doc-li",
    listitemChecked: "doc-check on",
    listitemUnchecked: "doc-check",
    checklist: "doc-checklist",
    nested: { listitem: "doc-nested" },
  },
  table: "doc-table",
  tableCell: "doc-td",
  tableCellHeader: "doc-th",
  text: {
    strikethrough: "doc-strike",
    underline: "doc-underline",
    code: "doc-inline-code",
  },
};

// TabExtension: Tab as in Docs where the file can keep it: a list's item
// one deeper (Shift+Tab back), a tab in code; elsewhere nothing (a
// paragraph has no indent in Markdown: one shown would be lost).
const TabExtension = defineExtension({
  name: "ringil/tab",
  register: (editor) =>
    editor.registerCommand(
      KEY_TAB_COMMAND,
      (e) => {
        const sel = $getSelection();
        if (!$isRangeSelection(sel)) return false;
        e.preventDefault();
        const at = sel.anchor.getNode();
        if ($findMatchingParent(at, $isCodeNode))
          return editor.dispatchCommand(INSERT_TAB_COMMAND, undefined);
        const item = $findMatchingParent(at, $isListItemNode);
        // a list's first item has nothing to go under: as Docs, it stays
        // (audit 17/12: "- - uno", an empty item above it)
        if (item && !e.shiftKey && !item.getPreviousSibling()) return true;
        if (item)
          return editor.dispatchCommand(
            e.shiftKey ? OUTDENT_CONTENT_COMMAND : INDENT_CONTENT_COMMAND,
            undefined,
          );
        return true;
      },
      COMMAND_PRIORITY_EDITOR,
    ),
});

// StrikeExtension: Ctrl+Shift+X strikes the text through (⇧⌘X on a Mac),
// as Word's and the bar's menu says it (18/12, Antonio); by the key's code,
// whatever the keyboard's letters; before the page's own key handlers
// (one of them takes the key first, the strike never seen)
const StrikeExtension = defineExtension({
  name: "ringil/strike",
  register: (editor) =>
    editor.registerCommand(
      KEY_DOWN_COMMAND,
      (e) => {
        const mod = navigator.platform.startsWith("Mac")
          ? e.metaKey
          : e.ctrlKey;
        if (e.code !== "KeyX" || !mod || !e.shiftKey || e.altKey) return false;
        e.preventDefault();
        return editor.dispatchCommand(FORMAT_TEXT_COMMAND, "strikethrough");
      },
      COMMAND_PRIORITY_HIGH,
    ),
});

// StyleKeysExtension: Ctrl+Alt+0 makes normal text, Ctrl+Alt+1 to 3 a
// heading (⌥⌘ on a Mac), as Docs' and the bar's Styles say it (18/12,
// Antonio); by the key's code, whatever the keyboard; not where the
// Markdown would not keep it (a code block's lines: docformat.can).
const StyleKeysExtension = defineExtension({
  name: "ringil/style-keys",
  register: (editor) =>
    editor.registerCommand(
      KEY_DOWN_COMMAND,
      (e) => {
        const mod = navigator.platform.startsWith("Mac")
          ? e.metaKey
          : e.ctrlKey;
        const style = styleKeys[e.code];
        if (!style || !mod || !e.altKey || e.shiftKey) return false;
        e.preventDefault();
        const at = { ...editor.read($readAt), canUndo: false, canRedo: false };
        if (!can(at).style) return true;
        editor.update(() => $setStyle(style));
        return true;
      },
      COMMAND_PRIORITY_HIGH,
    ),
});

const styleKeys: Record<string, BlockStyle> = {
  Digit0: "normal",
  Digit1: "h1",
  Digit2: "h2",
  Digit3: "h3",
  Numpad0: "normal",
  Numpad1: "h1",
  Numpad2: "h2",
  Numpad3: "h3",
};

// RowTabExtension: Tab in a table's last cell makes a row more under it,
// as Docs' (the table's own Tab has nothing after its last cell); Tab
// elsewhere in a table is the table's, the cell beside.
const RowTabExtension = defineExtension({
  name: "ringil/row-tab",
  register: (editor) =>
    editor.registerCommand(
      KEY_TAB_COMMAND,
      (e) => {
        const sel = $getSelection();
        if (!$isRangeSelection(sel) || !sel.isCollapsed() || e.shiftKey)
          return false;
        const cell = $findMatchingParent(
          sel.anchor.getNode(),
          $isTableCellNode,
        );
        const row = cell?.getParent();
        if (
          !cell ||
          cell.getNextSibling() ||
          !$isTableRowNode(row) ||
          row.getNextSibling()
        )
          return false;
        e.preventDefault();
        $insertTableRowAtSelection(true);
        const next = row.getNextSibling();
        if ($isTableRowNode(next)) next.getFirstChild()?.selectStart();
        return true;
      },
      // before the table's own Tab
      COMMAND_PRIORITY_CRITICAL,
    ),
});

// fileOf is a's file as the server keeps it: its text and its version.
function fileOf(id: string): Remote {
  const path = artifactContent(id);
  return {
    async load() {
      try {
        const r = await response(path, { cache: "no-store" });
        return { text: await r.text(), version: r.headers.get("ETag") ?? "" };
      } catch (e) {
        if (e instanceof ApiError && e.status === 404)
          throw new Gone(e.message);
        throw e;
      }
    },
    async save(text, over) {
      try {
        const r = await response(path, {
          method: "PUT",
          headers: { "If-Match": over, "Content-Type": "text/markdown" },
          body: text,
        });
        return ((await r.json()) as { version: string }).version;
      } catch (e) {
        if (e instanceof ApiError && e.status === 409) return null;
        if (e instanceof ApiError && e.status === 404)
          throw new Gone(e.message);
        throw e;
      }
    },
  };
}

// DocEditor is a's page, written on: read once, then kept as the file.

// last is the page last shown, as it looked as it went: the next one
// shows it while it loads (no "Loading" between two pages)
let last: { html: string; at: number } | null = null;

export function DocEditor({ a }: { a: Artifact }) {
  const { t } = useI18n();
  const [first, setFirst] = useState<Read | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let gone = false;
    setFirst(null);
    setError("");
    fileOf(a.id)
      .load()
      .then((r) => !gone && setFirst(r))
      .catch((e) => !gone && setError(message(e)));
    return () => {
      gone = true;
    };
  }, [a.id]);
  // read as the page before has gone (its unmount runs after this
  // render, before this effect), still before anything is painted
  const [stand, setStand] = useState<string | null>(null);
  useLayoutEffect(() => {
    const left = last;
    setStand(left && stillShown(left.at, performance.now()) ? left.html : null);
  }, [a.id]);
  if (error)
    return (
      <div className="artifact-note">
        <ErrorBox error={error} />
      </div>
    );
  // the page gone just now stands, still, while this one loads (T3,
  // Antonio 19/12: a title's Enter, a tab deleted, flashed "Loading")
  if (!first && stand)
    return (
      <div
        className="doc-left"
        inert
        aria-hidden
        dangerouslySetInnerHTML={{ __html: stand }}
      />
    );
  if (!first) return <p className="muted artifact-note">{t("loading")}</p>;
  return <Sheet key={a.id} a={a} first={first} />;
}

// Sheet is the page itself, made once per document: the editor knows
// GitHub's Markdown and keeps the rest (docmd.ts); typing "# " or "- "
// makes a heading, a list, as in the Markdown.
// useSheetZoom is the sheet's scale (doczoom.ts) in the room the panel
// gives it, said to the zoom's menu; Ctrl and the wheel, Ctrl+= and
// Ctrl+− on the sheet step it, Ctrl+0 puts it back to 100% (as Docs').
function useSheetZoom(sheet: RefObject<HTMLDivElement | null>) {
  const { chosen } = useZoom();
  const [room, setRoom] = useState(sheetWidth);
  useLayoutEffect(() => {
    const el = sheet.current;
    if (!el) return;
    const measure = () => {
      const c = getComputedStyle(el);
      setRoom(
        el.clientWidth - parseFloat(c.paddingLeft) - parseFloat(c.paddingRight),
      );
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(el);
    // Ctrl and the wheel: the sheet's zoom, never the page scrolled
    const wheel = (e: WheelEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.deltaY === 0) return;
      e.preventDefault();
      zoomBy(e.deltaY < 0);
    };
    // the keys, by their place too (WebKitGTK: Ctrl+= may say "+")
    const keys = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
      const k = e.key;
      const up = k === "=" || k === "+" || e.code === "NumpadAdd";
      const down = k === "-" || k === "_" || e.code === "NumpadSubtract";
      const reset = k === "0" || e.code === "Digit0" || e.code === "Numpad0";
      if (!up && !down && !reset) return;
      e.preventDefault();
      if (reset) setZoom(100);
      else zoomBy(up);
    };
    el.addEventListener("wheel", wheel, { passive: false });
    el.addEventListener("keydown", keys);
    return () => {
      watch.disconnect();
      el.removeEventListener("wheel", wheel);
      el.removeEventListener("keydown", keys);
    };
  }, [sheet]);
  const scale = scaleOf(chosen, room);
  useEffect(() => showZoom(scale * 100), [scale]);
  return scale;
}

function Sheet({ a, first }: { a: Artifact; first: Read }) {
  const extension = useMemo(
    () =>
      defineExtension({
        name: "[root]",
        namespace: "ringil-doc",
        theme,
        $initialEditorState: () => $readMarkdown(first.text),
        dependencies: [
          ...pageExtensions,
          TabExtension,
          RowTabExtension,
          StrikeExtension,
          StyleKeysExtension,
        ],
      }),
    // made once: the file's later text comes in through Saved
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [a.id],
  );
  // the page's element, the same one each render: the composer makes its
  // editor again when it changes (audit 17/12: a save's new version made
  // a new editor, the keys typed meanwhile lost)
  const page = useMemo(
    () => (
      <ContentEditable
        className="doc-page markdown"
        // the system's spell checker on the page (17/12)
        spellCheck
      />
    ),
    [],
  );
  // a typeface changed: the page keeps the one before until the new one
  // is in, then fades to it (18/12, Antonio: never a jump)
  const sheet = useRef<HTMLDivElement>(null);
  const zoom = useSheetZoom(sheet);
  // as it goes, the page as it looks is kept (DocEditor's last)
  useLayoutEffect(
    () => () => {
      const el = sheet.current;
      if (el) last = { html: el.outerHTML, at: performance.now() };
    },
    [],
  );
  const fade = useRef<Animation | null>(null);
  // the document's style: its fonts loaded, the page laid out with them
  const laid = {
    ...useLaid((put) => {
      fade.current?.cancel();
      fade.current = null;
      const page = sheet.current?.querySelector(".doc-page");
      if (!page || matchMedia("(prefers-reduced-motion: reduce)").matches)
        return put();
      // the one before fades out, the new one in (audit 18/12: dropped at
      // once to faint, it read as a flash)
      const out = page.animate([{ opacity: 1 }, { opacity: 0.4 }], {
        duration: 120,
        easing: "ease-out",
      });
      fade.current = out;
      out.onfinish = () => {
        if (fade.current !== out) return;
        put();
        fade.current = page.animate([{ opacity: 0.4 }, { opacity: 1 }], {
          duration: 200,
          easing: "ease-in",
        });
      };
    }),
    "--doc-zoom": `${zoom}`,
  } as CSSProperties;
  return (
    <div ref={sheet} className="doc-sheet" style={laid}>
      <LexicalExtensionComposer extension={extension} contentEditable={page}>
        <Saved id={a.id} version={a.version} first={first} />
        <Named title={a.title} />
        <Anchors />
        <Placeholders />
      </LexicalExtensionComposer>
    </div>
  );
}

// useLaid is the document's style as the page's variables (style.css),
// its fonts loaded first: the sheet's and the page read alike. onSwap
// puts a typeface changed in (the sheet fades to it).
function useLaid(onSwap: (put: () => void) => void) {
  const { t } = useI18n();
  const fonts = useDocStyle().fonts ?? {};
  const list = useFontList();
  const shown = useLoadedFonts(list, fonts, onSwap);
  const typeface = (name = "") => stack(name, find(list, name)?.kind);
  // the sizes, in points: the titles' from the main one's, code's in
  // proportion to the text it is in (a word of code in a title, a
  // title's)
  const size = sizesOf(fonts);
  const space = spaceOf(fonts.paragraphs);
  return {
    "--doc-body-font": typeface(shown.body),
    "--doc-head-font": typeface(shown.headings),
    "--doc-code-font": stack(shown.code ?? "", "mono"),
    "--doc-size": `${size.body}pt`,
    "--doc-h1": `${size.h1}pt`,
    "--doc-h2": `${size.h2}pt`,
    "--doc-h3": `${size.h3}pt`,
    "--doc-code-ratio": `${size.code / size.body}`,
    "--doc-line": `${fonts.line_height ?? 1.5}`,
    // an empty collapsible section's words (style.css)
    "--doc-collapse-empty": JSON.stringify(t("docToggleEmpty")),
    "--doc-before": space.before ? "0.75em" : "0",
    "--doc-after": space.after ? "0.75em" : "0",
  } as CSSProperties;
}

// DocReader is a document read (S, 20/12, Antonio: its styles, never
// its sheet): the editor's own drawing of its text, nothing written on
// it, its fonts, colours, titles, spacing and alignment as edited; as
// wide as the panel, its lines no longer than a reader's measure. A
// link opens: a title's in the page, a file's beside it via onLink,
// any other (site, mail, phone) in the browser.
export function DocReader({
  a,
  text,
  onLink,
}: {
  a: Artifact;
  text: string;
  onLink?: (href: string) => void;
}) {
  const laid = useLaid((put) => put());
  const page = useMemo(
    () => <ContentEditable className="doc-page markdown doc-read" />,
    [],
  );
  const initial = useRef(text);
  initial.current = text;
  const extension = useMemo(
    () =>
      defineExtension({
        name: "[root]",
        namespace: "ringil-doc",
        theme,
        editable: false,
        $initialEditorState: () => $readMarkdown(initial.current),
        dependencies: pageExtensions,
      }),
    [],
  );
  return (
    <div className="doc-reading" style={laid}>
      <LexicalExtensionComposer
        key={a.id}
        extension={extension}
        contentEditable={page}
      >
        <ReadText text={text} />
        <Named title={a.title} />
        <Anchors read />
        <Links onLink={onLink} />
      </LexicalExtensionComposer>
    </div>
  );
}

// ReadText keeps DocReader's editor in sync when text changes without
// remounting the editor (preserving open/closed collapsible sections).
function ReadText({ text }: { text: string }) {
  const [editor] = useLexicalComposerContext();
  const last = useRef(text);
  useEffect(() => {
    if (last.current === text) return;
    last.current = text;
    editor.update(() => $showMarkdown(text), { discrete: true });
  }, [editor, text]);
  return null;
}

// closestLink finds the enclosing <a> for an event target, handling both
// Element and Text nodes.
function closestLink(target: EventTarget | null): HTMLAnchorElement | null {
  const el =
    target instanceof Element ? target : (target as Node | null)?.parentElement;
  return el?.closest("a") ?? null;
}

// hasScheme reports whether url starts with a URI scheme (e.g. javascript:, data:).
const hasScheme = (url: string) => /^[a-z][a-z0-9+.-]*:/i.test(url.trim());

// Links opens a link of a page read: a site's, mail's or phone's in the
// browser, a relative path via onLink (another file of the work), never
// a script or other unknown scheme; a title's (#) is Anchors'.
function Links({ onLink }: { onLink?: (href: string) => void }) {
  const [editor] = useLexicalComposerContext();
  const linkRef = useRef(onLink);
  linkRef.current = onLink;
  useEffect(() => {
    const urlOf = (a: HTMLAnchorElement) =>
      editor.read(() => {
        const n = $findMatchingParent(
          $getNearestNodeFromDOMNode(a) ?? $getRoot(),
          $isLinkNode,
        );
        return $isLinkNode(n) ? n.getURL() : "";
      });
    const click = (e: MouseEvent) => {
      const a = closestLink(e.target);
      if (!a || a.getAttribute("href")?.startsWith("#")) return;
      e.preventDefault();
      const url = urlOf(a);
      if (opensOut(url)) window.open(url, "_blank", "noreferrer");
      else if (url && !hasScheme(url)) linkRef.current?.(url);
    };
    const auxclick = (e: MouseEvent) => {
      const a = closestLink(e.target);
      if (!a || a.getAttribute("href")?.startsWith("#")) return;
      e.preventDefault();
      if (e.button === 1) {
        const url = urlOf(a);
        if (opensOut(url)) window.open(url, "_blank", "noreferrer");
      }
    };
    const off = editor.registerRootListener((root, prev) => {
      prev?.removeEventListener("click", click);
      prev?.removeEventListener("auxclick", auxclick);
      root?.addEventListener("click", click);
      root?.addEventListener("auxclick", auxclick);
    });
    return () => {
      off();
      const root = editor.getRootElement();
      root?.removeEventListener("click", click);
      root?.removeEventListener("auxclick", auxclick);
    };
  }, [editor]);
  return null;
}

// Named names the page by its document's title, renamed or not (its
// element made once: a new one would make a new editor).
// Anchors gives the page's titles their anchors (data-anchor, the
// link box's #slug: never an id, the app's own are ids), and takes Ctrl
// (⌘) and a click on a link to a title there, as Docs' (18/12, Antonio:
// a link in the text).
// read: a page read, where a click alone follows it (nothing to write)
function Anchors({ read = false }: { read?: boolean }) {
  const [editor] = useLexicalComposerContext();
  useEffect(() => {
    const mark = () =>
      editor.getEditorState().read(() => {
        const all = $headingNodes();
        const named = all.filter((h) => slugOf(h.getTextContent()));
        const titles = headingsOf(
          named.map((h) => ({
            text: h.getTextContent(),
            level: Number(h.getTag().slice(1)),
          })),
        );
        const slugFor = new Map(named.map((h, i) => [h, titles[i].slug]));
        for (const h of all) {
          const el = editor.getElementByKey(h.getKey());
          if (!el) continue;
          const slug = slugFor.get(h);
          if (slug) {
            if (el.dataset.anchor !== slug) el.dataset.anchor = slug;
          } else if ("anchor" in el.dataset) {
            delete el.dataset.anchor;
          }
        }
      });
    const click = (e: MouseEvent) => {
      if (!read && !(e.ctrlKey || e.metaKey)) return;
      const a = closestLink(e.target);
      const href = a?.getAttribute("href") ?? "";
      if (!href.startsWith("#")) return;
      const slug = decodeAnchor(href);
      const to = [
        ...(editor
          .getRootElement()
          ?.querySelectorAll<HTMLElement>("[data-anchor]") ?? []),
      ].find((el) => el.dataset.anchor === slug);
      if (!to) return;
      e.preventDefault();
      if (to.closest(".doc-collapse[data-open='false']")) {
        editor.update(
          () => {
            let n = $getNearestNodeFromDOMNode(to);
            while (n) {
              if ($isCollapsibleNode(n) && !n.isOpen()) n.setOpen(true);
              n = n.getParent();
            }
          },
          { discrete: true },
        );
      }
      to.scrollIntoView({ block: "start", behavior: "smooth" });
    };
    mark();
    const off = editor.registerUpdateListener(mark);
    const offRoot = editor.registerRootListener((root, prev) => {
      prev?.removeEventListener("click", click);
      root?.addEventListener("click", click);
    });
    return () => {
      off();
      offRoot();
      editor.getRootElement()?.removeEventListener("click", click);
    };
  }, [editor, read]);
  return null;
}

// Placeholders writes each line's placeholder (docfresh.ts) on its
// element, data-placeholder, drawn by the style: never text, never saved.
function Placeholders() {
  const { t } = useI18n();
  const [editor] = useLexicalComposerContext();
  useEffect(() => {
    const said = { title: t("docTitleHere"), start: t("docStartWriting") };
    const mark = () =>
      editor.getEditorState().read(() => {
        const lines = $getRoot().getChildren();
        const blocks: Block[] = lines.map((n) => ({
          kind: $isHeadingNode(n)
            ? "heading"
            : $isParagraphNode(n)
              ? "paragraph"
              : "other",
          empty: n.getTextContentSize() === 0,
        }));
        placeholdersOf(blocks).forEach((p, i) => {
          const el = editor.getElementByKey(lines[i].getKey());
          if (!el) return;
          if (p) el.dataset.placeholder = said[p];
          else if ("placeholder" in el.dataset) delete el.dataset.placeholder;
        });
      });
    mark();
    return editor.registerUpdateListener(mark);
  }, [editor, t]);
  return null;
}

function Named({ title }: { title: string }) {
  const [editor] = useLexicalComposerContext();
  useEffect(
    () =>
      editor.registerRootListener((root) => {
        root?.setAttribute("aria-label", title);
      }),
    [editor, title],
  );
  return null;
}

// Saved keeps the page and its file the same: the person's writing
// saved as they pause and as they leave, the file's read in as it
// changes (version: the file's, as the artifact list says it).
function Saved({
  id,
  version,
  first,
}: {
  id: string;
  version?: string;
  first: Read;
}) {
  const { t } = useI18n();
  const [editor] = useLexicalComposerContext();
  const failed = useUnsaved("page");
  const history = () =>
    getExtensionDependencyFromEditor(
      editor,
      HistoryExtension,
    ).output.historyState.peek();
  const resetHistory = () => {
    editor.dispatchCommand(CLEAR_HISTORY_COMMAND, undefined);
    history().current = { editor, editorState: editor.getEditorState() };
  };
  const [s] = useState(() =>
    sync({
      remote: fileOf(id),
      first,
      normal: normalized,
      delay,
      failed: (e) => said(id, e),
      page: {
        text: () => editor.read($writeMarkdown),
        show: (text) => {
          editor.update(() => $showMarkdown(text), {
            tag: remoteTag,
            discrete: true,
          });
          // the person's undo never takes the agent's writing away: its
          // Back does, a turn at a time. The page as it is now is where
          // undo starts (else the next key typed could not be undone:
          // audit 17/12)
          resetHistory();
        },
      },
    }),
  );
  useEffect(
    () =>
      editor.registerUpdateListener(
        ({ dirtyElements, dirtyLeaves, tags, prevEditorState }) => {
          // the page drawn as it opened is the file's, not the person's
          if (tags.has(remoteTag) || prevEditorState.isEmpty()) return;
          if (dirtyElements.size === 0 && dirtyLeaves.size === 0) return;
          s.edited();
        },
      ),
    [editor, s],
  );
  // the document's steps: whether Back and Forward (the agent's turn, the
  // person's writing before it) have one to go to that changes it
  const bind = useContext(DocBind);
  const steps = useRef({ back: false, forward: false });
  const gone = useRef(false);
  // tell: the bar told what is at the person's place, and what Undo and
  // Redo would do
  const tell = useRef(() => {});
  tell.current = () => {
    if (!bind || gone.current) return;
    const h = history();
    bind.show({
      ...editor.read($readAt),
      canUndo: h.undoStack.length > 0 || steps.current.back,
      canRedo: h.redoStack.length > 0 || steps.current.forward,
    });
  };
  const readSteps = useRef(async () => {});
  readSteps.current = async () => {
    try {
      const r = await api<{ back: boolean; forward: boolean }>(
        `/v1/artifacts/${enc(id)}/steps`,
      );
      if (gone.current) return;
      steps.current = { back: r.back, forward: r.forward };
    } catch {
      if (gone.current) return;
      steps.current = { back: false, forward: false };
    }
    tell.current();
  };
  useEffect(() => {
    gone.current = false;
    if (!bind) return;
    bind.bind(editor);
    // a place on the page from the start, as Docs' (the bar's tools act
    // on it), the focus left where it is
    editor.update(
      () => {
        if (!$getSelection()) $getRoot().selectStart();
      },
      { tag: "skip-dom-selection" },
    );
    void readSteps.current();
    return () => {
      gone.current = true;
      queue.current = [];
      bind.bind(null);
    };
  }, [bind, editor]);
  // a change of the style from the bar: the writing saved first, its own
  // step; then undo walks the steps, the style's first (Ctrl+Z takes the
  // font back, as in Docs)
  const styles = useContext(DocStyle);
  useEffect(() => {
    if (!styles) return;
    styles.hook({
      before: () => s.flush(),
      after: () => {
        if (gone.current) return;
        resetHistory();
        steps.current.forward = false;
        void readSteps.current();
      },
    });
    return () => styles.hook(null);
  }, [styles, s, editor]);
  // Undo and Redo, by the keys or the bar: the person's writing first,
  // a word at a time; with none left, the document's step before (the
  // agent's turn, as a whole), its writing saved first (17/12)
  const walking = useRef(false);
  const queue = useRef<("back" | "forward")[]>([]);
  useEffect(() => {
    // walk goes a step, the clicks made meanwhile each one more after it
    // (audit 17/12: a quick double Undo went back once)
    const walk = (to: "back" | "forward") => {
      if (gone.current) return;
      queue.current.push(to);
      if (walking.current) return;
      walking.current = true;
      void (async () => {
        while (queue.current.length && !gone.current) {
          const next = queue.current.shift()!;
          try {
            await s.flush();
            if (gone.current) break;
            await api(`/v1/artifacts/${enc(id)}/${next}`, "POST");
            if (gone.current) break;
            await s.changed();
            await styles?.reload();
          } catch {
            // no step there any more (another window went there): the
            // bar says so as the steps are read again
            queue.current = [];
          }
          if (gone.current) break;
          await readSteps.current();
        }
        walking.current = false;
      })();
    };
    return mergeRegister(
      editor.registerUpdateListener(({ tags, dirtyElements, dirtyLeaves }) => {
        // the person wrote: nothing ahead to redo any more
        if (
          !tags.has(remoteTag) &&
          (dirtyElements.size > 0 || dirtyLeaves.size > 0)
        )
          steps.current.forward = false;
        tell.current();
      }),
      editor.registerCommand(
        UNDO_COMMAND,
        () => {
          if (history().undoStack.length > 0) return false;
          if (steps.current.back || walking.current) walk("back");
          return true;
        },
        COMMAND_PRIORITY_LOW,
      ),
      editor.registerCommand(
        REDO_COMMAND,
        () => {
          if (history().redoStack.length > 0) return false;
          if (steps.current.forward || walking.current) walk("forward");
          return true;
        },
        COMMAND_PRIORITY_LOW,
      ),
    );
    // history: the editor's, the same for its life
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [editor, s, id, styles]);
  // the file changed (the agent, or the page's own save): read again,
  // and its steps
  const seenVersion = useRef(version);
  useEffect(() => {
    if (seenVersion.current === version) return;
    seenVersion.current = version;
    void s.changed().then(() => readSteps.current());
    void styles?.reload();
  }, [s, version, styles]);
  // leaving the page, or the window: what is not saved yet, saved now;
  // back to it: the file read again (another program may have written)
  useEffect(() => {
    const leave = () => void s.flush();
    const back = () => {
      void s.changed();
      void styles?.reload();
    };
    const hidden = () => (document.hidden ? leave() : back());
    window.addEventListener("focus", back);
    window.addEventListener("blur", leave);
    window.addEventListener("pagehide", leave);
    document.addEventListener("visibilitychange", hidden);
    return () => {
      window.removeEventListener("focus", back);
      window.removeEventListener("blur", leave);
      window.removeEventListener("pagehide", leave);
      document.removeEventListener("visibilitychange", hidden);
    };
  }, [s, styles]);
  // the chat saves it before it sends; closed, what it could not save
  // is tried again by itself, and taken back when it opens again
  useEffect(() => {
    // one saved meanwhile: the file read again, this page maybe opened
    // on it as it was before (audit 18/12)
    const was = leftOf(id);
    const adopting = adopt(id).then((l) => {
      if (l) return s.take(l);
      if (was) return s.changed();
    });
    return opened(id, s, adopting);
  }, [id, s]);
  return failed ? (
    <p className="doc-unsaved" role="status">
      {t("docUnsaved")}
    </p>
  ) : null;
}
