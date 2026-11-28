import { useEffect, useState } from "react";
import { api, enc, message, response } from "./api";
import { LayersIcon, XIcon } from "./icons";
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

// kindLabel is what a kind is called in the app.
export function kindLabel(kind: string, t: (k: Key) => string) {
  return t(("kind_" + kind) as Key) || kind;
}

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
    <button className="item-card artifact-card" onClick={onOpen}>
      <LayersIcon />
      <span className="item-card-text">
        <strong>{a.title}</strong>
        <span className="muted">{kindLabel(a.kind, t)}</span>
      </span>
    </button>
  );
}

// ArtifactPanel is an artifact beside the chat; Esc or × closes it.
export function ArtifactPanel({
  a,
  open,
  onClose,
  onForget,
}: {
  a: Artifact;
  open: boolean;
  onClose: () => void;
  onForget: () => void;
}) {
  const { t } = useI18n();
  return (
    <aside
      className="artifacts"
      aria-label={a.title}
      onKeyDown={(e) => {
        if (e.key === "Escape") onClose();
      }}
    >
      <header>
        <div className="artifact-head">
          <h2>{a.title}</h2>
          <p className="muted artifact-path">{a.path}</p>
        </div>
        {/* the panel takes the focus when it opens (over the chat on a
            narrow screen); Esc closes it */}
        <button
          className="icon"
          autoFocus
          onClick={onClose}
          aria-label={t("close")}
        >
          <XIcon />
        </button>
      </header>
      <ArtifactBody
        key={a.id + a.updated}
        a={a}
        open={open}
        onForget={onForget}
      />
    </aside>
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
          <div className="artifact-head">
            <h1>{shown.title}</h1>
            <p className="muted artifact-path">{shown.path}</p>
          </div>
          <button onClick={() => onChat(shown.scope)}>{t("openChat")}</button>
        </div>
        <div className="surface artifact-page">
          <ArtifactBody
            key={shown.id + shown.updated}
            a={shown}
            open={list.open}
            onForget={() => {
              setList((l) => ({
                ...l,
                artifacts: l.artifacts.filter((x) => x.id !== shown.id),
              }));
              onPath([], { replace: true });
            }}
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
            <LayersIcon />
            <span className="item-card-text">
              <strong>{a.title}</strong>
              <span className="muted">
                {kindLabel(a.kind, t)} · {a.conversation_title || a.scope}
              </span>
            </span>
          </button>
        ))}
      </div>
    </>
  );
}

// ArtifactBody is what to do with an artifact (open it, show its folder,
// or download it) and the file shown: as itself, or its code.
function ArtifactBody({
  a,
  open,
  onForget,
}: {
  a: Artifact;
  open: boolean;
  onForget: () => void;
}) {
  const { t } = useI18n();
  const [error, setError] = useState("");
  const [code, setCode] = useState(false);
  function ask(folder: boolean) {
    setError("");
    api(`/v1/artifacts/${enc(a.id)}/open`, "POST", { folder }).catch((e) =>
      setError(message(e)),
    );
  }
  // a file gone: say so, and take it off the list (nothing else is lost)
  if (a.state === "missing")
    return (
      <>
        <p className="muted">{t("artifactGone")}</p>
        <ErrorBox error={error} />
        <button
          onClick={() =>
            api(`/v1/artifacts/${enc(a.id)}`, "DELETE")
              .then(onForget)
              .catch((e) => setError(message(e)))
          }
        >
          {t("removeFromList")}
        </button>
      </>
    );
  return (
    <>
      {a.state === "changed" && <p className="muted">{t("artifactChanged")}</p>}
      <div className="artifact-actions">
        {previewed.has(a.kind) && (
          <div className="segmented" role="group" aria-label={t("view")}>
            <button aria-pressed={!code} onClick={() => setCode(false)}>
              {t("preview")}
            </button>
            <button aria-pressed={code} onClick={() => setCode(true)}>
              {t("code")}
            </button>
          </div>
        )}
        <div className="spacer" />
        {open ? (
          <>
            <button onClick={() => ask(true)}>{t("showInFolder")}</button>
            <button className="primary" onClick={() => ask(false)}>
              {t("open")}
            </button>
          </>
        ) : (
          <a className="button primary" href={content(a) + "?download"}>
            {t("download")}
          </a>
        )}
      </div>
      <ErrorBox error={error} />
      <Preview a={a} code={code} />
    </>
  );
}

// Preview shows the file: a page in a sandbox of no origin, an image or
// a PDF as itself, Markdown, Mermaid and SVG drawn, any other text as
// code; with code, the text of what is drawn.
function Preview({ a, code }: { a: Artifact; code: boolean }) {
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
      .then(setText)
      .catch((e) => {
        if (!abort.signal.aborted) setError(message(e));
      });
    return () => abort.abort();
  }, [a.id, textual]);
  if (error) return <ErrorBox error={error} />;
  if (a.kind === "image")
    return <img className="artifact-image" src={content(a)} alt={a.title} />;
  if (a.kind === "pdf")
    return (
      <iframe className="artifact-frame" src={content(a)} title={a.title} />
    );
  if (a.kind === "file") return <p className="muted">{t("noPreview")}</p>;
  if (large) return <p className="muted">{t("tooLargeToShow")}</p>;
  if (a.kind === "html" && !code)
    return (
      <iframe
        className="artifact-frame"
        sandbox="allow-scripts"
        src={content(a) + "?view"}
        title={a.title}
      />
    );
  if (text === null) return <p className="muted">{t("loading")}</p>;
  if (code || !previewed.has(a.kind))
    return <Markdown text={fenced(text, a.language || codeLanguage(a.kind))} />;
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
