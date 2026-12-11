import { useEffect, useRef, useState, type ReactNode } from "react";
import { api, enc, message, response } from "./api";
import { useI18n, type Key } from "./i18n";
import { FilledField } from "./ui";
import {
  FileIcon,
  FolderIcon,
  FolderOpenIcon,
  GitBranchIcon,
  LinkIcon,
  ProjectIcon,
  RotateCcwIcon,
  XIcon,
} from "./icons";
import { projectColors } from "./projectIcons";
import { IconSearch } from "./IconSearch";
import {
  PlusMenu,
  CategoryIcon,
  dropped,
  fromPaths,
  fromPicker,
  pendingCategory,
  useNativeDrop,
  pendingName,
  type Pending,
} from "./Attach";
import type { Project } from "./types";

// Chosen is the folder picked for the project: its path, whether it is a
// git repository already, and the files in it a wiki starts from (its
// CLAUDE.md, AGENTS.md, DESIGN.md, MOTION.md, README.md: 10/12).
type Chosen = { dir: string; git: boolean; found?: string[] };

// folderName is the last name of a path.
export const folderName = (dir: string) =>
  dir
    .replace(/[\\/]+$/, "")
    .split(/[\\/]/)
    .pop() ?? "";

// nameFor is the project's name once dir is its folder: the name written
// by hand stays; none, or the one the last folder gave (auto), becomes
// the folder's (10/12).
export function nameFor(name: string, auto: string, dir: string): string {
  const own = folderName(dir);
  return (name.trim() && name !== auto) || !own ? name : own;
}

// NewProjectDialog makes a project (08/12), in a box like the search's:
// its icon and name, its folder (none chosen: Projects/<name> in the
// chats' folder, a git repository), an optional brief, and its context:
// files and folders dropped or uploaded (copied into its folder) and
// folders linked (read where they are). With a project (its ⋯ Edit,
// 09/12) the same box, filled, changes it: its folder stays where it is,
// what is added to its context is copied in, the button says Update.
export function NewProjectDialog({
  project,
  byKey,
  nativeUpload = false,
  onClose,
  onMade,
}: {
  project?: Project;
  // byKey: opened from the keyboard, the focus goes back where it was;
  // with a click, nothing is left marked (the + of the sidebar, 08/12)
  byKey: boolean;
  nativeUpload?: boolean;
  onClose: () => void;
  onMade: (p: Project) => void;
}) {
  const { t } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const nameField = useRef<HTMLInputElement>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);
  const [name, setName] = useState(project?.name ?? "");
  const [icon, setIcon] = useState(project?.icon || "lightbulb");
  const [color, setColor] = useState(project?.color || "default");
  const pickerBox = useRef<HTMLDivElement>(null);
  const [picking, setPicking] = useState(false);
  const [brief, setBrief] = useState(project?.brief ?? "");
  const [folder, setFolder] = useState<Chosen>();
  // path: the folder's field, open (written by hand or chosen), else null
  const [path, setPath] = useState<string | null>(null);
  const pathField = useRef<HTMLInputElement>(null);
  const [git, setGit] = useState(false);
  const [files, setFiles] = useState<Pending[]>([]);
  const [links, setLinks] = useState<string[]>(project?.links ?? []);
  // sources: the folder's files the wiki starts from, found in it
  const [sources, setSources] = useState<string[]>(project?.sources ?? []);
  // autoName: the name the folder gave, replaced by the next folder's;
  // one written by hand stays (10/12)
  const autoName = useRef("");
  // chosen: a folder taken for the project, its name and its seed files
  // now: the name and the sources as they are, for a create that has
  // just checked the folder (its state is the render's before, audit 10/12)
  const now = useRef({ name, sources });
  now.current = { name, sources };
  const chosen = (got: Chosen) => {
    const next = nameFor(now.current.name, autoName.current, got.dir);
    if (next !== now.current.name) autoName.current = next;
    now.current = { name: next, sources: got.found ?? [] };
    setFolder(got);
    setPath(got.dir);
    setSources(now.current.sources);
    setName(next);
  };
  const [over, setOver] = useState(false);
  const [busy, setBusy] = useState("");
  const busyRef = useRef("");
  busyRef.current = busy;
  const [error, setError] = useState("");
  const context = useRef<HTMLElement>(null);
  // the window's drop (desktop, Linux): the paths of what was dropped
  useNativeDrop(
    context,
    (paths) => {
      if (busyRef.current) return;
      void fromPaths(paths).then(
        (got) => setFiles((fs) => [...fs, ...got]),
        (e) => setError(message(e)),
      );
    },
    setOver,
  );
  // canPick: the system has a folder dialog
  const [canPick, setCanPick] = useState(false);
  // made: the project once made, and the files copied into it: a copy
  // that fails is tried again from there, never a second project
  const made = useRef<Project | undefined>(undefined);
  const copied = useRef(new Set<File | Pending>());
  const locked = !!busy || !!made.current;
  // wasCopied: p is in the project's folder already, whole or in part
  const wasCopied = (p: Pending) =>
    p.kind === "file"
      ? copied.current.has(p.file)
      : p.kind === "folder"
        ? p.files.some((f) => copied.current.has(f.file))
        : copied.current.has(p);
  useEffect(() => {
    const d = dialog.current;
    d?.showModal();
    nameField.current?.focus();
    api<{ pick?: boolean }>("/v1/settings/workdir")
      .then((w) => {
        setCanPick(!!w.pick);
      })
      .catch(() => {}); // no hint of the place: the project is made all the same
    return () => {
      d?.close(); // the browser gives the focus back to the opener...
      if (!byKey) (document.activeElement as HTMLElement | null)?.blur();
    };
  }, []);
  // the icon picker closes at a click outside it
  useEffect(() => {
    if (!picking) return;
    const away = (e: PointerEvent) => {
      if (!pickerBox.current?.contains(e.target as Node)) setPicking(false);
    };
    document.addEventListener("pointerdown", away);
    return () => document.removeEventListener("pointerdown", away);
  }, [picking]);
  async function pick(kind: "folder" | "link" | "upload") {
    setError("");
    try {
      // the dialog opens on the folder chosen (or written) already
      const start = kind === "folder" ? (path ?? "").trim() : "";
      const got = await api<Chosen>("/v1/projects/pick", "POST", {
        for: kind,
        ...(start ? { start } : {}),
      });
      if (!got.dir) return; // the dialog closed
      if (kind === "upload") {
        const more = await fromPaths([got.dir]);
        setFiles((fs) => [...fs, ...more]);
      } else if (kind === "folder") {
        chosen(got);
        setGit(false);
      } else if (!links.includes(got.dir)) setLinks([...links, got.dir]);
    } catch (e) {
      setError(message(e));
    }
  }
  // checkPath asks the server what the path written is: a folder the
  // project can have (there or to make), a repository or not
  async function checkPath(text: string) {
    const dir = text.trim();
    if (!dir) {
      setFolder(undefined);
      setSources([]);
      return undefined;
    }
    if (dir === folder?.dir) return folder;
    try {
      const got = await api<Chosen>("/v1/projects/folder", "POST", { dir });
      chosen(got);
      setError("");
      return got;
    } catch (e) {
      setFolder(undefined);
      setSources([]);
      setError(message(e));
      return null; // refused: no project made with it
    }
  }
  // the files to copy into the folder, each with its path there
  function toCopy() {
    return files.flatMap((p) =>
      p.kind === "file"
        ? [{ file: p.file, path: safeName(p.file.name) }]
        : p.kind === "folder"
          ? p.files.map((f) => ({
              file: f.file,
              path: [p.name, ...f.path.split("/")].map(safeName).join("/"),
            }))
          : [],
    );
  }
  // close: once the project is made (a copy failed after), it is opened,
  // never left unseen to be made again
  const close = () => (made.current ? onMade(made.current) : onClose());
  async function create() {
    if (busy) return;
    setPicking(false);
    setError("");
    const creating = t(project ? "updating" : "creating");
    busyRef.current = creating;
    setBusy(creating);
    try {
      const place = path === null ? undefined : await checkPath(path);
      if (place === null || !now.current.name.trim()) {
        busyRef.current = "";
        setBusy("");
        return;
      }
      made.current ??= project
        ? await api<Project>(`/v1/projects/${enc(project.id)}`, "PATCH", {
            name: name.trim(),
            icon,
            color: color === "default" ? "" : color,
            brief,
            // only when changed: a linked folder on a disk taken away
            // would refuse any other change
            ...(sameList(links, project.links ?? []) ? {} : { links }),
            ...(sameList(sources, project.sources ?? []) ? {} : { sources }),
          })
        : await api<Project>("/v1/projects", "POST", {
            name: now.current.name.trim(),
            icon,
            ...(color !== "default" ? { color } : {}),
            brief,
            ...(place ? { folder: place.dir, git: !place.git && git } : {}),
            ...(place && now.current.sources.length
              ? { sources: now.current.sources }
              : {}),
            ...(links.length ? { links } : {}),
          });
      const p = made.current;
      const all = toCopy();
      for (const [i, f] of all.entries()) {
        if (copied.current.has(f.file)) continue;
        setBusy(
          t("copyingFiles")
            .replace("{n}", String(i + 1))
            .replace("{total}", String(all.length)),
        );
        await response(
          `/v1/projects/${enc(p.id)}/files/${f.path
            .split("/")
            .map(enc)
            .join("/")}`,
          { method: "PUT", body: f.file },
        );
        copied.current.add(f.file);
      }
      // those of this computer, copied by the server from where they are
      for (const l of files) {
        if (l.kind !== "local" || copied.current.has(l)) continue;
        setBusy(t("copyingFolder").replace("{name}", l.name));
        await api(`/v1/projects/${enc(p.id)}/import`, "POST", {
          from: l.path,
        });
        copied.current.add(l);
      }
      // the wiki is written from the context, now in the folder
      if (!project) {
        await api(`/v1/projects/${enc(p.id)}/wiki`, "POST").catch(() => {});
      }
      onMade(p);
    } catch (e) {
      setError(message(e));
      busyRef.current = "";
      setBusy("");
    }
  }
  return (
    <dialog
      ref={dialog}
      className="search-dialog new-project"
      aria-label={t(project ? "editProject" : "newProject")}
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) close();
      }}
      onClick={(e) => {
        if (e.target === dialog.current && !busy) close();
      }}
    >
      <form
        className="search-box"
        onSubmit={(e) => {
          e.preventDefault();
          void create();
        }}
      >
        <div className="search-field project-head">
          {/* the name, the one field required, in a grey field with the
              icon and the folder inside: it has the focus at the opening */}
          <div className="project-name-field">
            <div className="project-icon-picker" ref={pickerBox}>
              <button
                type="button"
                className="icon-button project-icon-button"
                aria-label={t("projectIcon")}
                title={t("projectIcon")}
                aria-haspopup="dialog"
                aria-expanded={picking}
                disabled={locked}
                onClick={() => setPicking((p) => !p)}
              >
                <ProjectIcon name={icon} color={color} size={20} />
              </button>
              {picking && (
                <div
                  className="picker-menu project-picker"
                  role="group"
                  aria-label={t("projectIcon")}
                  onKeyDown={(e) => {
                    if (e.key !== "Escape") return;
                    e.preventDefault(); // the picker's, not the dialog's
                    e.stopPropagation();
                    setPicking(false);
                    pickerBox.current?.querySelector("button")?.focus();
                  }}
                >
                  <IconSearch icon={icon} onPick={setIcon} />
                  <div
                    className="project-colors"
                    role="radiogroup"
                    aria-label={t("projectColor")}
                  >
                    {projectColors.map((c) => (
                      <button
                        type="button"
                        key={c}
                        role="radio"
                        aria-checked={color === c}
                        aria-label={t(("color_" + c) as Key)}
                        title={t(("color_" + c) as Key)}
                        className="project-swatch"
                        onClick={() => setColor(c)}
                      >
                        <span className={"swatch-dot pc-" + c} />
                      </button>
                    ))}
                  </div>
                  <button
                    type="button"
                    className="project-reset"
                    disabled={icon === "lightbulb" && color === "default"}
                    onClick={() => {
                      setIcon("lightbulb");
                      setColor("default");
                    }}
                  >
                    <RotateCcwIcon size={16} />
                    {t("resetIcon")}
                  </button>
                </div>
              )}
            </div>
            <input
              ref={nameField}
              required
              maxLength={120}
              value={name}
              placeholder={t("nameExample")}
              aria-label={t("projectName")}
              disabled={locked}
              onChange={(e) => setName(e.target.value)}
            />
            <button
              type="button"
              className="icon-button project-folder-button"
              aria-label={t("projectFolder")}
              title={
                project?.folder ??
                (folder ? folder.dir : t("projectFolderHint"))
              }
              // a project's folder stays where it is: its sessions and its
              // history are there
              disabled={locked || !!project}
              onClick={() => {
                if (canPick) void pick("folder");
                else {
                  setPath((p) => p ?? "");
                  requestAnimationFrame(() => pathField.current?.focus());
                }
              }}
            >
              {folder || project ? (
                <FolderOpenIcon size={16} />
              ) : (
                <FolderIcon size={16} />
              )}
            </button>
          </div>
          <button
            type="button"
            className="quiet search-close"
            aria-label={t("close")}
            title={t("close")}
            disabled={!!busy}
            onClick={close}
          >
            <XIcon size={18} />
          </button>
        </div>
        {path !== null && (
          <FilledField
            inputRef={pathField}
            value={path}
            label={t("projectFolderPath")}
            placeholder={t("projectFolderPath")}
            disabled={locked}
            onChange={setPath}
            onBlur={() => void checkPath(path)}
            onClear={() => {
              setPath(null);
              setFolder(undefined);
              setSources([]);
              setError("");
            }}
            tools={
              folder && (
                // git: on, off; a repository already, on and locked
                <button
                  type="button"
                  className={
                    "icon-button git-toggle" + (folder.git || git ? " on" : "")
                  }
                  aria-pressed={folder.git || git}
                  aria-label={t("gitConnect")}
                  title={t(folder.git || git ? "gitConnected" : "gitConnect")}
                  disabled={folder.git || locked}
                  onClick={() => setGit((g) => !g)}
                >
                  <GitBranchIcon size={15} />
                </button>
              )
            }
          />
        )}
        <label className="project-brief">
          {t("briefLabel")}
          <textarea
            className="filled-input"
            value={brief}
            placeholder={t("briefExample")}
            disabled={locked}
            onChange={(e) => setBrief(e.target.value)}
          />
        </label>
        <section
          ref={context}
          className={"project-context" + (over && !busy ? " over" : "")}
          aria-label={t("projectContext")}
          onDragOver={(e) => {
            e.preventDefault();
            if (!busy) setOver(true);
          }}
          onDragLeave={(e) => {
            if (!e.currentTarget.contains(e.relatedTarget as Node)) {
              setOver(false);
            }
          }}
          onDrop={(e) => {
            e.preventDefault();
            setOver(false);
            if (busy) return;
            void dropped(e.dataTransfer).then((got) =>
              setFiles((fs) => [
                ...fs,
                ...got.filter((p) => p.kind !== "link"),
              ]),
            );
          }}
        >
          <div className="project-context-head">
            <span>{t("projectContext")}</span>
            <PlusMenu
              label="addToContext"
              disabled={!!busy}
              adds={[
                [
                  "uploadFiles",
                  <FileIcon size={16} />,
                  () => fileInput.current?.click(),
                ],
                [
                  "uploadFolder",
                  <FolderIcon size={16} />,
                  // the system's dialog where there is one: the desktop
                  // window on Linux gives the page no folder (08/12)
                  () =>
                    canPick && nativeUpload
                      ? void pick("upload")
                      : folderInput.current?.click(),
                ],
                ...(canPick && !made.current
                  ? [
                      [
                        "linkFolder",
                        <LinkIcon size={16} />,
                        () => void pick("link"),
                      ] satisfies [Key, ReactNode, () => void],
                    ]
                  : []),
              ]}
            />
          </div>
          <div className="project-drop">
            {files.length + links.length + sources.length === 0 ? (
              <p className="muted">{t("contextDrop")}</p>
            ) : (
              <div className="attachments">
                {/* the folder's own files: read there, not copied */}
                {sources.map((s) => (
                  <span className="chip" key={"s" + s} title={t("inTheFolder")}>
                    <FolderOpenIcon size={14} />
                    <span className="chip-name">{s}</span>
                    <button
                      type="button"
                      disabled={locked}
                      aria-label={`${t("remove")} ${s}`}
                      onClick={() =>
                        setSources((ss) => ss.filter((x) => x !== s))
                      }
                    >
                      <XIcon size={14} />
                    </button>
                  </span>
                ))}
                {files.map((f, i) => (
                  <span className="chip" key={"f" + i}>
                    <CategoryIcon category={pendingCategory(f)} />
                    <span className="chip-name">{pendingName(f)}</span>
                    <button
                      type="button"
                      // one already in the project's folder (a copy after
                      // it failed) stays: taken off here, it would stay there
                      disabled={!!busy || wasCopied(f)}
                      aria-label={`${t("remove")} ${pendingName(f)}`}
                      onClick={() =>
                        setFiles((fs) => fs.filter((_, j) => i !== j))
                      }
                    >
                      <XIcon size={14} />
                    </button>
                  </span>
                ))}
                {links.map((l) => (
                  <span className="chip" key={"l" + l} title={l}>
                    <LinkIcon size={14} />
                    <span className="chip-name">{l.split(/[\\/]/).pop()}</span>
                    <button
                      type="button"
                      disabled={locked}
                      aria-label={`${t("remove")} ${l}`}
                      onClick={() =>
                        setLinks((ls) => ls.filter((x) => x !== l))
                      }
                    >
                      <XIcon size={14} />
                    </button>
                  </span>
                ))}
              </div>
            )}
          </div>
          <input
            ref={fileInput}
            type="file"
            multiple
            hidden
            onChange={(e) => {
              const got = Array.from(e.target.files ?? []).map((file) => ({
                kind: "file" as const,
                file,
              }));
              setFiles((fs) => [...fs, ...got]);
              e.target.value = "";
            }}
          />
          <input
            ref={folderInput}
            type="file"
            hidden
            {...{ webkitdirectory: "" }}
            onChange={(e) => {
              const got = fromPicker(Array.from(e.target.files ?? []));
              setFiles((fs) => [...fs, ...got]);
              e.target.value = "";
            }}
          />
        </section>
        {error && (
          <p className="danger" role="alert">
            {error}
          </p>
        )}
        <div className="actions">
          <button type="button" disabled={!!busy} onClick={close}>
            {t("cancel")}
          </button>
          <button className="primary" disabled={!!busy || !name.trim()}>
            {busy || t(project ? "update" : "create")}
          </button>
        </div>
      </form>
    </dialog>
  );
}

// sameList: a and b hold the same strings in the same order.
function sameList(a: string[], b: string[]) {
  return a.length === b.length && a.every((x, i) => x === b[i]);
}

// safeName is a file's or folder's name as the project's folder takes it
// on every system: what Windows refuses becomes _, no dot or space at its
// end, no device name (CON, NUL…).
export function safeName(name: string) {
  // eslint-disable-next-line no-control-regex
  let out = name
    .replace(/[<>:"\\|?*\u0000-\u001f]/g, "_")
    .replace(/[. ]+$/, "");
  if (!out) out = "_";
  if (/^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)/i.test(out)) out = "_" + out;
  return out;
}
