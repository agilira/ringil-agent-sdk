// DocEditor.tsx: a document's page in its Canvas, written on
//
// The page is the Markdown file (docmd.ts), always saved (docsync.ts):
// the person writes, the agent writes in its turn, and each sees the
// other's writing as it comes.

import { useContext, useEffect, useMemo, useRef, useState } from "react";
import {
  $findMatchingParent,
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
import { $isCodeNode } from "@lexical/code-core";
import {
  $insertTableRowAtSelection,
  $isTableCellNode,
  $isTableRowNode,
} from "@lexical/table";
import { mergeRegister } from "@lexical/utils";
import { ApiError, api, artifactContent, enc, message, response } from "./api";
import {
  $readMarkdown,
  $showMarkdown,
  $writeMarkdown,
  normalized,
  pageExtensions,
} from "./docmd";
import { $readAt } from "./docformat";
import { DocBind } from "./docbind";
import { sync, type Read, type Remote } from "./docsync";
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
      const r = await response(path, { cache: "no-store" });
      return { text: await r.text(), version: r.headers.get("ETag") ?? "" };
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
        throw e;
      }
    },
  };
}

// DocEditor is a's page, written on: read once, then kept as the file.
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
  if (error)
    return (
      <div className="artifact-note">
        <ErrorBox error={error} />
      </div>
    );
  if (!first) return <p className="muted artifact-note">{t("loading")}</p>;
  return <Sheet key={a.id} a={a} first={first} />;
}

// Sheet is the page itself, made once per document: the editor knows
// GitHub's Markdown and keeps the rest (docmd.ts); typing "# " or "- "
// makes a heading, a list, as in the Markdown.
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
  return (
    <div className="doc-sheet">
      <LexicalExtensionComposer extension={extension} contentEditable={page}>
        <Saved id={a.id} version={a.version} first={first} />
        <Named title={a.title} />
      </LexicalExtensionComposer>
    </div>
  );
}

// Named names the page by its document's title, renamed or not (its
// element made once: a new one would make a new editor).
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
  const [failed, setFailed] = useState(false);
  const [s] = useState(() =>
    sync({
      remote: fileOf(id),
      first,
      normal: normalized,
      delay,
      failed: (e) => setFailed(e !== null),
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
          editor.dispatchCommand(CLEAR_HISTORY_COMMAND, undefined);
          const history = getExtensionDependencyFromEditor(
            editor,
            HistoryExtension,
          ).output.historyState.peek();
          history.current = { editor, editorState: editor.getEditorState() };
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
  const history = () =>
    getExtensionDependencyFromEditor(
      editor,
      HistoryExtension,
    ).output.historyState.peek();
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
  }, [editor, s, id]);
  // the file changed (the agent, or the page's own save): read again,
  // and its steps
  const seenVersion = useRef(version);
  useEffect(() => {
    if (seenVersion.current === version) return;
    seenVersion.current = version;
    void s.changed().then(() => readSteps.current());
  }, [s, version]);
  // leaving the page, or the window: what is not saved yet, saved now;
  // back to it: the file read again (another program may have written)
  useEffect(() => {
    const leave = () => void s.flush();
    const back = () => void s.changed();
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
      void s.close();
    };
  }, [s]);
  return failed ? (
    <p className="doc-unsaved" role="status">
      {t("docUnsaved")}
    </p>
  ) : null;
}
