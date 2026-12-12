import { Media } from "./Media";
import { VideoPlayer } from "./VideoPlayer";
import { useEffect, useRef, type ReactNode } from "react";
import { useI18n } from "./i18n";
import { ChevronLeftIcon, ChevronRightIcon, XIcon } from "./icons";

// Viewed is a media the viewer shows: its words, its kind (image, svg,
// video, audio) and where its bytes are.
export type Viewed = {
  id: string;
  title: string;
  name: string;
  kind: string;
  src: string;
  // its file's, when known: its place before it loads
  width?: number;
  height?: number;
  // a video's length, when known
  duration?: number;
  // poster: a video's kept frame, shown at once while it loads
  poster?: string;
};

// MediaViewer shows media on the whole screen, from the one clicked, the
// same for the chat's images and the gallery's (11/12): the arrows (and
// the keys) go to the one before and after; Esc or × closes it; tools are
// the media's ⋯, in the bar. A modal dialog: the page behind takes no
// focus, and the focus goes back where it was.
export function MediaViewer({
  items,
  at,
  onAt,
  onClose,
  tools,
  onShown,
}: {
  items: Viewed[];
  at: string;
  onAt: (id: string) => void;
  onClose: () => void;
  tools: (id: string) => ReactNode;
  // onShown: one was shown, looked at (12/12: the last opened first)
  onShown?: (id: string) => void;
}) {
  const { t } = useI18n();
  useEffect(() => onShown?.(at), [at]);
  const i = items.findIndex((m) => m.id === at);
  const m = items[i];
  const go = (step: number) => {
    const next = items[i + step];
    if (next) onAt(next.id);
  };
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = dialog.current;
    const opener = document.activeElement as HTMLElement | null;
    d?.showModal();
    // the focus on the viewer itself, not on its first button (11/12: its
    // first tool opened lit, as if chosen)
    d?.focus();
    return () => {
      d?.close();
      opener?.focus();
    };
  }, []);
  // one no longer there: nothing to show
  useEffect(() => {
    if (!m) onClose();
  }, [m, onClose]);
  return (
    <dialog
      ref={dialog}
      className="image-viewer"
      aria-label={m?.title}
      tabIndex={-1}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onKeyDown={(e) => {
        // the keys are the viewer's: not the page's behind it
        e.stopPropagation();
        // an open menu's keys are its own, a player's seek its own
        const el = e.target as Element;
        if (el.closest?.("details[open], video, audio, input")) return;
        if (e.key === "ArrowLeft") go(-1);
        if (e.key === "ArrowRight") go(1);
      }}
      onClick={(e) => {
        if (e.target !== e.currentTarget) return;
        // a menu open: the click closes it, not the viewer (audit 11/12)
        const menu = e.currentTarget.querySelector("details[open]");
        if (menu) (menu as HTMLDetailsElement).open = false;
        else onClose();
      }}
    >
      {m && (
        <>
          <div className="image-viewer-bar">
            <span className="image-viewer-name">{m.name}</span>
            {items.length > 1 && (
              <span className="image-viewer-count">
                {i + 1} / {items.length}
              </span>
            )}
            <span className="bar-tools">
              {tools(m.id)}
              <button
                type="button"
                className="bar-button"
                aria-label={t("close")}
                title={t("close")}
                onClick={onClose}
              >
                <XIcon size={16} />
              </button>
            </span>
          </div>
          {items.length > 1 && (
            <>
              {/* both stay, so the focus on one stays: the first has no
                  before, the last no after */}
              <button
                className="image-viewer-go before"
                aria-label={t("previousMedia")}
                title={t("previousMedia")}
                aria-disabled={i === 0}
                onClick={() => go(-1)}
              >
                <ChevronLeftIcon size={24} />
              </button>
              <button
                className="image-viewer-go after"
                aria-label={t("nextMedia")}
                title={t("nextMedia")}
                aria-disabled={i === items.length - 1}
                onClick={() => go(1)}
              >
                <ChevronRightIcon size={24} />
              </button>
            </>
          )}
          <Shown key={m.id} m={m} />
        </>
      )}
    </dialog>
  );
}

// shape is a video's, width over height: 16:9 not read.
const shape = (m: Viewed) =>
  m.width && m.height ? m.width / m.height : 16 / 9;

// Shown is the media itself: an image drawn, a video in the app's own
// player (12/12). A sound is never shown here: it plays where it is. Never played at once: in WebKitGTK a video with its sound,
// started as it opened, stuck on its first frame one time in two
// (11/12); played by its own button, every time.
function Shown({ m }: { m: Viewed }) {
  if (m.kind === "video")
    return (
      <VideoPlayer
        // the screen's height less the bar's, in its shape: the whole
        // video in sight, its controls on it
        style={{
          aspectRatio: String(shape(m)),
          width: `min(100%, calc((100vh - 80px) * ${shape(m)}))`,
        }}
        src={m.src}
        title={m.title}
        width={m.width}
        height={m.height}
        duration={m.duration}
        poster={m.poster}
        eager
      />
    );
  return (
    <Media
      kind="image"
      className="image-viewer-image"
      boxClassName="image-viewer-media"
      src={m.src}
      alt={m.title}
      width={m.width}
      height={m.height}
      eager
    />
  );
}
