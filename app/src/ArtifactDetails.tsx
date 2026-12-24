// ArtifactDetails.tsx: «Edit details», an artifact's window (T3b)
//
// In place of «Rename» everywhere (Antonio 19/12): its title and, for a
// document, its description and its context (notes, a draft, a PDF, a
// CSV), each Canvas type its own fields. Saved once, all or nothing:
// nothing in a card or a tab turns into a field, so the chat never moves.
// The same window as a media's (MediaEdit): its focus, its way back.

import { useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { ApiError, message } from "./api";
import { useI18n } from "./i18n";
import { DialogHead } from "./DialogHead";
import { CircleXIcon, XIcon } from "./icons";
import { CategoryIcon, pendingCategory, type Pending } from "./Attach";
import { ContextBox } from "./ContextBox";
import { LinkChip } from "./ContextSource";
import { lastInputPointer } from "./ui";
import {
  detailsOf,
  fieldsOf,
  hasDetails,
  keyOf,
  linkedKeys,
  addedTo,
  batchTooLarge,
  contextFiles,
  maxContext,
  maxContextBatch,
  refusedText,
  saveDetails,
  titleOf,
  toggled,
  workKey,
  type Details,
  type Link,
  isBusy,
} from "./details";
import type { Artifact } from "./types";

const none: Details = { description: "", context: [] };

export function ArtifactDetails({
  a,
  whole = false,
  onSaved,
  onClose,
}: {
  a: Artifact;
  // whole: its work's title, never its file's (the artifacts' page, a
  // row a work)
  whole?: boolean;
  // onSaved: renamed, a as the server has it now (its moved, if any)
  onSaved: (y: Artifact | undefined) => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const name = useRef<HTMLInputElement>(null);
  const fields = fieldsOf(a);
  const withDetails = hasDetails(a);
  const [cur, setCur] = useState(a);
  const [title, setTitle] = useState(titleOf(a, whole));
  // was: the details as the server has them; none read yet, undefined
  const [was, setWas] = useState<Details | undefined>(
    withDetails ? undefined : none,
  );
  const [description, setDescription] = useState("");
  const [keep, setKeep] = useState<Details["context"]>([]);
  const [add, setAdd] = useState<File[]>([]);
  const [links, setLinks] = useState<Link[]>([]);
  const [busy, setBusy] = useState(false);
  // reading: a folder of this computer read into the context, file by file
  const [reading, setReading] = useState(false);
  const live = useRef(true);
  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
    };
  }, []);
  const [error, setError] = useState("");
  const [loadErr, setLoadErr] = useState(false);
  const [loadTry, setLoadTry] = useState(0);
  // the title another file's or folder's in its folder: said by its field
  const [taken, setTaken] = useState(false);
  useEffect(() => {
    const d = dialog.current;
    const back = document.activeElement as HTMLElement | null;
    // opened by a pointer or a key: how it closes is not the question
    // (as a media's window, 12/12)
    const byPointer = lastInputPointer();
    d?.showModal();
    name.current?.select();
    return () => {
      d?.close();
      if (byPointer) {
        back?.blur();
        (document.activeElement as HTMLElement | null)?.blur();
      } else back?.focus({ preventScroll: true });
    };
  }, []);
  useEffect(() => {
    if (!withDetails) return;
    let live = true;
    detailsOf(a).then(
      (d) => {
        if (!live) return;
        setLoadErr(false);
        setWas(d);
        setDescription(d.description);
        setKeep(d.context);
      },
      (e) => {
        if (!live) return;
        setLoadErr(true);
        setError(message(e));
      },
    );
    return () => {
      live = false;
    };
    // a's ID alone (plus explicit retry): never re-fetch after a mid-dialog rename
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [a.id, loadTry]);
  const loading = was === undefined;
  async function save() {
    if (!title.trim() || busy || !was) return;
    setBusy(true);
    setError("");
    try {
      let renamed = false;
      const y = await saveDetails(
        cur,
        was,
        { title, description, keep: keep.map((k) => k.id), add, link: links },
        whole,
        (moved) => {
          renamed = true;
          setCur(moved);
          onSaved(moved);
        },
      );
      if (!renamed) onSaved(y);
      onClose();
    } catch (e) {
      if (e instanceof ApiError && e.code === "SERVE_TAKEN") setTaken(true);
      else {
        const broken =
          e instanceof ApiError &&
          e.code === "SERVE_UNREADABLE" &&
          add.find((f) => e.message.startsWith(f.name));
        setError(
          broken
            ? t("contextUnreadable").replace("{name}", broken.name)
            : isBusy(e)
              ? t("workBusy")
              : message(e),
        );
      }
      setBusy(false);
    }
  }
  // take adds what was given to the context: the files it reads, within
  // its 20 and the bytes of one save; what it leaves is said
  async function take(got: Pending[]) {
    if (!got.length) return;
    setError("");
    setReading(true);
    try {
      const room = maxContext - keep.length - add.length - links.length;
      const bytesRoom = Math.max(
        0,
        maxContextBatch - add.reduce((n, f) => n + f.size, 0),
      );
      const { files, refused, over, batchOver } = await contextFiles(
        got,
        Math.max(0, room),
        undefined,
        bytesRoom,
      );
      if (!live.current) return;
      const said = [refusedText(refused, t)];
      let next = addedTo(add, files, keep, links.length);
      if (
        over > 0 ||
        (next.length < add.length + files.length &&
          next.length + keep.length + links.length === maxContext)
      )
        said.push(t("contextTooMany"));
      if (batchOver || batchTooLarge(next)) {
        const kept: File[] = [];
        let total = 0;
        for (const f of next)
          if (total + f.size <= maxContextBatch) {
            kept.push(f);
            total += f.size;
          }
        said.push(t("contextBatchTooLarge"));
        next = kept;
      }
      setAdd(next);
      setError(said.filter(Boolean).join(" · "));
    } catch (e) {
      if (live.current) setError(message(e));
    } finally {
      if (live.current) setReading(false);
    }
  }
  function link(l: Link) {
    const next = toggled(keep, links, l, add.length);
    setError(next ? "" : t("contextTooMany"));
    if (!next) return;
    setKeep(next.kept);
    setLinks(next.links);
  }
  const chip = (
    key: string,
    label: string,
    icon: ReactNode,
    drop: () => void,
  ) => (
    <span className="chip" key={key}>
      {icon}
      <span className="chip-name">{label}</span>
      <button
        type="button"
        disabled={busy || reading}
        aria-label={`${t("remove")} ${label}`}
        onClick={drop}
      >
        <XIcon size={14} />
      </button>
    </span>
  );
  return createPortal(
    <dialog
      ref={dialog}
      className="search-dialog new-project media-edit artifact-details"
      aria-label={t("editDetails")}
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) onClose();
      }}
      onClick={(e) => {
        if (e.target === dialog.current && !busy) onClose();
      }}
    >
      <form
        className="search-box"
        onSubmit={(e) => {
          e.preventDefault();
          void save();
        }}
      >
        <DialogHead
          title={t("editDetails")}
          disabled={busy}
          onClose={onClose}
        />
        <label className="project-brief">
          {t("title")}
          <span className={"name-field" + (taken ? " taken" : "")}>
            <input
              ref={name}
              className="filled-input"
              required
              maxLength={200}
              value={title}
              disabled={busy}
              aria-invalid={taken || undefined}
              aria-describedby={taken ? "details-taken" : undefined}
              onChange={(e) => {
                setTitle(e.target.value);
                setTaken(false);
              }}
            />
            {taken && <CircleXIcon size={16} />}
          </span>
          {taken && (
            <span id="details-taken" className="field-note" role="alert">
              {t("nameTakenHere")}
            </span>
          )}
        </label>
        {fields.description && (
          <label className="project-brief">
            {t("descriptionOptional")}
            <textarea
              className="filled-input"
              maxLength={4000}
              value={description}
              placeholder={t("descriptionExample")}
              disabled={busy || loading}
              onChange={(e) => setDescription(e.target.value)}
            />
          </label>
        )}
        {fields.context && (
          <ContextBox
            label={t("contextOptional")}
            disabled={busy || loading || reading}
            onError={setError}
            onFiles={(got) => void take(got)}
            self={workKey(cur)}
            linked={linkedKeys(keep, links)}
            onLink={link}
            chips={[
              ...keep.map((k) =>
                keyOf(k) ? (
                  <LinkChip
                    key={"k" + k.id}
                    link={k}
                    disabled={busy || reading}
                    onDrop={() => setKeep(keep.filter((x) => x.id !== k.id))}
                  />
                ) : (
                  chip(
                    "k" + k.id,
                    k.name,
                    <CategoryIcon
                      category={pendingCategory({
                        kind: "local",
                        path: k.name,
                        name: k.name,
                        folder: false,
                      })}
                    />,
                    () => setKeep((ks) => ks.filter((x) => x.id !== k.id)),
                  )
                ),
              ),
              ...links.map((l) => (
                <LinkChip
                  key={"l" + l.key}
                  link={l}
                  disabled={busy || reading}
                  onDrop={() => link(l)}
                />
              )),
              ...add.map((f, i) =>
                chip(
                  "a" + i + f.name,
                  f.name,
                  <CategoryIcon
                    category={pendingCategory({ kind: "file", file: f })}
                  />,
                  () => setAdd((fs) => fs.filter((_, j) => j !== i)),
                ),
              ),
            ]}
          />
        )}
        {error && (
          <p className="danger" role="alert">
            {error}
            {loadErr && (
              <>
                {" "}
                <button
                  type="button"
                  className="quiet"
                  onClick={() => {
                    setLoadErr(false);
                    setError("");
                    setLoadTry((n) => n + 1);
                  }}
                >
                  {t("tryAgain")}
                </button>
              </>
            )}
          </p>
        )}
        <div className="actions dialog-actions">
          <button type="button" disabled={busy} onClick={onClose}>
            {t("cancel")}
          </button>
          <button
            type="submit"
            className="primary"
            disabled={busy || loading || reading || !title.trim()}
          >
            {t("save")}
          </button>
        </div>
      </form>
    </dialog>,
    document.body,
  );
}
