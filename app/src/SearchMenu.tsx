// SearchMenu.tsx: a list to choose from, a search on top
//
// The projects' list of the sidebar (14/12), one for all who choose so
// (23/12, Antonio: the same, never a window): a context's library and
// gallery too. The words narrow it as they are written; arrows move from
// the search to the list, Esc or the arrow left go back.

import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { message } from "./api";
import { CheckIcon, SearchIcon } from "./icons";

export type Choice = { id: string; name: string; icon: ReactNode };

// placed is where the list goes for anchor: beside the menu it is a row
// of, else under it, their right sides in line; always inside the window.
function placed(anchor: HTMLElement, list: HTMLElement): CSSProperties {
  const at = anchor.getBoundingClientRect();
  const menu = anchor.closest(".picker-menu")?.getBoundingClientRect();
  const gap = 4;
  const edge = 8;
  const within = (v: number, size: number, room: number) =>
    Math.max(edge, Math.min(v, room - edge - size));
  const { offsetWidth: w, offsetHeight: h } = list;
  if (menu) {
    // at the right of the menu, which sits at the left; else at its left
    const right = menu.right + gap;
    const left = right + w <= innerWidth - edge ? right : menu.left - gap - w;
    return { left: Math.max(edge, left), top: within(at.top, h, innerHeight) };
  }
  const under = at.bottom + gap;
  const top = under + h <= innerHeight - edge ? under : at.top - gap - h;
  return {
    left: within(at.right - w, w, innerWidth),
    top: Math.max(edge, top),
  };
}

export function SearchMenu<C extends Choice>({
  id,
  label,
  search,
  none,
  find,
  chosen,
  many = false,
  anchor,
  onBack,
  onChosen,
}: {
  id: string;
  label: string;
  // search: the search field's words; none: said when nothing has them
  search: string;
  none: string;
  // find: what has the words, at once or from the server; another
  // function, the list is asked for again
  find: (words: string, signal: AbortSignal) => C[] | Promise<C[]>;
  chosen: (id: string) => boolean;
  // many: more than one is chosen, the list stays open
  many?: boolean;
  anchor: HTMLElement | null | undefined;
  onBack: () => void;
  onChosen: (c: C) => void;
}) {
  const list = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const [words, setWords] = useState("");
  const [place, setPlace] = useState<CSSProperties>({ visibility: "hidden" });
  // shown: none asked yet, undefined: nothing is said to be missing
  const [shown, setShown] = useState<C[]>();
  const [failed, setFailed] = useState("");
  // late: the answer to the words is not here yet; entered: Enter was
  // pressed meanwhile, for the first of it, never of the list before
  const late = useRef(false);
  const entered = useRef(false);
  const choosing = useRef(onChosen);
  choosing.current = onChosen;
  useLayoutEffect(() => {
    const ask = new AbortController();
    entered.current = false;
    const answer = (x: C[], error = "") => {
      if (ask.signal.aborted) return;
      late.current = false;
      setShown(x);
      setFailed(error);
      if (entered.current && x.length) choosing.current(x[0]);
      entered.current = false;
    };
    const got = find(words.trim(), ask.signal);
    if (Array.isArray(got)) answer(got);
    else {
      late.current = true;
      got.then(answer, (e) => answer([], message(e)));
    }
    return () => ask.abort();
  }, [words, find]);
  useLayoutEffect(() => {
    if (anchor && list.current) setPlace(placed(anchor, list.current));
  }, [anchor, shown]);
  // the search once the list is placed: a hidden field takes no focus
  const ready = place.visibility !== "hidden";
  useEffect(() => {
    if (ready) field.current?.focus();
  }, [ready]);
  function keys(e: KeyboardEvent) {
    const items = Array.from(
      list.current?.querySelectorAll<HTMLElement>("input, [role^=menuitem]") ??
        [],
    );
    const at = items.indexOf(document.activeElement as HTMLElement);
    const to = { ArrowDown: at + 1, ArrowUp: at - 1 }[e.key];
    const inSearch = document.activeElement === field.current;
    if (e.key === "Escape" || (e.key === "ArrowLeft" && !inSearch)) {
      e.preventDefault();
      e.stopPropagation();
      onBack();
    } else if (to !== undefined) {
      e.preventDefault();
      items[(to + items.length) % items.length]?.focus();
    } else if (e.key === "Enter" && inSearch) {
      e.preventDefault(); // never the form's around it
      if (late.current) entered.current = true;
      else if (shown?.length) onChosen(shown[0]);
    }
  }
  return (
    <div
      ref={list}
      id={id}
      className="picker-menu picker-side place-side"
      role="menu"
      tabIndex={-1} // a click on no row keeps the focus, and Esc, here
      aria-label={label}
      style={place}
      onKeyDown={keys}
    >
      <label className="place-search">
        <SearchIcon size={14} />
        <input
          ref={field}
          type="search"
          value={words}
          placeholder={search}
          aria-label={search}
          onChange={(e) => setWords(e.target.value)}
        />
      </label>
      {shown?.map((c) => (
        <button
          key={c.id}
          type="button"
          role={many ? "menuitemcheckbox" : "menuitemradio"}
          aria-checked={chosen(c.id)}
          onClick={() => onChosen(c)}
        >
          <span className="place-row">
            {c.icon}
            <span className="picker-title">{c.name}</span>
          </span>
          {chosen(c.id) && <CheckIcon size={16} />}
        </button>
      ))}
      {shown?.length === 0 && (
        <p className="picker-heading place-none">{failed || none}</p>
      )}
    </div>
  );
}
