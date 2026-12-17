// DocEditor.tsx: a document's page in its Canvas, written on
//
// The page is the Markdown file (docmd.ts), always saved (docsync.ts):
// the person writes, the agent writes in its turn, and each sees the
// other's writing as it comes.

import { useEffect, useMemo, useRef, useState } from "react";
import {
  $findMatchingParent,
  $getSelection,
  $isRangeSelection,
  CLEAR_HISTORY_COMMAND,
  COMMAND_PRIORITY_EDITOR,
  defineExtension,
  INDENT_CONTENT_COMMAND,
  INSERT_TAB_COMMAND,
  KEY_TAB_COMMAND,
  OUTDENT_CONTENT_COMMAND,
  type EditorThemeClasses,
} from "lexical";
import { LexicalExtensionComposer } from "@lexical/react/LexicalExtensionComposer";
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext";
import { ContentEditable } from "@lexical/react/LexicalContentEditable";
import { RichTextExtension } from "@lexical/rich-text";
import { HistoryExtension } from "@lexical/history";
import { getExtensionDependencyFromEditor } from "@lexical/extension";
import {
  $isListItemNode,
  CheckListExtension,
  ListExtension,
} from "@lexical/list";
import { $isCodeNode } from "@lexical/code-core";
import { LinkExtension } from "@lexical/link";
import { TableExtension } from "@lexical/table";
import { MdastShortcutsExtension } from "@lexical/mdast";
import { ApiError, artifactContent, message, response } from "./api";
import {
  $readMarkdown,
  $showMarkdown,
  $writeMarkdown,
  docExtensions,
  normalized,
} from "./docmd";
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
          ...docExtensions,
          RichTextExtension,
          HistoryExtension,
          ListExtension,
          CheckListExtension,
          LinkExtension,
          TableExtension,
          TabExtension,
          MdastShortcutsExtension,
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
  // the file changed (the agent, or the page's own save): read again
  const seenVersion = useRef(version);
  useEffect(() => {
    if (seenVersion.current === version) return;
    seenVersion.current = version;
    void s.changed();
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
