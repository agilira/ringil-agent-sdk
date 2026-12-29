import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
} from "react";
import { deleteFile, renamedFrom } from "./renamed";
import { ArtifactDetails } from "./ArtifactDetails";
import { afterClose, openDocs, tabNames, workTabs } from "./canvastabs";
import { useTabDrag } from "./tabdrag";
import { api, ApiError, artifactContent, enc, message, response } from "./api";
import { ListTools, openedOrders, useKept } from "./ListTools";
import { dateOf, seen, seenSaid } from "./opened";
import { CodeText } from "./CodeText";
import { Glimpse } from "./Glimpse";
import {
  XIcon,
  FolderOpenIcon,
  LayoutGridIcon,
  LayoutListIcon,
  MessageIcon,
  ShareIcon,
  AtSignIcon,
  FolderIcon,
  MaximizeIcon,
  MinimizeIcon,
  PencilSparklesIcon,
  MessagePlusIcon,
  TrashIcon,
  PenLineIcon,
  ImagePlusIcon,
  MoreIcon,
} from "./icons";
import { CardMenu, type CardMenuItem } from "./ConversationMenu";
import { Media } from "./Media";
import { inRows, type Shown } from "./rows";
import { useLight } from "./light";
import { useSlide } from "./slide";
import type { Place } from "./imageplaces";
import { MediaMenu, fileItems } from "./MediaMenu";
import { artifactActions, type ArtifactAction } from "./artifactActions";
import { MediaViewer } from "./MediaViewer";
import { VideoPlayer } from "./VideoPlayer";
import { AudioRow } from "./AudioCover";
import { Dated } from "./Turns";
import { AskBar, AskRingilButton, type Corner } from "./AskRingil";
import {
  fileName,
  linked,
  named,
  sameWork,
  Tab,
  TabStrip,
  workName,
} from "./ArtifactTabs";
import {
  KindTile,
  artifactTypes,
  categoryOf,
  kindLine,
  officeFile,
  type ArtifactType,
} from "./category";
import { useI18n, type Key } from "./i18n";
import type { Artifact, Artifacts, ChatShow, Project, Sent } from "./types";
import {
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
import { OfficeView, SentPdf } from "./OfficeView";
import { DocEditor, DocReader } from "./DocEditor";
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

// previewed are the kinds shown as themselves, never as their code.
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
  const [details, openDetails] = useDetails();
  // renamed: its old name fades out as the new one fades in, in its
  // place (T3b #4: nothing else moves; 19/12, Antonio: never a blank
  // between, a flash); never as it first shows
  const [names, setNames] = useState({ now: name, old: "" });
  if (names.now !== name) setNames({ now: name, old: names.now });
  // its kind's place, a light over it, until the run is over (28/12,
  // Antonio: "Being made…" was ugly); said in words to who cannot see it
  const cardWait = (
    <>
      <span className="card-wait light" aria-hidden="true" />
      <span className="sr-only">{t("artifactBusy")}</span>
    </>
  );
  const [waited, setWaited] = useState(busy);
  if (busy && !waited) setWaited(true);
  return (
    <div className="artifact-card-row">
      {details}
      {
        <button
          className={gone ? "artifact-card gone" : "artifact-card"}
          onClick={gone ? undefined : onOpen}
          disabled={gone}
        >
          <KindTile category={categoryOf(a)} />
          <span className="artifact-card-text">
            <span className="artifact-card-title">
              {names.old ? (
                <>
                  <span key={name} className="title-in">
                    {name}
                  </span>
                  <span
                    key={"was" + names.old}
                    className="title-out"
                    aria-hidden="true"
                    onAnimationEnd={() =>
                      setNames((n) => ({ now: n.now, old: "" }))
                    }
                  >
                    {names.old}
                  </span>
                </>
              ) : (
                name
              )}
            </span>
            <span
              className={
                "artifact-card-kind" + (waited && !busy ? " title-in" : "")
              }
            >
              {gone ? t("artifactDeleted") : busy ? cardWait : kindLine(a, t)}
            </span>
          </span>
        </button>
      }
      {!gone && (
        <CardMenu
          label={t("menu")}
          className="artifact-card-menu"
          tip={false}
          // the panel's own, as its ⋯ (13/12): the card opens the panel,
          // the menu its file (a file gone, no reference: audit 12/12)
          items={artifactActions({
            details: true,
            reference: true,
            open,
            missing: a.state === "missing",
          }).flatMap((x) => {
            const item = {
              details: {
                icon: <PenLineIcon size={16} />,
                label: t("editDetails"),
                onClick: () => openDetails(a, onChanged),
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
            }[x as "details" | "reference" | "open" | "folder" | "download"];
            return item ? [item] : [];
          })}
        />
      )}
    </div>
  );
}

// useDetails is «Edit details» (T3b, in place of Rename: Antonio 19/12):
// its window, and how it opens for an artifact; renamed, onSaved has it
// as the server keeps it (its moved). whole: its work's title (the
// artifacts' page, a row a work).
export function useDetails() {
  const [at, setAt] = useState<{
    a: Artifact;
    whole: boolean;
    onSaved: (y: Artifact) => void;
  }>();
  const node = at && (
    <ArtifactDetails
      a={at.a}
      whole={at.whole}
      onSaved={(y: Artifact | undefined) => y && at.onSaved(y)}
      onClose={() => setAt(undefined)}
    />
  );
  const open = (a: Artifact, onSaved: (y: Artifact) => void, whole = false) =>
    setAt({ a, onSaved, whole });
  return [node, open] as const;
}

// MadeImages are the images a turn made, in the chat as ChatGPT and
// Claude show one (02/12: a card with its name hid it): across the
// column, in rows of one height, each uncut (rows.ts). Each has its tools on hover; a
// click shows it on the whole screen. The images still being made hold
// their place in the same grid (placesOf), so nothing moves when they
// arrive (10/12: two coming stood one above the other, then snapped side
// by side).
export function MadeImages({
  places,
  growing = false,
  open,
  onView,
  onReference,
  onSaved,
  onChanged,
}: {
  places: Place[];
  // growing: nobody knows how many more will come (inRows)
  growing?: boolean;
  open: boolean;
  onView: (id: string) => void;
  onReference: (a: Artifact) => void;
  onSaved: (a: Artifact, item: string, saved: boolean) => void;
  onChanged: (a: Artifact) => void;
}) {
  const { t } = useI18n();
  const n = places.length;
  // loaded: the shapes of the images whose file said none
  const [loaded, setLoaded] = useState<Record<string, number>>({});
  const all = places.map((p) => ({
    ...p,
    r: p.sure ? p.r : (loaded[p.key] ?? p.r),
  }));
  // being made: one is said, not each
  const said = all.findIndex((x) => !x.image && !x.still);
  const laid = inRows(
    all.map((x) => x.r),
    growing,
  );
  const box = useRef<HTMLDivElement>(null);
  const at = laid.map((x) => `${x.shape} ${x.part}`).join();
  useSlide(box, at);
  // those seen coming: their image comes up softly in its place
  const [came] = useState(() => new Set<number>());
  all.forEach((x, i) => {
    if (!x.image) came.add(i);
  });
  useLight(box, at + all.map((x) => (x.image ? 1 : 0)).join(""));
  return (
    <div
      ref={box}
      className={
        "made-images " +
        (n === 1
          ? "made-one"
          : growing
            ? "made-rows made-growing"
            : "made-rows")
      }
    >
      {all.map((x, i) =>
        !x.image ? (
          <div
            key={x.key}
            data-place={i}
            className={
              "made-image image-coming" + (x.still ? " still" : " light")
            }
            // the live region is the places' alone, and one: the images
            // made beside are not read out again as others come
            {...(i === said && {
              role: "status",
              "aria-label": t("imageComing"),
            })}
            style={
              n === 1
                ? // one alone is as an image made (aloneWidth)
                  { aspectRatio: String(x.r), width: aloneWidth(x.r) }
                : rowPlace(laid[i])
            }
          />
        ) : (
          <MadeImage
            key={x.key}
            at={i}
            a={x.image}
            alone={n === 1}
            came={came.has(i)}
            // one alone of known shape: the place is the box's, so its
            // button, its corners and its ⋯ are the picture's, not the
            // column's (21/12)
            place={
              n > 1
                ? rowPlace(laid[i])
                : x.image.width && x.image.height
                  ? {
                      ...sizedPlace(x.image, true, x.r),
                      aspectRatio: String(x.r),
                    }
                  : undefined
            }
            onShape={(r) => setLoaded((l) => ({ ...l, [x.key]: r }))}
            onView={onView}
          >
            <MediaMenu
              a={x.image}
              open={open}
              onReference={onReference}
              onSaved={onSaved}
              onChanged={onChanged}
            />
          </MadeImage>
        ),
      )}
    </div>
  );
}

// MadeImage is one of them, its ⋯ (children) over it.
function MadeImage({
  at,
  a,
  alone,
  came,
  place,
  onShape,
  onView,
  children,
}: {
  // at: its number among them
  at: number;
  a: Artifact;
  alone: boolean;
  // came: its place was seen waiting for it
  came: boolean;
  place?: CSSProperties;
  // onShape says the shape of a file that did not say its own
  onShape: (r: number) => void;
  onView: (id: string) => void;
  children: ReactNode;
}) {
  const known = Boolean(a.width && a.height);
  // large enough for any place here: it fills it, the hair's breadth a
  // model rounded its shape by left out
  const fills = known && a.width! >= 700;
  return (
    <div
      className={
        "made-image" + (fills ? " made-fills" : "") + (came ? " made-came" : "")
      }
      data-place={at}
      style={place}
    >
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
          // alone, the box's place filled (sizedPlace)
          boxClassName={known ? "made-sized" : undefined}
          style={
            fills || (alone && known) ? { width: "100%" } : sizedPlace(a, false)
          }
          onLoad={(e) => {
            const img = e.currentTarget;
            if (known || !(img.naturalWidth > 0 && img.naturalHeight > 0))
              return;
            onShape(img.naturalWidth / img.naturalHeight);
            if (img.parentElement)
              img.parentElement.style.maxWidth = `min(100%, ${img.naturalWidth}px)`;
          }}
        />
      </button>
      <span className="made-image-tools">{children}</span>
    </div>
  );
}

// rowPlace is an image's place in its row (inRows): the row's width less
// the gaps, shared by shape. A pixel less, then grown to fill: the last is
// never sent to the next row by a rounding.
function rowPlace({ part, shape, of }: Shown): CSSProperties {
  const width = `calc((100% - ${(of - 1) * rowGap}px) * ${part} - 1px)`;
  return {
    flex: `${shape} 1 ${width}`,
    maxWidth: `calc(${width} + 2px)`,
    aspectRatio: String(shape),
  };
}
const rowGap = 8; // .made-images' gap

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
          // it, whole in the window: aloneWidth): the player fills it, and
          // its ⋯ sits on its corner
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

// sizedPlace is the place of an image of known shape: never wider than
// the image; alone, as wide as the column while it fits the window's
// height (aloneWidth), its height then following: the place is right
// before it loads.
export function sizedPlace(
  a: { width?: number; height?: number },
  alone: boolean,
  shape?: number,
): CSSProperties {
  if (!a.width) return {};
  if (!alone || !a.height) return { maxWidth: `min(100%, ${a.width}px)` };
  return {
    width: aloneWidth(shape ?? a.width / a.height, a.width),
    maxWidth: "100%",
  };
}

// aloneWidth is the width of a media alone of shape r (width over
// height), px wide at most when known: the column's, unless the window
// is too low to show it whole beside the chat's header and composer
// (21/12, Antonio: the bound is on the height; 60vh had held a 4:3 photo
// narrower than the column, and with no bound a square one was taller
// than the window).
export const aloneWidth = (r: number, px?: number) =>
  `min(100%${px ? `, ${px}px` : ""}, calc((100vh - ${chrome}px) * ${r}))`;

// chrome is the window's height the chat's header and composer take
// around a media alone.
const chrome = 200;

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
  canvas = false,
  document = a.kind === "markdown",
  onCanvas,
  onRead,
  whole = false,
  onWhole,
  docs,
  onDoc,
  onCloseDoc,
  onDeleted,
  onReorder,
  onShowChat,
  projects,
  onMove,
  onAsk,
}: {
  a: Artifact;
  open: boolean;
  // onShowChat: the chat it was made in, it shown there (the Artifacts
  // page's, S2)
  onShowChat?: () => void;
  // projects, onMove: its work moved into a project (the page's)
  projects?: Project[];
  onMove?: (project: string) => void;
  // onAsk: lines of its code handed to the agent (the page's: its chat)
  onAsk?: () => void;
  // onReorder: its tabs dragged into another order, their IDs
  onReorder?: (ids: string[]) => void;
  // canvas: edited (its pen, S, 19/12 night, Antonio): its bars, the
  // sidebar hidden; else read, nothing but the artifact. One panel, one
  // place: Esc is the page's (an editor's) there, never a way out
  canvas?: boolean;
  // document: edited as a document (its work's: a site's Markdown is the
  // site's, canvastabs.workTabs); a document file else
  document?: boolean;
  // onCanvas: its pen, which edits it
  onCanvas?: () => void;
  // onRead: edited, back to reading it (20/12, Antonio: read and edit,
  // one panel's two modes, a switch both ways where its pen was)
  onRead?: () => void;
  // whole, onWhole: alone, the chat hidden, read or edited (its button,
  // first in its bar)
  whole?: boolean;
  onWhole?: (whole: boolean) => void;
  // docs, onDoc: its tabs, read or edited (a document's: its work's
  // documents; 17/12, Antonio), one shown on a tab's click; none, its
  // own alone
  docs?: Artifact[];
  onDoc?: (id: string) => void;
  // onCloseDoc: a tab's X (T3, Antonio 19/12: closing, never deleting)
  onCloseDoc?: (id: string) => void;
  // onDeleted: its file deleted from the bar's ⋯, alone
  onDeleted?: (id: string) => void;
  onLink?: (href: string) => void;
  onClose: () => void;
  onForget: () => void;
  onChanged: (a: Artifact) => void;
  onReference: (a: Artifact) => void;
}) {
  const { t } = useI18n();
  // its tabs, its own alone else; each tab says its own title, two of
  // one told apart by their folders (T3)
  const listed = docs?.length ? docs : [a];
  // dragged, the tabs in the order shown until the server's comes (T3)
  const drag = useTabDrag(
    listed.map((d) => d.id),
    listed.length > 1 ? onReorder : undefined,
  );
  const tabbed = drag.order.flatMap(
    (id) => listed.find((d) => d.id === id) ?? [],
  );
  const doc = useMemo(() => docBinding(), [a.id]);
  // a document edited: its bars and its sheet (F3)
  const editing = canvas && document;
  // the document's style, for its bar and its page, edited or read (S:
  // its styles in either, its sheet only edited)
  const docStyle = useMemo(
    () => (document ? docStyleStore(a.id) : null),
    [a.id, document],
  );
  useEffect(() => {
    if (!docStyle) return;
    const again = () => void docStyle.reload();
    window.addEventListener(turnEnded, again);
    return () => window.removeEventListener(turnEnded, again);
  }, [docStyle]);
  // mainOf: a work's main file (a site's page), its ⋯ the work's; the
  // others of a work that is no document have none (19/12, Antonio: a
  // site's style renamed alone breaks the site)
  const mainOf = (d: Artifact) =>
    d.work?.main ? d.path === d.work.main : !d.work || listed[0]?.id === d.id;
  // a document's tabs say their titles (T3), a file of no work its own (as
  // its card in the chat); a site's page its site's,
  // which its ⋯ renames (20/12, Antonio: as a browser's tab, never
  // index.html); its other files their names, as in its folder
  // (style.css, js/app.js)
  const names = tabNames(tabbed);
  const docName = (d: Artifact) =>
    document
      ? (names.get(d.id) ?? d.title)
      : !d.work
        ? d.title
        : mainOf(d)
          ? d.work.title
          : workName(d);
  // tabMenu is the ⋯ of a tab not shown: as the shown one's, in its
  // order (artifactActions), for its own file
  const [deleteDialog, removeFile] = useDeleteFile(open);
  const [details, openDetails] = useDetails();
  const [, setError] = useErrorNote();
  const tabMenu = (d: Artifact) => {
    const path = `/v1/artifacts/${enc(d.id)}`;
    const items: Partial<Record<ArtifactAction, CardMenuItem>> = {
      details: {
        icon: <PenLineIcon size={16} />,
        label: t("editDetails"),
        onClick: () => onChanged && openDetails(d, onChanged),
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
          details: !!onChanged,
          reference: true,
          open,
          missing: d.state === "missing",
          remove: !!onDeleted && document,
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
        ?.focus({ preventScroll: true }),
    );
  };
  // The panel takes the focus when an artifact opens in it (over the chat
  // on a narrow screen): on its tab, a keyboard's place (audit 17/12; no
  // ring to the mouse's people: style.css); once, not when the file
  // changes under a run (the person may be writing). Its pen puts it in
  // the document (S). A document renamed is on a new ID, the same
  // document: the focus stays where it is (19/12: the chat moved); never
  // a scroll for it either.
  const panel = useRef<HTMLElement>(null);
  const focusedFor = useRef({ id: "", canvas });
  useEffect(() => {
    const was = focusedFor.current;
    focusedFor.current = { id: a.id, canvas };
    if (was.id && renamedFrom(was.id, a.id)) return;
    const penned = canvas && !was.canvas && was.id === a.id;
    if (!penned && was.id === a.id && was.canvas === canvas) return;
    const root = panel.current;
    if (!root) return;
    // the page comes once its file is read: focused as it comes
    return focusOnceThere(
      root,
      penned && editing
        ? ".doc-page"
        : ".artifact-tab.active .artifact-tab-title",
    );
    // the focus as a page opens or is edited, not as it stops being new
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [a.id, canvas]);
  return (
    <aside
      ref={panel}
      className={"artifacts" + (canvas ? " canvas" : "")}
      aria-label={a.title}
      onKeyDown={(e) => {
        if (e.key !== "Escape" || canvas || whole || e.defaultPrevented) return;
        if (escTaken(e.target as HTMLElement | null)) return;
        e.preventDefault(); // taken: no other way back for it (the page's)
        onClose();
      }}
    >
      {deleteDialog}
      {details}
      <DocBind.Provider value={doc}>
        <DocStyle.Provider value={docStyle}>
          <ArtifactView
            // a document edited is written on: the same page as its file
            // changes (its own saves, the agent's), never made again under
            // the cursor
            key={editing ? a.id : a.id + a.updated}
            a={a}
            open={open}
            onForget={onForget}
            onChanged={onChanged}
            onReference={onReference}
            onLink={onLink}
            projects={projects}
            onMove={onMove}
            onAsk={onAsk}
            // a document edited: its bar under the panel's (F3), and its
            // bar under the sheet (18/12); another kind edited, the same
            // places empty, as tall: nothing moves from one to the other
            // (S, 19/12 night, Antonio: its own tools when its Canvas comes)
            under={
              editing ? (
                <DocToolbar />
              ) : canvas ? (
                <div className="doc-toolbar" aria-hidden="true" />
              ) : undefined
            }
            below={
              editing ? (
                <DocFooter />
              ) : canvas ? (
                <div className="doc-toolbar doc-footer" aria-hidden="true" />
              ) : undefined
            }
            canvas={editing}
            zoomed={canvas}
            document={document}
            // a work's file is deleted alone only in a document's work: a
            // site's page or style, deleted alone, breaks the site
            onDeleted={
              onDeleted && document ? () => onDeleted(a.id) : undefined
            }
            docTabs={(menu) =>
              tabbed.map((d) => (
                <Tab
                  key={d.id}
                  a={d}
                  name={docName(d)}
                  active={d.id === a.id}
                  // a document's every tab its ⋯, always (Antonio 19/12:
                  // without it a tab looks empty; S: never the panel bar's,
                  // which repeated the card's in the chat), a site's on its
                  // page alone; the shown one's the view's
                  menu={
                    !document && !mainOf(d)
                      ? undefined
                      : d.id === a.id
                        ? menu
                        : tabMenu(d)
                  }
                  onOpen={() => onDoc?.(d.id)}
                  onClose={onCloseDoc && (() => closeDoc(d.id))}
                  closeLabel={t("docCloseTab")}
                  drag={drag.handlers(d.id)}
                />
              ))
            }
            extra={
              <>
                {/* the chat it was made in (the page's, S2): in words,
                    the screen changes */}
                {onShowChat && (
                  <button
                    type="button"
                    className="bar-button bar-words"
                    onClick={onShowChat}
                  >
                    <MessageIcon size={16} />
                    <span>{t("showChat")}</span>
                  </button>
                )}
                {/* its full screen, read or edited beside the chat
                    (20/12, Antonio: full screen, pen, share): the chat
                    hidden, still the chat, and back (Esc too: App.tsx);
                    none on the Artifacts page, alone already */}
                {onWhole && (
                  <BarButton
                    label={t(whole ? "docFullScreenExit" : "docFullScreen")}
                    onClick={() => onWhole(!whole)}
                    pressed={whole}
                  >
                    {whole ? (
                      <MinimizeIcon size={16} />
                    ) : (
                      <MaximizeIcon size={16} />
                    )}
                  </BarButton>
                )}
                {/* its pen, out of the Canvas; in it, its chat mode
                    (20/12, Antonio: two ways of changing it, by asking
                    or by hand; one look everywhere, the Artifacts
                    page's too, where Ask Ringil asks its chat) */}
                {!canvas && onCanvas && (
                  <BarButton label={t("editInCanvas")} onClick={onCanvas}>
                    <PencilSparklesIcon size={16} />
                  </BarButton>
                )}
                {canvas && onRead && (
                  <BarButton label={t("chatMode")} onClick={onRead}>
                    <MessageIcon size={16} />
                  </BarButton>
                )}
                {/* a copy sent to others (20/12, Antonio: mail first,
                    then Drive, Notion, the socials; through Ringil's
                    server, with the account), last, its word on hover:
                    read or edited, any kind. Its window comes with the
                    account */}
                <BarButton label={t("share")} onClick={() => {}}>
                  <ShareIcon size={16} />
                </BarButton>
              </>
            }
          />
        </DocStyle.Provider>
      </DocBind.Provider>
    </aside>
  );
}

// escTaken: an Esc pressed at el is another's: a field's, or a dialog's,
// a menu's open (audit 20/12: Esc in «Edit details» closed it and the
// panel too, its dialog being in the panel's tree).
function escTaken(el: HTMLElement | null): boolean {
  return (
    !!el?.closest("input, textarea, select, [contenteditable]") ||
    !!document.querySelector("dialog[open], details[open], [role=dialog]")
  );
}

// focusOnceThere focuses what selector finds in root as soon as it is
// there (a page shows once its file is read), never scrolling for it;
// given up after 3 s, or by the function it returns.
function focusOnceThere(root: HTMLElement, selector: string): () => void {
  const stop = () => {
    cancelAnimationFrame(frame);
    watch.disconnect();
    clearTimeout(late);
  };
  const now = () => {
    const el = root.querySelector<HTMLElement>(selector);
    el?.focus({ preventScroll: true });
    return !!el;
  };
  const frame = requestAnimationFrame(() => {
    if (now()) stop();
  });
  const watch = new MutationObserver(() => {
    if (now()) stop();
  });
  watch.observe(root, { childList: true, subtree: true });
  const late = setTimeout(stop, 3000);
  return stop;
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

// SentPanel is a file sent with a message, a PDF or an Office one, in
// the chat's panel as an artifact is (28/12, Antonio): its name, its ⋯,
// itself. from is where the server gives it back.
export function SentPanel({
  a,
  from,
  onClose,
}: {
  a: Sent;
  from: string;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [, setError] = useErrorNote();
  const panel = useRef<HTMLElement>(null);
  useEffect(() => {
    panel.current
      ?.querySelector<HTMLElement>(".artifact-tab-title")
      ?.focus({ preventScroll: true });
  }, [from]);
  const title = a.name || "PDF";
  const kind = officeFile(title) ? "office" : "pdf";
  const items = fileItems(from, from, t, setError);
  return (
    <aside
      ref={panel}
      className="artifacts"
      aria-label={title}
      onKeyDown={(e) => {
        if (e.key !== "Escape" || e.defaultPrevented) return;
        if (escTaken(e.target as HTMLElement | null)) return;
        e.preventDefault();
        onClose();
      }}
    >
      <div className="artifact-view">
        <div className="artifact-bar">
          <TabStrip shown={from}>
            <Tab
              a={{ id: from, kind, path: title, title } as Artifact}
              name={title}
              active
              onOpen={() => {}}
              menu={
                <CardMenu
                  label={t("menu")}
                  className="page-menu artifact-bar-menu"
                  tip={false}
                  icon={<MoreIcon size={16} />}
                  // on the disk where it was sent, opened there; else in
                  // the message alone, saved
                  items={
                    a.type === "file"
                      ? [items.open, items.folder]
                      : [items.download]
                  }
                />
              }
              onClose={onClose}
              closeLabel={t("close")}
            />
          </TabStrip>
        </div>
        <div className="artifact-body">
          {kind === "office" ? (
            <OfficeView
              key={from}
              src={from + "?view"}
              title={title}
              name={title}
            />
          ) : (
            <SentPdf key={from} src={from + "?view"} title={title} />
          )}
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
  pressed,
  children,
}: {
  label: string;
  keys?: string;
  onClick: () => void;
  className?: string;
  // pressed: a button that stays on (the full screen's)
  pressed?: boolean;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      className={"bar-button " + className}
      aria-label={label}
      aria-pressed={pressed}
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
  active = true,
}: {
  path: string[];
  // active: shown; kept alive, hidden, while another screen is (App):
  // nothing of it heard or read, its list read again when back
  active?: boolean;
  onPath: PathSetter;
  // project: the artifacts of one project, in its page (13/12): under a
  // heading of their own, as its media; one opened is the Artifacts'
  // page's (onPath)
  project?: string;
  // projects: those a work is moved into (13/12)
  projects: Project[];
  // onChat opens the chat a work was made in, with it shown in its panel
  // (ask: a question sent there at once, Ask Ringil's: S2, 20/12,
  // Antonio); edited only there
  onChat: (conversation: string, show?: ChatShow) => void;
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
  // activeNow: active, for answers that come later
  const activeNow = useRef(active);
  activeNow.current = active;
  const [, setError] = useErrorNote();
  // chat: the artifacts of the shown one's chat, its tabs (13/12, Antonio)
  const [chat, setChat] = useState<Artifact[]>([]);
  // opens: this computer opens the files, as the chat's list says (one
  // opened from its address, the list never read: 13/12, it said Download)
  const [opens, setOpens] = useState(false);
  const chatNow = useRef(chat);
  chatNow.current = chat;
  const scope = shown?.scope ?? "";
  // another chat: its tabs anew, the one shown the first looked at
  const shownNow = useRef(shown);
  shownNow.current = shown;
  useEffect(() => {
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
    setShown(y);
    // another screen since: its address is its own (audit 21/12)
    if (activeNow.current) onPath([y.id], { replace: true });
  };
  // asking: Ask Ringil's bar is open, grown from its button's corner
  // (13/12; 20/12, Antonio: it opened with a jump)
  const [asking, setAsking] = useState<Corner | null>(null);
  // askBack: its bar closed by Esc, the focus back on its button
  const [askBack, setAskBack] = useState(false);
  // ask: the question goes to the chat the work was made in, where the
  // agent knows it, shown in its panel (S2, 20/12, Antonio: a new chat
  // knew nothing of it); one made in none, a new chat with its file
  const askAgent = async (a: Artifact, text: string) => {
    if (a.scope) return onChat(a.scope, { id: a.id, ask: text });
    const file = await artifactFile(a);
    onReference(file, { project: a.project, text });
  };
  // what the one shown is shown as is its work's (canvastabs.workTabs)
  const shownTabs = shown
    ? workTabs(chat.some((x) => x.id === shown.id) ? chat : [shown], shown)
    : null;
  const asDoc = !!shownTabs?.document;
  // another one shown: Ask Ringil's bar, open on the one before, closed
  // (audit 20/12: its question went to the one shown now)
  useEffect(() => {
    setAsking(null);
    setAskBack(false);
  }, [shown?.id]);
  // closed: its tabs closed by their X, while it is open (T3)
  const [closed, setClosed] = useState<ReadonlySet<string>>(new Set());
  useEffect(() => {
    if (!shown) setClosed(new Set());
  }, [shown]);
  const [details, openDetails] = useDetails();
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
  // (back from another screen too: a preview whose version is the same
  // stays as it is, only one changed loads)
  useEffect(() => {
    if (!id && active) void seenSaid().then(reload);
  }, [order, type, page, id, project, active]);
  // the titles the breadcrumb knows: the page's and the one open, which
  // may be on another page
  useEffect(() => {
    if (active) onList(shown ? [...list.artifacts, shown] : list.artifacts);
  }, [list, shown, active]);
  // the one the address names: read by its id, on whatever page it is
  useEffect(() => {
    if (path.length > 1) return onPath([], { replace: true });
    // another one named: never the one before under its address; one of
    // the tabs shows at once as its chat listed it, read again below
    setShown(chatNow.current.find((x) => x.id === id) ?? null);
    if (!id) return;
    let live = true;
    api<Artifact>(`/v1/artifacts/${enc(id)}`)
      .then((a) => {
        if (!live) return;
        setShown(a);
      })
      .catch((e) => {
        if (!live) return;
        // one no longer there (deleted, a stale address): the list
        // (another screen since: its address is its own; audit 21/12)
        if (e instanceof ApiError && e.status === 404) {
          if (activeNow.current) onPath([], { replace: true });
        } else setError(message(e));
      });
    return () => {
      live = false;
    };
  }, [id, path.length]);
  // Esc goes back to the list, as it closes the panel: only from the page
  // itself, never while something else is open (a dialog, a menu, the
  // sidebar: Esc is theirs; audit 02/12) or a field has it
  useEffect(() => {
    if (!shown || !active) return;
    const back = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      const el = e.target as HTMLElement | null;
      const onPage =
        el === document.body || !!el?.closest(".artifact-page, .page-header");
      if (!onPage || escTaken(el)) return;
      onPath([]);
    };
    document.addEventListener("keydown", back);
    return () => document.removeEventListener("keydown", back);
  }, [shown, onPath, active]);
  // menuOf is a work's ⋯, the same in the grid and in the list
  function menuOf(a: Artifact): CardMenuItem[] {
    return [
      // its details first, its name what is done most from a list (12/12;
      // «Edit details», T3b): its work's, a row a work
      {
        icon: <PenLineIcon size={16} />,
        label: t("editDetails"),
        onClick: () => openDetails(a, replace, true),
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
        onClick: () => onChat(a.scope, { id: a.id }),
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
  // one being read: an empty page, never the list in between; the list
  // stays mounted (hidden) so returning does not rebuild preview iframes.
  let detailView: ReactNode = null;
  // hidden (another screen): the one open is not kept, its page may play
  // sounds; the list alone stays
  if (!active) {
    detailView = null;
  } else if (id && !shown) {
    detailView = <div className="artifact-page" />;
  } else if (shown && shownTabs) {
    // one open: the chat's panel, alone (S2, 19/12 night, Antonio: one
    // screen), read: Show chat and Share, never a pen (20/12, Antonio:
    // edited only in its chat, kinds of Canvas to come)
    const docs = openDocs(shownTabs.tabs, closed, shown.id);
    // closeTab: a tab's X, or its file deleted; the last one back to the
    // list (but a closed one of the work opened again when deleted)
    const closeTab = (x: string, gone = false) => {
      const next = afterClose(
        docs.map((d) => d.id),
        x,
        shown.id,
      );
      if ("exit" in next) {
        const left = gone && shownTabs.tabs.find((d) => d.id !== x);
        if (left) return onPath([left.id], { replace: true });
        return onPath([], { replace: true });
      }
      if (!gone) setClosed((c) => new Set(c).add(x));
      if (next.show !== shown.id) onPath([next.show], { replace: true });
    };
    detailView = (
      <div className="artifact-page">
        <ArtifactPanel
          a={shown}
          open={list.open || opens}
          document={asDoc}
          onShowChat={() =>
            shown.scope
              ? onChat(shown.scope, { id: shown.id })
              : startFrom(shown)
          }
          docs={docs}
          onDoc={(x) => onPath([x])}
          onCloseDoc={closeTab}
          onDeleted={(deletedId) => {
            closeTab(deletedId, true);
            if (scope)
              api<Artifacts>(`/v1/conversations/${enc(scope)}/artifacts`)
                .then((l) => setChat(l.artifacts))
                .catch(() => {});
          }}
          onReorder={(ids) =>
            api(`/v1/artifacts/${enc(shown.id)}/order`, "PUT", { ids })
              .then(() =>
                api<Artifacts>(`/v1/conversations/${enc(scope)}/artifacts`),
              )
              .then((l) => setChat(l.artifacts))
              .catch((e) => setError(message(e)))
          }
          // the work renamed: its files carry its new title; files moved
          // (renamed: new IDs), the address follows
          onChanged={(y) => {
            if (y.moved) return void moved(y);
            setShown(y);
            replace(y);
            setChat((l) =>
              l.map((c) =>
                c.id === y.id ? y : sameWork(y, c) ? { ...c, work: y.work } : c,
              ),
            );
          }}
          onReference={startFrom}
          projects={projects}
          onMove={(p) =>
            moveTo(shown, p)
              .then(moved)
              .catch((e) => setError(message(e)))
          }
          onAsk={() =>
            shown.scope
              ? onChat(shown.scope, { id: shown.id })
              : startFrom(shown)
          }
          onLink={(href) => {
            const to = linked(chatNow.current, shown, href);
            if (to) onPath([to.id]);
          }}
          onClose={() => onPath([])}
          // the list shown is read again
          onForget={() => onPath([], { replace: true })}
        />
        {/* Ask Ringil over it; not on code: there one asks from its
            lines */}
        {categoryOf(shown) !== "code" &&
          (asking ? (
            <AskBar
              from={asking}
              onSend={(text) => askAgent(shown, text)}
              onClose={(by) => {
                setAsking(null);
                setAskBack(by === "keys");
              }}
            />
          ) : (
            <AskRingilButton onOpen={setAsking} focused={askBack} />
          ))}
      </div>
    );
  }
  return (
    <>
      {detailView}
      <div hidden={!!detailView}>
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
        {details}
        {view === "list" && (
          // a row each, as the gallery's and the chats' lists (14/12,
          // Antonio): its kind, its title, what it is, its date, its ⋯
          <ul className="gallery-rows">
            {list.artifacts.map((a) => (
              <li key={a.id} className="gallery-row" data-artifact={a.id}>
                <KindTile category={categoryOf(a)} />
                <button
                  type="button"
                  className="gallery-row-main"
                  onClick={() => onPath([a.id])}
                >
                  <span className="row-title">{named(a)}</span>
                </button>
                <span className="gallery-row-kind artifact-row-kind">
                  {t(("cat_" + categoryOf(a)) as Key)}
                </span>
                <span className="gallery-row-date">
                  <Dated at={dateOf(a, order)} />
                </span>
                <span className="gallery-row-tools">
                  <CardMenu label={t("menu")} items={menuOf(a)} tip={false} />
                </span>
              </li>
            ))}
          </ul>
        )}
        {view === "grid" && (
          <div className="artifact-grid">
            {list.artifacts.map((a) => (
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
            ))}
          </div>
        )}
        <Pages page={page} last={pageCount(total)} onPage={setPage} />
      </div>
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
  extra,
  under,
  below,
  canvas = false,
  zoomed = false,
  document = false,
  onAsk,
  docTabs,
  onLink,
  projects,
  onMove,
  onDeleted,
}: {
  a: Artifact;
  open: boolean;
  // onDeleted: its ⋯ deletes its file alone, asked first; then this (a
  // Canvas's)
  onDeleted?: () => void;
  // projects, onMove: its work moved into one of its moves (the page's)
  projects?: Project[];
  onMove?: (project: string) => void;
  onForget: () => void;
  // onLink: a link in its page, to a file beside it (its href)
  onLink?: (href: string) => void;
  // onChanged: renamed from its «Edit details», as the server keeps it;
  // none, no details there
  onChanged?: (a: Artifact) => void;
  // onReference: used as a reference (a chat's, or a new one); none, not
  // offered there
  onReference?: (a: Artifact) => void;
  extra?: ReactNode;
  // under: what goes between the bar and the page (a Canvas's own bar)
  under?: ReactNode;
  // below: what goes under the page (a Canvas's bar under its sheet)
  below?: ReactNode;
  // canvas: edited (its pen, S), a document's page written on
  canvas?: boolean;
  // zoomed: in its Canvas, of any kind: an Office file at its zoom
  zoomed?: boolean;
  // document: a document's file, read with its styles (S)
  document?: boolean;
  // onAsk: lines were handed to the agent (where no composer is on
  // screen, the chat is opened)
  onAsk?: () => void;
  // docTabs: the panel's tabs, the one shown with its ⋯ (17/12, Antonio:
  // an editor's; S: read or edited, one panel, the page's too)
  docTabs: (menu: ReactNode) => ReactNode;
}) {
  const { t } = useI18n();
  const [, setError] = useErrorNote();
  const view = useRef<HTMLDivElement>(null);
  const [confirmDialog, removeFile] = useDeleteFile(open);
  const [details, openDetails] = useDetails();
  // shown: looked at (12/12, the last opened first); not again as its
  // file changes under a run
  useEffect(() => seen(`/v1/artifacts/${enc(a.id)}`), [a.id]);
  const missing = a.state === "missing";
  const move = onMove ? moveItem(a, projects ?? [], t, onMove) : [];
  const bar: Partial<Record<ArtifactAction, CardMenuItem>> = {
    details: {
      icon: <PenLineIcon size={16} />,
      label: t("editDetails"),
      onClick: () => onChanged && openDetails(a, onChanged),
    },
    move: move[0] ?? { label: "", onClick: () => {} },
    reference: {
      icon: <AtSignIcon size={16} />,
      label: t("mention"), // the panel is a chat's
      onClick: () => onReference?.(a),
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
    details: !!onChanged,
    move: move.length > 0,
    reference: !!onReference,
    open,
    missing,
    remove: !!onDeleted,
  }).flatMap((x) => bar[x] ?? []);
  // the bar: its tabs, the one shown with its ⋯ (12/12, Antonio: the
  // icons were many), then its tools
  const barNode = (
    <div className="artifact-bar">
      <TabStrip shown={a.id}>
        {docTabs(
          <CardMenu
            label={t("menu")}
            className="page-menu artifact-bar-menu"
            tip={false}
            icon={<MoreIcon size={16} />}
            items={items}
          />,
        )}
      </TabStrip>
      <span className="bar-tools">{extra}</span>
    </div>
  );
  return (
    <div ref={view} className="artifact-view">
      {confirmDialog}
      {details}
      {barNode}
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
                document={document}
                canvas={zoomed}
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
const asItself = new Set(["image", "video", "audio", "pdf", "office", "file"]);

// Preview shows the file: a page in a sandbox of no origin, an email as
// the email it is (the server's page of it, in a sandbox that runs
// nothing), an image, a video, a sound or a PDF as itself, Markdown,
// Mermaid and SVG drawn, any other text as code (S, 19/12 night,
// Antonio: what is drawn is never shown as its code; its Canvas will).
export function Preview({
  a,
  document = false,
  canvas = false,
  onAsk,
  onLink,
}: {
  a: Artifact;
  // canvas: in its Canvas, an Office file zoomed
  canvas?: boolean;
  // document: a document's Markdown, read with its styles (S)
  document?: boolean;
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
      })
      .catch((e) => {
        if (!abort.signal.aborted) setError(message(e));
      });
    return () => abort.abort();
    // the file edited under the view (the agent at work): read again,
    // the view kept as it is (07/12)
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
        allow="microphone 'none'; camera 'none'; geolocation 'none'"
        src={content(a)}
        title={a.title}
      />
    );
  if (a.kind === "office")
    return (
      <OfficeView
        key={rev}
        src={content(a) + "?view"}
        title={a.title}
        name={a.path}
        canvas={canvas}
      />
    );
  if (a.kind === "file")
    return <p className="muted artifact-note">{t("noPreview")}</p>;
  // an email is someone else's HTML: no script, whatever its size (its
  // pictures in it make it large; 11/12: it said "No preview"); its head
  // is the app's, out of its reach. The page is kept while the file is
  // the same (v: its version).
  if (a.kind === "email")
    return (
      <div className="email-view">
        <EmailHeader key={rev} a={a} />
        <iframe
          key={rev}
          className="artifact-frame"
          sandbox=""
          allow="microphone 'none'; camera 'none'; geolocation 'none'"
          src={`${content(a)}?view&v=${enc(a.version ?? "")}`}
          title={a.title}
        />
      </div>
    );
  if (large)
    return <p className="muted artifact-note">{t("tooLargeToShow")}</p>;
  if (a.kind === "html")
    return (
      <iframe
        key={rev}
        ref={frame}
        className="artifact-frame"
        sandbox="allow-scripts allow-forms"
        allow="microphone 'none'; camera 'none'; geolocation 'none'"
        src={content(a) + "?view"}
        title={a.title}
      />
    );
  if (text === null)
    return <p className="muted artifact-note">{t("loading")}</p>;
  if (!previewed.has(a.kind))
    return (
      <NumberedCode
        a={a}
        text={text}
        language={a.language || codeLanguage(a.kind)}
        onAsk={onAsk}
      />
    );
  if (a.kind === "markdown")
    return document ? (
      <DocReader a={a} text={text} onLink={onLink} />
    ) : (
      <Markdown text={text} />
    );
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
      <CodeText text={text} language={language} />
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
