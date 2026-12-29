import { useEffect, useRef, useState, type RefObject } from "react";
import { opens } from "./actions";
import { extension } from "./category";
import { opensOut } from "./docformat";
import { showZoom, useZoom, type Zoom } from "./doczoom";
import { useI18n, type Key } from "./i18n";

// Said is what the server's page of an Office file (serve/office.js) says.
type Said = {
  sheets?: { name: string; at: number }[];
  sheet?: number;
  scale?: number;
  ready?: boolean;
  failed?: boolean;
  missing?: boolean;
  large?: boolean;
  gone?: boolean;
  // link: one of the file's, clicked: the page opens nothing itself
  link?: string;
};

// saidOf is a message of that page's read: a hostile file may be in it,
// so nothing is taken but what is of its kind.
export function saidOf(data: unknown): Said | null {
  const said = (data as { ringilOffice?: unknown } | null)?.ringilOffice;
  if (!said || typeof said !== "object") return null;
  const s = said as Record<string, unknown>;
  const out: Said = {};
  if (Array.isArray(s.sheets))
    out.sheets = s.sheets.slice(0, 500).flatMap((x) => {
      const { name, at } = (x ?? {}) as { name?: unknown; at?: unknown };
      return typeof name === "string" && Number.isInteger(at)
        ? [{ name: name.slice(0, 100), at: at as number }]
        : [];
    });
  if (Number.isInteger(s.sheet)) out.sheet = s.sheet as number;
  if (typeof s.scale === "number" && s.scale > 0 && s.scale < 100)
    out.scale = s.scale;
  for (const k of ["ready", "failed", "missing", "large", "gone"] as const)
    if (s[k] === true) out[k] = true;
  if (typeof s.link === "string" && opensOut(s.link)) out.link = s.link;
  return out;
}

// whyNot is why the file is not shown, "" when it is.
const whyNot = (said: Said): Key | "" =>
  said.missing
    ? "officeMissing"
    : said.large
      ? "tooLargeToShow"
      : said.gone
        ? "artifactGone"
        : said.failed
          ? "officeFailed"
          : "";

// useSaid is what the page in frame has said until now.
function useSaid(
  frame: RefObject<HTMLIFrameElement | null>,
  src: string,
): Said {
  const [said, setSaid] = useState<Said>({});
  useEffect(() => {
    setSaid({});
  }, [src]);
  useEffect(() => {
    const hear = (e: MessageEvent) => {
      if (e.source !== frame.current?.contentWindow) return;
      const { link, ...now } = saidOf(e.data) ?? {};
      // only while the person is in the file: it opens nothing by itself
      if (link && document.activeElement === frame.current)
        window.open(link, "_blank", "noreferrer");
      setSaid((was) => ({ ...was, ...now }));
    };
    window.addEventListener("message", hear);
    return () => window.removeEventListener("message", hear);
  }, [frame]);
  return said;
}

// SentPdf is a PDF sent with a message, in the browser's own viewer, or
// why it is not there (serve/attachments.go, notShown).
export function SentPdf({ src, title }: { src: string; title: string }) {
  const { t } = useI18n();
  const frame = useRef<HTMLIFrameElement>(null);
  const why = whyNot(useSaid(frame, src));
  if (why) return <p className="muted artifact-note">{t(why)}</p>;
  return (
    <iframe
      ref={frame}
      className="artifact-frame"
      allow="microphone 'none'; camera 'none'; geolocation 'none'"
      src={src}
      title={title}
    />
  );
}

// lines are a sheet of paper's while it loads, as wide as a text's: a
// title, then paragraphs, their last line short.
const lines = [38, 0, 96, 100, 93, 98, 54, 0, 97, 94, 100, 61, 0, 99, 95, 42];

// OfficeSkeleton is the file's shape until it is drawn (29/12, Antonio: a
// Word file is waited for, and nothing said it was coming): a page, a
// grid or slides, by its name; white in the dark too, as what comes.
export function OfficeSkeleton({ name }: { name: string }) {
  const { t } = useI18n();
  const kind = extension(name).slice(0, 3);
  return (
    <div className="office-loading" role="status">
      <span className="sr-only">{t("loading")}</span>
      {kind === "xls" ? (
        <div className="office-skeleton-grid" aria-hidden="true">
          {Array.from({ length: 32 }, (_, i) => (
            <span key={i} />
          ))}
        </div>
      ) : kind === "ppt" ? (
        [0, 1, 2].map((i) => (
          <div className="office-skeleton-slide" aria-hidden="true" key={i}>
            <span style={{ width: "52%" }} />
            <span style={{ width: "34%" }} />
          </div>
        ))
      ) : (
        <div className="office-skeleton-page" aria-hidden="true">
          {lines.map((w, i) => (
            <span key={i} style={{ width: w + "%" }} />
          ))}
        </div>
      )}
    </div>
  );
}

// OfficeView is a Word, Excel or PowerPoint file, drawn in a page of no
// origin (serve/office.go). Nothing around it (28/12, Antonio: no bars in
// the chat's panel) but a spreadsheet's sheets under it, when there are
// more than one; zoomed in its Canvas alone.
export function OfficeView({
  src,
  title,
  name,
  canvas = false,
}: {
  src: string;
  title: string;
  // name: the file's, its kind by its extension
  name: string;
  canvas?: boolean;
}) {
  const { t } = useI18n();
  const frame = useRef<HTMLIFrameElement>(null);
  const said = useSaid(frame, src);
  const { chosen } = useZoom();
  const tell = (what: { sheet?: number; zoom?: Zoom }) =>
    // its page is of no origin: no address to name
    frame.current?.contentWindow?.postMessage({ ringilOffice: what }, "*");
  useEffect(() => {
    if (said.ready) tell({ zoom: canvas ? chosen : null });
  }, [said.ready, canvas, chosen]);
  useEffect(() => {
    if (canvas && said.scale) showZoom(said.scale * 100);
  }, [canvas, said.scale]);
  const why = whyNot(said);
  if (why) return <p className="muted artifact-note">{t(why)}</p>;
  const sheets = said.sheets ?? [];
  return (
    <div className="office-view">
      <div className="office-page">
        <iframe
          ref={frame}
          className="artifact-frame"
          sandbox="allow-scripts"
          allow="microphone 'none'; camera 'none'; geolocation 'none'"
          src={src}
          title={title}
        />
        {!said.ready && <OfficeSkeleton name={name} />}
      </div>
      {sheets.length > 1 && (
        <div className="office-sheets" role="group" aria-label={t("sheets")}>
          {sheets.map((s) => (
            <button
              {...opens()}
              key={s.at}
              type="button"
              className="office-sheet"
              aria-pressed={s.at === said.sheet}
              onClick={() => tell({ sheet: s.at })}
            >
              {s.name}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
