// ContextBox.tsx: the files given as a context, dropped or chosen
//
// A project's context (08/12) and a document's, from its «Edit details»
// (T3b, 19/12): one box, never two copies. What is dropped on it (the
// page's drop, or the desktop window's by its paths) or chosen with its
// + comes back as files to send; what it holds is said by its owner, as
// chips.

import { useRef, useState, type ReactNode } from "react";
import { message } from "./api";
import { useI18n, type Key } from "./i18n";
import { FileIcon } from "./icons";
import {
  PlusMenu,
  dropped,
  fromPaths,
  useNativeDrop,
  type Pending,
} from "./Attach";

export function ContextBox({
  label,
  head,
  chips,
  empty,
  disabled = false,
  adds = [],
  onFiles,
  onError,
}: {
  // label: the box's name, said to a reader and shown at its head
  label: string;
  // head: what comes after its name at its head (a document's (i))
  head?: ReactNode;
  // chips: what it holds; none, empty says how to fill it
  chips: ReactNode[];
  empty: string;
  disabled?: boolean;
  // adds: more of its +, after «Upload files» (a project's folder, its
  // linked folders)
  adds?: [Key, ReactNode, () => void][];
  onFiles: (got: Pending[]) => void;
  onError: (e: string) => void;
}) {
  const { t } = useI18n();
  const box = useRef<HTMLElement>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const [over, setOver] = useState(false);
  // the window's drop (desktop, Linux): the paths of what was dropped
  useNativeDrop(
    box,
    (paths) => {
      if (disabled) return;
      void fromPaths(paths).then(onFiles, (e) => onError(message(e)));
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
        void dropped(e.dataTransfer).then(
          (got) => onFiles(got.filter((p) => p.kind !== "link")),
          (err) => onError(message(err)),
        );
      }}
    >
      <div className="project-context-head">
        <span className="project-context-label">
          {label}
          {head}
        </span>
        <PlusMenu
          label="addToContext"
          disabled={disabled}
          adds={[
            [
              "uploadFiles",
              <FileIcon size={16} />,
              () => fileInput.current?.click(),
            ],
            ...adds,
          ]}
        />
      </div>
      <div className="project-drop">
        {chips.length === 0 ? (
          <p className="muted">{empty}</p>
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
    </section>
  );
}
