import { Media } from "./Media";
import { waitForServer } from "./restart";
import {
  memo,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type AnchorHTMLAttributes,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  type Ref,
} from "react";
import { newItem } from "./state";
import ReactMarkdown from "react-markdown";
import sanitize from "rehype-sanitize";
import gfm from "remark-gfm";
import highlight from "rehype-highlight";
import codeLines from "./codelines";
import { useI18n } from "./i18n";
import { MentionPill } from "./MentionPill";
import { piecesOf, type Mention } from "./mentions";
import {
  CheckIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  CopyIcon,
  InfoIcon,
  LinkIcon,
  PlusIcon,
  RefreshIcon,
  TrashIcon,
  XIcon,
} from "./icons";
import { api, ApiError, message } from "./api";
import { ToastIcon, useErrorNote } from "./notify";
// Notice is what stays true on a page, inline, in the toasts' own look
// (notify.tsx): a run's last error, a folder missing, the connection
// lost. How an action went is a toast instead (04/12).
export function Notice({
  kind = "error",
  children,
}: {
  kind?: "error" | "warn" | "info";
  children: ReactNode;
}) {
  return (
    <div
      className={`notice notice-${kind}`}
      role={kind === "error" ? "alert" : "status"}
    >
      <ToastIcon kind={kind} />
      <span>{children}</span>
    </div>
  );
}

// Switch is an on/off, as a small track and its knob (role switch: a
// screen reader says on or off); label names it for screen readers and
// the tooltip.
export function Switch({
  on,
  label,
  disabled = false,
  onChange,
}: {
  on: boolean;
  label: string;
  disabled?: boolean;
  onChange: (on: boolean) => void;
}) {
  return (
    <button
      type="button"
      role="switch"
      className="switch"
      aria-checked={on}
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={() => onChange(!on)}
    >
      <span className="switch-knob" aria-hidden="true" />
    </button>
  );
}

// SwitchRow is an on/off setting in words: its text at the left, its
// switch at the right (the app's one on/off, 04/12: no checkboxes).
export function SwitchRow({
  label,
  on,
  disabled,
  onChange,
}: {
  label: string;
  on: boolean;
  disabled?: boolean;
  onChange: (on: boolean) => void;
}) {
  return (
    <div className="switch-row">
      <span>{label}</span>
      <Switch label={label} on={on} disabled={disabled} onChange={onChange} />
    </div>
  );
}

// Segmented is one of a few choices side by side, the chosen one raised
// (a radio group: arrows move between them).
export function Segmented({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: string;
  options: { value: string; label: string }[];
  onChange: (value: string) => void;
}) {
  function move(e: ReactKeyboardEvent, at: number) {
    const by = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[
      e.key
    ];
    if (!by) return;
    e.preventDefault();
    const next = options[(at + by + options.length) % options.length];
    onChange(next.value);
    const group = e.currentTarget.parentElement;
    requestAnimationFrame(() =>
      group?.querySelector<HTMLButtonElement>('[aria-checked="true"]')?.focus(),
    );
  }
  return (
    <div className="choice-group" role="radiogroup" aria-label={label}>
      {options.map((o, i) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={o.value === value}
          tabIndex={o.value === value ? 0 : -1}
          onClick={() => onChange(o.value)}
          onKeyDown={(e) => move(e, i)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

// ErrorBox is an error that stays on the page (Notice), none when empty.
export function ErrorBox({ error }: { error: string }) {
  return error ? <Notice>{error}</Notice> : null;
}
export function Copy({ text }: { text: string }) {
  const { t } = useI18n();
  const [copied, setCopied] = useState(false);
  const [, setError] = useErrorNote();
  return (
    <>
      {/* an icon, the same in every language (its name for screen
          readers and the tooltip), as under a message */}
      <button
        type="button"
        className="quiet copy-icon"
        aria-label={t(copied ? "copied" : "copy")}
        title={t(copied ? "copied" : "copy")}
        onClick={() => {
          navigator.clipboard
            .writeText(text)
            .then(() => {
              setCopied(true);
              setTimeout(() => setCopied(false), 1800);
            })
            .catch((e) => setError(message(e)));
        }}
      >
        {copied ? <CheckIcon size={16} /> : <CopyIcon size={16} />}
      </button>
    </>
  );
}
// siteOf is an address's site, as a chip says it: "gsmarena.com".
export function siteOf(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url;
  }
}

// source is what a link's chip says, when it is one: a source found by a
// web search keeps its words (a site's name); a bare address, never fit to
// read, says its site; any other link is no chip ("").
function source(
  href: string | undefined,
  children: ReactNode,
  known?: Set<string>,
) {
  // only in an answer: elsewhere (what the person wrote, a note, an
  // artifact) an address stays whole (audit 03/12)
  if (known === undefined || !href || !/^https?:\/\//i.test(href)) return "";
  if (children === href) return siteOf(href);
  // the Markdown escapes an address (an accent becomes %C3%A0): both
  // compared as the browser writes them
  return known.has(sameURL(href)) ? children : "";
}

function sameURL(u: string) {
  try {
    return new URL(u).href;
  } catch {
    return u;
  }
}

// MdNode is a node of the Markdown's tree, as far as sourceRefs reads it.
type MdNode = {
  type: string;
  value?: string;
  url?: string;
  children?: MdNode[];
};

// sourceRefs: a site's name in brackets with no address ("[Releasebot]",
// as gpt-oss wrote it, 03/12) is a link to the source found on that site;
// a name of no site found stays as written. Code is not text: untouched.
function sourceRefs(sources?: string) {
  const sites = (sources ? sources.split("\n").filter(Boolean) : []).map(
    (url) => ({
      url,
      labels: siteOf(url).toLowerCase().split(".").slice(0, -1),
    }),
  );
  return (tree: MdNode) => {
    if (sites.length) linkNames(tree, sites);
  };
}

// mentionHref is a mention's place in a message's Markdown: a link of
// its own, drawn as its pill (15/12).
const mentionHref = "#ringil-mention-";

// mentionRefs: each mention in the text is a link to its pill (never in
// code, nor in a link).
function mentionRefs(mentions?: Mention[]) {
  return (tree: MdNode) => {
    if (mentions?.length) mentionLinks(tree, mentions);
  };
}

function mentionLinks(node: MdNode, mentions: Mention[]) {
  if (!node.children) return;
  node.children = node.children.flatMap((c): MdNode[] => {
    if (c.type === "text")
      return piecesOf(c.value ?? "", mentions).map((p) =>
        p.mention
          ? {
              type: "link",
              url: mentionHref + mentions.indexOf(p.mention),
              children: [{ type: "text", value: p.text }],
            }
          : { type: "text", value: p.text },
      );
    if (c.type !== "link" && c.type !== "linkReference")
      mentionLinks(c, mentions);
    return [c];
  });
}

// Site is a source's address and the parts of its name ("blog",
// "langchain"), read once.
type Site = { url: string; labels: string[] };

function linkNames(node: MdNode, sites: Site[]) {
  if (!node.children) return;
  node.children = node.children.flatMap((c) => {
    if (c.type === "text") return linked(c.value ?? "", sites);
    if (c.type !== "link" && c.type !== "linkReference") linkNames(c, sites);
    return [c];
  });
}

// a name in brackets: not an image's ("![x]"), nor a note's ("[^1]")
const bracketed = /(?<!!)\[([^[\]\n^][^[\]\n]{1,59})\]/g;

function linked(text: string, sites: Site[]): MdNode[] {
  const out: MdNode[] = [];
  let at = 0;
  for (const m of text.matchAll(bracketed)) {
    const url = siteNamed(m[1], sites);
    if (!url) continue;
    if (m.index > at)
      out.push({ type: "text", value: text.slice(at, m.index) });
    out.push({ type: "link", url, children: [{ type: "text", value: m[1] }] });
    at = m.index + m[0].length;
  }
  if (!out.length) return [{ type: "text", value: text }];
  if (at < text.length) out.push({ type: "text", value: text.slice(at) });
  return out;
}

// generic are parts of an address that name no site ("[Il mio blog]"
// is no source on blog.langchain.com).
const generic = new Set([
  "blog",
  "blogs",
  "news",
  "docs",
  "help",
  "support",
  "info",
  "home",
  "shop",
  "store",
  "forum",
  "wiki",
  "mail",
  "maps",
  "apps",
  "developer",
  "developers",
  "community",
  "learn",
  "about",
  "www",
  "com",
  "org",
  "net",
]);

// siteNamed is the source whose site the name says ("LangChain Blog":
// blog.langchain.com), the one that says most of it; "" when none does.
// A part of the site is said by whole words of the name, one or more in a
// row ("GSM Arena": gsmarena), never by a piece of a word ("pineapple" is
// not apple.com, audit 03/12).
function siteNamed(name: string, sites: Site[]): string {
  const words = name
    .toLowerCase()
    .split(/[^a-z0-9]+/)
    .filter(Boolean);
  const said = new Set<string>();
  for (let i = 0; i < words.length; i++)
    for (let j = i + 1; j <= words.length; j++)
      said.add(words.slice(i, j).join(""));
  let best = "";
  let most = 0;
  for (const { url, labels } of sites) {
    const own = labels.filter(
      (l) => l.length >= 3 && !generic.has(l) && said.has(l),
    );
    if (!own.length) continue;
    const n = labels
      .filter((l) => said.has(l))
      .reduce((n, l) => n + l.length, 0);
    if (n > most) [best, most] = [url, n];
  }
  return best;
}

// OutLink is a link out, in a new tab: a chip when it is a source.
function OutLink({
  p,
  chip,
  children,
}: {
  p: AnchorHTMLAttributes<HTMLAnchorElement>;
  chip: ReactNode;
  children: ReactNode;
}) {
  return chip ? (
    <a
      {...p}
      className="source-chip"
      rel="noreferrer"
      target="_blank"
      title={p.href}
    >
      <LinkIcon size={13} />
      <span>{chip}</span>
    </a>
  ) : (
    <a {...p} rel="noreferrer" target="_blank">
      {children}
    </a>
  );
}

// IconPill is a choice of a few, an icon each, its word on hover (the
// theme, a text written or seen): one pill wherever an icon chooses.
export function IconPill({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: string;
  // keys: its shortcut, in its tooltip
  options: { value: string; label: string; icon: ReactNode; keys?: string }[];
  onChange: (value: string) => void;
}) {
  return (
    <div className="icon-pill" role="group" aria-label={label}>
      {options.map((x) => (
        <button
          key={x.value}
          type="button"
          aria-pressed={value === x.value}
          aria-label={x.label}
          data-tip={x.label}
          data-tip-keys={x.keys}
          onClick={() => onChange(x.value)}
        >
          {x.icon}
        </button>
      ))}
    </div>
  );
}

// Markdown is made again only when its text changes (a finished part of
// an answer being written is not).
export const Markdown = memo(function Markdown({
  text,
  plain,
  lines,
  sources,
  mentions,
}: {
  text: string;
  // mentions: what a person's message named with @, drawn as pills
  mentions?: Mention[];
  // sources: the addresses web searches found, one a line: a link to one
  // is a source, a chip as Claude shows it (03/12)
  sources?: string;
  // plain: no colours for code (a block still being written)
  plain?: boolean;
  // lines: code numbered by line (a file's code view)
  lines?: boolean;
}) {
  const { t } = useI18n();
  // the sources, as the browser writes their addresses: read once
  const known = useMemo(
    () =>
      sources === undefined
        ? undefined
        : new Set(sources.split("\n").filter(Boolean).map(sameURL)),
    [sources],
  );
  return (
    <div className="markdown">
      <ReactMarkdown
        // GitHub's Markdown, as the models write it: tables, strikethrough,
        // task lists, bare links
        remarkPlugins={[gfm, [sourceRefs, sources], [mentionRefs, mentions]]}
        // the sanitizer prefixes ids itself: once (the links reach them
        // by click, below)
        remarkRehypeOptions={{
          clobberPrefix: "",
          footnoteLabel: t("footnotes"),
          footnoteBackLabel: t("footnoteBack"),
        }}
        rehypePlugins={
          plain
            ? [sanitize]
            : lines
              ? [sanitize, highlight, codeLines]
              : [sanitize, highlight]
        }
        components={{
          // a colour written in code (#E0A458, rgb(…)) shows beside it
          code: ({ className, children, node: _, ...p }) => (
            <code className={className} {...p}>
              {/* inline code only: a block's text ends in a newline, with
                  a language or none */}
              {!className &&
              typeof children === "string" &&
              !children.includes("\n")
                ? withSwatches(children)
                : children}
            </code>
          ),
          img: ({ src, alt }) => {
            if (!src) return null;
            if (/^data:image\/(png|jpe?g|gif|webp);/i.test(src))
              return <img src={src} alt={alt ?? ""} />;
            try {
              // Only the app's own API/static images: no external sites, no
              // data: SVG (a page of its own), and no bare relative paths that
              // appFiles() would answer with index.html.
              const url = new URL(src, window.location.origin);
              if (
                url.origin !== window.location.origin ||
                (!src.startsWith("/") &&
                  !src.startsWith(window.location.origin)) ||
                (!url.pathname.startsWith("/v1/") &&
                  !/\.(png|jpe?g|gif|webp|svg|ico)$/i.test(url.pathname))
              )
                return <span>{alt || src}</span>;
            } catch {
              return <span>{alt || src}</span>;
            }
            return (
              <Media
                kind="image"
                src={src}
                alt={alt ?? ""}
                boxClassName="media-told"
              />
            );
          },
          // a link out opens a tab; one in the page (a footnote) stays
          a: ({ children, node: _, ...p }) => {
            const named = p.href?.startsWith(mentionHref)
              ? mentions?.[Number(p.href.slice(mentionHref.length))]
              : undefined;
            if (named)
              return (
                <MentionPill
                  text={named.text}
                  kind={named.kind}
                  name={named.name}
                />
              );
            return p.href?.startsWith("#") ? (
              <a
                {...p}
                // its target's id carries the sanitizer's prefix (no id of
                // a message names anything of the page): found as GitHub does
                // in this message (another may have its own [^1]); the
                // address never changes (it is the app's route)
                onClick={(e) => {
                  e.preventDefault();
                  e.currentTarget
                    .closest(".markdown")
                    ?.querySelector(
                      "#" + CSS.escape("user-content-" + p.href!.slice(1)),
                    )
                    ?.scrollIntoView({ block: "center" });
                }}
              >
                {children}
              </a>
            ) : (
              <OutLink p={p} chip={source(p.href, children, known)}>
                {children}
              </OutLink>
            );
          },
          pre: ({ children }) => (
            <div className="code-block">
              <div className="code-head">
                <span>{language(children)}</span>
                <Copy text={extract(children)} />
              </div>
              <pre>{children}</pre>
            </div>
          ),
        }}
      >
        {sources === undefined ? text : squareCites(text)}
      </ReactMarkdown>
    </div>
  );
});

// squareCites: a source named in lenticular brackets, as some models
// write it ("【The Rundown AI】(https://…)", 05/12), is a Markdown link
// ("[The Rundown AI](https://…)"): its chip, without the brackets left
// beside it. Only before an address: 【注意】 in a text stays as written.
// Code is not text: untouched.
export function squareCites(text: string) {
  if (!text.includes("【")) return text;
  return text
    .split(/((?:```|~~~)[\s\S]*?(?:```|~~~|$)|(`+)[\s\S]*?\2)/)
    .map((part, i) =>
      // split's groups: the code (i % 3 == 1), then its ticks, already in it
      i % 3 === 1
        ? part
        : i % 3 === 2
          ? ""
          : part.replace(/【([^【】[\]\n]{1,80})】(?=\()/g, "[$1]"),
    )
    .join("");
}
// colorWords finds what may be colours in a text: hex (#E0A458) and
// colour functions (rgb(…), hsl(…), oklch(…) and the like).
const colorWords =
  /#(?:[0-9a-f]{8}|[0-9a-f]{6}|[0-9a-f]{3,4})(?![\w-])|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch)\([^()]{1,80}\)/gi;

// withSwatches is text with a swatch before each colour in it the browser
// knows (reference 15: "#0F0E0D", and a colour inside a longer piece of
// code alike).
export function withSwatches(text: string): ReactNode {
  const out: ReactNode[] = [];
  let at = 0;
  for (const m of text.matchAll(colorWords)) {
    const color = cssColor(m[0]);
    if (
      !color ||
      /^#(?:\d{4}|\d{8})$/.test(m[0]) || // a number (#1234), hardly a colour
      (m.index > 0 && m[0][0] === "#" && /[\w&]/.test(text[m.index - 1]))
    )
      continue; // a word's #, an entity's (&#123;)
    const [, head, tail] = /^(\S+)(.*)$/s.exec(m[0]) ?? ["", m[0], ""];
    // the swatch and its colour together: never one at a line's end and
    // the other on the next (screenshot 21)
    out.push(
      text.slice(at, m.index),
      <span key={m.index} className="color">
        <span
          className="swatch"
          style={{ background: color }}
          aria-hidden="true"
        />
        {head}
      </span>,
      tail, // a long rgb(…) may wrap after its first word, not out of a narrow column
    );
    at = m.index + m[0].length;
  }
  if (!out.length) return text;
  out.push(text.slice(at));
  return out;
}
// cssColor is text when it is a colour alone (hex, rgb(), hsl(), oklch()
// and the like) the browser knows; "" otherwise.
export function cssColor(text: string): string {
  const t = text.trim();
  if (
    !/^#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.test(t) &&
    !/^(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch)\([^()]{1,80}\)$/i.test(t)
  )
    return "";
  return typeof CSS !== "undefined" && CSS.supports("color", t) ? t : "";
}
// language is a block's, from its code's class (language-go): "" none.
function language(node: ReactNode): string {
  const code = (Array.isArray(node) ? node[0] : node) as {
    props?: { className?: string };
  } | null;
  const m = /(?:^|\s)language-([\w+#.-]+)/.exec(code?.props?.className ?? "");
  return m ? m[1] : "";
}
function extract(node: ReactNode): string {
  if (typeof node === "string") return node;
  if (Array.isArray(node)) return node.map(extract).join("");
  if (node && typeof node === "object" && "props" in node)
    return extract((node.props as { children: ReactNode }).children);
  return "";
}
// themeNow is the theme the page shows ("dark" or "light"), and
// useTheme follows it as it changes.
const themeNow = () =>
  document.documentElement.dataset.theme === "dark" ? "dark" : "light";
function useTheme() {
  const [theme, setTheme] = useState(themeNow);
  useEffect(() => {
    const watch = new MutationObserver(() => setTheme(themeNow()));
    watch.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ["data-theme"],
    });
    return () => watch.disconnect();
  }, []);
  return theme;
}
// Mermaid draws a diagram for the page's theme (drawn again when it
// changes); screen readers read "Diagram", and the source is one click away.
export function Mermaid({ text }: { text: string }) {
  const { t } = useI18n();
  const [svg, setSvg] = useState("");
  const [error, setError] = useState("");
  const theme = useTheme();
  useEffect(() => {
    let active = true;
    import("mermaid")
      .then(async ({ default: m }) => {
        m.initialize({
          startOnLoad: false,
          securityLevel: "strict",
          theme: theme === "dark" ? "dark" : "neutral",
        });
        const { svg } = await m.render("diagram-" + crypto.randomUUID(), text);
        if (active) setSvg(svg);
      })
      .catch((e) => active && setError(message(e)));
    return () => {
      active = false;
    };
  }, [text, theme]);
  return error ? (
    <>
      <ErrorBox error={error} />
      <pre>{text}</pre>
    </>
  ) : (
    <figure className="diagram-figure">
      <img
        className="diagram"
        alt={t("diagram")}
        src={`data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`}
      />
      <details>
        <summary>{t("diagramSource")}</summary>
        <pre>{text}</pre>
      </details>
    </figure>
  );
}
// AddButton is the app's one way to start a new item (04/12): "+ Add
// new", at the top right of a list's page, shown on the list only.
// AddButton is the app's one "make a new one": blue, its plus, its word
// (addNew, or the page's own: a project's new session, 10/12).
export function AddButton({
  onClick,
  label,
}: {
  onClick: () => void;
  label?: string;
}) {
  const { t } = useI18n();
  return (
    <button className="primary" onClick={onClick}>
      <PlusIcon size={16} />
      {label ?? t("addNew")}
    </button>
  );
}
// DeleteButton is the app's one delete (04/12): soft red, its bin and its
// word; in an .actions row it goes first, the farthest from the save.
export function DeleteButton({
  label,
  disabled,
  onClick,
}: {
  label?: string;
  disabled?: boolean;
  onClick: () => void;
}) {
  const { t } = useI18n();
  return (
    <button
      type="button"
      className="danger-button"
      disabled={disabled}
      onClick={onClick}
    >
      <TrashIcon size={16} />
      {label ?? t("delete")}
    </button>
  );
}
// useConfirm is Confirm for a handler: ask(text) shows it and resolves
// true for the action, false for Cancel or Esc; dialog is placed in the
// page (anywhere: it is modal).
export function useConfirm() {
  const { t } = useI18n();
  const [asked, setAsked] = useState<{
    text: string;
    action?: string;
    safe?: boolean;
    answer: (yes: boolean) => void;
  } | null>(null);
  // safe: the action deletes none of the person's files (an import, a
  // project taken off its folder): the plain primary
  const ask = (text: string, action?: string, safe?: boolean) =>
    new Promise<boolean>((answer) => setAsked({ text, action, safe, answer }));
  const reply = (yes: boolean) => {
    asked?.answer(yes);
    setAsked(null);
  };
  const dialog = asked && (
    <Confirm
      text={asked.text}
      action={asked.action}
      safe={asked.safe}
      onConfirm={() => reply(true)}
      onCancel={() => reply(false)}
    />
  );
  // remove asks, then deletes path: done after it, fail with why not.
  const remove = async (
    path: string,
    done: () => void,
    fail: (why: string) => void,
  ) => {
    if (!(await ask(t("deleteConfirm")))) return;
    api(path, "DELETE")
      .then(done)
      .catch((e) => fail(message(e)));
  };
  // erase sends DELETE path, asked already; a file the trash cannot take
  // (a disk without one) is asked again, for good, as any desktop program
  // does (09/12). True once deleted; an error is thrown.
  const erase = async (path: string) => {
    try {
      await api(path, "DELETE");
    } catch (e) {
      // the person said no in the system's own dialog: nothing to say
      if (e instanceof ApiError && e.code === "SERVE_CANCELLED") return false;
      if (!(e instanceof ApiError) || e.code !== "SERVE_NO_TRASH") throw e;
      if (!(await ask(t("noTrashConfirm"), t("deleteForever")))) return false;
      await api(path + "?forever=true", "DELETE");
    }
    return true;
  };
  return [dialog, ask, remove, erase] as const;
}
// Confirm asks before something that cannot be undone, as a modal dialog:
// it takes the focus (on Cancel, the safe answer), keeps it, and Esc
// cancels; closing it gives the focus back to where it was.
// lastInputPointer says whether the person last used a pointer (mouse,
// touch, pen) rather than a key: a focus given by script shows its ring
// only to the keyboard.
let pointerLast = false;
if (typeof window !== "undefined") {
  window.addEventListener("pointerdown", () => (pointerLast = true), true);
  window.addEventListener("keydown", () => (pointerLast = false), true);
}
export function lastInputPointer() {
  return pointerLast;
}

export function Confirm({
  text,
  action,
  safe = false,
  onConfirm,
  onCancel,
}: {
  text: string;
  // action names what is confirmed (Delete, unless told)
  action?: string;
  // safe: what is confirmed deletes nothing, the primary without the bin
  safe?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  const { t } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const cancel = useRef<HTMLButtonElement>(null);
  // byPointer: asked with the mouse, Cancel takes the focus without its
  // ring (the browser shows one for a focus given by script, 09/12);
  // the first key shows it again
  const [byPointer, setByPointer] = useState(lastInputPointer);
  useEffect(() => {
    const d = dialog.current;
    const back = document.activeElement as HTMLElement | null;
    // its menu's button, if what asked was an item of a menu now gone
    // (audit 17/12: Delete's item went with its menu, the focus to the
    // page)
    const menu = back?.closest("details")?.querySelector("summary");
    d?.showModal(); // it focuses its first button: Cancel is the one
    cancel.current?.focus();
    return () => {
      d?.close();
      if (back?.isConnected) back.focus();
      else if (menu?.isConnected) menu.focus();
    };
  }, []);
  return (
    <dialog
      ref={dialog}
      className={"confirm" + (byPointer ? " pointer-focus" : "")}
      onKeyDown={() => setByPointer(false)}
      role="alertdialog"
      aria-label={action ?? t("delete")}
      onCancel={(e) => {
        e.preventDefault();
        onCancel();
      }}
    >
      <p>{text}</p>
      {/* a dialog's own order: cancel, then what it asks */}
      <div className="actions dialog-actions">
        {/* type button: a dialog asked from inside a form submits nothing */}
        <button type="button" ref={cancel} onClick={onCancel}>
          {t("cancel")}
        </button>
        <button
          type="button"
          className={safe ? "primary" : "danger-button"}
          onClick={onConfirm}
        >
          {!safe && <TrashIcon size={16} />}
          {action ?? t("delete")}
        </button>
      </div>
    </dialog>
  );
}

export function tabKeys(event: import("react").KeyboardEvent<HTMLDivElement>) {
  const tabs = Array.from(
    event.currentTarget.querySelectorAll<HTMLButtonElement>("[role=tab]"),
  );
  const current = tabs.indexOf(document.activeElement as HTMLButtonElement);
  let next: number;
  switch (event.key) {
    case "ArrowRight":
      next = (current + 1) % tabs.length;
      break;
    case "ArrowLeft":
      next = (current - 1 + tabs.length) % tabs.length;
      break;
    case "Home":
      next = 0;
      break;
    case "End":
      next = tabs.length - 1;
      break;
    default:
      return;
  }
  event.preventDefault();
  tabs[next]?.focus();
  tabs[next]?.click();
}

export function RestartControl({
  onRestart,
  why,
}: {
  onRestart?: () => void;
  // why: what waits for the restart, for the tooltip
  why?: string;
}) {
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  const [, setError] = useErrorNote();
  const label = `${t("restart")}: ${t("restartHelp")}${why ? ` (${why})` : ""}`;
  return (
    <>
      <button
        className={`icon-button restart${busy ? " busy" : ""}${why ? " pending" : ""}`}
        disabled={busy}
        aria-label={label}
        title={label}
        onClick={async () => {
          setBusy(true);
          setError("");
          try {
            await api("/v1/restart", "POST");
            await waitForServer(t("serverTimeout"));
            onRestart?.();
          } catch (e) {
            setError(message(e));
          } finally {
            setBusy(false);
          }
        }}
      >
        <RefreshIcon size={18} />
      </button>
      <span role="status" className="sr-only">
        {busy ? t("restarting") : ""}
      </span>
    </>
  );
}
// useOpened keeps a screen's form on the item its address names (key: its
// name, newItem for a new one, "" for none): open fills the form, once per
// key, so that a reload of the list does not reset what is being typed;
// close empties it; gone is called for a name no longer in the list.
export function useOpened<T>(
  key: string,
  items: T[],
  loaded: boolean,
  nameOf: (item: T) => string,
  open: (item?: T) => void,
  close: () => void,
  gone: () => void,
) {
  const shown = useRef("");
  useEffect(() => {
    if (!key) {
      if (shown.current) close();
      shown.current = "";
      return;
    }
    if (key === shown.current) return;
    if (key === newItem) {
      shown.current = key;
      open();
      return;
    }
    if (!loaded) return;
    const item = items.find((i) => nameOf(i) === key);
    if (item) {
      shown.current = key;
      open(item);
    } else gone();
  }, [key, items, loaded]);
}
// ListInput edits a list as text, one item per line (lines) or between
// commas: it keeps the text as typed, so that the separator being typed
// stays, and gives the list without empty items. A list changed from
// outside (another item opened) replaces the text.
export function ListInput({
  value,
  onChange,
  lines = false,
}: {
  value: string[];
  onChange: (list: string[]) => void;
  lines?: boolean;
}) {
  const join = lines ? "\n" : ", ";
  const [text, setText] = useState(value.join(join));
  const given = useRef(value);
  useEffect(() => {
    if (value.join("\n") !== given.current.join("\n")) {
      given.current = value;
      setText(value.join(join));
    }
  }, [value]);
  const change = (next: string) => {
    setText(next);
    const list = next
      .split(lines ? "\n" : ",")
      .map((s) => s.trim())
      .filter(Boolean);
    given.current = list;
    onChange(list);
  };
  return lines ? (
    <textarea value={text} onChange={(e) => change(e.target.value)} />
  ) : (
    <input value={text} onChange={(e) => change(e.target.value)} />
  );
}
// usePolling calls poll every so often while the page is seen (not in a
// hidden tab), restarted when deps change; poll is always the latest
// (no interval keeps an old closure).
export function usePolling(poll: () => void, every: number, deps: unknown[]) {
  const latest = useRef(poll);
  latest.current = poll;
  useEffect(() => {
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") latest.current();
    }, every);
    return () => clearInterval(timer);
  }, deps);
}

// BackButton is the way back of a page inside a page: a word with its
// arrow, apart from the title, as the way forward ("Manage … ›") is a
// word with its arrow (03/12: the arrow alone read as the title's).
export function BackButton({ onClick }: { onClick: () => void }) {
  const { t } = useI18n();
  return (
    <button type="button" className="icon-text back-button" onClick={onClick}>
      <ChevronLeftIcon size={16} />
      {t("back")}
    </button>
  );
}

// InfoTip is an (i) that tells a field's detail: on the pointer, on the
// focus of Tab and on a tap, and Esc or leaving hides it. The same bubble
// as an agent card's description (05/12).
export function InfoTip({ text }: { text: string }) {
  const { t } = useI18n();
  const id = useId();
  const [open, setOpen] = useState(false);
  return (
    <span
      className="info-tip"
      onMouseEnter={() => setOpen(true)}
      onMouseLeave={() => setOpen(false)}
    >
      <button
        type="button"
        className="icon-button"
        aria-label={t("moreInfo")}
        aria-describedby={id}
        onClick={() => setOpen(true)}
        onFocus={() => setOpen(true)}
        onBlur={() => setOpen(false)}
        onKeyDown={(e) => {
          if (e.key === "Escape") setOpen(false);
        }}
      >
        <InfoIcon size={16} />
      </button>
      <span role="tooltip" id={id} className="tip-bubble" hidden={!open}>
        {text}
      </span>
    </span>
  );
}

// FadingTitle is a title on one line that, when cut, fades out instead of
// ending in dots (they read as a menu's button, 05/12); only when cut, so
// a short one keeps its last letters.
export function FadingTitle({ text }: { text: string }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [cut, setCut] = useState(false);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => setCut(el.scrollWidth > el.clientWidth + 1);
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(el);
    return () => watch.disconnect();
  }, [text]);
  return (
    <span ref={ref} className={"topbar-title" + (cut ? " cut" : "")}>
      {text}
    </span>
  );
}

// TitlePending is a title still being written: a quiet bar of a
// title's width on its line (the line keeps its height: nothing moves
// when the title comes), its words for screen readers (text, short).
export function TitlePending({ text }: { text: string }) {
  return (
    <span className="title-pending">
      <span className="sr-only">{text}</span>
      <span className="title-shimmer" aria-hidden="true" />
    </span>
  );
}

// FilledField is a secondary field (08/12): the quiet grey of the
// buttons beside it, no frame, a little darker while written in
// (.filled-input, a textarea's too); its ×, inside at its end, empties it
// (onClear), after the tools given.
export function FilledField({
  value,
  label,
  placeholder,
  disabled,
  inputRef,
  onChange,
  onBlur,
  onClear,
  tools,
}: {
  value: string;
  label: string;
  placeholder?: string;
  disabled?: boolean;
  inputRef?: Ref<HTMLInputElement>;
  onChange: (value: string) => void;
  onBlur?: () => void;
  onClear: () => void;
  // tools: more buttons inside the field, before its ×
  tools?: ReactNode;
}) {
  const { t } = useI18n();
  return (
    <div className="filled-field">
      <input
        className="filled-input"
        ref={inputRef}
        value={value}
        spellCheck={false}
        placeholder={placeholder}
        aria-label={label}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
        onBlur={onBlur}
      />
      <span className="filled-field-tools">
        {tools}
        <button
          type="button"
          className="icon-button"
          aria-label={`${t("remove")}: ${label}`}
          title={t("remove")}
          disabled={disabled}
          onClick={onClear}
        >
          <XIcon size={14} />
        </button>
      </span>
    </div>
  );
}

// perPage: the items on a page of the app's lists (chats, projects: 20)
export const perPage = 20;

// pageCount is how many pages total items fill.
export function pageCount(total: number) {
  return Math.max(1, Math.ceil(total / perPage));
}

// Pages are a list's numbered pages (chats, projects), with the way to
// the one before and after; nothing when there is one.
export function Pages({
  page,
  last,
  onPage,
}: {
  page: number;
  last: number;
  onPage: (n: number) => void;
}) {
  const { t } = useI18n();
  // an arrow that ends disabled (the first page, the last) would drop the
  // focus: it goes to the page's number
  function go(n: number, from: HTMLElement) {
    turn(n, from);
    if (n === 1 || n === last)
      requestAnimationFrame(() => {
        if (
          document.activeElement === from ||
          document.activeElement === document.body
        )
          from
            .closest(".pages")
            ?.querySelector<HTMLElement>('[aria-current="page"]')
            ?.focus();
      });
  }
  // turn shows page n from its top, as a website's pages (11/12): the
  // list the page scrolls in goes back up
  function turn(n: number, from: HTMLElement) {
    onPage(n);
    scrollerOf(from)?.scrollTo({ top: 0 });
  }
  if (last < 2) return null;
  return (
    <nav className="pages" aria-label={t("pages")}>
      <button
        aria-label={t("previousPage")}
        disabled={page === 1}
        onClick={(e) => go(page - 1, e.currentTarget)}
      >
        <ChevronLeftIcon size={16} />
      </button>
      {numbers(page, last).map((n, i) =>
        n === 0 ? (
          <span key={"gap" + i} className="pages-gap" aria-hidden="true">
            …
          </span>
        ) : (
          <button
            key={n}
            aria-current={n === page ? "page" : undefined}
            onClick={(e) => turn(n, e.currentTarget)}
          >
            {n}
          </button>
        ),
      )}
      <button
        aria-label={t("nextPage")}
        disabled={page === last}
        onClick={(e) => go(page + 1, e.currentTarget)}
      >
        <ChevronRightIcon size={16} />
      </button>
    </nav>
  );
}

// scrollerOf is the box el scrolls in: its nearest ancestor that
// scrolls, else the document's.
function scrollerOf(el: HTMLElement): Element | null {
  for (let p = el.parentElement; p; p = p.parentElement) {
    const y = getComputedStyle(p).overflowY;
    if ((y === "auto" || y === "scroll") && p.scrollHeight > p.clientHeight)
      return p;
  }
  return document.scrollingElement;
}

// numbers are the pages shown: all up to 7, else the first, the last and
// the ones beside the current, 0 for a gap.
export function numbers(page: number, last: number): number[] {
  if (last <= 7) return Array.from({ length: last }, (_, i) => i + 1);
  const from = Math.max(2, Math.min(page - 1, last - 4));
  const to = Math.min(last - 1, Math.max(page + 1, 5));
  const out = [1];
  if (from > 2) out.push(0);
  for (let n = from; n <= to; n++) out.push(n);
  if (to < last - 1) out.push(0);
  out.push(last);
  return out;
}
