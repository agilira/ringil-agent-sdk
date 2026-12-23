// ContextBox.tsx: the files given as a context, dropped or chosen
//
// A project's context (08/12) and a document's, from its «Edit details»
// (T3b, 19/12): one box, never two copies. What is dropped on it (the
// page's drop, or the desktop window's by its paths) or chosen with its
// paperclip (files, a folder: 20/12, Antonio, the same in both) comes
// back as files to send; what it holds is said by its owner, as chips.
// Before the paperclip, the library and the gallery (ContextSource, 23/12).
// Its (i) says what a context reads, the same in both.

import { useEffect, useRef, useState, type ReactNode } from "react";
import { api, message } from "./api";
import { useI18n, type Key } from "./i18n";
import { FileIcon, FolderIcon, PaperclipIcon } from "./icons";
import { native } from "./desktop";
import { InfoTip } from "./ui";
import { ContextSource } from "./ContextSource";
import type { Link } from "./details";
import {
  PlusMenu,
  dropped,
  fromPaths,
  fromPicker,
  useNativeDrop,
  type Pending,
} from "./Attach";

export function ContextBox({
  label,
  chips,
  disabled = false,
  adds = [],
  self,
  linked,
  onLink,
  onFiles,
  onError,
}: {
  // label: the box's name, said to a reader and shown at its head
  label: string;
  // chips: what it holds; none, the box says how to fill it
  chips: ReactNode[];
  disabled?: boolean;
  // adds: more of its paperclip, after its files and its folder (a
  // project's linked folders)
  adds?: [Key, ReactNode, () => void][];
  // self: the path of the document whose context it is
  self?: string;
  // linked: the keys of what it links to (details.ts, keyOf), of the
  // library and of the gallery; onLink: one chosen, or taken off (none
  // while what it links to is not read)
  linked: string[];
  onLink?: (l: Link) => void;
  onFiles: (got: Pending[]) => void;
  onError: (e: string) => void;
}) {
  const { t } = useI18n();
  const box = useRef<HTMLElement>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);
  const [over, setOver] = useState(false);
  // canPick: the desktop window's system has a folder dialog
  const [canPick, setCanPick] = useState(false);
  useEffect(() => {
    if (!native) return;
    let live = true;
    api<{ pick?: boolean }>("/v1/settings/workdir")
      .then((w) => live && setCanPick(!!w.pick))
      .catch(() => {}); // no dialog: the page's own picker
    return () => {
      live = false;
    };
  }, []);
  const took = (got: Promise<Pending[]>) =>
    void got.then(
      (list) => list.length > 0 && onFiles(list),
      (e) => onError(message(e)),
    );
  // a folder: the system's dialog where the window gives the page none
  async function pickFolder(): Promise<Pending[]> {
    const got = await api<{ dir: string }>("/v1/projects/pick", "POST", {
      for: "upload",
    });
    return got.dir ? fromPaths([got.dir]) : [];
  }
  // the window's drop (desktop, Linux): the paths of what was dropped
  useNativeDrop(
    box,
    (paths) => {
      if (!disabled) took(fromPaths(paths));
    },
    setOver,
  );
  return (
    <section
      ref={box}
      className={"project-context" + (over && !disabled ? " over" : "")}
      aria-label={label}
      onDragOver={(e) => {
        e.preventDefault();
        if (!disabled) setOver(true);
      }}
      onDragLeave={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node)) setOver(false);
      }}
      onDrop={(e) => {
        e.preventDefault();
        setOver(false);
        if (disabled) return;
        // files and folders, never a link (20/12, Antonio)
        took(
          dropped(e.dataTransfer).then((got) =>
            got.filter((p) => p.kind !== "link"),
          ),
        );
      }}
    >
      <div className="project-context-head">
        <span className="project-context-label">
          {label}
          <InfoTip text={t("contextHint")} />
        </span>
        <span className="project-context-tools">
          {(["library", "gallery"] as const).map((of) => (
            <ContextSource
              key={of}
              of={of}
              self={self}
              linked={linked}
              disabled={disabled || !onLink}
              onLink={(l) => onLink?.(l)}
            />
          ))}
          <PlusMenu
            label="filesOrFolders"
            disabled={disabled}
            icon={<PaperclipIcon size={18} />}
            kind="attach-button"
            adds={[
              [
                "uploadFiles",
                <FileIcon size={16} />,
                () => fileInput.current?.click(),
              ],
              [
                "uploadFolder",
                <FolderIcon size={16} />,
                () =>
                  native && canPick
                    ? took(pickFolder())
                    : folderInput.current?.click(),
              ],
              ...adds,
            ]}
          />
        </span>
      </div>
      <div className="project-drop">
        {chips.length === 0 ? (
          <p className="muted">{t("contextDrop")}</p>
        ) : (
          <div className="attachments">{chips}</div>
        )}
      </div>
      <input
        ref={fileInput}
        type="file"
        multiple
        hidden
        aria-label={t("uploadFiles")}
        onChange={(e) => {
          onFiles(
            Array.from(e.target.files ?? []).map((file) => ({
              kind: "file" as const,
              file,
            })),
          );
          e.target.value = "";
        }}
      />
      <input
        ref={folderInput}
        type="file"
        hidden
        aria-label={t("uploadFolder")}
        {...{ webkitdirectory: "" }}
        onChange={(e) => {
          onFiles(fromPicker(Array.from(e.target.files ?? [])));
          e.target.value = "";
        }}
      />
    </section>
  );
}
