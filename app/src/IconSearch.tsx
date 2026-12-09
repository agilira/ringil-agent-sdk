import { useEffect, useRef, useState } from "react";
import { api } from "./api";
import { useI18n } from "./i18n";
import { ProjectIcon, SearchIcon } from "./icons";
import { projectIconNames } from "./projectIcons";

// iconSearchWait is the pause after the last key before the search by
// meaning, in milliseconds.
const iconSearchWait = 250;

// IconSearch is the project icons with a search over them, its field
// first and with the focus: by name at once, then by meaning in any
// language (GET /v1/icons, the embedding model: "pizzeria" finds the fork
// and knife). Enter picks the first one found.
export function IconSearch({
  icon,
  onPick,
}: {
  icon: string;
  onPick: (name: string) => void;
}) {
  const { t } = useI18n();
  const [query, setQuery] = useState("");
  // meant: what the search by meaning found, for the query it was for
  const [meant, setMeant] = useState({ q: "", icons: [] as string[] });
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => field.current?.focus(), []);
  useEffect(() => {
    const q = query.trim();
    if (!q) return;
    let live = true;
    const timer = setTimeout(() => {
      api<{ icons: string[] }>("/v1/icons?q=" + encodeURIComponent(q))
        .then((x) => live && setMeant({ q, icons: x.icons ?? [] }))
        .catch(() => live && setMeant({ q, icons: [] })); // the search by name stays
    }, iconSearchWait);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [query]);
  const shown = found(query, meant.q === query.trim() ? meant.icons : []);
  return (
    <>
      <span className="icon-search">
        <SearchIcon size={14} />
        <input
          ref={field}
          value={query}
          maxLength={200}
          placeholder={t("searchIcons")}
          aria-label={t("searchIcons")}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            // an Enter that ends a word being composed (Chinese,
            // Japanese) is the word's, not a pick
            if (e.key !== "Enter" || e.nativeEvent.isComposing) return;
            e.preventDefault(); // the picker's, not the form's
            if (shown.length) onPick(shown[0]);
          }}
        />
      </span>
      <div
        className="project-icons"
        role="radiogroup"
        aria-label={t("projectIcon")}
      >
        {shown.map((n) => (
          <button
            type="button"
            key={n}
            role="radio"
            aria-checked={icon === n}
            aria-label={n}
            title={n}
            className={"quiet" + (icon === n ? " chosen" : "")}
            onClick={() => onPick(n)}
          >
            <ProjectIcon name={n} size={18} />
          </button>
        ))}
      </div>
      {!shown.length && meant.q === query.trim() && (
        <p className="muted icon-none">{t("noIcons")}</p>
      )}
    </>
  );
}

// found is the icons shown for query: every one with none; else those
// whose name holds it, then those the search by meaning found.
export function found(query: string, meant: string[]): string[] {
  const q = query.trim().toLowerCase();
  if (!q) return projectIconNames;
  const named = projectIconNames.filter((n) => n.includes(q));
  const known = meant.filter((n) => projectIconNames.includes(n));
  return [...new Set([...named, ...known])];
}
