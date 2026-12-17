import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { fitGroups } from "./docbar";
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
  LinkBarIcon,
  ListChecksIcon,
  ListCollapseIcon,
  ListIcon,
  ListOrderedIcon,
  MinusIcon,
  MoreIcon,
  PageBreakIcon,
  PrinterIcon,
  PlusIcon,
  QuoteIcon,
  RedoIcon,
  StrikeIcon,
  TableIcon,
  TextColorIcon,
  TypeIcon,
  UnderlineIcon,
  UndoIcon,
} from "./icons";

// DocToolbar is a document's bar in its Canvas (F3, 16/12, Antonio): at
// the top as Google Docs', in our look; the person makes the skeleton,
// the agent makes it fine, so the bar has what a skeleton needs. Fonts,
// size, colour and alignment are the document's style (its
// <doc>.style.json), never a word's: markdown keeps none of them.
//
// For now the bar is shown, not wired: what it does comes with the
// editor (Lexical) behind it.
export function DocToolbar() {
  const { t } = useI18n();
  const none = () => {};
  const item = (label: Key, icon?: ReactNode): CardMenuItem => ({
    label: t(label),
    icon,
    onClick: none,
  });
  // the groups, in the order people know from Google Docs and Word (17/12,
  // Antonio): style, font, size; bold, italic, underline, colour; link,
  // image; alignment, lists; the rest in the ⋯. What does not fit goes
  // into the ⋯ from the last group; each says there what it is.
  // joined: no line before it (the font's size, after the font)
  const groups: {
    tools: ReactNode;
    more: CardMenuItem[];
    joined?: boolean;
  }[] = [
    {
      tools: (
        <>
          <Tool
            label={t("docBack")}
            keys={shortcutText("Z", false)}
            onClick={none}
          >
            <UndoIcon size={18} />
          </Tool>
          <Tool
            label={t("docForward")}
            keys={shortcutText("Z", true)}
            onClick={none}
          >
            <RedoIcon size={18} />
          </Tool>
          <Tool
            label={t("docPrint")}
            keys={shortcutText("P", false)}
            onClick={none}
          >
            <PrinterIcon size={18} />
          </Tool>
        </>
      ),
      more: [],
    },
    {
      tools: (
        <Menu
          label={t("docParagraph")}
          wide
          face={<span className="doc-face">{t("docNormal")}</span>}
          items={[
            { ...item("docNormal"), checked: true },
            { ...item("docH1"), checked: false },
            { ...item("docH2"), checked: false },
            { ...item("docH3"), checked: false },
          ]}
        />
      ),
      more: [item("docParagraph", <TypeIcon size={16} />)],
    },
    {
      tools: (
        <Menu
          label={t("docFonts")}
          wide
          face={<span className="doc-face">Google Sans</span>}
          items={[
            item("docFontAll"),
            item("docFontHeadings"),
            item("docFontBody"),
          ]}
        />
      ),
      more: [item("docFonts", <TypeIcon size={16} />)],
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
      more: [item("docSize", <TypeIcon size={16} />)],
    },
    {
      tools: (
        <>
          <Tool
            label={t("docBold")}
            keys={shortcutText("B", false)}
            onClick={none}
          >
            <BoldIcon size={18} />
          </Tool>
          <Tool
            label={t("docItalic")}
            keys={shortcutText("I", false)}
            onClick={none}
          >
            <ItalicIcon size={18} />
          </Tool>
          <Tool
            label={t("docUnderline")}
            keys={shortcutText("U", false)}
            onClick={none}
          >
            <UnderlineIcon size={18} />
          </Tool>
          <Menu
            label={t("docColor")}
            face={<TextColorIcon size={18} />}
            items={[
              item("docColorText"),
              item("docColorHeadings"),
              item("docColorAccent"),
            ]}
          />
        </>
      ),
      more: [
        item("docBold", <BoldIcon size={16} />),
        item("docItalic", <ItalicIcon size={16} />),
        item("docUnderline", <UnderlineIcon size={16} />),
        item("docColor", <TextColorIcon size={16} />),
      ],
    },
    {
      tools: (
        <>
          <Tool
            label={t("docLink")}
            // no keys: Ctrl+K is the app's search, everywhere (17/12)
            onClick={none}
          >
            <LinkBarIcon size={18} />
          </Tool>
          <Tool label={t("docMedia")} onClick={none}>
            <ImageIcon size={18} />
          </Tool>
        </>
      ),
      more: [
        item("docLink", <LinkBarIcon size={16} />),
        item("docMedia", <ImageIcon size={16} />),
      ],
    },
    {
      tools: (
        <>
          <Menu
            label={t("docAlign")}
            face={<AlignLeftIcon size={18} />}
            items={[
              {
                ...item("docAlignLeft", <AlignLeftIcon size={16} />),
                checked: true,
              },
              {
                ...item("docAlignCenter", <AlignCenterIcon size={16} />),
                checked: false,
              },
              {
                ...item("docAlignRight", <AlignRightIcon size={16} />),
                checked: false,
              },
              {
                ...item("docAlignJustify", <AlignJustifyIcon size={16} />),
                checked: false,
              },
            ]}
          />
          <Menu
            label={t("docLists")}
            face={<ListIcon size={18} />}
            items={[
              item("docBullet", <ListIcon size={16} />),
              item("docNumbered", <ListOrderedIcon size={16} />),
              item("docChecklist", <ListChecksIcon size={16} />),
              item("docToggle", <ListCollapseIcon size={16} />),
            ]}
          />
          <Menu
            label={t("docInsert")}
            face={<PlusIcon size={18} />}
            items={[
              item("docQuote", <QuoteIcon size={16} />),
              item("docCodeBlock", <CodeIcon size={16} />),
              item("docDivider", <MinusIcon size={16} />),
              item("docContents", <ContentsIcon size={16} />),
              item("docDropdown", <DropdownIcon size={16} />),
              item("docDate", <CalendarIcon size={16} />),
              item("docFootnote", <FootnoteIcon size={16} />),
            ]}
          />
        </>
      ),
      more: [
        item("docAlign", <AlignLeftIcon size={16} />),
        item("docLists", <ListIcon size={16} />),
        item("docInsert", <PlusIcon size={16} />),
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
      const more = width(box.querySelector(".doc-more"));
      const room = Math.floor(box.getBoundingClientRect().width);
      // the steps always; the ⋯ always reached (audit 17/12: three kept
      // put it past the edge in a narrow panel)
      setShown(fitGroups(widths, room - more, 0, 1));
    };
    fit();
    const watch = new ResizeObserver(fit);
    watch.observe(box);
    box.querySelectorAll(".doc-group").forEach((g) => watch.observe(g));
    return () => watch.disconnect();
  }, []);
  return (
    <div className="doc-toolbar" role="toolbar" aria-label={t("docToolbar")}>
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
        <span className="doc-more">
          <Menu
            label={t("docMore")}
            bare
            face={<MoreIcon size={18} />}
            items={[
              ...groups.slice(shown).flatMap((g) => g.more),
              {
                ...item("docTable", <TableIcon size={16} />),
                heading: shown < groups.length ? t("docMore") : undefined,
              },
              item("docPageNumbers", <HashIcon size={16} />),
              item("docPageBreak", <PageBreakIcon size={16} />),
              item("docStrike", <StrikeIcon size={16} />),
              item("docInlineCode", <CodeIcon size={16} />),
            ]}
          />
        </span>
      </div>
    </div>
  );
}

// Tool is one of the bar's buttons: its name and its keys in our
// tooltip, as Docs' (17/12, Antonio: the bar's tools want them)
function Tool({
  label,
  keys,
  onClick,
  children,
}: {
  label: string;
  keys?: string;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      className="doc-tool"
      aria-label={label}
      data-tip={label}
      data-tip-keys={keys}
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
}: {
  label: string;
  face: ReactNode;
  items: CardMenuItem[];
  wide?: boolean;
  bare?: boolean;
}) {
  return (
    <CardMenu
      label={label}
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

// exportFormats are what a document leaves as (F7; 17/12, Antonio), in
// the order people use them; the Canvas's own markdown stays its source
// whatever is chosen, never shown: Markdown here is a copy.
export const exportFormats = ["PDF", "DOCX", "Markdown", "ODT"] as const;
export type ExportFormat = (typeof exportFormats)[number];

// ExportButton is a Canvas's export (17/12, Antonio): «Save as» and a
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
      label={t("docSaveAs")}
      tip={false}
      className="export-menu"
      icon={
        <>
          <span className="export-face">{t("docSaveAs")}</span>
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
