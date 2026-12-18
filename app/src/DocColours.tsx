// DocColours.tsx: text and highlight colour pickers for a document's bar

import {
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent as ReactPointerEvent,
} from "react";
import { arrows } from "./DocPop";
import { readableInk } from "./docmd";
import { mixed } from "./docformat";
import { hexIn, hexOf, hsvOf, palette, type Hsv } from "./docpalette";
import { useI18n } from "./i18n";
import { CheckIcon } from "./icons";

// Paint is what a colour's box colours: the text, or its highlight
export type Paint = "color" | "background-color";

// Colours is a colour's box, the text's or its highlight's (18/12,
// Antonio: as his color-picker.png): two tabs. Colours: the page's own
// first (Default for the text, None for a highlight), then the ten
// (docpalette.ts), each its swatch and its name, the chosen text's
// checked. Custom: a shade's square, a hue's bar, its code.
export function Colours({
  what,
  now,
  ground,
  onPick,
  onTry,
}: {
  what: Paint;
  now: string;
  ground?: string;
  onPick: (what: Paint, colour: string) => void;
  onTry: (what: Paint, colour: string) => void;
}) {
  const { t } = useI18n();
  const of = (c: (typeof palette)[number]) =>
    what === "color" ? c.text : c.highlight;
  const rows = [
    {
      key: "none",
      label: t(what === "color" ? "docDefault" : "docNoColour"),
      colour: "",
    },
    ...palette.map((c) => ({ key: c.name, label: t(c.name), colour: of(c) })),
  ];
  const hit = rows.some((r) => r.colour === now);
  // a colour of its own (not the list's): its tab open
  const [tab, setTab] = useState<"list" | "custom">(
    hit || now === mixed ? "list" : "custom",
  );
  const tabs = useRef<HTMLDivElement>(null);
  // a tab's keys: the arrows to the other, open as it gets the focus
  const turn = (e: KeyboardEvent<HTMLElement>) => {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(e.key)) return;
    e.preventDefault();
    const to = tab === "list" ? "custom" : "list";
    setTab(e.key === "Home" ? "list" : e.key === "End" ? "custom" : to);
    requestAnimationFrame(() =>
      tabs.current
        ?.querySelector<HTMLElement>("[aria-selected='true']")
        ?.focus(),
    );
  };
  const start =
    /^#[0-9a-f]{6}$/i.test(now) && now !== mixed ? now : of(palette[6]);
  return (
    <div className={"doc-colours " + what}>
      <div
        ref={tabs}
        className="doc-tabs"
        role="tablist"
        aria-label={t(what === "color" ? "docColor" : "docHighlight")}
        onKeyDown={turn}
      >
        {(["list", "custom"] as const).map((k) => (
          <button
            key={k}
            type="button"
            role="tab"
            aria-selected={tab === k}
            tabIndex={tab === k ? 0 : -1}
            onClick={() => setTab(k)}
          >
            {t(k === "list" ? "docColours" : "docCustom")}
          </button>
        ))}
      </div>
      {tab === "list" ? (
        <div
          className="doc-colour-list"
          role="radiogroup"
          aria-label={t(what === "color" ? "docColor" : "docHighlight")}
          onKeyDown={arrows}
        >
          {rows.map((r, i) => {
            const on = r.colour === now;
            const first = on || (!hit && i === 0);
            return (
              <button
                type="button"
                role="radio"
                key={r.key}
                aria-checked={on}
                tabIndex={first ? 0 : -1}
                data-first={first || undefined}
                className="doc-colour-row"
                onClick={() => onPick(what, r.colour)}
              >
                <span
                  className={"doc-colour-dot" + (r.colour ? "" : " none")}
                  style={r.colour ? { background: r.colour } : undefined}
                />
                {r.label}
                {on && (
                  <span className="menu-check">
                    <CheckIcon size={16} />
                  </span>
                )}
              </button>
            );
          })}
        </div>
      ) : (
        <CustomColour
          start={start}
          now={now}
          // a text's colour its sheet or highlight would not show: said,
          // not put
          readable={
            what === "color"
              ? (c) => readableInk(c, ground ?? "#ffffff")
              : () => true
          }
          onTry={(c) => onTry(what, c)}
          onPick={(c) => onPick(what, c)}
        />
      )}
    </div>
  );
}

const clamp = (x: number) => Math.min(1, Math.max(0, x));

// CustomColour is a colour of one's own: the shade's square (saturation
// across, brightness up), the hue's bar, the code. On the text as one
// lets go (a drag, a key) or leaves the code; Enter in the code puts it
// and closes the box.
function CustomColour({
  start,
  now,
  readable,
  onTry,
  onPick,
}: {
  start: string;
  now: string;
  readable: (hex: string) => boolean;
  onTry: (hex: string) => void;
  onPick: (hex: string) => void;
}) {
  const { t } = useI18n();
  const [hsv, setHsvNow] = useState<Hsv>(() => hsvOf(start));
  const cur = useRef(hsv);
  const setHsv = (n: Hsv) => {
    cur.current = n;
    setHsvNow(n);
  };
  const hex = hexOf(hsv);
  // the code as it is being written, else the colour's
  const [field, setField] = useState<string | null>(null);
  const [bad, setBad] = useState(false);
  const tried = useRef(now.toLowerCase());
  const put = () => {
    const h = hexOf(cur.current);
    if (h === tried.current || !readable(h)) return;
    tried.current = h;
    onTry(h);
  };
  const [h, s, v] = hsv;
  // drag: a press on the square or the bar, followed to its release
  const drag =
    (at: (now: Hsv, x: number, y: number) => Hsv) =>
    (e: ReactPointerEvent<HTMLDivElement>) => {
      if (e.button !== 0) return;
      e.preventDefault();
      const el = e.currentTarget;
      el.focus();
      el.setPointerCapture(e.pointerId);
      const move = (ev: PointerEvent) => {
        const r = el.getBoundingClientRect();
        setHsv(
          at(
            cur.current,
            clamp((ev.clientX - r.left) / r.width),
            clamp((ev.clientY - r.top) / r.height),
          ),
        );
        setField(null);
        setBad(false);
      };
      move(e.nativeEvent);
      const up = () => {
        el.removeEventListener("pointermove", move);
        el.removeEventListener("pointerup", up);
        el.removeEventListener("pointercancel", up);
        put();
      };
      el.addEventListener("pointermove", move);
      el.addEventListener("pointerup", up);
      el.addEventListener("pointercancel", up);
    };
  // keys: the arrows a step (with Shift ten), the colour put as they let go
  const keys =
    (by: (now: Hsv, dx: number, dy: number) => Hsv) =>
    (e: KeyboardEvent<HTMLDivElement>) => {
      const d = e.shiftKey ? 10 : 1;
      const step = {
        ArrowLeft: [-d, 0],
        ArrowRight: [d, 0],
        ArrowUp: [0, d],
        ArrowDown: [0, -d],
      }[e.key];
      if (!step) return;
      e.preventDefault();
      setHsv(by(cur.current, step[0], step[1]));
      setField(null);
      setBad(false);
    };
  const done = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key.startsWith("Arrow")) put();
  };
  const pct = (x: number) => Math.round(x * 100) + "%";
  return (
    <div className="doc-custom">
      <div
        data-first
        className="doc-shade"
        role="slider"
        tabIndex={0}
        aria-label={t("docShade")}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(s * 100)}
        aria-valuetext={pct(s) + ", " + pct(v)}
        style={{ backgroundColor: `hsl(${h} 100% 50%)` }}
        onPointerDown={drag(([hh], x, y) => [hh, x, 1 - y])}
        onKeyDown={keys(([hh, ss, vv], dx, dy) => [
          hh,
          clamp(ss + dx / 100),
          clamp(vv + dy / 100),
        ])}
        onKeyUp={done}
      >
        <span
          className="doc-shade-thumb"
          style={{ left: pct(s), top: pct(1 - v), background: hex }}
        />
      </div>
      <div
        className="doc-hue"
        role="slider"
        tabIndex={0}
        aria-label={t("docHue")}
        aria-valuemin={0}
        aria-valuemax={360}
        aria-valuenow={Math.round(h)}
        onPointerDown={drag(([, ss, vv], x) => [x * 360, ss, vv])}
        onKeyDown={keys(([hh, ss, vv], dx, dy) => [
          Math.min(360, Math.max(0, hh + dx * 2 + dy * 2)),
          ss,
          vv,
        ])}
        onKeyUp={done}
      >
        <span
          className="doc-hue-thumb"
          style={{
            left: (h / 360) * 100 + "%",
            background: `hsl(${h} 100% 50%)`,
          }}
        />
      </div>
      <div className="doc-custom-code">
        <span className="doc-colour-dot" style={{ background: hex }} />
        <input
          type="text"
          aria-label={t("docColourCode")}
          aria-invalid={bad || undefined}
          spellCheck={false}
          autoComplete="off"
          value={field ?? hex.toUpperCase()}
          onChange={(e) => {
            const typed = e.target.value;
            setField(typed);
            setBad(false);
            const c = hexIn(typed);
            if (c) setHsv(hsvOf(c));
          }}
          onBlur={() => {
            if (field === null) return;
            if (hexIn(field)) {
              setField(null);
              put();
            } else setBad(true);
          }}
          onKeyDown={(e) => {
            if (e.key !== "Enter") return;
            e.preventDefault();
            const c = field === null ? hex : hexIn(field);
            if (!c) return setBad(true);
            if (!readable(c)) return;
            onPick(c);
          }}
        />
      </div>
      {!readable(hex) && (
        <p className="doc-custom-faint" role="status">
          {t("docColourFaint")}
        </p>
      )}
    </div>
  );
}
