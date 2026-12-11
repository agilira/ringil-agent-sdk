import { useState, type ReactNode } from "react";
import { CardMenu, type CardMenuItem } from "./ConversationMenu";
import { useI18n, type Key } from "./i18n";
import { SearchIcon, SortIcon } from "./icons";

// Order is how a list of the app is sorted, by the server (?sort=): the
// latest changed first, the latest made first, alphabetical (11/12).
export type Order = "changed" | "created" | "name";
export const orders: { value: Order; label: Key }[] = [
  { value: "changed", label: "sortChanged" },
  { value: "created", label: "sortCreated" },
  { value: "name", label: "sortName" },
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
  children,
}: {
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
  // children: the page's own action after them (+ Add new)
  children?: ReactNode;
}) {
  const { t } = useI18n();
  const items: CardMenuItem[] = orders.map((o, i) => ({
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
        title={searchLabel}
        onClick={onSearch}
      >
        <SearchIcon size={18} />
      </button>
      <CardMenu
        label={filters ? t("sortAndShow") : t("sortBy")}
        icon={<SortIcon size={18} />}
        items={items}
      />
      {children}
    </div>
  );
}
