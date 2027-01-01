import {
  useEffect,
  useId,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
} from "react";
import { api, enc, message } from "./api";
import { size } from "./Attach";
import { CardMenu } from "./ConversationMenu";
import { Divider } from "./Divider";
import { kept as readWidth } from "./divider";
import { ExtensionLogo } from "./extensionLogos";
import { useI18n, type Key } from "./i18n";
import {
  BadgeCheckIcon,
  CheckIcon,
  LoaderIcon,
  SortIcon,
  ExternalLinkIcon,
} from "./icons";
import { useKept } from "./ListTools";
import { notify } from "./notify";
import type { PathSetter } from "./state";
import { Markdown } from "./ui";

// Components.tsx: the programs Ringil runs beside itself (ffmpeg), which
// it fetches alone the first time (21/12): said once when they are in, shown
// in the Extensions page as what is there.

export type Component = {
  name: string;
  version: string;
  categories: string[];
  state: "checking" | "fetching" | "waiting" | "installed" | "missing";
  size: number;
  done: number;
};

// how often they are asked: while something moves, and while Ringil waits
// to try again
const soon = 1500;
const later = 5000;

// settled: nothing is changing now, no need to ask again soon.
export const settled = (list: Component[]) =>
  list.every((c) => c.state !== "checking" && c.state !== "fetching");

const ended = (list: Component[]) =>
  list.every((c) => c.state === "installed" || c.state === "missing");

// Shared poller so ComponentsNote and Extensions share a single
// GET /v1/components loop; resets when the last subscriber unmounts.
const pollSubscribers = new Set<(list: Component[]) => void>();
let pollTimer = 0;
let pollLast: Component[] = [];
let pollGen = 0;

function runPoll(gen: number) {
  void api<Component[]>("/v1/components")
    .catch(() => null)
    .then((now) => {
      if (gen !== pollGen || pollSubscribers.size === 0) return;
      if (now) {
        pollLast = now;
        for (const fn of pollSubscribers) fn(now);
      }
      if (now && ended(now)) {
        pollTimer = 0;
        return;
      }
      pollTimer = window.setTimeout(
        () => runPoll(gen),
        now && settled(now) ? later : soon,
      );
    });
}

// useComponents asks how they are until each is there; a failure is asked
// again, the page is not told.
function useComponents() {
  const [list, setList] = useState<Component[]>(() => pollLast);
  useEffect(() => {
    pollSubscribers.add(setList);
    // what came since the first render, perhaps the last answer there is
    setList(pollLast);
    if (pollSubscribers.size === 1) {
      const gen = ++pollGen;
      runPoll(gen);
    }
    return () => {
      pollSubscribers.delete(setList);
      if (pollSubscribers.size === 0) {
        pollGen++;
        window.clearTimeout(pollTimer);
        pollTimer = 0;
        pollLast = [];
      }
    };
  }, []);
  return list;
}

// ComponentsNote tells, once, that those fetched are in: never while they
// come, as nothing waits for them (Antonio, 1/1).
export function ComponentsNote() {
  const { t } = useI18n();
  const list = useComponents();
  const fetched = useRef(new Set<string>());
  useEffect(() => {
    for (const c of list)
      if (c.state === "fetching") fetched.current.add(c.name);
    if (fetched.current.size === 0 || !ended(list)) return;
    const all = list.every(
      (c) => c.state === "installed" || !fetched.current.has(c.name),
    );
    fetched.current.clear();
    if (all) notify("success", t("componentsUpdated"));
  }, [list]);
  return null;
}

// Extension is a card of the page: what Ringil installs by itself
// (its category, required) today, one the person adds tomorrow (22/12, Antonio: one UI
// for all, as the projects' cards).
type Categorised = Pick<Component, "name" | "categories" | "state">;

const names: Record<string, string> = {
  ffmpeg: "FFmpeg",
  python: "Python",
  office: "Office Viewer",
};
export const extensionName = (name: string) => names[name] ?? name;
const nameOf = (c: Categorised) => extensionName(c.name);
const about: Record<string, Key> = {
  ffmpeg: "extAboutFfmpeg",
  python: "extAboutPython",
  office: "extAboutOffice",
};

// categories are what an extension may be for, by the names the server
// gives them, in the order the menu and the list say them.
export const categories = [
  "required",
  "communication",
  "productivity",
  "design",
  "media",
  "web",
] as const;
const orders = ["name", "category"] as const;
// installed is no category but how they are: shown alone as one
const kinds = ["all", "installed", ...categories] as const;
type Kind = (typeof kinds)[number];

const place = (c: Categorised) => {
  const all = c.categories.map((k) =>
    (categories as readonly string[]).indexOf(k),
  );
  return Math.min(
    ...all.map((n) => (n < 0 ? categories.length : n)),
    categories.length,
  );
};

const isOf = (c: Categorised, kind: Kind) =>
  kind === "all" ||
  (kind === "installed"
    ? c.state === "installed"
    : c.categories.includes(kind));

// arranged is the list as the menu says: of one category, or all, by name
// or by category then name.
export function arranged<T extends Categorised>(
  list: T[],
  order: (typeof orders)[number],
  kind: Kind,
) {
  return list
    .filter((c) => isOf(c, kind))
    .sort(
      (a, b) =>
        (order === "category" ? place(a) - place(b) : 0) ||
        nameOf(a).localeCompare(nameOf(b)),
    );
}

// firstExtension is the address of whichever comes first in the list.
export const firstExtension = "~first";

// the page beside its panel: the least of each, the list's part at first
const listMin = 420;
const panelMin = 320;
const listPart = 0.45;
const widthKey = "ringil.extensionsW";

// Extensions: what, installed, changes Ringil and works in it (voice,
// Pexels, Hugo, a chat's channels...): today those Ringil needs. One
// opened has its panel beside the list, and its address (path [name]).
export function Extensions({
  path,
  onPath,
}: {
  path: string[];
  onPath: PathSetter;
}) {
  const { t } = useI18n();
  const list = useComponents();
  const [order, setOrder] = useKept("ringil.extensionsSort", orders, "name");
  const [kept, setKind] = useKept("ringil.extensionsKind", kinds, "all");
  // only what there is something of
  const there = kinds.filter(
    (k) => k === "all" || list.some((c) => isOf(c, k)),
  );
  const kind = there.includes(kept) ? kept : "all";
  const open = list.find((c) => c.name === path[0]);
  // the bar's button, none opened before: the first; an address of none
  // there: the list
  useEffect(() => {
    if (!path.length || !list.length || open) return;
    const first = path[0] === firstExtension && arranged(list, order, kind)[0];
    onPath(first ? [first.name] : [], { replace: true });
  }, [path, list, open]);
  const layout = useRef<HTMLDivElement>(null);
  const cards = useRef(new Map<string, HTMLButtonElement>());
  const [width, setWidth] = useState(() =>
    readWidth(localStorage.getItem(widthKey), 0, listMin, 4000),
  );
  const resize = (w: number, box: number, done: boolean) => {
    const left = Math.max(listMin, Math.round(box - w));
    layout.current?.style.setProperty("--chat-w", left + "px");
    if (!done) return;
    setWidth(left);
    localStorage.setItem(widthKey, String(left));
  };
  const close = () => {
    const card = open && cards.current.get(open.name);
    onPath([]);
    card?.focus();
  };
  return (
    <div
      ref={layout}
      className="chat-layout extensions-layout"
      style={
        width ? ({ "--chat-w": width + "px" } as CSSProperties) : undefined
      }
    >
      <div className="extensions-list">
        <div className="page">
          <div className="page-header">
            <h1 tabIndex={-1}>{t("extensions")}</h1>
            <div className="page-tools">
              <CardMenu
                label={t("sortAndShow")}
                icon={<SortIcon size={18} />}
                items={[
                  ...orders.map((o, i) => ({
                    label: t(o === "name" ? "sortName" : "extSortCategory"),
                    heading: i === 0 ? t("sortBy") : undefined,
                    checked: o === order,
                    onClick: () => setOrder(o),
                  })),
                  ...there.map((k, i) => ({
                    label: t(k === "all" ? "extAll" : (`ext_${k}` as Key)),
                    heading: i === 0 ? t("extShow") : undefined,
                    checked: k === kind,
                    onClick: () => setKind(k),
                  })),
                ]}
              />
            </div>
          </div>
          <div className="card-list">
            {arranged(list, order, kind).map((c) => (
              <button
                key={c.name}
                type="button"
                ref={(el) => {
                  if (el) cards.current.set(c.name, el);
                  else cards.current.delete(c.name);
                }}
                className={
                  "item-card project-card extension-card" +
                  (c === open ? " open" : "")
                }
                aria-expanded={c === open}
                onClick={() => (c === open ? close() : onPath([c.name]))}
              >
                <ExtensionTile name={c.name} />
                <span className="item-card-text">
                  <strong>{nameOf(c)}</strong>
                  <span className="muted">
                    {c.state === "missing" ? t("componentMissing") : said(c, t)}
                  </span>
                </span>
                <ExtensionMark state={c.state} />
              </button>
            ))}
          </div>
        </div>
      </div>
      {open && (
        <>
          <Divider
            label={t("resizeSidePanel")}
            side="end"
            column={() => layout.current?.querySelector(".divider-panel + *")}
            className="divider-panel"
            within={() => layout.current}
            bounds={(box) => [panelMin, box - listMin]}
            fallback={(box) => box * (1 - listPart)}
            onSize={resize}
          />
          <ExtensionPanel key={open.name} c={open} onClose={close} />
        </>
      )}
    </div>
  );
}

// said is an extension's categories, in the person's language.
const said = (c: Component, t: (k: Key) => string) =>
  c.categories
    .filter((k) => (categories as readonly string[]).includes(k))
    .map((k) => t(k === "required" ? "extRequired" : (`ext_${k}` as Key)))
    .join(" · ");

const ExtensionTile = ({ name, size }: { name: string; size?: number }) => (
  <span className="kind-tile extension-tile" aria-hidden="true">
    <ExtensionLogo name={name} size={size} />
  </span>
);

// ExtensionMark is how an extension is, in one sign: there, or on its way
// (a try that failed too: Ringil tries again by itself).
function ExtensionMark({ state }: { state: Component["state"] }) {
  const { t } = useI18n();
  if (state === "missing") return null;
  const there = state === "installed";
  return (
    <span
      className={"extension-mark" + (there ? " there" : "")}
      role="img"
      aria-label={t(there ? "componentInstalled" : "componentFetching")}
    >
      {there ? <CheckIcon size={18} /> : <LoaderIcon size={18} />}
    </span>
  );
}

// Details is an extension's page: its project's own README and changelog.
type Details = {
  author: string;
  verified: boolean;
  project: string;
  source: string;
  license: string;
  readme: string;
  changelog: string;
};
const pages = ["readme", "changelog"] as const;

// ExtensionPanel is an extension's page beside the list, as an editor's
// (22/12, Antonio: nobody likes what they cannot see into): what it is,
// its version, where it comes from (its bar: the repository it is built
// in), its README and its changelog. No X of its own, under the window's:
// the top bar's button, Esc or its card close it.
function ExtensionPanel({ c, onClose }: { c: Component; onClose: () => void }) {
  const { t } = useI18n();
  const panel = useRef<HTMLElement>(null);
  const [page, setPage] = useState<(typeof pages)[number]>("readme");
  const [details, setDetails] = useState<Details>();
  const [error, setError] = useState("");
  const id = useId();
  useEffect(() => {
    panel.current?.focus(); // Esc closes it, the arrows scroll it
    let live = true;
    api<Details>(`/v1/components/${enc(c.name)}`)
      .then((d) => live && setDetails(d))
      .catch((e) => live && setError(message(e)));
    return () => {
      live = false;
    };
  }, []);
  // the arrows move between the two, as tabs do
  const arrows = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    e.preventDefault();
    const next = pages[(pages.indexOf(page) + 1) % pages.length];
    setPage(next);
    document.getElementById(`${id}-${next}`)?.focus();
  };
  const safeHttps = (href: string) => /^https:\/\//i.test(href);
  const link = (href: string) => {
    const label = href.replace(/^https:\/\/(www\.)?/, "");
    return safeHttps(href) ? (
      <a href={href} target="_blank" rel="noreferrer">
        {label}
      </a>
    ) : (
      <span>{label}</span>
    );
  };
  return (
    <aside
      ref={panel}
      className="artifacts extension-panel"
      tabIndex={-1}
      aria-label={nameOf(c)}
      onKeyDown={(e) => {
        if (e.key === "Escape") onClose();
      }}
    >
      <div className="artifact-view">
        <div className="artifact-bar">
          <span className="bar-tools">
            {details && safeHttps(details.source) && (
              <a
                className="bar-button bar-link"
                href={details.source}
                target="_blank"
                rel="noreferrer"
              >
                GitHub
                <ExternalLinkIcon size={14} />
              </a>
            )}
          </span>
        </div>
        <div className="artifact-body">
          <header className="extension-head">
            <ExtensionTile name={c.name} size={36} />
            <div>
              <h2>{nameOf(c)}</h2>
              {about[c.name] && <p className="muted">{t(about[c.name])}</p>}
            </div>
            <ExtensionMark state={c.state} />
          </header>
          <dl className="extension-facts">
            <dt>{t("extVersion")}</dt>
            <dd>{c.version}</dd>
            {c.size > 0 && (
              <>
                <dt>{t("extDownload")}</dt>
                <dd>{size(c.size)}</dd>
              </>
            )}
            {details && (
              <>
                <dt>{t("extAuthor")}</dt>
                <dd className="extension-author">
                  {details.author}
                  {details.verified && (
                    <span
                      role="img"
                      aria-label={t("extVerified")}
                      data-tip={t("extVerified")}
                    >
                      <BadgeCheckIcon size={16} />
                    </span>
                  )}
                </dd>
                <dt>{t("extLicense")}</dt>
                <dd>{details.license}</dd>
                <dt>{t("extProject")}</dt>
                <dd>{link(details.project)}</dd>
              </>
            )}
          </dl>
          <div
            className="extension-tabs"
            role="tablist"
            aria-label={nameOf(c)}
            onKeyDown={arrows}
          >
            {pages.map((p) => (
              <button
                key={p}
                id={`${id}-${p}`}
                type="button"
                role="tab"
                aria-selected={p === page}
                aria-controls={id}
                tabIndex={p === page ? 0 : -1}
                onClick={() => setPage(p)}
              >
                {t(p === "readme" ? "extDetails" : "extChangelog")}
              </button>
            ))}
          </div>
          <div
            id={id}
            className="extension-doc"
            role="tabpanel"
            aria-labelledby={`${id}-${page}`}
          >
            {error && <p className="muted">{error}</p>}
            {details && <Markdown text={details[page]} />}
          </div>
        </div>
      </div>
    </aside>
  );
}
