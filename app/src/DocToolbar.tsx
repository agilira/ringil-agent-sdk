import {
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
} from "react";
import {
  FORMAT_ELEMENT_COMMAND,
  REDO_COMMAND,
  UNDO_COMMAND,
  type ElementFormatType,
} from "lexical";
import { INSERT_TABLE_COMMAND } from "@lexical/table";
import { fitGroups } from "./docbar";
import { Pop, arrows } from "./DocPop";
import { FontBox, StyleList, targetOf } from "./DocTextStyle";
import {
  DocStyle as DocStyleStore,
  paragraphsOf,
  sizesOf,
  spaceOf,
  useDocStyle,
} from "./docstylestore";
import { DocBind, useDocAt } from "./docbind";
import { readableInk } from "./docmd";
import type { BlockSpace } from "./docspace";
import {
  $insertRule,
  $isolateLines,
  $setChosenSpace,
  $removeLink,
  $setCodeBlock,
  $setColour,
  $setFormat,
  $setLink,
  $setList,
  $setQuote,
  $setStyle,
  can,
  addressOf,
  decodeAnchor,
  $headings,
  $placeRect,
  type Heading,
  mixed,
  type DocAlign,
  type DocAt,
  type DocList,
  type DocStyle,
} from "./docformat";
import { hexIn, hexOf, hsvOf, palette, type Hsv } from "./docpalette";
import { defaultStyle } from "./docstyle.gen";
import { setZoom, useZoom, zooms } from "./doczoom";
import { shortcutText } from "./AppMenu";
import { useI18n, type Key } from "./i18n";
import { CardMenu, type CardMenuItem } from "./ConversationMenu";
import { AskBar } from "./AskRingil";
import { ModePicker, otherMode } from "./AgentPicker";
import { ChatMode, type ChatModeOf } from "./chatmode";
import {
  AlignCenterIcon,
  AlignJustifyIcon,
  AlignLeftIcon,
  AlignRightIcon,
  BoldIcon,
  CalendarIcon,
  CheckIcon,
  ChevronDownIcon,
  CodeIcon,
  ContentsIcon,
  DropdownIcon,
  FootnoteIcon,
  HashIcon,
  HighlighterIcon,
  HighlightIcon,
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
  MessagesIcon,
  MinusIcon,
  MoreIcon,
  PageBreakIcon,
  PlusIcon,
  QuoteIcon,
  RedoIcon,
  SpacingIcon,
  StrikeIcon,
  SubscriptIcon,
  SuperscriptIcon,
  TableIcon,
  TextColorIcon,
  UnderlineIcon,
  UndoIcon,
  UnlinkIcon,
  LinkIcon,
} from "./icons";

// lineHeights are the bar's line spacings, as Docs' (docstyle:
// fonts.line_height, 1 to 2).
const lineHeights: { label: Key; value: number }[] = [
  { label: "docSpacingSingle", value: 1 },
  { label: "docSpacing115", value: 1.15 },
  { label: "docSpacing15", value: 1.5 },
  { label: "docSpacingDouble", value: 2 },
];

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
  const { t, language } = useI18n();
  const bind = useContext(DocBind);
  const chat = useContext(ChatMode);
  const at = useDocAt();
  const ok = can(at);
  // pop: the colours, the link's or the table's box open, under the tool
  // that opened it (the ⋯ when from its menu)
  // pop: the box open, under its tool, or under the place on the page
  // (a link's: under, read as it opens)
  const [pop, setPop] = useState<{
    kind: Pop;
    anchor: HTMLElement;
    under?: DOMRect;
  } | null>(null);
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
    // the lines chosen apart first, in the same step (18/12, Antonio)
    editor.update(() => {
      $isolateLines();
      editor.dispatchCommand(
        FORMAT_ELEMENT_COMMAND,
        (a || "left") as ElementFormatType,
      );
    });
    editor.focus();
  };
  const step = (back: boolean) => {
    const editor = bind?.editor();
    if (!editor) return;
    editor.dispatchCommand(back ? UNDO_COMMAND : REDO_COMMAND, undefined);
    editor.focus();
  };
  const open = (kind: Pop, anchor: HTMLElement | null | undefined) => {
    if (!anchor) return;
    const editor = bind?.editor();
    const under =
      kind === "link" && editor
        ? editor.getEditorState().read(() => $placeRect(editor))
        : undefined;
    setPop((p) => (p?.kind === kind ? null : { kind, anchor, under }));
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
  // the typeface of the text at the cursor: the body's, the headings',
  // code's (18/12, Antonio: the one in use seen on the bar)
  const fonts = useDocStyle().fonts ?? {};
  const target = targetOf(at);
  const fontName = fonts[target] ?? "";
  // and its size, the text's at the cursor: a title's own (18/12,
  // Antonio: the size seen beside the name)
  const sized = sizesOf(fonts);
  const fontSize = new Intl.NumberFormat(language, {
    maximumFractionDigits: 1,
  }).format(
    target === "code"
      ? sized.code
      : at.style === "h1"
        ? sized.h1
        : at.style === "h2"
          ? sized.h2
          : at.style === "normal"
            ? sized.body
            : sized.h3,
  );
  const aligns: {
    align: DocAlign;
    label: Key;
    Icon: (p: { size?: number }) => ReactNode;
  }[] = [
    { align: "", label: "docAlignLeft", Icon: AlignLeftIcon },
    { align: "center", label: "docAlignCenter", Icon: AlignCenterIcon },
    { align: "right", label: "docAlignRight", Icon: AlignRightIcon },
    { align: "justify", label: "docAlignJustify", Icon: AlignJustifyIcon },
  ];
  const alignItems = aligns.map((a) => ({
    ...item(a.label, <a.Icon size={16} />),
    checked: at.align === a.align,
    disabled: !ok.align,
    onClick: () => align(a.align),
  }));
  // the lines' and paragraphs' room: the whole document's style (F6),
  // as Docs' menu; each a step Ctrl+Z takes back
  const styleStore = useContext(DocStyleStore);
  // the spacing shown and set: the chosen blocks' with text chosen, else
  // the document's (18/12, Antonio)
  const docParas = spaceOf(fonts.paragraphs);
  const docSpace = {
    line: fonts.line_height ?? 1.5,
    before: docParas.before,
    after: docParas.after,
  };
  const own = at.chosen;
  const lineHeight = (own && at.space.line) || docSpace.line;
  const paras = {
    before: own ? (at.space.before ?? docSpace.before) : docSpace.before,
    after: own ? (at.space.after ?? docSpace.after) : docSpace.after,
  };
  const setSpace = (change: BlockSpace) => {
    const editor = bind?.editor();
    if (own && editor) {
      editor.update(() => $setChosenSpace(change, docSpace));
      editor.focus();
      return;
    }
    const all = { ...paras, ...change };
    void styleStore?.set({
      fonts:
        change.line !== undefined
          ? {
              // the default's unsaid, as the paragraphs' (audit 18/12)
              line_height:
                change.line === defaultStyle.fonts?.line_height
                  ? null
                  : change.line,
            }
          : {
              paragraphs: paragraphsOf({
                before: !!all.before,
                after: !!all.after,
              }),
            },
    });
  };
  const spacingItems: CardMenuItem[] = [
    ...lineHeights.map(({ label, value }, i): CardMenuItem => ({
      ...item(label),
      heading: i === 0 ? t("docLineSpacing") : undefined,
      checked: lineHeight === value,
      onClick: () => {
        if (!own && value === lineHeight) return;
        setSpace({ line: value });
      },
    })),
    ...(["before", "after"] as const).map((side, i): CardMenuItem => ({
      ...item(side === "before" ? "docSpaceBefore" : "docSpaceAfter"),
      heading: i === 0 ? t("docParagraphSpacing") : undefined,
      checked: paras[side],
      toggle: true,
      onClick: () => setSpace({ [side]: !paras[side] }),
    })),
  ];
  const AlignFace =
    aligns.find((a) => a.align === at.align)?.Icon ?? AlignLeftIcon;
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
  const mark = (
    label: Key,
    format:
      | "bold"
      | "italic"
      | "underline"
      | "strikethrough"
      | "superscript"
      | "subscript"
      | "code",
    on: boolean,
    icon: ReactNode,
    keys?: string,
  ): CardMenuItem => ({
    ...item(label, icon),
    keys,
    disabled: !ok.marks,
    onClick: () => act(() => $setFormat(format)),
    // lit as on the bar
    checked: on,
    toggle: true,
  });
  // the underline's kin, in its menu (18/12, Antonio: as Docs'): the
  // underline, the strike, raised, lowered, each its keys where it has
  // them (Ctrl+, and Ctrl+. are the app's: Settings, the side panel)
  const lineItems = [
    mark(
      "docUnderline",
      "underline",
      at.underline,
      <UnderlineIcon size={16} />,
      shortcutText("U", false),
    ),
    mark(
      "docStrike",
      "strikethrough",
      at.strike,
      <StrikeIcon size={16} />,
      shortcutText("X", true),
    ),
    mark(
      "docSuperscript",
      "superscript",
      at.sup,
      <SuperscriptIcon size={16} />,
    ),
    mark("docSubscript", "subscript", at.sub, <SubscriptIcon size={16} />),
  ];
  // the face of the underline's tool: the one of them the text has (a
  // strike seen as such), the underline when none; a click puts or takes
  // it, as the menu's item
  const line = [
    {
      on: at.underline,
      format: "underline" as const,
      label: "docUnderline" as const,
      Icon: UnderlineIcon,
      keys: shortcutText("U", false),
    },
    {
      on: at.strike,
      format: "strikethrough" as const,
      label: "docStrike" as const,
      Icon: StrikeIcon,
      keys: shortcutText("X", true),
    },
    {
      on: at.sup,
      format: "superscript" as const,
      label: "docSuperscript" as const,
      Icon: SuperscriptIcon,
      keys: undefined,
    },
    {
      on: at.sub,
      format: "subscript" as const,
      label: "docSubscript" as const,
      Icon: SubscriptIcon,
      keys: undefined,
    },
  ];
  const face = line.find((l) => l.on) ?? line[0];
  // the groups, in the order people know from Google Docs and Word (17/12,
  // Antonio): style, font, size; bold, italic, underline, colour; link,
  // image; alignment, lists, insert; the rest in the ⋯. What does not fit
  // goes into the ⋯ from the last group, under its name there.
  // joined: no line before it (the font's size, after the font)
  const groups: {
    tools: ReactNode;
    // tight: its tools in less room, before the group goes into the ⋯
    tight?: ReactNode;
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
      // the paragraph's style by its sign, then the typeface of the text
      // at the cursor by its name and size, one group: the typeface shown
      // is the style's (18/12, Antonio: a line between them read as two
      // things apart). The name in a fixed box, a long one cut with its
      // dots (17/12: the bar never moves with the name). Their boxes:
      // each style as it looks (DocTextStyle.tsx); the body's, the
      // headings' and code's typefaces
      tools: (
        <>
          <Tool
            label={t("docParagraph")}
            opens
            open={pop?.kind === "style"}
            disabled={!ok.style}
            onClick={(e) => open("style", e.currentTarget)}
          >
            <span className="doc-face">
              <StyleSign size={18} />
            </span>
            <ChevronDownIcon size={12} />
          </Tool>
          <Tool
            label={t("docFonts")}
            opens
            open={pop?.kind === "font"}
            onClick={(e) => open("font", e.currentTarget)}
          >
            <span className="doc-face">
              <span className="doc-face-font">{fontName}</span>
              <span className="doc-face-size">{fontSize}</span>
            </span>
            <ChevronDownIcon size={12} />
          </Tool>
        </>
      ),
      more: [
        { heading: t("docParagraph"), items: styleItems },
        {
          heading: t("docFonts"),
          items: [
            {
              ...item("docFonts"),
              label: fontName,
              onClick: fromMore("font"),
            },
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
          <span className="doc-split">
            <Tool
              label={t(face.label)}
              keys={face.keys}
              on={face.on}
              disabled={!ok.marks}
              onClick={() => act(() => $setFormat(face.format))}
            >
              <face.Icon size={18} />
            </Tool>
            <Menu
              label={t("docUnderlineMore")}
              bare
              disabled={!ok.marks}
              face={<ChevronDownIcon size={12} />}
              items={lineItems}
            />
          </span>
          <Tool
            label={t("docInlineCode")}
            on={at.code}
            disabled={!ok.marks}
            onClick={() => act(() => $setFormat("code"))}
          >
            <CodeIcon size={18} />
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
          <Tool
            label={t("docHighlight")}
            opens
            open={pop?.kind === "highlight"}
            disabled={!ok.marks}
            onClick={(e) => open("highlight", e.currentTarget)}
          >
            <span className="doc-colour-face">
              <HighlighterIcon size={18} />
              <span
                className="doc-colour-line doc-highlight-line"
                style={
                  at.highlight && at.highlight !== mixed
                    ? { background: at.highlight }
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
            mark(
              "docBold",
              "bold",
              at.bold,
              <BoldIcon size={16} />,
              shortcutText("B", false),
            ),
            mark(
              "docItalic",
              "italic",
              at.italic,
              <ItalicIcon size={16} />,
              shortcutText("I", false),
            ),
            ...lineItems,
            mark("docInlineCode", "code", at.code, <CodeIcon size={16} />),
            {
              ...item("docColor", <TextColorIcon size={16} />),
              disabled: !ok.marks,
              onClick: fromMore("colour"),
            },
            {
              ...item("docHighlight", <HighlightIcon size={16} />),
              disabled: !ok.marks,
              onClick: fromMore("highlight"),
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
        </>
      ),
      more: [
        {
          heading: t("docLink"),
          items: [
            {
              ...item("docLink", <LinkBarIcon size={16} />),
              disabled: !ok.link,
              onClick: fromMore("link"),
            },
          ],
        },
      ],
    },
    {
      // the four alignments at hand as Docs' (18/12, Antonio), one menu
      // when the room is short (tight)
      tools: (
        <>
          {aligns.map((a) => (
            <Tool
              key={a.align}
              label={t(a.label)}
              on={ok.align && at.align === a.align}
              disabled={!ok.align}
              onClick={() => align(a.align)}
            >
              <a.Icon size={18} />
            </Tool>
          ))}
        </>
      ),
      tight: (
        <Menu
          label={t("docAlign")}
          disabled={!ok.align}
          face={<AlignFace size={18} />}
          items={alignItems}
        />
      ),
      more: [{ heading: t("docAlign"), items: alignItems }],
    },
    {
      // the lines' and paragraphs' room, the whole document's as Docs'
      // menu (18/12, Antonio): its style (F6)
      joined: true,
      tools: (
        <Menu
          label={t("docSpacing")}
          face={<SpacingIcon size={18} />}
          items={spacingItems}
        />
      ),
      more: [{ heading: t("docSpacing"), items: spacingItems }],
    },
    {
      tools: (
        <Menu
          label={t("docLists")}
          disabled={!ok.list}
          face={<ListIcon size={18} />}
          items={listItems}
        />
      ),
      more: [{ heading: t("docLists"), items: listItems }],
    },
  ];
  // shown: how many groups fit, from the first; tight: the alignments
  // in their menu, the room short for the four
  const tools = useRef<HTMLDivElement>(null);
  const [{ shown, tight }, setFit] = useState({
    shown: groups.length,
    tight: false,
  });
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
      const widths = [
        ...box.querySelectorAll(":scope > .doc-group:not(.doc-measure)"),
      ].map(width);
      const moreWidth = width(box.querySelector(".doc-more"));
      const whole = Math.floor(box.getBoundingClientRect().width);
      const room = whole - moreWidth;
      // the tight group as it is in either form, measured apart
      const k = groups.findIndex((g) => g.tight);
      const form = (f: string) =>
        width(box.querySelector(`.doc-measure[data-form="${f}"]`));
      const wide = widths.map((w, i) => (i === k ? form("wide") : w));
      // all of them in the bar's whole width: no ⋯ at all
      if (fitGroups(wide, whole, 0, 1) === groups.length)
        return setFit({ shown: groups.length, tight: false });
      // the steps always; the ⋯ always reached (audit 17/12: three kept
      // put it past the edge in a narrow panel)
      if (k < 0)
        return setFit({ shown: fitGroups(wide, room, 0, 1), tight: false });
      const less = widths.map((w, i) => (i === k ? form("tight") : w));
      if (fitGroups(less, whole, 0, 1) === groups.length)
        return setFit({ shown: groups.length, tight: true });
      setFit({ shown: fitGroups(less, room, 0, 1), tight: true });
    };
    fit();
    const watch = new ResizeObserver(fit);
    watch.observe(box);
    box
      .querySelectorAll(":scope > .doc-group")
      .forEach((g) => watch.observe(g));
    return () => watch.disconnect();
    // the groups: the same for the bar's life
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  // the ⋯: only the groups that do not fit; none when all do (18/12,
  // Antonio: a ⋯ for the inline code alone, the code its own tool)
  const moreItems = flat(groups.slice(shown).flatMap((g) => g.more));
  const moreOff = shown >= groups.length;
  const close = (back: boolean) => {
    const was = pop;
    setPop(null);
    if (back) was?.anchor.focus();
  };
  const bar = useRef<HTMLDivElement>(null);
  useGutter(bar);
  // page: back to writing, where the person was
  const page = () => bind?.editor()?.focus();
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
  return (
    <div
      ref={bar}
      className="doc-toolbar"
      role="toolbar"
      aria-label={t("docToolbar")}
      aria-keyshortcuts="F10"
      onKeyDown={(e) =>
        turnMode(e, chat) ||
        barKeys(e, bar.current, page, () => {
          // F10 again: the bar under the page, else the page
          const under = bar.current
            ?.closest(".artifact-view")
            ?.querySelector<HTMLElement>(".doc-footer");
          const first = reachable(under ?? null)[0];
          if (first) first.focus();
          else page();
        })
      }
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
            {g.tight && tight ? g.tight : g.tools}
          </span>
        ))}
        {/* the tight group's two forms, out of the row, unseen: measured
            whichever is shown */}
        {groups
          .filter((g) => g.tight)
          .flatMap((g) => [
            <span
              key="wide"
              className="doc-group doc-measure"
              data-form="wide"
              data-off
              aria-hidden
              inert
            >
              {g.tools}
            </span>,
            <span
              key="tight"
              className="doc-group doc-measure"
              data-form="tight"
              data-off
              aria-hidden
              inert
            >
              {g.tight}
            </span>,
          ])}
        <span
          ref={more}
          className="doc-more"
          data-off={moreOff || undefined}
          aria-hidden={moreOff || undefined}
          inert={moreOff || undefined}
        >
          <Menu
            label={t("docMore")}
            bare
            face={<MoreIcon size={18} />}
            items={moreItems}
          />
        </span>
      </div>
      {(pop?.kind === "colour" || pop?.kind === "highlight") && (
        <Pop
          anchor={pop.anchor}
          label={t(pop.kind === "colour" ? "docColor" : "docHighlight")}
          onClose={close}
        >
          <Colours
            key={pop.kind}
            what={pop.kind === "colour" ? "color" : "background-color"}
            now={pop.kind === "colour" ? at.color : at.highlight}
            ground={
              pop.kind === "colour" && at.highlight && at.highlight !== mixed
                ? at.highlight
                : undefined
            }
            onPick={(what, colour) => {
              setPop(null);
              act(() => $setColour(what, colour));
            }}
            // a colour of one's own as it is chosen: on the text at once,
            // the box open and its focus kept
            onTry={(what, colour) =>
              bind?.editor()?.update(() => $setColour(what, colour))
            }
          />
        </Pop>
      )}
      {pop?.kind === "style" && (
        <Pop anchor={pop.anchor} label={t("docParagraph")} onClose={close}>
          <StyleList
            now={at.style}
            canStyle={ok.style}
            onStyle={(s) => {
              setPop(null);
              act(() => $setStyle(s));
            }}
          />
        </Pop>
      )}
      {pop?.kind === "font" && (
        <Pop anchor={pop.anchor} label={t("docFonts")} onClose={close}>
          <FontBox first={target} />
        </Pop>
      )}
      {pop?.kind === "link" && (
        <Pop
          anchor={pop.anchor}
          under={pop.under}
          label={t("docLink")}
          onClose={close}
        >
          <LinkForm
            at={at}
            headings={bind?.editor()?.getEditorState().read($headings) ?? []}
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
    </div>
  );
}

// useGutter keeps the sheet's middle for a bar of its Canvas: the page's
// scrollbar takes room at its right, so the bar takes as much
// (--doc-gutter) and its tools stand centred over the sheet (17/12,
// Antonio: at the left they looked lost, maximised)
function useGutter(bar: React.RefObject<HTMLDivElement | null>) {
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
  }, [bar]);
}

// barKeys are a bar's keys: the arrows, Home and End tool to tool, Esc
// back to the page where the person was, F10 on (next: the other bar or
// the page); in a menu, a box, their own keys
function barKeys(
  e: KeyboardEvent<HTMLDivElement>,
  bar: HTMLElement | null,
  back: () => void,
  next: () => void,
) {
  if (e.defaultPrevented) return;
  const target = e.target as HTMLElement;
  const sideways = ["ArrowLeft", "ArrowRight", "Home", "End"];
  // in a menu, a box: its keys theirs; but never WebKit's own move of
  // the page's chosen text, which takes the focus there with it (audit
  // 17/12: → in the Styles menu emptied the choice, the menu left open)
  if (target.closest(".menu, details[open], .ask-bar")) {
    if (sideways.includes(e.key) && target.closest(".menu, details[open]"))
      e.preventDefault();
    return;
  }
  if (e.key === "Escape") {
    e.preventDefault();
    back();
    return;
  }
  if (e.key === "F10") {
    e.preventDefault();
    next();
    return;
  }
  const step = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
  if (!step && e.key !== "Home" && e.key !== "End") return;
  const all = reachable(bar);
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
}

// turnMode: Shift+Tab on a bar of the Canvas turns the chat's mode, as
// in the chat's box (18/12, Antonio); true when it did. By the key's
// code, as the chat's box: WebKitGTK gives Shift+Tab no key
// ("Unidentified": audit 18/12)
function turnMode(e: KeyboardEvent<HTMLElement>, chat: ChatModeOf | null) {
  if (
    !chat ||
    e.code !== "Tab" ||
    !e.shiftKey ||
    e.ctrlKey ||
    e.altKey ||
    e.metaKey ||
    e.defaultPrevented
  )
    return false;
  if ((e.target as HTMLElement).closest(".menu, details[open], .ask-bar"))
    return false;
  e.preventDefault();
  chat.choose(otherMode(chat.mode));
  return true;
}

type Pop = "style" | "font" | "colour" | "highlight" | "link" | "table";

// reachable are the bar's tools the keys go to: the ones shown and on
function reachable(bar: HTMLElement | null): HTMLElement[] {
  if (!bar) return [];
  return [
    ...bar.querySelectorAll<HTMLElement>(
      ".doc-group:not([data-off]) :is(button.doc-tool, .doc-menu > summary, .picker > summary), .doc-more:not([data-off]) > .doc-menu > summary",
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
  bare = false,
  disabled = false,
}: {
  label: string;
  face: ReactNode;
  items: CardMenuItem[];
  bare?: boolean;
  disabled?: boolean;
}) {
  return (
    <CardMenu
      label={label}
      disabled={disabled}
      className="doc-menu"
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

// Paint is what a colour's box colours: the text, or its highlight
type Paint = "color" | "background-color";

// Colours is a colour's box, the text's or its highlight's (18/12,
// Antonio: as his color-picker.png): two tabs. Colours: the page's own
// first (Default for the text, None for a highlight), then the ten
// (docpalette.ts), each its swatch and its name, the chosen text's
// checked. Custom: a shade's square, a hue's bar, its code.
function Colours({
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

// LinkForm is a link's box (18/12, Antonio: his link.png, one line):
// a link pasted or a heading of the document looked for, in one field;
// the ✓ lit only for an address that opens or a heading found. A link
// written where nothing is chosen takes the words as written (the
// heading's, the address's); in a link, its address shown and the
// unlink beside the ✓.
function LinkForm({
  at,
  headings,
  onApply,
  onRemove,
}: {
  at: DocAt;
  headings: Heading[];
  onApply: (href: string, text: string) => void;
  onRemove: () => void;
}) {
  const { t } = useI18n();
  const linked = at.link.startsWith("#")
    ? headings.find((h) => h.slug === decodeAnchor(at.link))
    : undefined;
  const [query, setQuery] = useState(linked?.text ?? at.link);
  // the heading linked to the one lit, among those of the same words
  // (audit 18/12: the first of two «Prezzi» took the link)
  const [active, setActive] = useState(() =>
    linked
      ? Math.max(
          0,
          headings
            .filter((h) =>
              h.text
                .toLocaleLowerCase()
                .includes(linked.text.toLocaleLowerCase()),
            )
            .indexOf(linked),
        )
      : -1,
  );
  const address = addressOf(query);
  const q = query.trim().toLocaleLowerCase();
  // the headings with the words written; none before a word (18/12,
  // Antonio: a link is mostly pasted, the list only when one looks) and
  // none for an address
  const found =
    address || !q
      ? []
      : headings.filter((h) => h.text.toLocaleLowerCase().includes(q));
  // none lit till a word is written (audit 18/12: an empty field linked
  // the first heading, the ✓ lit)
  const pick =
    active < 0 ? undefined : found[Math.min(active, found.length - 1)];
  const ready = !!address || !!pick;
  const apply = (h = pick) => {
    // the words the person sees when nothing is chosen: the heading's,
    // the address as written
    if (address) return onApply(address, at.text ? "" : query.trim());
    if (h) onApply("#" + h.slug, at.text ? "" : h.text);
  };
  const list = "doc-link-headings";
  return (
    <form
      className="doc-link-bar"
      onSubmit={(e) => {
        e.preventDefault();
        if (ready) apply();
      }}
    >
      <div className="doc-link-field">
        <LinkIcon size={16} />
        <input
          data-first
          value={query}
          placeholder={t("docLinkHint")}
          aria-label={t("docLinkHint")}
          role="combobox"
          aria-expanded={found.length > 0}
          aria-controls={list}
          aria-activedescendant={pick ? `${list}-${pick.slug}` : undefined}
          aria-autocomplete="list"
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          onChange={(e) => {
            setQuery(e.target.value);
            setActive(e.target.value.trim() ? 0 : -1);
          }}
          onKeyDown={(e) => {
            const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
            if (!step || !found.length) return;
            e.preventDefault();
            setActive((i) =>
              Math.max(0, Math.min(found.length - 1, i < 0 ? 0 : i + step)),
            );
          }}
        />
        {at.link && (
          <button
            type="button"
            className="doc-link-icon"
            aria-label={t("docLinkRemove")}
            onClick={onRemove}
          >
            <UnlinkIcon size={16} />
          </button>
        )}
        <button
          className="doc-link-icon doc-link-ok"
          aria-label={t("docLinkApply")}
          disabled={!ready}
        >
          <CheckIcon size={16} />
        </button>
      </div>
      {found.length > 0 && (
        <div className="doc-link-found">
          <div className="menu-heading" aria-hidden>
            {t("docLinkHeadings")}
          </div>
          <ul id={list} role="listbox" aria-label={t("docLinkHeadings")}>
            {found.map((h, i) => (
              <li
                key={h.slug}
                id={`${list}-${h.slug}`}
                role="option"
                aria-selected={h === pick}
                className="doc-link-heading"
                data-level={h.level}
                onPointerDown={(e) => e.preventDefault()}
                onPointerMove={() => setActive(i)}
                onClick={() => apply(h)}
              >
                {h.text}
              </li>
            ))}
          </ul>
        </div>
      )}
      {!address && q && !found.length && (
        <p className="doc-link-none" role="status">
          {t("docLinkNone")}
        </p>
      )}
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

// DocFooter is a document's bar under its page (18/12, Antonio): what
// goes into the page, besides the text the bar over it shapes (an image,
// a table, a block), Ask Ringil, and the words counted; its tools
// centred under the sheet as the top bar's over it. Image, contents,
// dropdown, date, footnote, page numbers and breaks: shown, not wired
// yet. Ask Ringil's form says how the agent works (Edit: it writes in
// the document; Suggest: it answers in the chat), the chat's two modes;
// sending: F5.
export function DocFooter() {
  const { t } = useI18n();
  const bind = useContext(DocBind);
  const at = useDocAt();
  const ok = can(at);
  const [table, setTable] = useState<HTMLElement | null>(null);
  const [asking, setAsking] = useState(false);
  const chat = useContext(ChatMode);
  const bar = useRef<HTMLDivElement>(null);
  useGutter(bar);
  const page = () => bind?.editor()?.focus();
  const act = (f: () => void) => {
    const editor = bind?.editor();
    if (!editor) return;
    editor.update(f);
    editor.focus();
  };
  const item = (label: Key, icon?: ReactNode): CardMenuItem => ({
    label: t(label),
    icon,
    onClick: () => {},
  });
  const insertItems: CardMenuItem[] = [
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
  const moreItems = [
    item("docPageNumbers", <HashIcon size={16} />),
    item("docPageBreak", <PageBreakIcon size={16} />),
  ];
  const words =
    at.chosenWords > 0
      ? t("docWordsOf")
          .replace("{m}", String(at.chosenWords))
          .replace("{n}", String(at.words))
      : t(at.words === 1 ? "docWord" : "docWords").replace(
          "{n}",
          String(at.words),
        );
  return (
    <div
      ref={bar}
      className="doc-toolbar doc-footer"
      role="toolbar"
      aria-label={t("docFooter")}
      onKeyDown={(e) => {
        if (turnMode(e, chat)) return;
        barKeys(e, bar.current, page, page);
      }}
    >
      <div className="doc-tools">
        <span className="doc-group">
          <Tool label={t("docMedia")} onClick={() => {}}>
            <ImageIcon size={18} />
          </Tool>
          <Tool
            label={t("docTable")}
            opens
            open={!!table}
            disabled={!ok.block}
            onClick={(e) => {
              const el = e.currentTarget;
              setTable((was) => (was ? null : el));
            }}
          >
            <TableIcon size={18} />
          </Tool>
          <Menu
            label={t("docInsert")}
            face={<PlusIcon size={18} />}
            items={insertItems}
          />
          <Menu
            label={t("docMore")}
            bare
            face={<MoreIcon size={18} />}
            items={moreItems}
          />
        </span>
        <span className="doc-group">
          <button
            type="button"
            className="doc-tool doc-ask"
            aria-label={t("askRingil")}
            aria-expanded={asking}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => setAsking((a) => !a)}
          >
            <MessagesIcon size={16} />
            <span className="doc-ask-words">{t("askRingil")}</span>
          </button>
        </span>
        {/* the chat's mode, the same one, by Ask Ringil (18/12,
            Antonio): Auto writes in the document, Plan says what it
            would do; Shift+Tab turns it from the bars as from the chat */}
        {chat && (
          <span className="doc-group doc-mode">
            <ModePicker
              value={chat.mode}
              keys={chat.keys}
              steady
              onChange={chat.choose}
            />
          </span>
        )}
        <span className="doc-words">{words}</span>
      </div>
      {table && (
        <Pop
          anchor={table}
          label={t("docTable")}
          onClose={(back) => {
            const was = table;
            setTable(null);
            if (back) was.focus();
          }}
        >
          <TableGrid
            onPick={(columns, rows) => {
              setTable(null);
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
      {asking && (
        <AskBar
          named={false}
          toggle={() => bar.current?.querySelector<HTMLElement>(".doc-ask")}
          ready={false}
          onSend={async () => {}}
          onClose={(by) => {
            setAsking(false);
            // Esc: back to its button; a click away keeps the focus where
            // it went (taken back, the page put its old place in view:
            // 18/12, Antonio, a jump up)
            if (by === "keys")
              bar.current?.querySelector<HTMLElement>(".doc-ask")?.focus();
          }}
        />
      )}
    </div>
  );
}

// ZoomMenu is a Canvas's zoom, by its print in the window's bar (18/12,
// Antonio: people look for it at the top), as Docs': the size shown, a
// chevron, the sizes in its menu and the sheet as wide as the room
// (doczoom.ts).
export function ZoomMenu() {
  const { t } = useI18n();
  const { chosen, shown } = useZoom();
  return (
    <CardMenu
      label={t("docZoom")}
      tip={false}
      className="export-menu zoom-menu"
      icon={
        <>
          <span className="export-face">{shown}%</span>
          <ChevronDownIcon size={14} />
        </>
      }
      items={[
        ...zooms.map((z): CardMenuItem => ({
          label: z + "%",
          checked: chosen === z,
          onClick: () => setZoom(z),
        })),
        {
          label: t("docZoomFit"),
          checked: chosen === "fit",
          onClick: () => setZoom("fit"),
        },
      ]}
    />
  );
}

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
