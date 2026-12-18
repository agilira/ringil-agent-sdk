// DocTextStyle.tsx: the text's styles and the document's typefaces,
// two tools of a document's bar
//
// The styles (¶, H1…): normal text and the three headings, each written
// as it looks, its keys beside it. The typeface (18/12, Antonio: the
// one in use seen on the bar, by its name, as Docs'): a box of three
// tabs, the body, the headings and code, opened on the one where the
// cursor is; each a typeface and a size, chosen in a list under its
// field. They are the document's style (docstylestore.ts): every
// paragraph of a kind takes them, never one by one; the main title's
// size sets the other titles' (sizesOf).

import {
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
  type Ref,
} from "react";
import { DocStyle, sizesOf, useDocStyle } from "./docstylestore";
import type { Fonts } from "./docstyle.gen";
import {
  faceOf,
  find,
  isLoaded,
  loadFamily,
  popularNames,
  previewOf,
  quoted,
  stack,
  useFontList,
  type FontFamily,
  type FontKind,
  type FontList,
} from "./docfonts";
import type { DocAt, DocStyle as BlockStyle } from "./docformat";
import { arrows } from "./DocPop";
import { useI18n, type Key } from "./i18n";
import { CheckIcon, ChevronDownIcon, FilterIcon, SearchIcon } from "./icons";

// mac: the keys said as the Mac says them
const mac = /Mac|iPhone|iPad/.test(navigator.platform);

// styleKeys is a style's shortcut as the system shows it: ⌥⌘1, Ctrl+Alt+1
export function styleKeys(n: number) {
  return mac ? `⌥⌘${n}` : `Ctrl+Alt+${n}`;
}

// the styles, each as it looks: its typeface (the headings' or the
// body's), its size in the list, its weight
const styles: {
  style: BlockStyle;
  label: Key;
  size: number;
  heading: boolean;
}[] = [
  { style: "normal", label: "docNormal", size: 14, heading: false },
  { style: "h1", label: "docH1", size: 20, heading: true },
  { style: "h2", label: "docH2", size: 17, heading: true },
  { style: "h3", label: "docH3", size: 15, heading: true },
];

// StyleList is the styles' box: each as it looks, the one at the cursor
// checked, its keys beside it.
export function StyleList({
  now,
  canStyle,
  onStyle,
}: {
  now: BlockStyle;
  canStyle: boolean;
  onStyle: (s: BlockStyle) => void;
}) {
  const { t } = useI18n();
  const fonts = useDocStyle().fonts ?? {};
  const list = useFontList();
  const face = (name = "") => stack(name, find(list, name)?.kind);
  return (
    <div
      className="doc-style-list"
      role="radiogroup"
      aria-label={t("docParagraph")}
      onKeyDown={arrows}
    >
      {styles.map((s, i) => {
        const on = now === s.style;
        return (
          <button
            type="button"
            role="radio"
            key={s.style}
            aria-checked={on}
            tabIndex={
              on || (!styles.some((x) => x.style === now) && i === 0) ? 0 : -1
            }
            data-first={on || undefined}
            disabled={!canStyle}
            className="doc-style-row"
            onClick={() => onStyle(s.style)}
          >
            <span
              className="doc-style-name"
              style={{
                fontFamily: face(s.heading ? fonts.headings : fonts.body),
                fontSize: s.size,
                fontWeight: s.heading ? 600 : 400,
              }}
            >
              {t(s.label)}
            </span>
            {on && (
              <span className="menu-check">
                <CheckIcon size={16} />
              </span>
            )}
            <span className="doc-style-keys">{styleKeys(i)}</span>
          </button>
        );
      })}
    </div>
  );
}

// Target is a kind of text with its typeface: the body, the headings,
// code
export type Target = "body" | "headings" | "code";
const targets: { target: Target; label: Key }[] = [
  { target: "body", label: "docBody" },
  { target: "headings", label: "docHeadings" },
  { target: "code", label: "docCode" },
];

// targetOf is the kind of text at the cursor: code's (a block, or a
// word of it), a heading's, else the body's.
export function targetOf(
  at: Pick<DocAt, "style" | "code" | "codeBlock">,
): Target {
  if (at.codeBlock || at.code) return "code";
  return at.style === "normal" ? "body" : "headings";
}

// the sizes each kind is offered, as Docs' list (within the style's
// bounds: docstyle/style.go)
const sizes: Record<Target, number[]> = {
  body: [8, 9, 10, 11, 12, 13, 14, 16, 18, 20, 24],
  headings: [12, 14, 16, 18, 20, 22, 24, 28, 32, 36, 40, 48],
  code: [8, 9, 10, 11, 12, 13, 14, 16, 18],
};

// the size each kind's field sets, in the style
const sizeKey = {
  body: "size",
  headings: "heading_size",
  code: "code_size",
} as const;

// FontBox is the typeface's box: a tab each for the body, the headings
// and code, opened on first; in each its typeface and its size.
export function FontBox({ first }: { first: Target }) {
  const { t } = useI18n();
  const [tab, setTab] = useState<Target>(first);
  const tabs = useRef<HTMLDivElement>(null);
  const turn = (e: KeyboardEvent<HTMLElement>) => {
    const i = targets.findIndex((x) => x.target === tab);
    const to = {
      ArrowLeft: (i + targets.length - 1) % targets.length,
      ArrowRight: (i + 1) % targets.length,
      Home: 0,
      End: targets.length - 1,
    }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    setTab(targets[to].target);
    requestAnimationFrame(() =>
      tabs.current
        ?.querySelector<HTMLElement>("[aria-selected='true']")
        ?.focus(),
    );
  };
  return (
    <div className="doc-font-box">
      <div
        ref={tabs}
        className="doc-tabs"
        role="tablist"
        aria-label={t("docFonts")}
        onKeyDown={turn}
      >
        {targets.map(({ target, label }) => (
          <button
            key={target}
            type="button"
            role="tab"
            aria-selected={tab === target}
            tabIndex={tab === target ? 0 : -1}
            data-first={tab === target || undefined}
            onClick={() => setTab(target)}
          >
            {t(label)}
          </button>
        ))}
      </div>
      <TypeTab key={tab} target={tab} />
    </div>
  );
}

// TypeTab is a kind's typeface and size, each a field that opens its
// list under it.
function TypeTab({ target }: { target: Target }) {
  const { t, language } = useI18n();
  const store = useContext(DocStyle);
  const fonts = useDocStyle().fonts ?? {};
  const list = useFontList();
  const [open, setOpen] = useState<"font" | "size" | null>(null);
  const fontField = useRef<HTMLButtonElement>(null);
  const sizeField = useRef<HTMLButtonElement>(null);
  const name = fonts[target] ?? "";
  const kind = target === "code" ? "mono" : find(list, name)?.kind;
  const size = sizesOf(fonts)[target === "headings" ? "h1" : target];
  const said = (n: number) =>
    new Intl.NumberFormat(language, { maximumFractionDigits: 1 }).format(n);
  // closed, the focus back on its field: Esc again closes the box
  // (audit 18/12: it was on the page's body, the box kept open)
  const close = (field: HTMLButtonElement | null) => {
    setOpen(null);
    field?.focus();
  };
  // a click elsewhere in the box closes the list (18/12, Antonio); its
  // field's own click toggles it
  useEffect(() => {
    if (!open) return;
    const away = (e: PointerEvent) => {
      const at = e.target instanceof Element ? e.target : null;
      if (at?.closest(".doc-drop, .doc-field")) return;
      setOpen(null);
    };
    document.addEventListener("pointerdown", away, true);
    return () => document.removeEventListener("pointerdown", away, true);
  }, [open]);
  // a typeface just chosen: a bar that shimmers until it is in, then its
  // name fades in (18/12, Antonio: never a jump)
  const [ready, setReady] = useState(true);
  const chosen = useRef(name);
  useEffect(() => {
    if (!name || isLoaded(list, name)) {
      setReady(true);
      return;
    }
    let gone = false;
    setReady(false);
    void loadFamily(list, name).then(() => !gone && setReady(true));
    return () => {
      gone = true;
    };
  }, [list, name]);
  return (
    <div className="doc-type-tab" role="tabpanel">
      <span className="doc-type-label" id={`doc-type-font-${target}`}>
        {t("docFonts")}
      </span>
      <Field
        ref={fontField}
        open={open === "font"}
        labelledBy={`doc-type-font-${target}`}
        onClick={() => setOpen((o) => (o === "font" ? null : "font"))}
      >
        {ready ? (
          <span
            key={name}
            className="doc-field-font"
            data-new={name !== chosen.current || undefined}
            style={{ fontFamily: stack(name, kind) }}
          >
            {name}
          </span>
        ) : (
          <span className="doc-field-wait" aria-label={name} />
        )}
      </Field>
      <span className="doc-type-label" id={`doc-type-size-${target}`}>
        {t(target === "headings" ? "docHeadingSize" : "docSize")}
      </span>
      <Field
        ref={sizeField}
        open={open === "size"}
        labelledBy={`doc-type-size-${target}`}
        onClick={() => setOpen((o) => (o === "size" ? null : "size"))}
      >
        <span className="doc-field-size">{said(size)} pt</span>
      </Field>
      {open === "font" && (
        <FontPicker
          target={target}
          fonts={fonts}
          list={list}
          under={fontField.current}
          onPick={(n) => {
            close(fontField.current);
            if (n !== name) void store?.set({ fonts: { [target]: n } });
          }}
          onClose={() => close(fontField.current)}
        />
      )}
      {open === "size" && (
        <SizeList
          // a main title never under the body
          sizes={sizes[target].filter(
            (n) => target !== "headings" || n >= sizesOf(fonts).body,
          )}
          now={size}
          said={said}
          under={sizeField.current}
          onPick={(n) => {
            close(sizeField.current);
            if (n !== size)
              void store?.set({ fonts: { [sizeKey[target]]: n } });
          }}
          onClose={() => close(sizeField.current)}
        />
      )}
    </div>
  );
}

// Field is a field that opens a list: its value, a chevron.
function Field({
  ref,
  open,
  labelledBy,
  onClick,
  children,
}: {
  ref: Ref<HTMLButtonElement>;
  open: boolean;
  labelledBy: string;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      ref={ref}
      type="button"
      className="doc-field"
      aria-haspopup="listbox"
      aria-expanded={open}
      aria-labelledby={labelledBy}
      data-on={open || undefined}
      onClick={onClick}
    >
      {children}
      <ChevronDownIcon size={14} />
    </button>
  );
}

// useDrop places a list under its field, inside the box: as tall as the
// window lets it, up to most.
function useDrop(under: HTMLElement | null, most: number) {
  // hidden until placed, already at its most: never laid out at its
  // whole length
  const [place, setPlace] = useState<CSSProperties>({
    visibility: "hidden",
    height: most,
  });
  useLayoutEffect(() => {
    if (!under) return;
    const r = under.getBoundingClientRect();
    setPlace({
      top: under.offsetTop + under.offsetHeight + 4,
      height: Math.max(160, Math.min(most, window.innerHeight - r.bottom - 16)),
    });
  }, [under, most]);
  return place;
}

// SizeList is the sizes' list, under its field: the one now checked;
// the arrows, Enter and Esc as a list's.
function SizeList({
  sizes,
  now,
  said,
  under,
  onPick,
  onClose,
}: {
  sizes: number[];
  now: number;
  said: (n: number) => string;
  under: HTMLElement | null;
  onPick: (n: number) => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const place = useDrop(under, sizes.length * 32 + 10);
  const box = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState(() =>
    Math.max(
      0,
      sizes.findIndex((n) => n >= now),
    ),
  );
  // the focus in it once placed: hidden, it takes none
  const placed = place.visibility !== "hidden";
  useEffect(() => {
    if (placed) box.current?.focus();
  }, [placed]);
  useEffect(() => {
    box.current
      ?.querySelector(`[data-i="${active}"]`)
      ?.scrollIntoView({ block: "nearest" });
  }, [active]);
  const keys = (e: KeyboardEvent<HTMLElement>) => {
    const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (step) {
      e.preventDefault();
      setActive((i) => Math.max(0, Math.min(sizes.length - 1, i + step)));
    } else if (e.key === "Home" || e.key === "End") {
      e.preventDefault();
      setActive(e.key === "Home" ? 0 : sizes.length - 1);
    } else if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      onPick(sizes[active]);
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      onClose();
    }
  };
  return (
    <div
      ref={box}
      className="doc-drop doc-size-list"
      role="listbox"
      aria-label={t("docSize")}
      aria-activedescendant={`doc-size-${active}`}
      tabIndex={0}
      style={place}
      onKeyDown={keys}
    >
      {sizes.map((n, i) => (
        <div
          key={n}
          id={`doc-size-${i}`}
          data-i={i}
          role="option"
          aria-selected={n === now}
          className="doc-drop-row"
          data-active={i === active || undefined}
          onPointerMove={() => setActive(i)}
          onClick={() => onPick(n)}
        >
          <span>{said(n)}</span>
          {n === now && (
            <span className="menu-check">
              <CheckIcon size={16} />
            </span>
          )}
        </div>
      ))}
    </div>
  );
}

// kinds: a list's filter, Google Fonts' own kinds (code: monospaced only)
const kinds: { kind: FontKind | ""; label: Key }[] = [
  { kind: "", label: "docKindAll" },
  { kind: "sans", label: "docKindSans" },
  { kind: "serif", label: "docKindSerif" },
  { kind: "mono", label: "docKindMono" },
  { kind: "display", label: "docKindDisplay" },
  { kind: "handwriting", label: "docKindHandwriting" },
];

// Row is a typeface's row; inDoc, one the document has (no check: they
// are all in use)
export type Row = { f: FontFamily; inDoc?: boolean };
export type Section = { heading: Key; rows: Row[] };

// Item is a line of the list: a section's heading or a typeface's row
// (n: its place among the rows)
type Item =
  { key: string; heading: Key } | { key: string; row: Row; n: number };

// most: the typefaces' list's height at most
const most = 460;

// rowHeight: every line's, a heading's too: the list draws only the
// ones in view (audit 18/12: all 2,000 at once held the page 2.3 s)
const rowHeight = 32;
const overscan = 6;

// FontPicker is the typefaces' list, under its field: a search, a filter
// by kind, then the sections; each row its name in itself, the chosen
// one checked. The focus stays in the search; the arrows move among the
// rows, Enter takes one, Esc closes the list.
function FontPicker({
  target,
  fonts,
  list,
  under,
  onPick,
  onClose,
}: {
  target: Target;
  fonts: Fonts;
  list: FontList | null;
  under: HTMLElement | null;
  onPick: (name: string) => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [query, setQuery] = useState("");
  const [kind, setKind] = useState<FontKind | "">("");
  const [filtering, setFiltering] = useState(false);
  const scroller = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const place = useDrop(under, most);
  const now = fonts[target] ?? "";
  const code = target === "code";
  const items = useMemo(() => {
    const out: Item[] = [];
    let n = 0;
    for (const s of sectionsOf(list, fonts, target, query, kind)) {
      if (query === "") out.push({ key: s.heading, heading: s.heading });
      for (const row of s.rows)
        out.push({ key: s.heading + "/" + row.f.name, row, n: n++ });
    }
    return out;
    // t: the same for the language shown
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [list, fonts, target, query, kind]);
  const rows = useMemo(
    () => items.filter((it): it is Extract<Item, { row: Row }> => "row" in it),
    [items],
  );
  // the row the arrows are on: the chosen one at first, else the first
  const [active, setActive] = useState(0);
  useEffect(() => {
    const i = rows.findIndex((it) => it.row.f.name === now);
    setActive(query === "" && i >= 0 ? i : 0);
    // a new list: its chosen one, or its first
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [rows]);
  const [top, setTop] = useState(0);
  useEffect(() => {
    setTop(0);
    if (scroller.current) scroller.current.scrollTop = 0;
  }, [query, kind]);
  // the lines drawn: as many as the list's room holds, its box's height
  // at most (never read back from the page: a layout of its own)
  const height = typeof place.height === "number" ? place.height : most;
  // the focus in the search once placed: hidden, it takes none
  const placed = place.visibility !== "hidden";
  useEffect(() => {
    if (placed) input.current?.focus();
  }, [placed]);
  // the active row in view
  const at = rows[active];
  const line = at ? items.indexOf(at) : -1;
  useEffect(() => {
    const el = scroller.current;
    if (!el || line < 0) return;
    const y = line * rowHeight;
    if (y < el.scrollTop) el.scrollTop = y;
    else if (y + rowHeight > el.scrollTop + el.clientHeight)
      el.scrollTop = y + rowHeight - el.clientHeight;
  }, [line]);
  const keys = (e: KeyboardEvent<HTMLElement>) => {
    // the filter's menu open: its keys are its own, Esc aside (audit
    // 18/12: Enter there took the list's row, the arrows moved it)
    if (filtering && e.key !== "Escape") return;
    const step = { ArrowDown: 1, ArrowUp: -1, PageDown: 8, PageUp: -8 }[e.key];
    if (step) {
      e.preventDefault();
      setActive((i) => Math.max(0, Math.min(rows.length - 1, i + step)));
    } else if (e.key === "Enter") {
      e.preventDefault();
      if (at) onPick(at.row.f.name);
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      if (filtering) {
        setFiltering(false);
        input.current?.focus();
      } else onClose();
    }
  };
  const scroll = Math.min(top, Math.max(0, items.length * rowHeight - height));
  const first = Math.max(0, Math.floor(scroll / rowHeight) - overscan);
  const last = Math.min(
    items.length,
    Math.ceil((scroll + height) / rowHeight) + overscan,
  );
  const label = t(targets.find((x) => x.target === target)!.label);
  return (
    <div
      className="doc-drop doc-font-picker"
      style={place}
      onKeyDown={keys}
      onPointerDown={(e) => {
        const at = e.target instanceof Element ? e.target : null;
        if (!at?.closest(".doc-font-kinds, .doc-font-filter"))
          setFiltering(false);
      }}
    >
      <label className="doc-font-search">
        <SearchIcon size={16} />
        <input
          ref={input}
          type="search"
          value={query}
          placeholder={t("docFontSearch")}
          aria-label={t("docFontSearch")}
          role="combobox"
          aria-expanded
          aria-controls={`doc-font-list-${target}`}
          aria-activedescendant={
            line >= 0 ? `doc-font-${target}-${line}` : undefined
          }
          onChange={(e) => setQuery(e.target.value)}
        />
        {!code && (
          <button
            type="button"
            className="doc-font-filter"
            aria-label={t("docFontKind")}
            aria-haspopup="menu"
            aria-expanded={filtering}
            data-on={kind !== "" || filtering || undefined}
            onClick={(e) => {
              e.preventDefault();
              setFiltering((f) => !f);
              requestAnimationFrame(() =>
                document
                  .querySelector<HTMLElement>(
                    ".doc-font-kinds [aria-checked='true']",
                  )
                  ?.focus(),
              );
            }}
          >
            <FilterIcon size={16} />
          </button>
        )}
      </label>
      {filtering && (
        <div
          className="doc-font-kinds"
          role="menu"
          aria-label={t("docFontKind")}
          onKeyDown={arrows}
        >
          {kinds.map((k) => (
            <button
              type="button"
              role="menuitemradio"
              key={k.kind}
              aria-checked={kind === k.kind}
              data-first={kind === k.kind || undefined}
              onClick={() => {
                setKind(k.kind);
                setFiltering(false);
                input.current?.focus();
              }}
            >
              {t(k.label)}
              {kind === k.kind && (
                <span className="menu-check">
                  <CheckIcon size={16} />
                </span>
              )}
            </button>
          ))}
        </div>
      )}
      <div
        ref={scroller}
        id={`doc-font-list-${target}`}
        className="doc-font-list"
        role="listbox"
        aria-label={label}
        onScroll={(e) => setTop(e.currentTarget.scrollTop)}
      >
        {!list ? (
          Array.from({ length: 9 }, (_, i) => (
            <span key={i} className="doc-font-skeleton" aria-hidden />
          ))
        ) : rows.length === 0 ? (
          <p className="doc-font-none">{t("docFontNone")}</p>
        ) : (
          <div
            className="doc-font-lines"
            style={{ height: items.length * rowHeight }}
          >
            {items.slice(first, last).map((it, i) => (
              <div
                key={it.key}
                className="doc-font-line"
                style={{ top: (first + i) * rowHeight }}
              >
                {"heading" in it ? (
                  <div
                    className="menu-heading"
                    data-rule={first + i > 0 || undefined}
                  >
                    {t(it.heading)}
                  </div>
                ) : (
                  <FontRow
                    id={`doc-font-${target}-${first + i}`}
                    row={it.row}
                    on={it.row.f.name === now}
                    active={it === at}
                    onHover={() => setActive(it.n)}
                    onPick={() => onPick(it.row.f.name)}
                  />
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

// sectionsOf is the list's sections, as Docs' (18/12, Antonio): the
// document's typefaces, the known ones (popularNames), the computer's,
// then all of Google's, these by name; a search, the matches alone, by
// name, those starting with it first.
export function sectionsOf(
  list: FontList | null,
  fonts: Fonts,
  target: Target,
  query: string,
  kind: FontKind | "",
): Section[] {
  if (!list) return [];
  const code = target === "code";
  const fits = (f: FontFamily) =>
    code ? f.kind === "mono" : !kind || f.kind === kind;
  const byName = (a: FontFamily, b: FontFamily) =>
    folded(a.name).localeCompare(folded(b.name));
  const rows = (fs: FontFamily[]) => fs.map((f) => ({ f }));
  const q = fold(query.trim());
  if (q) {
    // each name folded once (audit 18/12: folded in the sort, a key took
    // up to 441 ms); those starting with it first, the known ones first
    // among them (Roboto before Road Rage), then by name
    const rank = (f: FontFamily) => {
      const at = popularNames.indexOf(f.name);
      return (folded(f.name).startsWith(q) ? 0 : 1000) + (at < 0 ? 999 : at);
    };
    const hits = [...list.system, ...list.google]
      .filter((f) => fits(f) && folded(f.name).includes(q))
      .sort((a, b) => rank(a) - rank(b) || byName(a, b));
    return [{ heading: "docFontResults", rows: rows(hits) }];
  }
  const used = [
    ...new Set(
      targets.map(({ target: k }) => fonts[k]).filter((n): n is string => !!n),
    ),
  ];
  const inDoc = used.flatMap((name) => {
    const f = find(list, name) ?? {
      name,
      source: "system" as const,
      kind: code ? ("mono" as const) : undefined,
    };
    return fits(f) || name === fonts[target] ? [{ f, inDoc: true }] : [];
  });
  const known = new Set(popularNames);
  const popular = popularNames.flatMap((n) => {
    const f = find(list, n);
    return f && fits(f) ? [f] : [];
  });
  return [
    { heading: "docFontInDocument", rows: inDoc },
    { heading: "docFontPopular", rows: rows(popular) },
    {
      heading: "docFontComputer",
      rows: rows(list.system.filter(fits).sort(byName)),
    },
    {
      heading: "docFontAllGoogle",
      rows: rows(
        list.google.filter((f) => fits(f) && !known.has(f.name)).sort(byName),
      ),
    },
  ].filter((s) => s.rows.length > 0) as Section[];
}

// fold: a name as a search compares it, its case and accents aside
function fold(s: string) {
  return s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
}

// folded is a family's name folded, once for all
const foldedNames = new Map<string, string>();
function folded(name: string) {
  let f = foldedNames.get(name);
  if (f === undefined) foldedNames.set(name, (f = fold(name)));
  return f;
}

// settle: how long a row stays in view before its preview is asked for
// (audit 18/12: a fast scroll asked for 321 the eye never saw)
const settle = 200;

// FontRow is a typeface's row: its name in the app's type, faint, until
// its own face is in (Google's: its name alone, fetched once the row
// stays in view), then in itself, faded in (18/12, Antonio: the
// previews appear one by one, the list never empty). Not reached, the
// name stays in the app's type.
function FontRow({
  id,
  row,
  on,
  active,
  onHover,
  onPick,
}: {
  id: string;
  row: Row;
  on: boolean;
  active: boolean;
  onHover: () => void;
  onPick: () => void;
}) {
  const { f, inDoc } = row;
  const [face, setFace] = useState(() => faceOf(f));
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (face) return;
    let gone = false;
    const wait = setTimeout(() => {
      previewOf(f)
        .then((family) => !gone && setFace(family))
        .catch(() => !gone && setFailed(true));
    }, settle);
    return () => {
      gone = true;
      clearTimeout(wait);
    };
    // once, for its family
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [f.name]);
  return (
    <div
      id={id}
      role="option"
      aria-selected={on && !inDoc}
      className="doc-font-row"
      data-active={active || undefined}
      data-shown={face || failed ? true : undefined}
      onPointerMove={active ? undefined : onHover}
      onClick={onPick}
    >
      <span
        className="doc-font-name"
        style={
          face
            ? { fontFamily: `${quoted(face)}, "Google Sans", sans-serif` }
            : undefined
        }
      >
        {f.name}
      </span>
      {on && !inDoc && (
        <span className="menu-check">
          <CheckIcon size={16} />
        </span>
      )}
    </div>
  );
}
