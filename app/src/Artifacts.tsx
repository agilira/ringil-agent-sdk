import { useEffect, useRef, useState, type ReactNode } from "react";
import { api, enc, message, response } from "./api";
import {
  XIcon,
  LayersIcon,
  EyeIcon,
  CodeIcon,
  FolderOpenIcon,
  ExternalLinkIcon,
  DownloadIcon,
  MessageIcon,
  CopyIcon,
  CheckIcon,
} from "./icons";
import { KindTile, categoryOf, kindLine } from "./category";
import { useI18n, type Key } from "./i18n";
import type { Artifact, Artifacts } from "./types";
import { Markdown, Mermaid, ErrorBox, useOpened } from "./ui";
import type { PathSetter } from "./state";

// An artifact is a file an agent made for the user, where the user
// wanted it; the app shows it and, on one's own computer, opens it with
// the computer's program or shows its folder; in a container (open
// false) it downloads it.

const content = (a: Artifact) => `/v1/artifacts/${enc(a.id)}/content`;

// maxPreview bounds a text shown in the app, in bytes.
const maxPreview = 2 << 20;

// previewed are the kinds shown as themselves, with their code beside.
const previewed = new Set(["markdown", "html", "svg", "mermaid"]);

// ArtifactCard is an artifact in the chat, where the agent made it: it
// opens the panel beside the chat.
export function ArtifactCard({
  a,
  onOpen,
}: {
  a: Artifact;
  onOpen: () => void;
}) {
  const { t } = useI18n();
  return (
    <button className="artifact-card" onClick={onOpen}>
      <KindTile category={categoryOf(a)} />
      <span className="artifact-card-text">
        <span className="artifact-card-title">{a.title}</span>
        <span className="artifact-card-kind">{kindLine(a, t)}</span>
      </span>
    </button>
  );
}

// ArtifactPanel is an artifact beside the chat, half of it (reference
// 08): its bar on top, the file under it edge to edge. Esc or × closes
// it; the bar's last but one goes to the Artifacts page, with how many
// the conversation has.
export function ArtifactPanel({
  a,
  open,
  count,
  onClose,
  onForget,
  onArtifacts,
}: {
  a: Artifact;
  open: boolean;
  count: number;
  onClose: () => void;
  onForget: () => void;
  onArtifacts: () => void;
}) {
  const { t } = useI18n();
  // the panel takes the focus when an artifact opens in it (over the chat
  // on a narrow screen): once, not when the file changes under a run
  // (the person may be writing)
  const panel = useRef<HTMLElement>(null);
  useEffect(() => {
    panel.current?.querySelector<HTMLElement>(".bar-close")?.focus();
  }, [a.id]);
  return (
    <aside
      ref={panel}
      className="artifacts"
      aria-label={a.title}
      onKeyDown={(e) => {
        if (e.key === "Escape") onClose();
      }}
    >
      <ArtifactView
        key={a.id + a.updated}
        a={a}
        open={open}
        onForget={onForget}
        extra={
          <>
            <BarButton
              label={`${t("artifacts")}: ${count}`}
              onClick={onArtifacts}
            >
              <LayersIcon size={16} />
              {count > 0 && (
                <span className="bar-count" aria-hidden="true">
                  {count}
                </span>
              )}
            </BarButton>
            <BarButton
              label={t("close")}
              onClick={onClose}
              className="bar-close"
            >
              <XIcon size={16} />
            </BarButton>
          </>
        }
      />
    </aside>
  );
}

// BarButton is an icon of an artifact's bar: its name is for screen
// readers and the tooltip.
function BarButton({
  label,
  onClick,
  className = "",
  children,
}: {
  label: string;
  onClick: () => void;
  className?: string;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      className={"bar-button " + className}
      aria-label={label}
      title={label}
      onClick={onClick}
    >
      {children}
    </button>
  );
}

// ArtifactsPage lists the artifacts of every conversation, the latest
// first; one opened is shown with what it was made in. Which one is open
// is the address's: path [id].
export function ArtifactsPage({
  path,
  onPath,
  onChat,
  onList,
}: {
  path: string[];
  onPath: PathSetter;
  onChat: (conversation: string) => void;
  onList: (items: Artifact[]) => void;
}) {
  const { t } = useI18n();
  const [list, setList] = useState<Artifacts>({ open: false, artifacts: [] });
  const [loaded, setLoaded] = useState(false);
  const [shown, setShown] = useState<Artifact | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    api<Artifacts>("/v1/artifacts")
      .then((x) => {
        setList(x);
        onList(x.artifacts);
        setLoaded(true);
      })
      .catch((e) => setError(message(e)));
  }, []);
  useOpened(
    // an address of another depth names none: gone takes it to the list
    path.length === 0 ? "" : path.length === 1 ? path[0] : "~",
    list.artifacts,
    loaded,
    (a) => a.id,
    (a) => setShown(a ?? null),
    () => setShown(null),
    () => onPath([], { replace: true }), // an artifact no longer there
  );
  if (shown)
    return (
      <>
        <div className="page-header">
          <h1>{shown.title}</h1>
        </div>
        <div className="artifact-page">
          <ArtifactView
            key={shown.id + shown.updated}
            a={shown}
            open={list.open}
            onForget={() => {
              const rest = list.artifacts.filter((x) => x.id !== shown.id);
              setList({ ...list, artifacts: rest });
              onList(rest);
              onPath([], { replace: true });
            }}
            extra={
              <BarButton
                label={t("openChat")}
                onClick={() => onChat(shown.scope)}
              >
                <MessageIcon size={16} />
              </BarButton>
            }
          />
        </div>
      </>
    );
  return (
    <>
      <div className="page-header">
        <h1>{t("artifacts")}</h1>
      </div>
      <ErrorBox error={error} />
      {loaded && list.artifacts.length === 0 && (
        <p className="muted">{t("noArtifacts")}</p>
      )}
      <div className="card-list">
        {list.artifacts.map((a) => (
          <button
            key={a.id}
            className="item-card"
            onClick={() => onPath([a.id])}
          >
            <KindTile category={categoryOf(a)} />
            <span className="item-card-text">
              <strong>{a.title}</strong>
              <span className="muted">
                {kindLine(a, t)} · {a.conversation_title || a.scope}
              </span>
            </span>
          </button>
        ))}
      </div>
    </>
  );
}

// ArtifactView is an artifact with its bar (reference 08 and 15): at the
// left preview or code, the file's name and what it is; at the right
// icons only, its folder and open it (on one's own computer) or download
// it (in a container), then what the place adds (extra). The file
// under it, edge to edge; its full path in the name's tooltip.
function ArtifactView({
  a,
  open,
  onForget,
  extra,
}: {
  a: Artifact;
  open: boolean;
  onForget: () => void;
  extra?: ReactNode;
}) {
  const { t } = useI18n();
  const [error, setError] = useState("");
  const [code, setCode] = useState(false);
  // text is the file's, once read: Copy in the bar while its code is shown
  const [text, setText] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  function ask(folder: boolean) {
    setError("");
    api(`/v1/artifacts/${enc(a.id)}/open`, "POST", { folder }).catch((e) =>
      setError(message(e)),
    );
  }
  const missing = a.state === "missing";
  return (
    <div className="artifact-view">
      <div className="artifact-bar">
        {previewed.has(a.kind) && !missing && (
          <div className="segmented" role="group" aria-label={t("view")}>
            <button
              aria-pressed={!code}
              aria-label={t("preview")}
              title={t("preview")}
              onClick={() => setCode(false)}
            >
              <EyeIcon size={16} />
            </button>
            <button
              aria-pressed={code}
              aria-label={t("code")}
              title={t("code")}
              onClick={() => setCode(true)}
            >
              <CodeIcon size={16} />
            </button>
          </div>
        )}
        <span className="artifact-name" title={a.path}>
          <span className="artifact-file">{fileName(a.path)}</span>
          <span className="artifact-what">
            {" "}
            · {t(("cat_" + categoryOf(a)) as Key)}
          </span>
        </span>
        <span className="bar-tools">
          {(code || !previewed.has(a.kind)) && text !== null && (
            <BarButton
              label={t(copied ? "copied" : "copy")}
              onClick={() =>
                navigator.clipboard
                  .writeText(text)
                  .then(() => {
                    setCopied(true);
                    setTimeout(() => setCopied(false), 1500);
                  })
                  .catch((e) => setError(message(e)))
              }
            >
              {copied ? <CheckIcon size={16} /> : <CopyIcon size={16} />}
            </BarButton>
          )}
          {!missing &&
            (open ? (
              <>
                <BarButton label={t("showInFolder")} onClick={() => ask(true)}>
                  <FolderOpenIcon size={16} />
                </BarButton>
                <BarButton label={t("open")} onClick={() => ask(false)}>
                  <ExternalLinkIcon size={16} />
                </BarButton>
              </>
            ) : (
              <a
                className="bar-button"
                href={content(a) + "?download"}
                aria-label={t("download")}
                title={t("download")}
              >
                <DownloadIcon size={16} />
              </a>
            ))}
          {extra}
        </span>
      </div>
      <ErrorBox error={error} />
      <div className="artifact-body">
        {missing ? (
          // a file gone: say so, and take it off the list (nothing else is lost)
          <div className="artifact-note">
            <p className="muted">{t("artifactGone")}</p>
            <button
              onClick={() =>
                api(`/v1/artifacts/${enc(a.id)}`, "DELETE")
                  .then(onForget)
                  .catch((e) => setError(message(e)))
              }
            >
              {t("removeFromList")}
            </button>
          </div>
        ) : (
          <>
            {a.state === "changed" && (
              <p className="muted artifact-note">{t("artifactChanged")}</p>
            )}
            <Preview a={a} code={code} onText={setText} />
          </>
        )}
      </div>
    </div>
  );
}

// fileName is a path's last part, on any system.
function fileName(path: string) {
  return path.split(/[\\/]/).pop() || path;
}

// Preview shows the file: a page in a sandbox of no origin, an image or
// a PDF as itself, Markdown, Mermaid and SVG drawn, any other text as
// code; with code, the text of what is drawn.
function Preview({
  a,
  code,
  onText,
}: {
  a: Artifact;
  code: boolean;
  // onText hands the text read to the view (its Copy)
  onText: (text: string) => void;
}) {
  const { t } = useI18n();
  const [text, setText] = useState<string | null>(null);
  const [error, setError] = useState("");
  // a text too long to show is opened or downloaded instead
  const large = a.size > maxPreview;
  const textual =
    a.kind !== "image" && a.kind !== "pdf" && a.kind !== "file" && !large;
  useEffect(() => {
    if (!textual) return;
    const abort = new AbortController();
    response(content(a), { signal: abort.signal })
      .then((r) => r.text())
      .then((x) => {
        setText(x);
        onText(x);
      })
      .catch((e) => {
        if (!abort.signal.aborted) setError(message(e));
      });
    return () => abort.abort();
  }, [a.id, textual]);
  if (error)
    return (
      <div className="artifact-note">
        <ErrorBox error={error} />
      </div>
    );
  if (a.kind === "image")
    return <img className="artifact-image" src={content(a)} alt={a.title} />;
  if (a.kind === "pdf")
    return (
      <iframe className="artifact-frame" src={content(a)} title={a.title} />
    );
  if (a.kind === "file")
    return <p className="muted artifact-note">{t("noPreview")}</p>;
  if (large)
    return <p className="muted artifact-note">{t("tooLargeToShow")}</p>;
  if (a.kind === "html" && !code)
    return (
      <iframe
        className="artifact-frame"
        sandbox="allow-scripts"
        src={content(a) + "?view"}
        title={a.title}
      />
    );
  if (text === null)
    return <p className="muted artifact-note">{t("loading")}</p>;
  if (code || !previewed.has(a.kind))
    return (
      <div className="artifact-code">
        <Markdown text={fenced(text, a.language || codeLanguage(a.kind))} />
      </div>
    );
  if (a.kind === "markdown") return <Markdown text={text} />;
  if (a.kind === "mermaid") return <Mermaid text={text} />;
  return (
    <img
      className="artifact-image"
      alt={a.title}
      src={`data:image/svg+xml;charset=utf-8,${enc(text)}`}
    />
  );
}

// codeLanguage is the highlighting of a drawn kind's code.
function codeLanguage(kind: string) {
  return { html: "html", svg: "xml", markdown: "markdown" }[kind] ?? "";
}

function fenced(text: string, language = "") {
  const longest = Math.max(
    2,
    ...(text.match(/`+/g) ?? []).map((s) => s.length),
  );
  const fence = "`".repeat(longest + 1);
  return `${fence}${language.replace(/[^a-z0-9_-]/gi, "")}\n${text}\n${fence}`;
}
