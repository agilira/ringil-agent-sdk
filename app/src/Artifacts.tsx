import {
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";
import { deleteFile, renameArtifact } from "./renamed";
import { tabNames } from "./canvastabs";
import { useTabDrag } from "./tabdrag";
import { api, ApiError, artifactContent, enc, message, response } from "./api";
import { ListTools, openedOrders, useKept } from "./ListTools";
import { dateOf, seen, seenSaid } from "./opened";
import { Glimpse } from "./Glimpse";
import {
  XIcon,
  LayersIcon,
  ExitCanvasIcon,
  EyeIcon,
  CodeIcon,
  FolderOpenIcon,
  LayoutGridIcon,
  LayoutListIcon,
  MessageIcon,
  AtSignIcon,
  FolderIcon,
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  MessagePlusIcon,
  CopyIcon,
  CheckIcon,
  TrashIcon,
  PenLineIcon,
  ImagePlusIcon,
  MoreIcon,
} from "./icons";
import { CardMenu, TitleField, type CardMenuItem } from "./ConversationMenu";
import { Media } from "./Media";
import { MediaMenu, fileItems } from "./MediaMenu";
import {
  artifactActions,
  focusBack,
  type ArtifactAction,
} from "./artifactActions";
import { MediaViewer } from "./MediaViewer";
import { VideoPlayer } from "./VideoPlayer";
import { AudioRow } from "./AudioCover";
import { Dated } from "./Turns";
import { AskBar, AskRingilButton } from "./AskRingil";
import {
  fileName,
  linked,
  byFile,
  named,
  sameWork,
  workName,
  Tab,
  TabStrip,
  tabsOf,
} from "./ArtifactTabs";
import {
  KindTile,
  artifactTypes,
  categoryOf,
  kindLine,
  type ArtifactType,
} from "./category";
import { useI18n, type Key } from "./i18n";
import type { Artifact, Artifacts, Project } from "./types";
import {
  IconPill,
  Markdown,
  Mermaid,
  ErrorBox,
  useConfirm,
  Pages,
  pageCount,
  perPage,
} from "./ui";
import { cite, citeLabel } from "./cites";
import type { PathSetter } from "./state";
import { useErrorNote } from "./notify";
import { DocEditor } from "./DocEditor";
import { DocFooter, DocToolbar } from "./DocToolbar";
import { DocBind, docBinding } from "./docbind";
import { DocStyle, docStyleStore, turnEnded } from "./docstylestore";

// An artifact is a file an agent made for the user, where the user
// wanted it; the app shows it and, on one's own computer, opens it with
// the computer's program or shows its folder; in a container (open
// false) it downloads it.

const content = (a: Artifact) => artifactContent(a.id);
// media is a picture's, a video's, a sound's address at its version: the
// browser keeps it while the file stays the same (11/12: read again at
// each view); an edit is another address.
const media = (a: Artifact) =>
  artifactContent(a.id) + (a.version ? `?v=${enc(a.version)}` : "");

// maxPreview bounds a text shown in the app, in bytes.
const maxPreview = 2 << 20;

// previewed are the kinds shown as themselves, with their code beside.
const previewed = new Set(["markdown", "html", "svg", "mermaid", "email"]);

// ArtifactCard is an artifact in the chat, where the agent made it: it
// opens the panel beside the chat. An image shows itself (MadeImages).
// Each file its own card, by its own name, a work's too: no heading over
// them (19/12, Antonio: the chat jumped as a Canvas's tab made one).
export function ArtifactCard({
  a,
  gone = false,
  name = a.title,
  busy = false,
  open = false,
  onOpen,
  onChanged,
  onReference,
}: {
  a: Artifact;
  // gone: its file deleted since: in its place still, saying so, nothing
  // to open (19/12, Antonio: the chat never jumps; it is its story). The
  // same button, never another element (audit 19/12: one taken away and
  // another put in its place, the chat moved by its height in between)
  gone?: boolean;
  // name: what it says (its title; two of one title in a turn, each with
  // its folder: canvastabs' tabNames)
  name?: string;
  // busy: the run making it goes on (14/12): it may change still
  busy?: boolean;
  // open: this computer opens its file (else it is downloaded)
  open?: boolean;
  onOpen: () => void;
  // onChanged: renamed, as the server keeps it
  onChanged: (a: Artifact) => void;
  // onReference: attached to the message being written
  onReference: (a: Artifact) => void;
}) {
  const { t } = useI18n();
  const [, setError] = useErrorNote();
  const [renaming, setRenaming] = useState(false);
  const card = useRef<HTMLDivElement>(null);
  return (
    <div ref={card} className="artifact-card-row">
      {renaming ? (
        // the title made a field where it shows, as the artifacts' page
        <div className="artifact-card renaming">
          <KindTile category={categoryOf(a)} />
          <ArtifactRename
            a={a}
            // a document of a work: its own file's name, its file alone;
            // a page's file: its work (byFile)
            value={byFile(a) ? a.title : named(a)}
            file={byFile(a) && (a.work?.files ?? 1) > 1}
            onChanged={onChanged}
            onDone={() => {
              setRenaming(false);
              // back to the card, unless saved by going elsewhere (the
              // composer keeps its cursor: audit 12/12)
              requestAnimationFrame(() => {
                if (
                  !focusBack(
                    document.activeElement,
                    card.current,
                    document.body,
                  )
                )
                  return;
                card.current
                  ?.querySelector<HTMLElement>(".artifact-card")
                  ?.focus();
              });
            }}
            onError={setError}
          />
        </div>
      ) : (
        <button
          className={gone ? "artifact-card gone" : "artifact-card"}
          onClick={gone ? undefined : onOpen}
          disabled={gone}
        >
          <KindTile category={categoryOf(a)} />
          <span className="artifact-card-text">
            <span className="artifact-card-title">{name}</span>
            <span className="artifact-card-kind">
              {gone
                ? t("artifactDeleted")
                : busy
                  ? t("artifactBusy")
                  : kindLine(a, t)}
            </span>
          </span>
        </button>
      )}
      {!renaming && !gone && (
        <CardMenu
          label={t("menu")}
          className="artifact-card-menu"
          tip={false}
          // the panel's own, as its ⋯ (13/12): the card opens the panel,
          // the menu its file (a file gone, no reference: audit 12/12)
          items={artifactActions({
            rename: true,
            reference: true,
            open,
            missing: a.state === "missing",
          }).flatMap((x) => {
            const item = {
              rename: {
                icon: <PenLineIcon size={16} />,
                label: t("rename"),
                onClick: () => setRenaming(true),
              },
              reference: {
                // in the chat it is named in: a mention (14/12, Antonio);
                // a reference starts another chat (the gallery's)
                icon: <AtSignIcon size={16} />,
                label: t("mention"),
                onClick: () => onReference(a),
              },
              ...fileItems(
                `/v1/artifacts/${enc(a.id)}`,
                content(a),
                t,
                setError,
              ),
            }[x as "rename" | "reference" | "open" | "folder" | "download"];
            return item ? [item] : [];
          })}
        />
      )}
    </div>
  );
}

// ArtifactRename is an artifact's title as a field: saved, its work's
// (its folder renamed with it) or, of no work, its file's (renamed: a
// title is its file's name, Antonio 18/12), in every chat.
function ArtifactRename({
  a,
  className,
  onChanged,
  onDone,
  onError,
  value,
  file,
}: {
  a: Artifact;
  className?: string;
  onChanged: (a: Artifact) => void;
  onDone: () => void;
  onError: (why: string) => void;
  // value: the name it starts from, its named() else (a Canvas's tab)
  value?: string;
  // file: its file alone renamed, never its work (a Canvas's tab of many)
  file?: boolean;
}) {
  return (
    <TitleField
      value={value ?? named(a)}
      className={className}
      max={200}
      onSave={(title) => renameArtifact(a, title, file).then(onChanged)}
      onDone={onDone}
      onError={onError}
    />
  );
}

// MadeImages are the images a turn made, in the chat as ChatGPT and
// Claude show one (02/12: a card with its name hid it): across the
// column, side by side to choose (layout). Each has its tools on hover; a
// click shows it on the whole screen. The images still being made hold
// their place in the same grid, in their shape (aspect, as the agent
// asked them: "16:9"), so nothing moves when they arrive (10/12: two
// coming stood one above the other, then snapped side by side).
export function MadeImages({
  images,
  coming = [],
  open,
  onView,
  onReference,
  onSaved,
  onChanged,
}: {
  images: Artifact[];
  coming?: { id: string; aspect?: string; count: number }[];
  open: boolean;
  onView: (id: string) => void;
  onReference: (a: Artifact) => void;
  onSaved: (a: Artifact, item: string, saved: boolean) => void;
  onChanged: (a: Artifact) => void;
}) {
  const { t } = useI18n();
  const places = coming.flatMap((c) => {
    const [w, h] = (c.aspect ?? "").split(":").map(Number);
    const r = w > 0 && h > 0 ? w / h : 1;
    const n = Math.min(Math.max(c.count, 1), 4);
    return Array.from({ length: n }, (_, i) => ({
      key: `${c.id}-${i}`,
      r,
      first: i === 0,
    }));
  });
  const n = images.length + places.length;
  return (
    <div {...layout(n)}>
      {images.map((a) => (
        <div key={a.id} className="made-image">
          <button
            className="made-image-view"
            onClick={() => onView(a.id)}
            aria-label={a.title}
          >
            <Media
              kind="image"
              src={media(a)}
              alt={a.title}
              width={a.width}
              height={a.height}
              // never wider than it is: a small image is not blown up;
              // alone, its place sized before it loads (60vh tall at most)
              boxClassName={a.width && a.height ? "made-sized" : undefined}
              style={sizedPlace(a, images.length + places.length === 1)}
              onLoad={(e) => {
                const img = e.currentTarget;
                if (!a.width && img.naturalWidth > 0 && img.parentElement)
                  img.parentElement.style.maxWidth = `min(100%, ${img.naturalWidth}px)`;
              }}
            />
          </button>
          <span className="made-image-tools">
            <MediaMenu
              a={a}
              open={open}
              onReference={onReference}
              onSaved={onSaved}
              onChanged={onChanged}
            />
          </span>
        </div>
      ))}
      {places.map((p) => (
        <div
          key={p.key}
          className="made-image image-coming"
          // the live region is the places' alone (the first of each ask):
          // the images made beside are not read out again as others come
          {...(p.first && { role: "status", "aria-label": t("imageComing") })}
          style={{
            aspectRatio: String(p.r),
            // one alone is as an image made: at most 60% of the screen high
            ...(n === 1 && { width: `min(100%, calc(60vh * ${p.r}))` }),
          }}
        />
      ))}
    </div>
  );
}

// MadeMedia are the videos and the sounds a turn made, in the chat as its
// images (12/12: a card opened them in the artifacts' panel, which holds
// documents only): a video at the column's width in the app's own
// player, a sound low and wide (AudioRow); each played where it is, with
// its ⋯.
export function MadeMedia({
  items,
  open,
  onReference,
  onSaved,
  onChanged,
}: {
  items: Artifact[];
  open: boolean;
  onReference: (a: Artifact) => void;
  onSaved: (a: Artifact, item: string, saved: boolean) => void;
  onChanged: (a: Artifact) => void;
}) {
  const tools = (a: Artifact) => (
    <MediaMenu
      a={a}
      open={open}
      onReference={onReference}
      onSaved={onSaved}
      onChanged={onChanged}
    />
  );
  return (
    <div className="made-media">
      {items.map((a) =>
        a.kind === "video" ? (
          // its place sized here, in the video's shape (never wider than
          // it, at most 60vh tall): the player fills it, and its ⋯ sits on
          // its corner
          <div
            key={a.id}
            className="made-video"
            style={sizedPlace(a, true)}
            data-seen={`/v1/artifacts/${enc(a.id)}`}
          >
            <VideoPlayer
              src={media(a)}
              title={a.title}
              width={a.width}
              height={a.height}
              duration={a.duration}
            />
            <span className="made-image-tools">{tools(a)}</span>
          </div>
        ) : (
          <div
            key={a.id}
            className="made-audio"
            data-seen={`/v1/artifacts/${enc(a.id)}`}
          >
            <AudioRow
              id={a.id}
              title={a.title}
              src={media(a)}
              duration={a.duration}
            />
            <span className="made-image-tools">{tools(a)}</span>
          </div>
        ),
      )}
    </div>
  );
}

// played are the kinds the chat plays where they are (MadeMedia).
export const played = new Set(["video", "audio"]);

// inTurn: a kind the chat shows in the turn itself (an image, a video, a
// sound), never in the panel beside (12/12: a sound made opened it).
export const inTurn = (kind: string) => kind === "image" || played.has(kind);

// layout is a set of n images': one alone, or n columns (four in two
// rows of two, large enough to choose from).
// sizedPlace is the place of an image of known shape: never wider than
// the image; alone, its width also that of the image 60vh tall (its
// height then follows: the place is right before it loads).
export function sizedPlace(
  a: { width?: number; height?: number },
  alone: boolean,
): CSSProperties {
  if (!a.width) return {};
  if (!alone || !a.height) return { maxWidth: `min(100%, ${a.width}px)` };
  const w = `min(100%, ${a.width}px, calc(60vh * ${a.width / a.height}))`;
  return { width: w, maxWidth: "100%" };
}

function layout(n: number) {
  return {
    className: "made-images" + (n === 1 ? " made-one" : ""),
    style: { "--columns": n === 4 ? 2 : Math.min(n, 3) } as CSSProperties,
  };
}

// ImageViewer shows the chat's images on the whole screen (MediaViewer),
// from the one clicked, the versions made on the way among them; each
// with its ⋯.
export function ImageViewer({
  images,
  at,
  open,
  onAt,
  onClose,
  onReference,
  onSaved,
  onChanged,
}: {
  images: Artifact[];
  at: string;
  open: boolean;
  onAt: (id: string) => void;
  onClose: () => void;
  onReference: (a: Artifact) => void;
  onSaved: (a: Artifact, item: string, saved: boolean) => void;
  onChanged: (a: Artifact) => void;
}) {
  return (
    <MediaViewer
      items={images.map((a) => ({
        id: a.id,
        title: a.title,
        name: fileName(a.path),
        kind: a.kind,
        src: media(a),
        width: a.width,
        height: a.height,
      }))}
      at={at}
      onAt={onAt}
      onShown={(i) => seen(`/v1/artifacts/${enc(i)}`)}
      onClose={onClose}
      tools={(id) => {
        const a = images.find((x) => x.id === id);
        return (
          a && (
            <MediaMenu
              a={a}
              open={open}
              onReference={onReference}
              onSaved={onSaved}
              onChanged={onChanged}
            />
          )
        );
      }}
    />
  );
}

// artifactFile is an artifact read again as a file to send (a media, a
// document: "use as reference"), as it is on disk, of its own type.
export async function artifactFile(a: Artifact): Promise<File> {
  const r = await response(content(a) + "?download");
  const blob = await r.blob();
  return new File([blob], fileName(a.path), {
    type: a.media_type || blob.type,
  });
}

// ArtifactPanel is an artifact beside the chat, half of it (reference
// 08): its bar on top, the file under it edge to edge. Esc or × closes
// it.
export function ArtifactPanel({
  a,
  open,
  onClose,
  onForget,
  onChanged,
  onReference,
  onLink,
  onPrev,
  onNext,
  works = [],
  onWork,
  canvas = false,
  onCanvas,
  docs,
  onDoc,
  onCloseDoc,
  onDeleted,
  onRenameDoc,
  onReorder,
  naming,
  onNamed,
}: {
  a: Artifact;
  open: boolean;
  // onReorder: a Canvas's tabs dragged into another order, their IDs
  onReorder?: (ids: string[]) => void;
  // canvas: shown as a Canvas (16/12, Antonio): its own place, no arrows
  // to another work, and Esc is the page's (an editor's, soon), never a
  // way out of it
  canvas?: boolean;
  // onCanvas: its Edit, which opens it as a Canvas (a document)
  onCanvas?: () => void;
  // docs, onDoc: a Canvas's documents, one tab each, always (17/12,
  // Antonio: an editor's, as a browser's, its + beside them), one shown
  // on a tab's click; none, its own alone
  docs?: Artifact[];
  onDoc?: (id: string) => void;
  // onCloseDoc: a tab's X (T3, Antonio 19/12: closing, never deleting)
  onCloseDoc?: (id: string) => void;
  // onDeleted: a tab's file deleted from its ⋯, alone; onRenameDoc: a
  // tab not shown renamed from its ⋯ (it is shown, its name's field open)
  onDeleted?: (id: string) => void;
  onRenameDoc?: (id: string) => void;
  // naming, onNamed: the document to name as it opens (renamed from its
  // tab's ⋯, not shown), said once its field is open
  naming?: string;
  onNamed?: () => void;
  onLink?: (href: string) => void;
  // works, onWork: the chat's works, each at its main file, chosen in a
  // menu by its title when more than one (14/12, Antonio); the arrows go
  // through the files of the one open
  works?: Artifact[];
  onWork?: (w: Artifact) => void;
  // onPrev, onNext: the chat's work before, after it, between its title
  // and its ⋯; none, its arrow is there, off, as the sidebar's (13/12,
  // Antonio)
  onPrev?: () => void;
  onNext?: () => void;
  onClose: () => void;
  onForget: () => void;
  onChanged: (a: Artifact) => void;
  onReference: (a: Artifact) => void;
}) {
  const { t } = useI18n();
  // a Canvas's documents, its own alone else; each tab says its own
  // title when there are more, its work's when alone (audit 17/12: every
  // tab of a work said the work's title)
  const listed = docs?.length ? docs : [a];
  // dragged, the tabs in the order shown until the server's comes (T3)
  const drag = useTabDrag(
    listed.map((d) => d.id),
    listed.length > 1 ? onReorder : undefined,
  );
  const tabbed = drag.order.flatMap(
    (id) => listed.find((d) => d.id === id) ?? [],
  );
  // a document's bar and its page, bound (docbind.ts): one per document
  const doc = useMemo(() => docBinding(), [a.id]);
  // the document's style, for its bar and its page (Canvas only)
  const docStyle = useMemo(
    () => (canvas && a.kind === "markdown" ? docStyleStore(a.id) : null),
    [a.id, a.kind, canvas],
  );
  useEffect(() => {
    if (!docStyle) return;
    const again = () => void docStyle.reload();
    window.addEventListener(turnEnded, again);
    return () => window.removeEventListener(turnEnded, again);
  }, [docStyle]);
  // each tab its file's title, always (19/12: each file its own name, as
  // its card in the chat; audit: one left said its work's, "Libro"), two
  // of one told apart by their folders (T3)
  const names = tabNames(tabbed);
  const docName = (d: Artifact) => names.get(d.id) ?? d.title;
  // tabMenu is the ⋯ of a tab not shown: as the shown one's, in its
  // order (artifactActions), for its own file
  const [deleteDialog, removeFile] = useDeleteFile(open);
  const [, setError] = useErrorNote();
  const tabMenu = (d: Artifact) => {
    const path = `/v1/artifacts/${enc(d.id)}`;
    const items: Partial<Record<ArtifactAction, CardMenuItem>> = {
      rename: {
        icon: <PenLineIcon size={16} />,
        label: t("rename"),
        onClick: () => onRenameDoc?.(d.id),
      },
      reference: {
        icon: <AtSignIcon size={16} />,
        label: t("mention"),
        onClick: () => onReference(d),
      },
      ...fileItems(path, content(d), t, setError),
      delete: {
        icon: <TrashIcon size={16} />,
        label: t("delete"),
        danger: true,
        onClick: () =>
          void removeFile(d).then((gone) => gone && onDeleted?.(d.id)),
      },
    };
    return (
      <CardMenu
        label={t("menu")}
        className="page-menu artifact-bar-menu"
        tip={false}
        icon={<MoreIcon size={16} />}
        items={artifactActions({
          rename: !!onRenameDoc,
          reference: true,
          open,
          missing: d.state === "missing",
          remove: !!onDeleted,
        }).flatMap((x) => items[x] ?? [])}
      />
    );
  };
  // closeDoc: a tab's X; the focus to the tab shown, its X gone
  const closeDoc = (id: string) => {
    onCloseDoc?.(id);
    requestAnimationFrame(() =>
      panel.current
        ?.querySelector<HTMLElement>(".artifact-tab.active .artifact-tab-title")
        ?.focus(),
    );
  };
  // the panel takes the focus when an artifact opens in it (over the chat
  // on a narrow screen): once, not when the file changes under a run
  // (the person may be writing)
  const panel = useRef<HTMLElement>(null);
  // In a Canvas, its document's tab (audit 17/12: the focus fell to the
  // page as it opened, a keyboard's place lost); no ring to the mouse's
  // people (style.css, the rings are the keyboard's)
  useEffect(() => {
    panel.current
      ?.querySelector<HTMLElement>(
        canvas ? ".artifact-tab.active .artifact-tab-title" : ".bar-close",
      )
      ?.focus();
    // the focus as a page opens, not as it stops being new
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [a.id, canvas]);
  return (
    <aside
      ref={panel}
      className={"artifacts" + (canvas ? " canvas" : "")}
      aria-label={a.title}
      onKeyDown={(e) => {
        if (e.key === "Escape" && !canvas) onClose();
      }}
    >
      {deleteDialog}
      <DocBind.Provider value={doc}>
        <DocStyle.Provider value={docStyle}>
          <ArtifactView
            // a Canvas's page is written on: the same page as its file changes
            // (its own saves, the agent's), never made again under the cursor
            key={canvas ? a.id : a.id + a.updated}
            a={a}
            open={open}
            onForget={onForget}
            onChanged={onChanged}
            onReference={onReference}
            onLink={onLink}
            // a document's Canvas: its bar under the panel's (F3)
            under={canvas && a.kind === "markdown" ? <DocToolbar /> : undefined}
            // and its bar under the sheet (18/12)
            below={canvas && a.kind === "markdown" ? <DocFooter /> : undefined}
            canvas={canvas}
            docName={canvas && byFile(a) ? a.title : named(a)}
            // a document's tab renamed: its file alone, never its work (T3);
            // a page's file: its work (byFile)
            fileAlone={canvas && byFile(a)}
            onDeleted={canvas && onDeleted ? () => onDeleted(a.id) : undefined}
            naming={naming === a.id ? onNamed : undefined}
            docTabs={
              canvas
                ? (menu, field) =>
                    tabbed.map((d) => (
                      <Tab
                        key={d.id}
                        a={d}
                        name={docName(d)}
                        active={d.id === a.id}
                        // every tab its ⋯, always (Antonio 19/12: without
                        // it a tab looks empty); the shown one's the view's
                        menu={d.id === a.id ? menu : tabMenu(d)}
                        field={d.id === a.id ? field : undefined}
                        onOpen={() => onDoc?.(d.id)}
                        onClose={onCloseDoc && (() => closeDoc(d.id))}
                        closeLabel={t("docCloseTab")}
                        drag={drag.handlers(d.id)}
                      />
                    ))
                : undefined
            }
            switcher={
              works.length > 1 && onWork && !canvas ? (
                <CardMenu
                  label={t("chatWorks")}
                  // a select by the title: it says itself (17/12, Antonio)
                  tip={false}
                  className="work-switch"
                  icon={<ChevronDownIcon size={16} />}
                  items={works.map((w) => ({
                    icon: <KindTile category={categoryOf(w)} />,
                    label: named(w),
                    checked: w.id === a.id || sameWork(w, a),
                    onClick: () => onWork(w),
                  }))}
                />
              ) : undefined
            }
            lead={
              canvas ? undefined : (
                <span className="bar-steps">
                  <button
                    type="button"
                    className="frame-button"
                    aria-label={t("previousMedia")}
                    disabled={!onPrev}
                    onClick={onPrev}
                  >
                    <ChevronLeftIcon size={16} />
                  </button>
                  <button
                    type="button"
                    className="frame-button frame-forward"
                    aria-label={t("nextMedia")}
                    disabled={!onNext}
                    onClick={onNext}
                  >
                    <ChevronRightIcon size={16} />
                  </button>
                </span>
              )
            }
            extra={
              <>
                {onCanvas && !canvas && (
                  <BarButton label={t("edit")} onClick={onCanvas}>
                    <PenLineIcon size={16} />
                  </BarButton>
                )}
                {canvas ? (
                  // a Canvas left in words, its way out drawn (17/12,
                  // Antonio: an X under the window's read as closing the
                  // window; the words say the screen changes)
                  <button
                    type="button"
                    className="bar-button bar-close canvas-close"
                    onClick={onClose}
                  >
                    <ExitCanvasIcon size={16} />
                    <span>{t("docExitCanvas")}</span>
                  </button>
                ) : (
                  <BarButton
                    label={t("close")}
                    onClick={onClose}
                    className="bar-close"
                  >
                    <XIcon size={16} />
                  </BarButton>
                )}
              </>
            }
          />
        </DocStyle.Provider>
      </DocBind.Provider>
    </aside>
  );
}

// EmptyPanel is the panel beside a chat with no artifact yet: what it
// shows then is Antonio's to say (13/12); its bar closes it.
export function EmptyPanel({ onClose }: { onClose: () => void }) {
  const { t } = useI18n();
  // the focus in it, as the artifact's panel: Esc closes it (audit 14/12)
  const panel = useRef<HTMLElement>(null);
  useEffect(() => {
    panel.current?.querySelector<HTMLElement>(".bar-close")?.focus();
  }, []);
  return (
    <aside
      ref={panel}
      className="artifacts"
      aria-label={t("sidePanel")}
      onKeyDown={(e) => {
        if (e.key === "Escape") onClose();
      }}
    >
      <div className="artifact-view">
        <div className="artifact-bar">
          <span className="bar-tools">
            <BarButton
              label={t("close")}
              onClick={onClose}
              className="bar-close"
            >
              <XIcon size={16} />
            </BarButton>
          </span>
        </div>
      </div>
    </aside>
  );
}

// BarButton is an icon of an artifact's bar: its name is for screen
// readers and our tooltip (17/12, Antonio: never the browser's)
function BarButton({
  label,
  keys,
  onClick,
  className = "",
  children,
}: {
  label: string;
  keys?: string;
  onClick: () => void;
  className?: string;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      className={"bar-button " + className}
      aria-label={label}
      data-tip={label}
      data-tip-keys={keys}
      onClick={onClick}
    >
      {children}
    </button>
  );
}

// ArtifactsPage lists the artifacts of every conversation, the latest
// first; one opened is shown with what it was made in. Which one is open
// is the address's: path [id].
export function ArtifactsPage({
  path,
  onPath,
  onChat,
  onReference,
  onSearch,
  onList,
  projects,
  project = "",
}: {
  path: string[];
  onPath: PathSetter;
  // project: the artifacts of one project, in its page (13/12): under a
  // heading of their own, as its media; one opened is the Artifacts'
  // page's (onPath)
  project?: string;
  // projects: those a work is moved into (13/12)
  projects: Project[];
  onChat: (conversation: string) => void;
  // onReference starts a new chat with the file attached (in a project,
  // with a message sent at once: the notes, 13/12), as the
  // gallery's
  onReference: (file: File, also?: { project?: string; text?: string }) => void;
  // onSearch opens the app's search on the artifacts
  onSearch: () => void;
  onList: (items: Artifact[]) => void;
}) {
  const { t } = useI18n();
  // headingRef: the list's own heading, where the keys go on from
  const headingRef = useRef<HTMLHeadingElement>(null);
  // list: the page shown (the server's pages, sorted and filtered there:
  // 11/12); total: how many there are of the type shown
  const [list, setList] = useState<Artifacts>({ open: false, artifacts: [] });
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loaded, setLoaded] = useState(false);
  // the last opened first, unless chosen otherwise (12/12)
  const [order, setOrder] = useKept(
    "ringil.artifactsOrder",
    openedOrders.map((o) => o.value),
    "opened",
  );
  const [type, setType] = useKept<"all" | ArtifactType>(
    "ringil.artifactsType",
    ["all", ...artifactTypes],
    "all",
  );
  // a grid of cards with their previews, or a list of their kinds (14/12,
  // Antonio: as the gallery's, kept)
  const [view, setView] = useKept<"grid" | "list">(
    "ringil.artifactsView",
    ["grid", "list"],
    "grid",
  );
  const [shown, setShown] = useState<Artifact | null>(null);
  const [, setError] = useErrorNote();
  // slot: the app's top bar's place for the shown one's bar
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  useLayoutEffect(() => {
    setSlot(shown ? document.getElementById("topbar-slot") : null);
  }, [shown?.id]);
  // chat: the artifacts of the shown one's chat, its tabs (13/12, Antonio)
  const [chat, setChat] = useState<Artifact[]>([]);
  // opens: this computer opens the files, as the chat's list says (one
  // opened from its address, the list never read: 13/12, it said Download)
  const [opens, setOpens] = useState(false);
  const chatNow = useRef(chat);
  chatNow.current = chat;
  // visited: the tabs looked at, kept open under the one shown: back to
  // one, it is there at once, as it was (13/12: the change jumped)
  const [visited, setVisited] = useState<string[]>([]);
  const scope = shown?.scope ?? "";
  // another chat: its tabs anew, the one shown the first looked at
  const shownNow = useRef(shown);
  shownNow.current = shown;
  useEffect(() => {
    setVisited(shownNow.current ? [shownNow.current.id] : []);
    if (!scope) return setChat([]);
    let live = true;
    api<Artifacts>(`/v1/conversations/${enc(scope)}/artifacts`)
      .then((l) => {
        if (!live) return;
        setChat(l.artifacts);
        setOpens(l.open);
      })
      .catch(() => live && setChat([])); // none read: its own tab alone
    return () => {
      live = false;
    };
  }, [scope]);
  // startFrom: a new chat with the file attached
  const startFrom = (a: Artifact) =>
    void artifactFile(a)
      .then((f) => onReference(f))
      .catch((e) => setError(message(e)));
  // moveTo moves a's work into a project: the work as it is there (a new
  // id, its place's)
  const moveTo = (a: Artifact, project: string) =>
    api<Artifact>(`/v1/artifacts/${enc(a.id)}/move`, "POST", { project });
  // moved: the one shown moved, its tabs read again at their new place
  const moved = async (y: Artifact) => {
    const l = await api<Artifacts>(
      `/v1/conversations/${enc(y.scope)}/artifacts`,
    ).catch(() => null);
    if (l) setChat(l.artifacts);
    setVisited([y.id]);
    setShown(y);
    onPath([y.id], { replace: true });
  };
  // asking: Ask Ringil's bar is open (13/12)
  const [asking, setAsking] = useState(false);
  // ask starts a chat from it with the change asked, in its project
  const askAgent = async (a: Artifact, text: string) => {
    const file = await artifactFile(a);
    onReference(file, { project: a.project, text });
  };
  const [renaming, setRenaming] = useState("");
  const renamedTo = useRef("");
  const [confirmDialog, ask, , erase] = useConfirm();
  // trash deletes an artifact and its file, asked first: on one's own
  // computer the file goes to the trash (09/12: Delete deletes, as in
  // any program), in a container for good
  async function trash(a: Artifact) {
    // a work of many files: all of them go, said
    const n = a.work?.files ?? 1;
    const said = (one: Key, many: Key) =>
      n > 1 ? t(many).replace("{n}", String(n)) : t(one);
    const asked = list.open
      ? ask(said("trashConfirm", "trashWorkConfirm"), t("moveToTrash"))
      : ask(said("deleteFileConfirm", "deleteWorkConfirm"));
    if (!(await asked)) return;
    try {
      if (!(await erase(`/v1/artifacts/${enc(a.id)}`))) return;
    } catch (e) {
      setError(message(e));
      return;
    }
    reload();
    // the focus to the list's own heading, the card gone (a project's
    // page: its Artifacts, not the project's title; audit 14/12)
    requestAnimationFrame(() => headingRef.current?.focus());
  }
  // replace puts an artifact changed (renamed) in the page at once, then
  // reads the page again: by name it may move
  const replace = (x: Artifact) => {
    renamedTo.current = x.id;
    const next = list.artifacts.map((y) =>
      y.id === x.id || x.moved?.[y.id] === x.id ? x : y,
    );
    setList({ ...list, artifacts: next });
    reload();
  };
  // asked: the last list asked; an older answer (another order, type or
  // page, or the same one asked again since) never overwrites it, nor
  // says its error
  const asked = useRef(0);
  function reload() {
    const mine = ++asked.current;
    const path =
      `/v1/artifacts?sort=${order}&offset=${(page - 1) * perPage}` +
      `&limit=${perPage}` +
      (type !== "all" ? `&type=${type}` : "") +
      (project ? `&project=${enc(project)}` : "");
    response(path)
      .then(async (r) => {
        const n = Number(r.headers.get("X-Total-Count") ?? 0);
        const got = ((await r.json()) ?? {
          open: false,
          artifacts: [],
        }) as Artifacts;
        if (asked.current !== mine) return;
        // a page emptied (its last artifact gone): the last one there is
        if (!got.artifacts.length && page > 1) return setPage(pageCount(n));
        setTotal(n);
        setList(got);
        setLoaded(true);
      })
      .catch((e) => {
        if (asked.current === mine) setError(message(e));
      });
  }
  // the one the address names, its id ("" the list)
  const id = path.length === 1 ? path[0] : "";
  // read again each time the list shows: one just looked at comes first
  // in "last opened" (12/12, Antonio: the list kept its old order)
  useEffect(() => {
    if (!id) void seenSaid().then(reload);
  }, [order, type, page, id, project]);
  // the titles the breadcrumb knows: the page's and the one open, which
  // may be on another page
  useEffect(() => {
    onList(shown ? [...list.artifacts, shown] : list.artifacts);
  }, [list, shown]);
  // the one the address names: read by its id, on whatever page it is
  useEffect(() => {
    if (path.length > 1) return onPath([], { replace: true });
    // another one named: never the one before under its address; one of
    // the tabs shows at once as its chat listed it, read again below
    setShown(chatNow.current.find((x) => x.id === id) ?? null);
    if (!id) return;
    setVisited((v) => (v.includes(id) ? v : [...v, id]));
    let live = true;
    api<Artifact>(`/v1/artifacts/${enc(id)}`)
      .then((a) => {
        if (!live) return;
        setShown(a);
      })
      .catch((e) => {
        if (!live) return;
        // one no longer there (deleted, a stale address): the list
        if (e instanceof ApiError && e.status === 404)
          onPath([], { replace: true });
        else setError(message(e));
      });
    return () => {
      live = false;
    };
  }, [id, path.length]);
  // Esc goes back to the list, as it closes the panel: only from the page
  // itself, never while something else is open (a dialog, a menu, the
  // sidebar: Esc is theirs; audit 02/12) or a field has it
  useEffect(() => {
    if (!shown) return;
    const back = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      const el = e.target as HTMLElement | null;
      const onPage =
        el === document.body || !!el?.closest(".artifact-page, .page-header");
      if (
        !onPage ||
        el?.closest("input, textarea, select, [contenteditable]") ||
        document.querySelector("dialog[open], details[open], [role=dialog]")
      )
        return;
      onPath([]);
    };
    document.addEventListener("keydown", back);
    return () => document.removeEventListener("keydown", back);
  }, [shown, onPath]);
  // an artifact open: edge to edge, its bar on top as the chat's panel,
  // Ask Ringil a round button over it and, open, a panel beside it as the
  // chat's (13/12, Antonio)
  // the work's files, as tabs when more than one
  const files = shown ? tabsOf(chat, shown) : [];
  const tabs =
    files.length > 1
      ? files.map((x) => (
          <Tab
            key={x.id}
            a={x}
            active={x.id === shown?.id}
            onOpen={() => onPath([x.id])}
          />
        ))
      : undefined;
  // doneRenaming: back to the work's card or row, as a chat's rename does
  function doneRenaming(a: Artifact) {
    const target = renamedTo.current || a.id;
    renamedTo.current = "";
    setRenaming("");
    requestAnimationFrame(() =>
      document
        .querySelector<HTMLElement>(
          `[data-artifact="${CSS.escape(target)}"] > button`,
        )
        ?.focus(),
    );
  }
  // menuOf is a work's ⋯, the same in the grid and in the list
  function menuOf(a: Artifact): CardMenuItem[] {
    return [
      // rename first, what is done most from a list (12/12)
      {
        icon: <PenLineIcon size={16} />,
        label: t("rename"),
        onClick: () => setRenaming(a.id),
      },
      ...moveItem(a, projects, t, (p) =>
        moveTo(a, p)
          .then(reload)
          .catch((e) => setError(message(e))),
      ),
      ...(a.state === "missing"
        ? []
        : [
            {
              icon: <ImagePlusIcon size={16} />,
              label: t("useAsReference"),
              onClick: () => startFrom(a),
            },
          ]),
      {
        // the chat it was made in, to go on from it (11/12),
        // after the reference as the ⋯ of the one open
        icon: <MessageIcon size={16} />,
        label: t("openChat"),
        onClick: () => onChat(a.scope),
      },
      // its own folder (the common one, a project's), on this
      // computer and while the file is there, as the bar's
      ...(list.open && a.state !== "missing"
        ? [
            {
              icon: <FolderOpenIcon size={16} />,
              label: t("showInFolder"),
              onClick: () =>
                api(`/v1/artifacts/${enc(a.id)}/open`, "POST", {
                  folder: true,
                }).catch((e) => setError(message(e))),
            },
          ]
        : []),
      {
        icon: <TrashIcon size={16} />,
        label: t("delete"),
        onClick: () => void trash(a),
        danger: true,
      },
    ];
  }
  // one being read: an empty page, never the list in between
  if (id && !shown) return <div className="artifact-page" />;
  if (shown)
    return (
      <div className="artifact-page">
        <div className="artifact-main">
          {visited.map((v) => {
            const x = v === shown.id ? shown : chat.find((c) => c.id === v);
            if (!x) return null;
            const here = v === shown.id;
            return (
              <div
                key={x.id + x.updated}
                className="artifact-tab-view"
                hidden={!here}
              >
                <ArtifactView
                  a={x}
                  open={list.open || opens}
                  onAsk={() => onChat(x.scope)}
                  // the work renamed: its files carry its new title;
                  // files moved (renamed: new IDs), the address follows
                  onChanged={(y) => {
                    if (y.moved) return void moved(y);
                    setShown(y);
                    replace(y);
                    setChat((l) =>
                      l.map((c) =>
                        c.id === y.id
                          ? y
                          : sameWork(y, c)
                            ? { ...c, work: y.work }
                            : c,
                      ),
                    );
                  }}
                  onReference={startFrom}
                  projects={projects}
                  onMove={(p) =>
                    moveTo(x, p)
                      .then(moved)
                      .catch((e) => setError(message(e)))
                  }
                  onForget={() => onPath([], { replace: true })} // the list shown is read again
                  // the way back is the app's ←, its chat in the ⋯ (13/12)
                  onChat={() => onChat(x.scope)}
                  copyInMenu
                  plain
                  // the bar of the one shown only, in the top bar
                  barTo={here ? slot : null}
                  before={
                    <BarButton label={t("back")} onClick={() => onPath([])}>
                      <ChevronLeftIcon size={16} />
                    </BarButton>
                  }
                  tabs={tabs}
                  onLink={(href) => {
                    const to = linked(chatNow.current, x, href);
                    if (to) onPath([to.id]);
                  }}
                />
              </div>
            );
          })}
          {/* not on code: there one asks from its lines */}
          {categoryOf(shown) !== "code" &&
            (asking ? (
              <AskBar
                onSend={(text) => askAgent(shown, text)}
                onClose={() => setAsking(false)}
              />
            ) : (
              <AskRingilButton onOpen={() => setAsking(true)} />
            ))}
        </div>
      </div>
    );
  return (
    <>
      <div
        className={"page-header" + (project ? " project-media-heading" : "")}
      >
        {project ? (
          <h2 ref={headingRef} tabIndex={-1}>
            {t("artifacts")}
          </h2>
        ) : (
          <h1 ref={headingRef} tabIndex={-1}>
            {t("artifacts")}
          </h1>
        )}
        <ListTools
          searchLabel={t("searchArtifacts")}
          onSearch={onSearch}
          order={order}
          choices={openedOrders}
          onOrder={(o) => {
            setOrder(o);
            setPage(1);
          }}
          filters={{
            heading: t("showType"),
            items: (["all", ...artifactTypes] as const).map((v) => ({
              value: v,
              label: t(v === "all" ? "showAll" : (("show_" + v) as Key)),
            })),
            value: type,
            onChange: (v) => {
              setType(v as "all" | ArtifactType);
              setPage(1);
            },
          }}
        >
          {/* the other view: a list, or the grid (kept) */}
          <button
            type="button"
            className="icon-button"
            aria-label={t(view === "grid" ? "showList" : "showGrid")}
            data-tip={t(view === "grid" ? "showList" : "showGrid")}
            onClick={() => setView(view === "grid" ? "list" : "grid")}
          >
            {view === "grid" ? (
              <LayoutListIcon size={18} />
            ) : (
              <LayoutGridIcon size={18} />
            )}
          </button>
        </ListTools>
      </div>
      {loaded && list.artifacts.length === 0 && (
        <p className="muted">
          {t(type === "all" ? "noArtifacts" : "noArtifactsOfType")}
        </p>
      )}
      {confirmDialog}
      {view === "list" && (
        // a row each, as the gallery's and the chats' lists (14/12,
        // Antonio): its kind, its title, what it is, its date, its ⋯
        <ul className="gallery-rows">
          {list.artifacts.map((a) => (
            <li key={a.id} className="gallery-row" data-artifact={a.id}>
              <KindTile category={categoryOf(a)} />
              {renaming === a.id ? (
                <TitleField
                  value={named(a)}
                  max={200}
                  onSave={(title) =>
                    renameArtifact(a, title).then((x) => replace(x))
                  }
                  onDone={() => doneRenaming(a)}
                  onError={setError}
                />
              ) : (
                <button
                  type="button"
                  className="gallery-row-main"
                  onClick={() => onPath([a.id])}
                >
                  <span className="row-title">{named(a)}</span>
                </button>
              )}
              <span className="gallery-row-kind artifact-row-kind">
                {t(("cat_" + categoryOf(a)) as Key)}
              </span>
              <span className="gallery-row-date">
                <Dated at={dateOf(a, order)} />
              </span>
              <span className="gallery-row-tools">
                {renaming !== a.id && (
                  <CardMenu label={t("menu")} items={menuOf(a)} tip={false} />
                )}
              </span>
            </li>
          ))}
        </ul>
      )}
      {view === "grid" && (
        <div className="artifact-grid">
          {list.artifacts.map((a) =>
            renaming === a.id ? (
              // the title made a field where it shows, as a chat's (05/12)
              <div key={a.id} className="artifact-tile renaming">
                <Glimpse a={a} />
                <TitleField
                  value={named(a)}
                  max={200}
                  onSave={(title) =>
                    renameArtifact(a, title).then((x) => replace(x))
                  }
                  onDone={() => doneRenaming(a)}
                  onError={setError}
                />
              </div>
            ) : (
              // a card as Drive's (14/12, Antonio): the file drawn small,
              // under it its title and its date, its ⋯ at the top right
              <div key={a.id} className="artifact-tile" data-artifact={a.id}>
                <button
                  className="artifact-tile-open"
                  onClick={() => onPath([a.id])}
                >
                  <Glimpse a={a} />
                  <span className="artifact-tile-text">
                    <strong>{named(a)}</strong>
                    <span className="artifact-tile-line">
                      <Dated at={dateOf(a, order)} />
                    </span>
                  </span>
                </button>
                <CardMenu label={t("menu")} items={menuOf(a)} tip={false} />
              </div>
            ),
          )}
        </div>
      )}
      <Pages page={page} last={pageCount(total)} onPage={setPage} />
    </>
  );
}

// moveItem is the ⋯'s Move to a project of a: the projects its work can
// go into (its moves), searched beside it; none when it moves nowhere.
export function moveItem(
  a: Artifact,
  projects: Project[],
  t: (k: Key) => string,
  onPick: (project: string) => void,
): CardMenuItem[] {
  const list = projects.filter((p) => a.moves?.includes(p.id));
  if (!list.length || a.state === "missing") return [];
  return [
    {
      icon: <FolderIcon size={16} />,
      label: t("moveProject"),
      onClick: () => {},
      projects: { list, onPick },
    },
  ];
}

// WorkIcon is a work's icon: a folder's, a folder; a set's, its files
// together (T3: a set is no folder, audit 19/12: the chat's said one).
function WorkIcon({ a }: { a: Artifact }) {
  return a.work?.dir ? <FolderIcon size={16} /> : <LayersIcon size={16} />;
}

// useDeleteFile deletes a file alone (a Canvas's tab), asked first: to
// the trash on one's own computer (open), as the page's Delete does;
// its dialog, and the deletion, true once done.
function useDeleteFile(open: boolean) {
  const { t } = useI18n();
  const [, setError] = useErrorNote();
  const [dialog, ask, , erase] = useConfirm();
  const remove = async (a: Artifact) => {
    const asked = open
      ? ask(t("trashConfirm"), t("moveToTrash"))
      : ask(t("deleteFileConfirm"));
    if (!(await asked)) return false;
    try {
      return await erase(deleteFile(a));
    } catch (e) {
      setError(message(e));
      return false;
    }
  };
  return [dialog, remove] as const;
}

// ArtifactView is an artifact with its bar (reference 08 and 15): at the
// left preview or code, the file's name and what it is; at the right
// icons only, its folder and open it (on one's own computer) or download
// it (in a container), what the place adds before its ⋯ (lead) and
// after it (extra: the panel's ×). The file
// under it, edge to edge; its full path in the name's tooltip.
function ArtifactView({
  a,
  open,
  onForget,
  onChanged,
  onReference,
  lead,
  extra,
  under,
  below,
  canvas = false,
  onChat,
  onAsk,
  copyInMenu,
  before,
  plain,
  barTo,
  tabs,
  docTabs,
  docName,
  onLink,
  projects,
  onMove,
  switcher,
  fileAlone,
  onDeleted,
  naming,
}: {
  a: Artifact;
  open: boolean;
  // fileAlone: renamed, its file alone, never its work (a Canvas's tab of
  // many: T3)
  fileAlone?: boolean;
  // onDeleted: its ⋯ deletes its file alone, asked first; then this (a
  // Canvas's)
  onDeleted?: () => void;
  // naming: its name's field open as it opens (renamed from its
  // tab's ⋯, not shown), then this said
  naming?: () => void;
  // switcher: in place of its kind after its title, the chat's works
  // to choose from (the panel's)
  switcher?: ReactNode;
  // projects, onMove: its work moved into one of its moves (the page's)
  projects?: Project[];
  onMove?: (project: string) => void;
  onForget: () => void;
  // onLink: a link in its page, to a file beside it (its href)
  onLink?: (href: string) => void;
  // onChanged: renamed in the bar, as the server keeps it; none, no
  // rename there
  onChanged?: (a: Artifact) => void;
  // onReference: used as a reference (a chat's, or a new one); none, not
  // offered there
  onReference?: (a: Artifact) => void;
  lead?: ReactNode;
  extra?: ReactNode;
  // under: what goes between the bar and the page (a Canvas's own bar)
  under?: ReactNode;
  // below: what goes under the page (a Canvas's bar under its sheet)
  below?: ReactNode;
  // canvas: shown as a Canvas (16/12, Antonio): no view/code pill, its
  // page always; its kind's icon before the title, never said in words
  canvas?: boolean;
  // the chat it was made in (the page's; the panel is in it)
  onChat?: () => void;
  // onAsk: lines were handed to the agent (where no composer is on
  // screen, the chat is opened)
  onAsk?: () => void;
  // copyInMenu: Copy in the ⋯, not in the bar (the page's: a bar kept
  // clean; the chat's panel copies at a click, 13/12 Antonio)
  copyInMenu?: boolean;
  // before: what the place puts first in the bar (the page's back)
  before?: ReactNode;
  // plain: the page's, to look at and ask changes of: no code view, no
  // kind beside the title, its menu on the title with a chevron as the
  // chat's (13/12, Antonio)
  plain?: boolean;
  // barTo: where the bar goes, out of the view (the app's top bar); null,
  // not found yet
  barTo?: HTMLElement | null;
  // tabs: the work's files, after its title (the page's)
  tabs?: ReactNode;
  // docTabs: a Canvas's documents in tabs, in place of its title, the
  // one shown with its ⋯ (17/12, Antonio: an editor, not a viewer)
  docTabs?: (menu: ReactNode, field?: ReactNode) => ReactNode;
  // docName: what its tab says, its rename starts from (a Canvas's)
  docName?: string;
}) {
  const { t } = useI18n();
  const [, setError] = useErrorNote();
  const [codeOn, setCode] = useState(false);
  // a Canvas has no view/code pill (16/12, Antonio): its page always
  const code = codeOn && !canvas;
  // text is the file's, once read: Copy in the bar while its code is shown
  const [text, setText] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [renaming, setRenaming] = useState(false);
  const view = useRef<HTMLDivElement>(null);
  const [confirmDialog, removeFile] = useDeleteFile(open);
  // renamed from its tab's ⋯, not shown: named as it opens, once
  useEffect(() => {
    if (!naming) return;
    setRenaming(true);
    naming();
  }, [naming]);
  // shown: looked at (12/12, the last opened first); not again as its
  // file changes under a run
  useEffect(() => seen(`/v1/artifacts/${enc(a.id)}`), [a.id]);
  const missing = a.state === "missing";
  const copyable = (code || !previewed.has(a.kind)) && text !== null;
  const copy = () =>
    navigator.clipboard
      .writeText(text ?? "")
      .then(() => {
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
      })
      .catch((e) => setError(message(e)));
  const move = onMove ? moveItem(a, projects ?? [], t, onMove) : [];
  const bar: Record<ArtifactAction, CardMenuItem> = {
    rename: {
      icon: <PenLineIcon size={16} />,
      label: t("rename"),
      onClick: () => setRenaming(true),
    },
    move: move[0] ?? { label: "", onClick: () => {} },
    reference: {
      icon: <AtSignIcon size={16} />,
      label: t("mention"), // the panel is a chat's
      onClick: () => onReference?.(a),
    },
    chat: {
      icon: <MessageIcon size={16} />,
      label: t("openChat"),
      onClick: () => onChat?.(),
    },
    copy: {
      icon: <CopyIcon size={16} />,
      label: t("copy"),
      onClick: () => void copy(),
    },
    ...fileItems(`/v1/artifacts/${enc(a.id)}`, content(a), t, setError),
    delete: {
      icon: <TrashIcon size={16} />,
      label: t("delete"),
      danger: true,
      onClick: () => void removeFile(a).then((gone) => gone && onDeleted?.()),
    },
  };
  const items = artifactActions({
    rename: !!onChanged,
    move: move.length > 0,
    reference: !!onReference,
    chat: !!onChat,
    copy: copyable && !!copyInMenu,
    open,
    missing,
    remove: !!onDeleted,
  }).map((x) => bar[x]);
  // rename: its name's field, in the bar in its name's place
  const rename = onChanged && (
    <ArtifactRename
      a={a}
      value={canvas ? docName : undefined}
      file={fileAlone}
      className="artifact-name-field"
      onChanged={onChanged}
      onDone={() => {
        setRenaming(false);
        // back to the ⋯: the panel's Esc still closes it
        requestAnimationFrame(() => {
          if (!focusBack(document.activeElement, null, document.body)) return;
          (barTo ?? view.current)
            ?.querySelector<HTMLElement>(".artifact-bar-menu summary")
            ?.focus();
        });
      }}
      onError={setError}
    />
  );
  // the bar: on top of the view, or where the place puts it
  const barNode = (
    <div className="artifact-bar">
      {before}
      {previewed.has(a.kind) && !missing && !plain && !canvas && (
        <IconPill
          label={t("view")}
          value={code ? "code" : "preview"}
          options={[
            {
              value: "preview",
              label: t("preview"),
              icon: <EyeIcon size={16} />,
            },
            { value: "code", label: t("code"), icon: <CodeIcon size={16} /> },
          ]}
          onChange={(v) => setCode(v === "code")}
        />
      )}
      {/* its title, as its card's (renamed here: 12/12) */}
      {canvas && docTabs ? (
        // a Canvas's tabs: renamed in its own tab, the others kept
        <TabStrip shown={a.id}>
          {docTabs(
            <CardMenu
              label={t("menu")}
              className="page-menu artifact-bar-menu"
              tip={false}
              icon={<MoreIcon size={16} />}
              items={items}
            />,
            renaming && onChanged ? rename : undefined,
          )}
        </TabStrip>
      ) : renaming && onChanged ? (
        rename
      ) : plain ? (
        // the work's folder and title, still; its menu the ⋯ after it,
        // apart from the tabs (13/12, Antonio)
        <>
          <span className="artifact-title">
            {a.work && <WorkIcon a={a} />}
            <span className="artifact-file">{named(a)}</span>
          </span>
          <CardMenu
            label={t("menu")}
            className="page-menu artifact-bar-menu"
            tip={false}
            icon={<MoreIcon size={16} />}
            items={items}
          />
        </>
      ) : (
        // its title whole in our tooltip, only when it is cut (17/12,
        // Antonio: never the browser's, never when it shows whole)
        <span className="artifact-name" data-tip={named(a)} data-tip-cut>
          <span className="artifact-file">{named(a)}</span>
          {/* a work of many files: the one shown after its title (14/12,
            Antonio: the arrows go through them) */}
          {!plain && !canvas && (a.work?.files ?? 1) > 1 && (
            <span className="artifact-what"> › {workName(a)}</span>
          )}
          {!plain && !switcher && !canvas && (a.work?.files ?? 1) < 2 && (
            <span className="artifact-what">
              {" "}
              · {t(("cat_" + categoryOf(a)) as Key)}
            </span>
          )}
        </span>
      )}
      {!renaming && !plain && switcher}
      {plain && tabs && <TabStrip shown={a.id}>{tabs}</TabStrip>}
      <span className="bar-tools">
        {copyable && !copyInMenu && (
          <BarButton label={t(copied ? "copied" : "copy")} onClick={copy}>
            {copied ? <CheckIcon size={16} /> : <CopyIcon size={16} />}
          </BarButton>
        )}
        {lead}
        {/* the rest in a ⋯ (12/12, Antonio: the icons were many) */}
        {!renaming && !plain && !canvas && (
          <CardMenu
            label={t("menu")}
            className="page-menu artifact-bar-menu"
            tip={false}
            icon={<MoreIcon size={16} />}
            items={items}
          />
        )}
        {extra}
      </span>
    </div>
  );
  return (
    <div ref={view} className="artifact-view">
      {confirmDialog}
      {barTo === undefined ? barNode : barTo && createPortal(barNode, barTo)}
      {under}
      <div className="artifact-body">
        {missing ? (
          // a file gone: say so, and take it off the list (nothing else is lost)
          <div className="artifact-note">
            <p className="muted">{t("artifactGone")}</p>
            <button
              className="danger-button"
              onClick={() =>
                api(`/v1/artifacts/${enc(a.id)}`, "DELETE")
                  .then(onForget)
                  .catch((e) => setError(message(e)))
              }
            >
              <TrashIcon size={16} />
              {t("removeFromList")}
            </button>
          </div>
        ) : (
          <>
            {canvas && a.kind === "markdown" ? (
              <DocEditor a={a} />
            ) : (
              <Preview
                a={a}
                code={code}
                onText={setText}
                onAsk={onAsk}
                onLink={onLink}
              />
            )}
          </>
        )}
      </div>
      {below}
    </div>
  );
}

// asItself are the kinds the browser shows as they are, never read as
// text.
const asItself = new Set(["image", "video", "audio", "pdf", "file"]);

// Preview shows the file: a page in a sandbox of no origin, an email as
// the email it is (the server's page of it, in a sandbox that runs
// nothing), an image, a video, a sound or a PDF as itself, Markdown,
// Mermaid and SVG drawn, any other text as code; with code, the text of
// what is drawn.
export function Preview({
  a,
  code,
  onText,
  onAsk,
  onLink,
}: {
  a: Artifact;
  code: boolean;
  // onText hands the text read to the view (its Copy)
  onText: (text: string) => void;
  onAsk?: () => void;
  // onLink: a link clicked in the page, to a file beside it: the page
  // says it (the server's script in its view), this frame's only
  onLink?: (href: string) => void;
}) {
  const { t } = useI18n();
  const frame = useRef<HTMLIFrameElement>(null);
  const linkTo = useRef(onLink);
  linkTo.current = onLink;
  useEffect(() => {
    const said = (e: MessageEvent) => {
      if (e.source !== frame.current?.contentWindow) return;
      const href = (e.data as { ringilLink?: unknown } | null)?.ringilLink;
      if (typeof href === "string") linkTo.current?.(href);
    };
    window.addEventListener("message", said);
    return () => window.removeEventListener("message", said);
  }, []);
  const [text, setText] = useState<string | null>(null);
  const [error, setError] = useState("");
  // a text too long to show is opened or downloaded instead
  const large = a.size > maxPreview;
  const textual = !asItself.has(a.kind) && !large;
  useEffect(() => {
    if (!textual) return;
    const abort = new AbortController();
    response(content(a), { signal: abort.signal })
      .then((r) => r.text())
      .then((x) => {
        setText(x);
        onText(x);
      })
      .catch((e) => {
        if (!abort.signal.aborted) setError(message(e));
      });
    return () => abort.abort();
    // the file edited under the view (the agent at work): read again,
    // the view kept as it is (its code shown, 07/12)
  }, [a.id, a.version, textual]);
  if (error)
    return (
      <div className="artifact-note">
        <ErrorBox error={error} />
      </div>
    );
  const rev = `${a.id}:${a.version ?? ""}`;
  if (a.kind === "image")
    return (
      <Media
        key={rev}
        kind="image"
        className="artifact-image"
        boxClassName="artifact-media"
        src={media(a)}
        alt={a.title}
        width={a.width}
        height={a.height}
        eager
      />
    );
  if (a.kind === "video")
    return (
      <Media
        key={rev}
        kind="video"
        className="artifact-video"
        boxClassName="artifact-media"
        src={media(a)}
        alt={a.title}
        width={a.width}
        height={a.height}
        controls
        eager
      />
    );
  if (a.kind === "audio")
    return (
      <audio
        key={rev}
        className="artifact-audio"
        src={media(a)}
        controls
        preload="metadata"
        aria-label={a.title}
      />
    );
  if (a.kind === "pdf")
    return (
      <iframe
        key={rev}
        className="artifact-frame"
        src={content(a)}
        title={a.title}
      />
    );
  if (a.kind === "file")
    return <p className="muted artifact-note">{t("noPreview")}</p>;
  // an email is someone else's HTML: no script, whatever its size (its
  // pictures in it make it large; 11/12: it said "No preview"); its head
  // is the app's, out of its reach. The page is kept while the file is
  // the same (v: its version).
  if (a.kind === "email" && !code)
    return (
      <div className="email-view">
        <EmailHeader key={rev} a={a} />
        <iframe
          key={rev}
          className="artifact-frame"
          sandbox=""
          src={`${content(a)}?view&v=${enc(a.version ?? "")}`}
          title={a.title}
        />
      </div>
    );
  if (large)
    return <p className="muted artifact-note">{t("tooLargeToShow")}</p>;
  if (a.kind === "html" && !code)
    return (
      <iframe
        key={rev}
        ref={frame}
        className="artifact-frame"
        sandbox="allow-scripts"
        src={content(a) + "?view"}
        title={a.title}
      />
    );
  if (text === null)
    return <p className="muted artifact-note">{t("loading")}</p>;
  if (code || !previewed.has(a.kind))
    return (
      <NumberedCode
        a={a}
        text={text}
        language={a.language || codeLanguage(a.kind)}
        onAsk={onAsk}
      />
    );
  if (a.kind === "markdown") return <Markdown text={text} />;
  if (a.kind === "mermaid") return <Mermaid text={text} />;
  return (
    <img
      className="artifact-image"
      alt={a.title}
      src={`data:image/svg+xml;charset=utf-8,${enc(text)}`}
    />
  );
}

// EmailHead is an email's head, as the server reads it (?headers): its
// date in RFC 3339, or as written when it could not be read.
export type EmailHead = {
  subject?: string;
  from?: string;
  to?: string;
  cc?: string;
  date?: string;
  date_text?: string;
};

// EmailHeader is the head of the email a shows, read from the server; a
// head that cannot be read is no head (the page still shows).
function EmailHeader({ a }: { a: Artifact }) {
  const [head, setHead] = useState<EmailHead | null>(null);
  useEffect(() => {
    const abort = new AbortController();
    response(content(a) + "?headers", { signal: abort.signal })
      .then((r) => r.json())
      .then(setHead)
      .catch(() => {});
    return () => abort.abort();
  }, [a.id, a.version]);
  return head && <EmailHeadView head={head} />;
}

// EmailHeadView is an email's subject over who sent it, to whom and when,
// in the app's language.
export function EmailHeadView({ head }: { head: EmailHead }) {
  const { t, language } = useI18n();
  const date = head.date
    ? new Date(head.date).toLocaleString(language)
    : head.date_text;
  const rows: [Key, string | undefined][] = [
    ["emailFrom", head.from],
    ["emailTo", head.to],
    ["emailCc", head.cc],
    ["emailDate", date],
  ];
  return (
    <div className="email-head">
      {head.subject && <div className="email-subject">{head.subject}</div>}
      {rows.map(
        ([key, value]) =>
          value && (
            <div key={key}>
              <span className="muted">{t(key)}:</span> {value}
            </div>
          ),
      )}
    </div>
  );
}

// gutter is the width of the line numbers' column (the CSS's, with its
// line): a press there picks lines, beyond it selects text.
const gutter = 48;

// NumberedCode is a file's code, its lines numbered: a press on a number
// picks that line, a drag or a Shift press some; "Ask in chat" beside
// them hands them to the composer (cites.ts). Esc lets them go.
function NumberedCode({
  a,
  text,
  language,
  onAsk,
}: {
  a: Artifact;
  text: string;
  language: string;
  onAsk?: () => void;
}) {
  const { t } = useI18n();
  const [pick, setPick] = useState<{ from: number; to: number } | null>(null);
  const [top, setTop] = useState(0);
  // said is what the live region last read out (a pick, or its end)
  const [said, setSaid] = useState("");
  const box = useRef<HTMLDivElement>(null);
  const help = useId();
  const anchor = useRef(0);
  // at is the line last pressed or moved to: the button beside its number
  const [at, setAt] = useState(0);
  const dragging = useRef(false);
  const lines = () =>
    Array.from(box.current?.querySelectorAll<HTMLElement>(".line") ?? []);
  // the line of a press in the numbers' column, from 1; 0 for none
  function lineAt(e: React.MouseEvent): number {
    const line = (e.target as Element).closest?.(".line");
    if (!(line instanceof HTMLElement)) return 0;
    if (e.clientX - line.getBoundingClientRect().left > gutter) return 0;
    return lines().indexOf(line) + 1;
  }
  function extend(n: number) {
    setAt(n);
    const from = Math.min(anchor.current, n);
    const to = Math.max(anchor.current, n);
    // the same lines: no render (a drag moves over many pixels of one line)
    setPick((p) => (p && p.from === from && p.to === to ? p : { from, to }));
  }
  useEffect(() => {
    const all = lines();
    all.forEach((l, i) =>
      l.classList.toggle(
        "picked",
        !!pick && i + 1 >= pick.from && i + 1 <= pick.to,
      ),
    );
    if (!pick) return;
    // the button beside the first line picked, wherever the lines wrap to
    // (the window or the panel resized)
    // 24px over a 22px line: a pixel above and below (WCAG 2.5.8)
    const place = () =>
      setTop((all[(at || pick.from) - 1]?.offsetTop ?? 1) - 1);
    place();
    const watch = new ResizeObserver(place);
    if (box.current) watch.observe(box.current);
    // Esc lets the pick go, before the panel's own Esc (which closes it);
    // only from the code or its button: a menu open elsewhere keeps its Esc
    const esc = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || !box.current?.contains(document.activeElement))
        return;
      e.stopPropagation();
      box.current.focus({ preventScroll: true }); // not lost with the button
      setPick(null);
      setSaid(t("pickCleared"));
    };
    document.addEventListener("keydown", esc, true);
    return () => {
      watch.disconnect();
      document.removeEventListener("keydown", esc, true);
    };
  }, [pick, at, text]);
  // ask hands the lines picked to the composer
  function ask(p: { from: number; to: number }) {
    cite({
      path: a.path,
      name: fileName(a.path),
      from: p.from,
      to: p.to,
      text: text
        .split("\n")
        .slice(p.from - 1, p.to)
        .join("\n")
        .replace(/\r$/gm, ""), // a Windows file's line ends
      language,
    });
    setSaid("");
    setPick(null);
    onAsk?.();
  }
  // by keyboard as by mouse (WCAG 2.1.1): the arrows pick a line, Shift
  // with them some, Enter asks the agent (Esc lets them go, above)
  function onKey(e: React.KeyboardEvent) {
    if (e.target !== e.currentTarget) return; // the button's own keys
    if (e.ctrlKey || e.metaKey || e.altKey) return; // the system's (Cmd+↑)
    const count = lines().length;
    if (e.key === "Enter" && pick) {
      e.preventDefault();
      return ask(pick);
    }
    if ((e.key !== "ArrowDown" && e.key !== "ArrowUp") || !count) return;
    e.preventDefault();
    const at = !pick ? 0 : anchor.current === pick.from ? pick.to : pick.from;
    const n = Math.min(
      count,
      Math.max(1, at + (e.key === "ArrowDown" ? 1 : at ? -1 : 1)),
    );
    if (e.shiftKey && pick) extend(n);
    else {
      anchor.current = n;
      setAt(n);
      setPick({ from: n, to: n });
    }
    lines()[n - 1]?.scrollIntoView({ block: "nearest" });
  }
  const label = pick
    ? citeLabel(
        { name: fileName(a.path), ...pick },
        t("citeLines"),
        t("citeLine"),
      )
    : "";
  useEffect(() => {
    const up = () => (dragging.current = false);
    window.addEventListener("mouseup", up);
    return () => window.removeEventListener("mouseup", up);
  }, []);
  return (
    <div
      ref={box}
      className="artifact-code"
      tabIndex={0}
      role="group"
      aria-label={`${t("code")}, ${fileName(a.path)}`}
      aria-describedby={help}
      onKeyDown={onKey}
      onMouseDown={(e) => {
        const n = lineAt(e);
        if (!n || e.button !== 0) return;
        e.preventDefault(); // a pick, not a text selection
        box.current?.focus({ preventScroll: true }); // the keys go on from it
        if (e.shiftKey && pick) return extend(n);
        if (pick && pick.from === n && pick.to === n) {
          setSaid("");
          setPick(null); // the same line again: let go
          return;
        }
        anchor.current = n;
        dragging.current = true;
        setAt(n);
        setPick({ from: n, to: n });
      }}
      onMouseMove={(e) => {
        if (!dragging.current) return;
        const line = (e.target as Element).closest?.(".line");
        const n = line instanceof HTMLElement ? lines().indexOf(line) + 1 : 0;
        if (n) extend(n);
      }}
    >
      {/* the file's last newline makes no empty numbered line */}
      <Markdown lines text={fenced(text.replace(/\r?\n$/, ""), language)} />
      <span id={help} className="sr-only">
        {t("codeLinesHelp")}
      </span>
      {/* what is picked, read out as it changes */}
      <span className="sr-only" aria-live="polite">
        {label || said}
      </span>
      {pick && (
        <button
          type="button"
          className="ask-lines"
          style={{ top }}
          aria-label={`${t("askAgent")}: ${label}`}
          title={`${t("askAgent")}: ${label}`} /* the name itself: not read twice */
          onMouseDown={(e) => e.stopPropagation()}
          onClick={() => ask(pick)}
        >
          <MessagePlusIcon size={16} />
        </button>
      )}
    </div>
  );
}

// codeLanguage is the highlighting of a drawn kind's code.
function codeLanguage(kind: string) {
  return { html: "html", svg: "xml", markdown: "markdown" }[kind] ?? "";
}

function fenced(text: string, language = "") {
  const longest = Math.max(
    2,
    ...(text.match(/`+/g) ?? []).map((s) => s.length),
  );
  const fence = "`".repeat(longest + 1);
  return `${fence}${language.replace(/[^a-z0-9_-]/gi, "")}\n${text}\n${fence}`;
}
