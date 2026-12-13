// ArtifactNotes.tsx: Ask Ringil, quick notes beside an artifact (13/12,
// Antonio): one writes while looking at it, then sends the note to an
// agent, in a new chat with the artifact as its reference. What is being
// written is never kept: closed unsent, it is gone (a long talk is the
// chat's). The notes sent are listed, the latest first, three lines of
// each; one opens alone in the field, to be sent again changed or thrown
// away with the bin. The field starts low and grows as one writes, the
// arrow under it.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { api, enc, message } from "./api";
import { useErrorNote } from "./notify";
import {
  ArrowUpIcon,
  ChevronLeftIcon,
  PlusIcon,
  TrashIcon,
  XIcon,
} from "./icons";
import { useI18n } from "./i18n";
import type { Artifact } from "./types";

// Notes are the server's: the same for the file in every chat.
export interface Notes {
  // sent: the notes sent to an agent, the latest first
  sent?: { text: string; at: string }[];
}

// maxNote bounds a note, in characters: the server takes 64 KiB, four
// bytes a character at the most (audit 13/12: past it, typing was lost)
export const maxNote = 16000;

export function ArtifactNotes({
  a,
  onSend,
  onClose,
}: {
  a: Artifact;
  // onSend opens the new chat with the note; sent is called once it can
  // (the file read), archiving the note before the chat opens
  onSend: (text: string, sent: () => Promise<void>) => Promise<void>;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const base = `/v1/artifacts/${enc(a.id)}/notes`;
  const [text, setText] = useState("");
  const [archive, setArchive] = useState<NonNullable<Notes["sent"]>>([]);
  // writing: the field is open; with notes sent, closed it lists them
  const [writing, setWriting] = useState(true);
  // opened: the note of the list in the field, its bin above
  const [opened, setOpened] = useState<string | null>(null);
  const [, setError] = useErrorNote(); // a toast, never a line left there
  const [sending, setSending] = useState(false);
  const field = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    let live = true;
    api<Notes>(base)
      .then((n) => {
        if (!live) return;
        setArchive(n.sent ?? []);
        // with notes sent they show first, unless one is being written
        if (n.sent?.length) setWriting(!!field.current?.value);
      })
      .catch((e) => live && setError(message(e)));
    return () => {
      live = false;
    };
  }, [base]);
  // write opens the field on text: a new note, or one of the list
  const write = (body: string, at: string | null) => {
    setText(body);
    setOpened(at);
    setWriting(true);
    requestAnimationFrame(() => field.current?.focus());
  };
  // list closes the field, what was in it gone
  const list = (n: Notes) => {
    setArchive(n.sent ?? []);
    setText("");
    setOpened(null);
    setWriting(false);
  };
  const send = async () => {
    setSending(true);
    try {
      const note = text;
      await onSend(note, async () => {
        list(await api<Notes>(base + "/sent", "POST", { text: note }));
      });
    } catch (e) {
      setError(message(e));
    } finally {
      setSending(false);
    }
  };
  // forget deletes the note opened from the archive
  const forget = (at: string) =>
    api<Notes>(`${base}/sent?at=${encodeURIComponent(at)}`, "DELETE")
      .then(list)
      .catch((e) => setError(message(e)));
  const open = writing || !archive.length;
  // the field as tall as its text, from two lines; the panel's height
  // stops it, and then it scrolls
  useLayoutEffect(() => {
    const el = field.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = el.scrollHeight + "px";
  }, [text, open]);
  return (
    <aside className="artifact-notes" aria-label={t("askRingil")}>
      <div className="artifact-notes-head">
        <span className="artifact-notes-title">{t("askRingil")}</span>
        <span className="artifact-notes-tools">
          {/* with notes sent: the + opens the field, alone; back shows
              them again (13/12, Antonio) */}
          {archive.length > 0 &&
            (open ? (
              <button
                type="button"
                className="bar-button"
                aria-label={t("back")}
                onClick={() => list({ sent: archive })}
              >
                <ChevronLeftIcon size={16} />
              </button>
            ) : (
              <button
                type="button"
                className="bar-button"
                aria-label={t("newNote")}
                onClick={() => write("", null)}
              >
                <PlusIcon size={16} />
              </button>
            ))}
          {/* a note of the list opened: its bin, deleted at once (a note,
              not a file) */}
          {open && opened && (
            <button
              type="button"
              className="bar-button"
              aria-label={t("delete")}
              onClick={() => void forget(opened)}
            >
              <TrashIcon size={16} />
            </button>
          )}
          <button
            type="button"
            className="bar-button"
            aria-label={t("close")}
            onClick={onClose}
          >
            <XIcon size={16} />
          </button>
        </span>
      </div>
      {open ? (
        <div className="artifact-notes-field">
          <textarea
            ref={field}
            rows={2}
            value={text}
            maxLength={maxNote}
            placeholder={t("notesPlaceholder")}
            onChange={(e) => setText(e.target.value)}
            // Ctrl+Enter sends, as the chat's field
            onKeyDown={(e) => {
              if (e.key !== "Enter" || !(e.ctrlKey || e.metaKey)) return;
              e.preventDefault();
              if (text.trim() && !sending) void send();
            }}
          />
          <div className="artifact-notes-foot">
            {/* the chat's arrow, no words (13/12, Antonio) */}
            <button
              type="button"
              className="round"
              aria-label={t("sendToAgent")}
              disabled={!text.trim() || sending}
              onClick={() => void send()}
            >
              <ArrowUpIcon size={16} />
            </button>
          </div>
        </div>
      ) : (
        <ul className="artifact-notes-archive">
          {archive.map((s) => (
            <li key={s.at}>
              <button
                type="button"
                className="artifact-notes-open"
                onClick={() => write(s.text, s.at)}
              >
                {/* cut in a span: a button takes no line clamp */}
                <span className="artifact-notes-text">{s.text}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </aside>
  );
}
