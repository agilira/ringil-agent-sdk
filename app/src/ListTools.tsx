import { useEffect, useRef, useState, type ReactNode } from "react";
import { CardMenu, type CardMenuItem } from "./ConversationMenu";
import { useI18n, type Key } from "./i18n";
import { SearchIcon, SelectIcon, SortIcon, XIcon } from "./icons";

// Order is how a list of the app is sorted, by the server (?sort=): the
// latest changed first, the latest made first, alphabetical (11/12).
export type Order = "changed" | "created" | "name" | "opened";
export const orders: { value: Order; label: Key }[] = [
  { value: "changed", label: "sortChanged" },
  { value: "created", label: "sortCreated" },
  { value: "name", label: "sortName" },
];
// openedOrders are a list of files': the last opened first, as a drive's
// (12/12, Antonio: the one shown to a client is the one looked for after)
export const openedOrders: { value: Order; label: Key }[] = [
  { value: "opened", label: "sortOpened" },
  ...orders,
];

// useKept is a list's choice (its order, its type) kept between sessions
// under key: one of values, else first. Without storage it holds for
// this view only.
export function useKept<T extends string>(
  key: string,
  values: readonly T[],
  first: T,
) {
  const [value, setValue] = useState<T>(() => {
    try {
      const kept = localStorage.getItem(key);
      return values.includes(kept as T) ? (kept as T) : first;
    } catch {
      return first;
    }
  });
  function keep(next: T) {
    try {
      localStorage.setItem(key, next);
    } catch {
      // no storage: kept for this view only
    }
    setValue(next);
  }
  return [value, keep] as const;
}

// ListTools are a list page's tools, left of its + Add new (11/12), the
// same on every list: the lens (the app's search, on the list's tag) and
// one menu with the order and, where the list has kinds, what to show.
export function ListTools({
  searchLabel,
  onSearch,
  order,
  onOrder,
  filters,
  onSelect,
  children,
  choices = orders,
}: {
  // choices: the orders offered, the app's lists' by default
  choices?: { value: Order; label: Key }[];
  searchLabel: string;
  onSearch: () => void;
  order: Order;
  onOrder: (o: Order) => void;
  // filters: the kinds to show, under the order (the artifacts' types)
  filters?: {
    heading: string;
    items: { value: string; label: string }[];
    value: string;
    onChange: (v: string) => void;
  };
  // onSelect: the list's items can be chosen (its select button)
  onSelect?: () => void;
  // children: the page's own action after them (+ Add new)
  children?: ReactNode;
}) {
  const { t } = useI18n();
  const items: CardMenuItem[] = choices.map((o, i) => ({
    label: t(o.label),
    heading: i === 0 && filters ? t("sortBy") : undefined,
    checked: o.value === order,
    onClick: () => onOrder(o.value),
  }));
  filters?.items.forEach((f, i) =>
    items.push({
      label: f.label,
      heading: i === 0 ? filters.heading : undefined,
      checked: f.value === filters.value,
      onClick: () => filters.onChange(f.value),
    }),
  );
  return (
    <div className="page-tools">
      <button
        type="button"
        className="icon-button"
        aria-label={searchLabel}
        data-tip={searchLabel}
        onClick={onSearch}
      >
        <SearchIcon size={18} />
      </button>
      <CardMenu
        label={filters ? t("sortAndShow") : t("sortBy")}
        icon={<SortIcon size={18} />}
        items={items}
      />
      {onSelect && (
        <button
          type="button"
          className="icon-button"
          aria-label={t("select")}
          data-tip={t("select")}
          onClick={onSelect}
        >
          <SelectIcon size={18} />
        </button>
      )}
      {children}
    </div>
  );
}

// SelectAction is one thing a selection does (pin, archive, delete):
// an icon with its word in the tooltip, the one that deletes in red.
export type SelectAction = {
  key: string;
  label: string;
  icon: ReactNode;
  onClick: () => void;
  danger?: boolean;
};

// SelectionBar is a list's header while choosing (11/12), the same on
// every list: the page's box (all of the page, some, none), how many are
// chosen, what to do with them, and the way out. Under it, as Gmail's,
// the way to choose every one of the list once the page is chosen whole.
export function SelectionBar({
  count,
  pageCount,
  pageChosen,
  total,
  all,
  actions,
  onPage,
  onAll,
  onDone,
  busy = false,
}: {
  // count: how many are chosen; pageChosen: of the page's pageCount
  count: number;
  pageCount: number;
  pageChosen: number;
  // total: how many the list holds; all: every one of them is chosen
  total: number;
  all: boolean;
  actions: SelectAction[];
  onPage: (on: boolean) => void;
  onAll: (on: boolean) => void;
  onDone: () => void;
  // busy: a change is being made, the actions wait for it
  busy?: boolean;
}) {
  const { t } = useI18n();
  const box = useRef<HTMLInputElement>(null);
  // the bar comes up in place of the list's tools: the keyboard goes on
  // from its first box, not from the page's top
  useEffect(() => box.current?.focus(), []);
  const whole = pageCount > 0 && pageChosen === pageCount;
  useEffect(() => {
    if (box.current) box.current.indeterminate = pageChosen > 0 && !whole;
  }, [pageChosen, whole]);
  return (
    <>
      <div className="selection-bar" role="toolbar" aria-label={t("selection")}>
        <input
          ref={box}
          type="checkbox"
          aria-label={t("selectPage")}
          data-tip={t("selectPage")}
          checked={whole}
          onChange={(e) => onPage(e.currentTarget.checked)}
        />
        <span className="selection-count" aria-live="polite">
          {t("chosenCount").replace("{n}", String(count))}
        </span>
        <span className="selection-actions">
          {actions.map((a) => (
            <button
              key={a.key}
              type="button"
              className={"icon-button" + (a.danger ? " danger-icon" : "")}
              aria-label={a.label}
              data-tip={a.label}
              disabled={count === 0 || busy}
              onClick={a.onClick}
            >
              {a.icon}
            </button>
          ))}
          <button
            type="button"
            className="icon-button"
            aria-label={t("endSelection")}
            data-tip={t("endSelection")}
            onClick={onDone}
          >
            <XIcon size={18} />
          </button>
        </span>
      </div>
      {whole && total > pageCount && (
        <p className="selection-all">
          {all
            ? t("chosenAll").replace("{n}", String(total))
            : t("chosenPage").replace("{n}", String(pageCount))}{" "}
          <button type="button" className="quiet" onClick={() => onAll(!all)}>
            {all
              ? t("clearSelection")
              : t("chooseAll").replace("{n}", String(total))}
          </button>
        </p>
      )}
    </>
  );
}
