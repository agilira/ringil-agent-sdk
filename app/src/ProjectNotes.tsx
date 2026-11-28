import { useRef, useState } from "react";
import { api, enc, message } from "./api";
import type { Project } from "./types";
import { useI18n } from "./i18n";
import { newItem, type PathSetter } from "./state";
import { Markdown, useOpened } from "./ui";
// ProjectNotes are a project's notes: the list, and the note the address
// opens ([id, notes, ...path], ~new for a new one) to read, edit and save.
export function ProjectNotes({
  project,
  notes,
  setNotes,
  id,
  base,
  path,
  onPath,
  reload,
  setError,
  remove,
}: {
  project?: Project;
  notes: string[];
  setNotes: (update: (notes: string[]) => string[]) => void;
  id: string;
  base: string;
  path: string[];
  onPath: PathSetter;
  reload: () => void;
  setError: (why: string) => void;
  remove: (path: string, done: () => void, fail: (why: string) => void) => void;
}) {
  const { t } = useI18n();
  const [note, setNote] = useState("");
  const [noteText, setNoteText] = useState("");
  const [preview, setPreview] = useState(false);
  const [saved, setSaved] = useState(false);
  // The note open is the address's: [id, notes, ...path]; ~new for a new
  // one.
  const noteKey = path.slice(2).join("/");
  const justSaved = useRef("");
  useOpened(
    noteKey,
    notes,
    !!project,
    (n) => n,
    (n) => {
      // a note just saved under a new name is already in the editor
      if (n && n === justSaved.current) justSaved.current = "";
      else if (n) void openNote(n);
      else {
        noteAsked.current = ""; // a note still loading is dropped
        setNote("untitled.md");
        setNoteText("");
        setSaved(false);
      }
    },
    () => {
      noteAsked.current = "";
      setNote("");
    },
    () => onPath([id, "notes"], { replace: true }), // a note removed
  );
  const openNotePath = (n: string) => onPath([id, "notes", ...n.split("/")]);
  // noteURL is a note's address in the API, each part of its path encoded.
  const noteURL = (n: string) =>
    `${base}/notes/${n.split("/").map(enc).join("/")}`;
  // noteAsked is the note last opened: a slower answer for one opened
  // before it is dropped, so that a note never shows (and saves) another's
  // text.
  const noteAsked = useRef("");
  async function openNote(path: string) {
    noteAsked.current = path;
    setNote(path);
    setSaved(false);
    try {
      const data = await api<{ text: string }>(noteURL(path));
      if (noteAsked.current === path) setNoteText(data.text);
    } catch (e) {
      if (noteAsked.current === path) setError(message(e));
    }
  }
  return (
    <div className="surface stack">
      <div className="actions">
        {notes.map((p) => (
          <button key={p} onClick={() => openNotePath(p)}>
            {p}
          </button>
        ))}
        <button onClick={() => openNotePath(newItem)}>{t("newNote")}</button>
      </div>
      {note && (
        <>
          <label>
            {t("path")}
            <input value={note} onChange={(e) => setNote(e.target.value)} />
          </label>
          <label>
            <input
              type="checkbox"
              checked={preview}
              onChange={(e) => setPreview(e.target.checked)}
            />
            {t("preview")}
          </label>
          {preview ? (
            <Markdown text={noteText} />
          ) : (
            <label>
              {t("content")}
              <textarea
                rows={15}
                value={noteText}
                onChange={(e) => {
                  setNoteText(e.target.value);
                  setSaved(false);
                }}
              />
            </label>
          )}
          <div className="actions">
            <button
              disabled={project?.archived}
              onClick={() =>
                api(noteURL(note), "PUT", { text: noteText })
                  .then(() => {
                    setSaved(true);
                    // the address takes a new name: the note is already
                    // in the editor, not to be read again (only then)
                    if (note !== noteKey) justSaved.current = note;
                    // saved under its name, which the address takes
                    // (the list has it before the address does)
                    setNotes((n) => (n.includes(note) ? n : [...n, note]));
                    if (note !== noteKey)
                      onPath([id, "notes", ...note.split("/")], {
                        replace: true,
                      });
                    reload();
                  })
                  .catch((e) => setError(message(e)))
              }
            >
              {t("save")}
            </button>
            <button
              disabled={project?.archived}
              onClick={() =>
                remove(
                  noteURL(note),
                  () => {
                    onPath([id, "notes"]);
                    reload();
                  },
                  setError,
                )
              }
            >
              {t("delete")}
            </button>
          </div>
          <p role="status">{saved ? t("saved") : ""}</p>
        </>
      )}
    </div>
  );
}
