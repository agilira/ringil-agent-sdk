// DocInsertPop.tsx: link and table size popovers for a document's bars

import { useState } from "react";
import { addressOf, decodeAnchor, type DocAt, type Heading } from "./docformat";
import { useI18n } from "./i18n";
import { CheckIcon, LinkIcon, UnlinkIcon } from "./icons";

// LinkForm is a link's box (18/12, Antonio: his link.png, one line):
// a link pasted or a heading of the document looked for, in one field;
// the ✓ lit only for an address that opens or a heading found. A link
// written where nothing is chosen takes the words as written (the
// heading's, the address's); in a link, its address shown and the
// unlink beside the ✓.
export function LinkForm({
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
export function TableGrid({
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
