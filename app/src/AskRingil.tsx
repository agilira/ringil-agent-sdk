// AskRingil.tsx: Ask Ringil on the Artifacts page (13/12, Antonio): a round
// button over the artifact, as the chat buttons of web pages; clicked, a
// bar at the bottom takes a change described and sends it to an agent, in
// a new chat with the file attached. Nothing kept: a quick ask while
// looking, a long talk is the chat's. Not on code: there one asks from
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
  named = true,
  toggle,
  ready = true,
  onSend,
  onClose,
}: {
  // named: its name in it (not where the button that opened it says it,
  // a Canvas's: 18/12, Antonio)
  named?: boolean;
  // toggle: the button that opens it, which closes it too (a click on it
  // is not one away: 18/12, it closed and opened again)
  toggle?: () => HTMLElement | null | undefined;
  // ready: what is written can be sent (not yet: the send stays off)
  ready?: boolean;
  onSend: (text: string) => Promise<void>;
  // onClose: by: "keys" (Esc), "away" (a click elsewhere, which takes the
  // focus where it lands: never taken back from there, 18/12), "sent"
  onClose: (by: "keys" | "away" | "sent") => void;
}) {
  const { t } = useI18n();
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const [, setError] = useErrorNote();
  const field = useRef<HTMLTextAreaElement>(null);
  const bar = useRef<HTMLDivElement>(null);
  const close = useRef(onClose);
  close.current = onClose;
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
    document.addEventListener("pointerdown", away, true);
    window.addEventListener("blur", framed);
    return () => {
      document.removeEventListener("pointerdown", away, true);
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
    if (!text.trim() || sending || !ready) return;
    setSending(true);
    try {
      await onSend(text);
      onClose("sent");
    } catch (e) {
      setError(message(e));
      setSending(false);
    }
  };
  return (
    <div
      ref={bar}
      className="ask-bar"
      role="group"
      aria-label={t("askRingil")}
      onKeyDown={(e) => {
        if (e.key !== "Escape") return;
        e.stopPropagation();
        e.preventDefault();
        onClose("keys");
      }}
    >
      {named && (
        <span className="ask-bar-name">
          <MessagesIcon size={14} />
          {t("askRingil")}
        </span>
      )}
      <textarea
        ref={field}
        autoFocus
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
export function AskRingilButton({ onOpen }: { onOpen: () => void }) {
  const { t } = useI18n();
  const [corner, setCorner] = useKept("ringil.askCorner", corners, "br");
  // at: where it is while dragged, in its box; null, in its corner
  const [at, setAt] = useState<{ x: number; y: number } | null>(null);
  const press = useRef<{ x: number; y: number; drag: boolean } | null>(null);
  // dragged: the click that ends a drag opens nothing
  const dragged = useRef(false);
  const box = (el: HTMLElement) =>
    (el.offsetParent ?? el.parentElement)!.getBoundingClientRect();
  return (
    <button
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
        setAt({ x: e.clientX - r.left, y: e.clientY - r.top });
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
        else onOpen();
      }}
    >
      <MessagesIcon size={18} />
    </button>
  );
}
