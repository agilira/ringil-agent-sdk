// AskRingil.tsx: Ask Ringil, one bar wherever it is asked from (20/12,
// Antonio): the Canvas's, opened by its button under the sheet, and the
// Artifacts page's, a round button over the artifact, as the chat buttons
// of web pages, that grows into it where it sits. The change described goes
// to the chat the work was made in (S2). Not on code: there one asks from
// the lines.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useKept } from "./ListTools";
import { ArrowUpIcon, MessagesIcon } from "./icons";
import { useI18n } from "./i18n";
import { message } from "./api";
import { useErrorNote } from "./notify";

// maxAsk bounds an ask, in characters, as the chat's field would take it.
export const maxAsk = 16000;

// AskBar is the bar an ask is written in: it grows with its text, Enter
// sends (Shift+Enter a new line), Esc or a click anywhere else closes it,
// the page too (13/12, Antonio: once open, nothing closed it).
export function AskBar({
  from,
  toggle,
  ready = true,
  onSend,
  onClose,
}: {
  // from: the corner of the round button it grows out of, and back into
  // as it closes (the page's); none, it rises over the button that opened
  // it (the Canvas's)
  from?: Corner;
  // toggle: the button that opens it, which closes it too (a click on it
  // is not one away: 18/12, it closed and opened again)
  toggle?: () => HTMLElement | null | undefined;
  // ready: what is written can be sent (not yet: the send stays off)
  ready?: boolean;
  onSend: (text: string) => Promise<void>;
  // onClose: by: "keys" (Esc), "away" (a click elsewhere, which takes the
  // focus where it lands: never taken back from there, 18/12), "sent"
  onClose: (by: Closed) => void;
}) {
  const { t } = useI18n();
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  // leaving: closed, shrinking back into its button first (from)
  const [leaving, setLeaving] = useState<Closed | null>(null);
  const [, setError] = useErrorNote();
  const field = useRef<HTMLTextAreaElement>(null);
  const bar = useRef<HTMLDivElement>(null);
  const shut = (by: Closed) => {
    if (!from || reduced()) return onClose(by);
    setLeaving((l) => l ?? by);
  };
  const close = useRef(shut);
  close.current = shut;
  const toggleRef = useRef(toggle);
  toggleRef.current = toggle;
  useEffect(() => {
    const away = (e: PointerEvent) => {
      const at = e.target as Node;
      if (bar.current?.contains(at) || toggleRef.current?.()?.contains(at))
        return;
      close.current("away");
    };
    // a click in the page is its frame's: the window's focus goes there
    const framed = () =>
      setTimeout(() => {
        if (document.activeElement instanceof HTMLIFrameElement)
          close.current("away");
      });
    // Esc wherever the focus went while it is open (a click on its edge,
    // a second click on its button: audit 20/12), first, before the page
    // takes it to go back; never one a dialog or a menu has
    const keys = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      if (document.querySelector("dialog[open], details[open], [role=dialog]"))
        return;
      e.preventDefault();
      e.stopPropagation();
      close.current("keys");
    };
    document.addEventListener("pointerdown", away, true);
    document.addEventListener("keydown", keys, true);
    window.addEventListener("blur", framed);
    return () => {
      document.removeEventListener("pointerdown", away, true);
      document.removeEventListener("keydown", keys, true);
      window.removeEventListener("blur", framed);
    };
  }, []);
  useLayoutEffect(() => {
    const el = field.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = el.scrollHeight + "px";
  }, [text]);
  const send = async () => {
    // closing: nothing more sent (audit 20/12: Enter as it went back in)
    if (!text.trim() || sending || !ready || leaving) return;
    setSending(true);
    try {
      await onSend(text);
      shut("sent");
    } catch (e) {
      setError(message(e));
      setSending(false);
    }
  };
  return (
    <div
      ref={bar}
      className={
        "ask-bar" + (from ? " from-" + from : "") + (leaving ? " leaving" : "")
      }
      role="group"
      aria-label={t("askRingil")}
      // a press on its edge keeps the focus in its field
      onMouseDown={(e) => {
        if (e.target !== e.currentTarget) return;
        e.preventDefault();
        field.current?.focus();
      }}
      onAnimationEnd={(e) => {
        if (leaving && e.target === e.currentTarget) onClose(leaving);
      }}
    >
      <textarea
        ref={field}
        autoFocus
        readOnly={!!leaving}
        rows={1}
        value={text}
        maxLength={maxAsk}
        aria-label={t("describeChange")}
        placeholder={t("describeChange")}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key !== "Enter" || e.shiftKey || e.nativeEvent.isComposing)
            return;
          e.preventDefault();
          void send();
        }}
      />
      <button
        type="button"
        className="round"
        aria-label={t("sendToAgent")}
        disabled={!text.trim() || sending || !ready}
        onClick={() => void send()}
      >
        <ArrowUpIcon size={16} />
      </button>
    </div>
  );
}

// Closed is how the bar was closed: Esc, a click elsewhere (the focus
// stays where it went: 18/12), sent.
type Closed = "keys" | "away" | "sent";

// reduced: motion turned down; the bar opens and closes at once.
const reduced = () =>
  window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;

// corners are where Ask Ringil's round button sits over the artifact:
// bottom right first, as the chat buttons of the web pages (13/12)
export const corners = ["br", "bl", "tr", "tl"] as const;
export type Corner = (typeof corners)[number];

// nearestCorner is the corner of a box w×h nearest to x, y in it.
export function nearestCorner(
  x: number,
  y: number,
  w: number,
  h: number,
): Corner {
  return ((y < h / 2 ? "t" : "b") + (x < w / 2 ? "l" : "r")) as Corner;
}

// moved is how far a press goes before it is a drag, not a click, in px.
const moved = 6;

// AskRingilButton opens Ask Ringil: round, over the artifact; dragged, it
// goes to the corner nearest to where it is let go, kept the next time
// (13/12, Antonio: where it is in the way, it moves).
export function AskRingilButton({
  onOpen,
  focused = false,
}: {
  // onOpen: clicked, with its corner, where its bar grows from
  onOpen: (from: Corner) => void;
  // focused: the focus on it as it comes (its bar closed by Esc: back
  // where it was, audit 20/12)
  focused?: boolean;
}) {
  const { t } = useI18n();
  const self = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (focused) self.current?.focus({ preventScroll: true });
  }, [focused]);
  const [corner, setCorner] = useKept("ringil.askCorner", corners, "br");
  // at: where it is while dragged, in its box (w×h); null, in its corner
  const [at, setAt] = useState<{
    x: number;
    y: number;
    w: number;
    h: number;
  } | null>(null);
  // near: the corner it goes to if let go now
  const near = at && nearestCorner(at.x, at.y, at.w, at.h);
  const press = useRef<{ x: number; y: number; drag: boolean } | null>(null);
  // dragged: the click that ends a drag opens nothing
  const dragged = useRef(false);
  const box = (el: HTMLElement) =>
    (el.offsetParent ?? el.parentElement)!.getBoundingClientRect();
  return (
    <>
      {/* while dragged, where it can be let go: the corners, the nearest
          lit (20/12, Antonio: nobody knew it moved, nor where to) */}
      {at &&
        corners.map((c) => (
          <span
            key={c}
            className={"ask-spot " + c + (c === near ? " near" : "")}
            aria-hidden="true"
          >
            <MessagesIcon size={18} />
          </span>
        ))}
      <button
        ref={self}
        type="button"
        className={"ask-ringil " + corner + (at ? " dragged" : "")}
        aria-label={t("askRingil")}
        style={at ? { left: at.x - 22, top: at.y - 22 } : undefined}
        onPointerDown={(e) => {
          if (e.button !== 0) return;
          press.current = { x: e.clientX, y: e.clientY, drag: false };
          e.currentTarget.setPointerCapture(e.pointerId);
        }}
        onPointerMove={(e) => {
          const p = press.current;
          if (!p) return;
          if (!p.drag && Math.hypot(e.clientX - p.x, e.clientY - p.y) < moved)
            return;
          p.drag = true;
          const r = box(e.currentTarget);
          setAt({
            x: e.clientX - r.left,
            y: e.clientY - r.top,
            w: r.width,
            h: r.height,
          });
        }}
        onPointerUp={(e) => {
          const p = press.current;
          press.current = null;
          if (!p?.drag) return;
          dragged.current = true;
          const r = box(e.currentTarget);
          setCorner(
            nearestCorner(
              e.clientX - r.left,
              e.clientY - r.top,
              r.width,
              r.height,
            ),
          );
          setAt(null);
        }}
        onPointerCancel={() => {
          press.current = null;
          setAt(null);
        }}
        // a click opens (Enter too); one that ended a drag does not
        onClick={() => {
          if (dragged.current) dragged.current = false;
          else onOpen(corner);
        }}
      >
        <MessagesIcon size={18} />
        {/* what it is, in words, on the side with room (20/12, Antonio: a
          friend did not know what it was) */}
        <span className="ask-tip" aria-hidden="true">
          {t("askRingil")}
        </span>
      </button>
    </>
  );
}
