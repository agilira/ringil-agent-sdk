import {
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";
import {
  FORMAT_ELEMENT_COMMAND,
  REDO_COMMAND,
  UNDO_COMMAND,
  type ElementFormatType,
} from "lexical";
import { INSERT_TABLE_COMMAND } from "@lexical/table";
import { fitGroups } from "./docbar";
import { DocBind, useDocAt } from "./docbind";
import {
  $insertRule,
  $removeLink,
  $setCodeBlock,
  $setColour,
  $setFormat,
  $setLink,
  $setList,
  $setQuote,
  $setStyle,
  can,
  linkHref,
  mixed,
  type DocAlign,
  type DocAt,
  type DocList,
  type DocStyle,
} from "./docformat";
import { palette } from "./docpalette";
import { shortcutText } from "./AppMenu";
import { useI18n, type Key } from "./i18n";
import { CardMenu, type CardMenuItem } from "./ConversationMenu";
import {
  AlignCenterIcon,
  AlignJustifyIcon,
  AlignLeftIcon,
  AlignRightIcon,
  BoldIcon,
  CalendarIcon,
  ChevronDownIcon,
  CodeIcon,
  ContentsIcon,
  DropdownIcon,
  FootnoteIcon,
  HashIcon,
  ImageIcon,
  ItalicIcon,
  LetterIcon,
  LinkBarIcon,
  ListChecksIcon,
  ListCollapseIcon,
  ListIcon,
  ListOrderedIcon,
  PilcrowIcon,
  Heading1Icon,
  Heading2Icon,
  Heading3Icon,
  Heading4Icon,
  Heading5Icon,
  Heading6Icon,
  MinusIcon,
  MoreIcon,
  PageBreakIcon,
  PlusIcon,
  QuoteIcon,
  RedoIcon,
  StrikeIcon,
  TableIcon,
  TextColorIcon,
  UnderlineIcon,
  UndoIcon,
  UnlinkIcon,
} from "./icons";

// DocToolbar is a document's bar in its Canvas (F3, 16/12, Antonio): at
// the top as Google Docs', in our look; the person makes the skeleton,
// the agent makes it fine, so the bar has what a skeleton needs.
//
// It acts on the page through its binding (docbind.ts) and shows what is
// at the person's place: the paragraph's style, the marks lit, the
// alignment, the list; a tool is off where the Markdown would not keep
// what it does (docformat.can). Fonts and size are the document's style
// (F6), the pages' numbers and breaks the pages' (F4), the image, the
// contents, the footnote, the date and the chips theirs to come: shown,
// not wired yet (17/12, Antonio: not taken away to be put back).
export function DocToolbar() {
  const { t } = useI18n();
  const bind = useContext(DocBind);
  const at = useDocAt();
  const ok = can(at);
  // pop: the colours, the link's or the table's box open, under the tool
  // that opened it (the ⋯ when from its menu)
  const [pop, setPop] = useState<{ kind: Pop; anchor: HTMLElement } | null>(
    null,
  );
  const more = useRef<HTMLSpanElement>(null);
  const none = () => {};
  // act: f on the page at the person's place, then back to writing there
  const act = (f: () => void) => {
    const editor = bind?.editor();
    if (!editor) return;
    editor.update(f);
    editor.focus();
  };
  const align = (a: DocAlign) => {
    const editor = bind?.editor();
    if (!editor) return;
    editor.dispatchCommand(
      FORMAT_ELEMENT_COMMAND,
      (a || "left") as ElementFormatType,
    );
    editor.focus();
  };
  const step = (back: boolean) => {
    const editor = bind?.editor();
    if (!editor) return;
    editor.dispatchCommand(back ? UNDO_COMMAND : REDO_COMMAND, undefined);
    editor.focus();
  };
  const open = (kind: Pop, anchor: HTMLElement | null | undefined) => {
    if (anchor) setPop((p) => (p?.kind === kind ? null : { kind, anchor }));
  };
  const fromMore = (kind: Pop) => () =>
    open(kind, more.current?.querySelector("summary"));
  const item = (label: Key, icon?: ReactNode): CardMenuItem => ({
    label: t(label),
    icon,
    onClick: none,
  });

  // the styles: a sign each (¶, H1…), the face of the menu; in it, the
  // sign and the name in words (17/12, Antonio)
  const signOf: Record<DocStyle, (p: { size?: number }) => ReactNode> = {
    normal: PilcrowIcon,
    h1: Heading1Icon,
    h2: Heading2Icon,
    h3: Heading3Icon,
    h4: Heading4Icon,
    h5: Heading5Icon,
    h6: Heading6Icon,
  };
  const styles: { style: DocStyle; label: Key }[] = [
    { style: "normal", label: "docNormal" },
    { style: "h1", label: "docH1" },
    { style: "h2", label: "docH2" },
    { style: "h3", label: "docH3" },
  ];
  const styleItems = styles.map((s) => ({
    ...item(s.label, signOf[s.style]({ size: 16 })),
    checked: at.style === s.style,
    disabled: !ok.style,
    onClick: () => act(() => $setStyle(s.style)),
  }));
  const StyleSign = signOf[at.style];
  const aligns: { align: DocAlign; label: Key; icon: ReactNode }[] = [
    { align: "", label: "docAlignLeft", icon: <AlignLeftIcon size={16} /> },
    {
      align: "center",
      label: "docAlignCenter",
      icon: <AlignCenterIcon size={16} />,
    },
    {
      align: "right",
      label: "docAlignRight",
      icon: <AlignRightIcon size={16} />,
    },
    {
      align: "justify",
      label: "docAlignJustify",
      icon: <AlignJustifyIcon size={16} />,
    },
  ];
  const alignItems = aligns.map((a) => ({
    ...item(a.label, a.icon),
    checked: at.align === a.align,
    disabled: !ok.align,
    onClick: () => align(a.align),
  }));
  const AlignFace = {
    "": AlignLeftIcon,
    center: AlignCenterIcon,
    right: AlignRightIcon,
    justify: AlignJustifyIcon,
  }[at.align];
  const lists: { list: Exclude<DocList, "">; label: Key; icon: ReactNode }[] = [
    { list: "bullet", label: "docBullet", icon: <ListIcon size={16} /> },
    {
      list: "number",
      label: "docNumbered",
      icon: <ListOrderedIcon size={16} />,
    },
    {
      list: "check",
      label: "docChecklist",
      icon: <ListChecksIcon size={16} />,
    },
  ];
  const listItems = [
    ...lists.map((l) => ({
      ...item(l.label, l.icon),
      checked: at.list === l.list,
      toggle: true,
      disabled: !ok.list,
      onClick: () => act(() => $setList(l.list, at.list)),
    })),
    item("docToggle", <ListCollapseIcon size={16} />),
  ];
  const insertItems = [
    {
      ...item("docQuote", <QuoteIcon size={16} />),
      checked: at.quote,
      toggle: true,
      disabled: !ok.block,
      onClick: () => act(() => $setQuote(at.quote)),
    },
    {
      ...item("docCodeBlock", <CodeIcon size={16} />),
      checked: at.codeBlock,
      toggle: true,
      disabled: !ok.block,
      onClick: () => act(() => $setCodeBlock(at.codeBlock)),
    },
    {
      ...item("docDivider", <MinusIcon size={16} />),
      disabled: !ok.block,
      onClick: () => act($insertRule),
    },
    item("docContents", <ContentsIcon size={16} />),
    item("docDropdown", <DropdownIcon size={16} />),
    item("docDate", <CalendarIcon size={16} />),
    item("docFootnote", <FootnoteIcon size={16} />),
  ];
  const mark = (
    label: Key,
    format: "bold" | "italic" | "underline" | "strikethrough" | "code",
    on: boolean,
    icon: ReactNode,
  ): CardMenuItem => ({
    ...item(label, icon),
    disabled: !ok.marks,
    onClick: () => act(() => $setFormat(format)),
    // lit as on the bar
    checked: on,
    toggle: true,
  });
  const fontItems = [
    item("docFontAll"),
    item("docFontHeadings"),
    item("docFontBody"),
  ];
  // the groups, in the order people know from Google Docs and Word (17/12,
  // Antonio): style, font, size; bold, italic, underline, colour; link,
  // image; alignment, lists, insert; the rest in the ⋯. What does not fit
  // goes into the ⋯ from the last group, under its name there.
  // joined: no line before it (the font's size, after the font)
  const groups: {
    tools: ReactNode;
    more: Section[];
    joined?: boolean;
  }[] = [
    {
      tools: (
        <>
          <Tool
            label={t("docBack")}
            keys={shortcutText("Z", false)}
            disabled={!at.canUndo}
            onClick={() => step(true)}
          >
            <UndoIcon size={18} />
          </Tool>
          <Tool
            label={t("docForward")}
            keys={shortcutText("Z", true)}
            disabled={!at.canRedo}
            onClick={() => step(false)}
          >
            <RedoIcon size={18} />
          </Tool>
        </>
      ),
      more: [],
    },
    {
      tools: (
        <Menu
          label={t("docParagraph")}
          disabled={!ok.style}
          face={<StyleSign size={18} />}
          items={styleItems}
        />
      ),
      more: [{ heading: t("docParagraph"), items: styleItems }],
    },
    {
      tools: (
        <Menu
          label={t("docFonts")}
          wide
          // a fixed box, a long name cut with its dots, as Docs' (17/12,
          // Antonio): the bar never moves with the name
          face={<span className="doc-face doc-face-font">Google Sans</span>}
          items={fontItems}
        />
      ),
      more: [{ heading: t("docFonts"), items: fontItems }],
    },
    {
      joined: true,
      tools: (
        <span className="doc-size" role="group" aria-label={t("docSize")}>
          <Tool
            label={t("docSizeLess")}
            keys={shortcutText(",", true)}
            onClick={none}
          >
            <MinusIcon size={16} />
          </Tool>
          <span className="doc-size-value">11</span>
          <Tool
            label={t("docSizeMore")}
            keys={shortcutText(".", true)}
            onClick={none}
          >
            <PlusIcon size={16} />
          </Tool>
        </span>
      ),
      more: [
        {
          heading: t("docSize"),
          items: [
            item("docSizeLess", <MinusIcon size={16} />),
            item("docSizeMore", <PlusIcon size={16} />),
          ],
        },
      ],
    },
    {
      tools: (
        <>
          <Tool
            label={t("docBold")}
            keys={shortcutText("B", false)}
            on={at.bold}
            disabled={!ok.marks}
            onClick={() => act(() => $setFormat("bold"))}
          >
            <BoldIcon size={18} />
          </Tool>
          <Tool
            label={t("docItalic")}
            keys={shortcutText("I", false)}
            on={at.italic}
            disabled={!ok.marks}
            onClick={() => act(() => $setFormat("italic"))}
          >
            <ItalicIcon size={18} />
          </Tool>
          <Tool
            label={t("docUnderline")}
            keys={shortcutText("U", false)}
            on={at.underline}
            disabled={!ok.marks}
            onClick={() => act(() => $setFormat("underline"))}
          >
            <UnderlineIcon size={18} />
          </Tool>
          <Tool
            label={t("docColor")}
            opens
            open={pop?.kind === "colour"}
            disabled={!ok.marks}
            onClick={(e) => open("colour", e.currentTarget)}
          >
            <span className="doc-colour-face">
              <LetterIcon size={18} />
              <span
                className="doc-colour-line"
                style={
                  at.color && at.color !== mixed
                    ? { background: at.color }
                    : undefined
                }
              />
            </span>
          </Tool>
        </>
      ),
      more: [
        {
          heading: t("docColorText"),
          items: [
            mark("docBold", "bold", at.bold, <BoldIcon size={16} />),
            mark("docItalic", "italic", at.italic, <ItalicIcon size={16} />),
            mark(
              "docUnderline",
              "underline",
              at.underline,
              <UnderlineIcon size={16} />,
            ),
            {
              ...item("docColor", <TextColorIcon size={16} />),
              disabled: !ok.marks,
              onClick: fromMore("colour"),
            },
          ],
        },
      ],
    },
    {
      tools: (
        <>
          <Tool
            label={t("docLink")}
            // no keys: Ctrl+K is the app's search, everywhere (17/12)
            opens
            open={pop?.kind === "link"}
            on={!!at.link}
            disabled={!ok.link}
            onClick={(e) => open("link", e.currentTarget)}
          >
            <LinkBarIcon size={18} />
          </Tool>
          <Tool label={t("docMedia")} onClick={none}>
            <ImageIcon size={18} />
          </Tool>
        </>
      ),
      more: [
        {
          heading: t("docInsert"),
          items: [
            {
              ...item("docLink", <LinkBarIcon size={16} />),
              disabled: !ok.link,
              onClick: fromMore("link"),
            },
            item("docMedia", <ImageIcon size={16} />),
          ],
        },
      ],
    },
    {
      tools: (
        <>
          <Menu
            label={t("docAlign")}
            disabled={!ok.align}
            face={<AlignFace size={18} />}
            items={alignItems}
          />
          <Menu
            label={t("docLists")}
            disabled={!ok.list}
            face={<ListIcon size={18} />}
            items={listItems}
          />
          <Menu
            label={t("docInsert")}
            face={<PlusIcon size={18} />}
            items={insertItems}
          />
        </>
      ),
      more: [
        { heading: t("docAlign"), items: alignItems },
        { heading: t("docLists"), items: listItems },
        { heading: t("docInsert"), items: insertItems },
      ],
    },
  ];
  // shown: how many groups fit, from the first
  const tools = useRef<HTMLDivElement>(null);
  const [shown, setShown] = useState(groups.length);
  useLayoutEffect(() => {
    const box = tools.current;
    if (!box) return;
    const fit = () => {
      // every group measured as it is now, the hidden ones too (laid
      // out out of the row, unseen): a font come late or another language
      // changes them (audit 17/12); fractions kept, rounded up, so a
      // group is never cut by a pixel
      const width = (el: Element | null) => {
        if (!el) return 0;
        const c = getComputedStyle(el); // its margins too (a joined one's)
        return Math.ceil(
          el.getBoundingClientRect().width +
            parseFloat(c.marginLeft) +
            parseFloat(c.marginRight),
        );
      };
      const widths = [...box.querySelectorAll(".doc-group")].map(width);
      const moreWidth = width(box.querySelector(".doc-more"));
      const room = Math.floor(box.getBoundingClientRect().width);
      // the steps always; the ⋯ always reached (audit 17/12: three kept
      // put it past the edge in a narrow panel)
      setShown(fitGroups(widths, room - moreWidth, 0, 1));
    };
    fit();
    const watch = new ResizeObserver(fit);
    watch.observe(box);
    box.querySelectorAll(".doc-group").forEach((g) => watch.observe(g));
    return () => watch.disconnect();
  }, []);
  const moreItems = [
    ...flat(groups.slice(shown).flatMap((g) => g.more)),
    ...flat([
      {
        heading: shown < groups.length ? t("docMore") : undefined,
        items: [
          {
            ...item("docTable", <TableIcon size={16} />),
            disabled: !ok.block,
            onClick: fromMore("table"),
          },
          item("docPageNumbers", <HashIcon size={16} />),
          item("docPageBreak", <PageBreakIcon size={16} />),
          mark(
            "docStrike",
            "strikethrough",
            at.strike,
            <StrikeIcon size={16} />,
          ),
          mark("docInlineCode", "code", at.code, <CodeIcon size={16} />),
        ],
      },
    ]),
  ];
  const close = (back: boolean) => {
    const was = pop;
    setPop(null);
    if (back) was?.anchor.focus();
  };
  // the sheet's middle: the page's scrollbar takes room at its right, so
  // the bar takes as much (--doc-gutter) and its tools stand centred over
  // the sheet (17/12, Antonio: at the left they looked lost, maximised)
  const bar = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = bar.current;
    const body = el
      ?.closest(".artifact-view")
      ?.querySelector<HTMLElement>(".artifact-body");
    if (!el || !body) return;
    const gutter = () =>
      el.style.setProperty(
        "--doc-gutter",
        body.offsetWidth - body.clientWidth + "px",
      );
    gutter();
    const watch = new ResizeObserver(gutter);
    watch.observe(body);
    if (body.firstElementChild) watch.observe(body.firstElementChild);
    return () => watch.disconnect();
  }, []);
  // F10 from the page: the bar's first tool, as Word's (Alt+F10 is the
  // window's maximise on GNOME); in the bar the arrows go tool to tool,
  // Esc back to the page where the person was (17/12, Antonio)
  useEffect(() => {
    const view = bar.current?.closest(".artifact-view");
    const key = (e: globalThis.KeyboardEvent) => {
      if (e.key !== "F10" || e.ctrlKey || e.metaKey || e.shiftKey) return;
      if (!(e.target instanceof Node) || !view?.contains(e.target)) return;
      if (!(e.target as Element).closest?.(".doc-page")) return;
      e.preventDefault();
      reachable(bar.current)[0]?.focus();
    };
    window.addEventListener("keydown", key, true);
    return () => window.removeEventListener("keydown", key, true);
  }, []);
  const toolKeys = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.defaultPrevented) return;
    const target = e.target as HTMLElement;
    const sideways = ["ArrowLeft", "ArrowRight", "Home", "End"];
    // in a menu, a box: its keys theirs; but never WebKit's own move of
    // the page's chosen text, which takes the focus there with it (audit
    // 17/12: → in the Styles menu emptied the choice, the menu left open)
    if (target.closest(".menu, details[open]")) {
      if (sideways.includes(e.key)) e.preventDefault();
      return;
    }
    if (e.key === "Escape" || e.key === "F10") {
      e.preventDefault();
      bind?.editor()?.focus();
      return;
    }
    const step = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (!step && e.key !== "Home" && e.key !== "End") return;
    const all = reachable(bar.current);
    const at = all.indexOf(target);
    if (at < 0) return;
    e.preventDefault();
    const to =
      e.key === "Home"
        ? 0
        : e.key === "End"
          ? all.length - 1
          : (at + step! + all.length) % all.length;
    all[to]?.focus();
  };
  return (
    <div
      ref={bar}
      className="doc-toolbar"
      role="toolbar"
      aria-label={t("docToolbar")}
      aria-keyshortcuts="F10"
      onKeyDown={toolKeys}
    >
      <div ref={tools} className="doc-tools">
        {groups.map((g, i) => (
          <span
            key={i}
            className={"doc-group" + (g.joined ? " joined" : "")}
            // out of the row, unseen, still measured (audit 17/12)
            aria-hidden={i >= shown || undefined}
            inert={i >= shown || undefined}
            data-off={i >= shown || undefined}
          >
            {g.tools}
          </span>
        ))}
        <span ref={more} className="doc-more">
          <Menu
            label={t("docMore")}
            bare
            face={<MoreIcon size={18} />}
            items={moreItems}
          />
        </span>
      </div>
      {pop?.kind === "colour" && (
        <Pop anchor={pop.anchor} label={t("docColor")} onClose={close}>
          <Colours
            at={at}
            onPick={(what, colour) => {
              setPop(null);
              act(() => $setColour(what, colour));
            }}
          />
        </Pop>
      )}
      {pop?.kind === "link" && (
        <Pop anchor={pop.anchor} label={t("docLink")} onClose={close}>
          <LinkForm
            at={at}
            onApply={(href, text) => {
              setPop(null);
              act(() => $setLink(href, text));
            }}
            onRemove={() => {
              setPop(null);
              act($removeLink);
            }}
          />
        </Pop>
      )}
      {pop?.kind === "table" && (
        <Pop anchor={pop.anchor} label={t("docTable")} onClose={close}>
          <TableGrid
            onPick={(columns, rows) => {
              setPop(null);
              const editor = bind?.editor();
              if (!editor) return;
              editor.dispatchCommand(INSERT_TABLE_COMMAND, {
                columns: String(columns),
                rows: String(rows),
                // GitHub's table has its first row for the heads
                includeHeaders: { rows: true, columns: false },
              });
              editor.focus();
            }}
          />
        </Pop>
      )}
    </div>
  );
}

type Pop = "colour" | "link" | "table";

// reachable are the bar's tools the keys go to: the ones shown and on
function reachable(bar: HTMLElement | null): HTMLElement[] {
  if (!bar) return [];
  return [
    ...bar.querySelectorAll<HTMLElement>(
      ".doc-group:not([data-off]) :is(button.doc-tool, .doc-menu > summary), .doc-more > .doc-menu > summary",
    ),
  ].filter(
    (el) =>
      !(el as HTMLButtonElement).disabled &&
      el.getAttribute("aria-disabled") !== "true" &&
      !el.closest(".menu"),
  );
}

// Section is a group's tools in the ⋯, under its name
type Section = { heading?: string; items: CardMenuItem[] };

// flat makes sections a menu's items, one name said once: the link and
// the image join the Insert's when both are in the ⋯
function flat(sections: Section[]): CardMenuItem[] {
  const joined: Section[] = [];
  for (const s of sections) {
    const same = s.heading && joined.find((j) => j.heading === s.heading);
    if (same) same.items = [...same.items, ...s.items];
    else joined.push({ heading: s.heading, items: [...s.items] });
  }
  return joined.flatMap((s) =>
    s.items.map((it, i) => (i === 0 ? { ...it, heading: s.heading } : it)),
  );
}

// Tool is one of the bar's buttons: its name and its keys in our
// tooltip, as Docs' (17/12, Antonio: the bar's tools want them). on: lit,
// what it does is so where the person writes; a click keeps the place
// on the page (the press does not take the focus from it).
function Tool({
  label,
  keys,
  on,
  opens = false,
  open,
  disabled = false,
  onClick,
  children,
}: {
  label: string;
  keys?: string;
  on?: boolean;
  opens?: boolean;
  open?: boolean;
  disabled?: boolean;
  onClick: (e: React.MouseEvent<HTMLButtonElement>) => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      className="doc-tool"
      aria-label={label}
      aria-pressed={on === undefined || opens ? undefined : on}
      aria-haspopup={opens ? "dialog" : undefined}
      aria-expanded={opens ? !!open : undefined}
      data-on={on || undefined}
      data-tip={label}
      data-tip-keys={keys}
      disabled={disabled}
      onMouseDown={(e) => e.preventDefault()}
      onClick={onClick}
    >
      {children}
    </button>
  );
}

// Menu is a tool that opens a menu: its face, then a small chevron (none
// on the ⋯), as Docs'.
function Menu({
  label,
  face,
  items,
  wide = false,
  bare = false,
  disabled = false,
}: {
  label: string;
  face: ReactNode;
  items: CardMenuItem[];
  wide?: boolean;
  bare?: boolean;
  disabled?: boolean;
}) {
  return (
    <CardMenu
      label={label}
      disabled={disabled}
      className={"doc-menu" + (wide ? " wide" : "")}
      icon={
        <>
          {face}
          {!bare && <ChevronDownIcon size={12} />}
        </>
      }
      items={items}
    />
  );
}

// Pop is a box under a tool (the colours, a link's, a table's size), as
// the app's menus: placed where it is seen whole, closed by a click
// elsewhere, a scroll or Esc (the focus back on its tool then).
function Pop({
  anchor,
  label,
  onClose,
  children,
}: {
  anchor: HTMLElement;
  label: string;
  onClose: (back: boolean) => void;
  children: ReactNode;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ visibility: "hidden" });
  const closeRef = useRef(onClose);
  closeRef.current = onClose;
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const a = anchor.getBoundingClientRect();
    const w = el.offsetWidth;
    const h = el.offsetHeight;
    const gap = 6;
    const edge = 8;
    // under the tool, its left with the tool's, as Docs'
    const left = a.left + w <= window.innerWidth - edge ? a.left : a.right - w;
    const below = a.bottom + gap + h <= window.innerHeight - edge;
    const top =
      below || a.top - gap - h < edge ? a.bottom + gap : a.top - gap - h;
    setPlace({
      top: Math.max(edge, Math.min(top, window.innerHeight - edge - h)),
      left: Math.max(edge, Math.min(left, window.innerWidth - edge - w)),
    });
  }, [anchor]);
  // the focus in it once it is placed (hidden until then: a hidden field
  // takes no focus), on what it marks data-first, else its first control
  const placed = place.visibility !== "hidden";
  useEffect(() => {
    if (!placed) return;
    const el = box.current;
    (
      el?.querySelector<HTMLElement>("[data-first]") ??
      el?.querySelector<HTMLElement>("input, button, [tabindex='0']")
    )?.focus();
  }, [placed]);
  useEffect(() => {
    const inside = (e: Event) =>
      e.target instanceof Node &&
      (box.current?.contains(e.target) || anchor.contains(e.target));
    const away = (e: Event) => {
      if (!inside(e)) closeRef.current(false);
    };
    const moved = (e: Event) => {
      if (!(e.target instanceof Node && box.current?.contains(e.target)))
        closeRef.current(false);
    };
    document.addEventListener("pointerdown", away, true);
    window.addEventListener("scroll", moved, true);
    window.addEventListener("resize", moved);
    return () => {
      document.removeEventListener("pointerdown", away, true);
      window.removeEventListener("scroll", moved, true);
      window.removeEventListener("resize", moved);
    };
  }, [anchor]);
  return createPortal(
    <div
      ref={box}
      role="dialog"
      aria-label={label}
      className="menu placed doc-pop"
      style={place}
      onKeyDown={(e) => {
        if (e.key !== "Escape") return;
        e.preventDefault();
        e.stopPropagation();
        closeRef.current(true);
      }}
    >
      {children}
    </div>,
    document.body,
  );
}

// arrows moves the focus among a row of swatches with the arrow keys, the
// row's ends joined (a radio group's keys)
function arrows(e: KeyboardEvent<HTMLElement>) {
  const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[
    e.key
  ];
  if (!step) return;
  e.preventDefault();
  const all = [...e.currentTarget.querySelectorAll<HTMLElement>("button")];
  const i = all.indexOf(document.activeElement as HTMLElement);
  all[(i + step + all.length) % all.length]?.focus();
}

// Colours are the text's colours and its highlights (17/12, Antonio: a
// palette, as Docs'): None first, then the ten (docpalette.ts); the
// one the chosen text has, ringed.
function Colours({
  at,
  onPick,
}: {
  at: DocAt;
  onPick: (what: "color" | "background-color", colour: string) => void;
}) {
  const { t } = useI18n();
  const rows = [
    {
      what: "color" as const,
      heading: t("docColorText"),
      now: at.color,
      of: (i: number) => palette[i].text,
    },
    {
      what: "background-color" as const,
      heading: t("docHighlight"),
      now: at.highlight,
      of: (i: number) => palette[i].highlight,
    },
  ];
  return (
    <div className="doc-colours">
      {rows.map((r) => {
        const hit = palette.some((_, i) => r.now === r.of(i));
        return (
          <div key={r.what}>
            <p className="menu-heading" id={"doc-colours-" + r.what}>
              {r.heading}
            </p>
            <div
              className="doc-swatches"
              role="radiogroup"
              aria-labelledby={"doc-colours-" + r.what}
              onKeyDown={arrows}
            >
              <button
                type="button"
                role="radio"
                aria-checked={r.now === ""}
                aria-label={t("docNoColour")}
                tabIndex={!hit ? 0 : -1}
                data-first={(r.what === "color" && !hit) || undefined}
                className="project-swatch doc-swatch"
                onClick={() => onPick(r.what, "")}
              >
                <span className="swatch-dot pc-default" />
              </button>
              {palette.map((c, i) => (
                <button
                  type="button"
                  role="radio"
                  key={c.name}
                  aria-checked={r.now === r.of(i)}
                  aria-label={t(c.name)}
                  tabIndex={r.now === r.of(i) ? 0 : -1}
                  data-first={
                    (r.what === "color" && r.now === r.of(i)) || undefined
                  }
                  className={"project-swatch doc-swatch " + r.what}
                  // the ring in the deep shade, a highlight's too
                  style={{ color: c.text }}
                  onClick={() => onPick(r.what, r.of(i))}
                >
                  <span
                    className="swatch-dot"
                    style={{ background: r.of(i) }}
                  />
                </button>
              ))}
            </div>
          </div>
        );
      })}
    </div>
  );
}

// LinkForm is a link's box (as Docs'): its text and its address, the
// address put right as the person writes it (docformat.linkHref); a link
// there, Remove link. No text when the chosen text runs over paragraphs
// (a field would make it one line).
function LinkForm({
  at,
  onApply,
  onRemove,
}: {
  at: DocAt;
  onApply: (href: string, text: string) => void;
  onRemove: () => void;
}) {
  const { t } = useI18n();
  const [text, setText] = useState(at.text);
  const [href, setHref] = useState(at.link);
  const [bad, setBad] = useState(false);
  const oneLine = !at.text.includes("\n");
  const address = useRef<HTMLInputElement>(null);
  // the address first, but for a link written where nothing is chosen
  const textFirst = oneLine && !at.text && !at.link;
  return (
    <form
      className="doc-link-form"
      onSubmit={(e) => {
        e.preventDefault();
        const h = linkHref(href);
        if (!h) {
          setBad(true);
          address.current?.focus();
          return;
        }
        onApply(h, oneLine ? text : "");
      }}
    >
      {oneLine && (
        <label>
          {t("docLinkText")}
          <input
            data-first={textFirst || undefined}
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
        </label>
      )}
      <label>
        {t("docLinkAddress")}
        <input
          ref={address}
          data-first={!textFirst || undefined}
          value={href}
          placeholder={t("docLinkAddressHint")}
          aria-invalid={bad || undefined}
          aria-describedby={bad ? "doc-link-bad" : undefined}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          onChange={(e) => {
            setHref(e.target.value);
            setBad(false);
          }}
        />
      </label>
      {bad && (
        <p id="doc-link-bad" className="doc-link-bad" role="alert">
          {t("docLinkBad")}
        </p>
      )}
      <div className="doc-link-actions">
        {at.link && (
          <button type="button" className="quiet" onClick={onRemove}>
            <UnlinkIcon size={16} />
            {t("docLinkRemove")}
          </button>
        )}
        <button className="primary" disabled={!href.trim()}>
          {t("docLinkApply")}
        </button>
      </div>
    </form>
  );
}

// tableMost is the largest table the grid offers (columns, rows): a
// document's, not a spreadsheet's
const tableMost = { columns: 8, rows: 8 };

// TableGrid is a table's size, chosen on a grid as Docs': under the
// pointer or with the arrows, then a click or Enter; its first row the
// heads (GitHub's table).
function TableGrid({
  onPick,
}: {
  onPick: (columns: number, rows: number) => void;
}) {
  const { t } = useI18n();
  const [size, setSize] = useState({ columns: 3, rows: 3 });
  const said = t("docTableSize")
    .replace("{columns}", String(size.columns))
    .replace("{rows}", String(size.rows));
  const cells = [];
  for (let r = 1; r <= tableMost.rows; r++)
    for (let c = 1; c <= tableMost.columns; c++)
      cells.push(
        <span
          key={r + "-" + c}
          className="doc-table-cell"
          data-on={(c <= size.columns && r <= size.rows) || undefined}
          onPointerEnter={() => setSize({ columns: c, rows: r })}
          onClick={() => onPick(c, r)}
        />,
      );
  return (
    <div className="doc-table-pick">
      <div
        data-first
        className="doc-table-grid"
        role="slider"
        tabIndex={0}
        aria-label={t("docTable")}
        aria-valuetext={said}
        aria-valuenow={size.columns * 100 + size.rows}
        onKeyDown={(e) => {
          const d: Record<string, [number, number]> = {
            ArrowRight: [1, 0],
            ArrowLeft: [-1, 0],
            ArrowDown: [0, 1],
            ArrowUp: [0, -1],
          };
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            onPick(size.columns, size.rows);
            return;
          }
          const m = d[e.key];
          if (!m) return;
          e.preventDefault();
          setSize((s) => ({
            columns: Math.min(tableMost.columns, Math.max(1, s.columns + m[0])),
            rows: Math.min(tableMost.rows, Math.max(1, s.rows + m[1])),
          }));
        }}
      >
        {cells}
      </div>
      <p className="doc-table-size" aria-hidden="true">
        {said}
      </p>
    </div>
  );
}

// exportFormats are what a document leaves as (17/12 night, Antonio: we
// are not Word): the PDF, the finished piece (the agent's Result, else
// the page); the DOCX, what was written, for the portals that ask for
// Word (a CV); the Markdown, the raw text. No ODT.
export const exportFormats = ["PDF", "DOCX", "Markdown"] as const;
export type ExportFormat = (typeof exportFormats)[number];

// ExportButton is a Canvas's export (17/12, Antonio): «Export» and a
// chevron, no select; the menu says the formats, one chosen is saved.
// Not wired yet (F7).
export function ExportButton({
  onExport = () => {},
}: {
  onExport?: (f: ExportFormat) => void;
}) {
  const { t } = useI18n();
  return (
    <CardMenu
      label={t("docExport")}
      tip={false}
      className="export-menu"
      icon={
        <>
          <span className="export-face">{t("docExport")}</span>
          <ChevronDownIcon size={14} />
        </>
      }
      items={exportFormats.map((f) => ({
        label: f,
        onClick: () => onExport(f),
      }))}
    />
  );
}
