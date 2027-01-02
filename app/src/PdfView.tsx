import {
  memo,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type RefObject,
} from "react";
import type { PageViewport, PDFPageProxy } from "pdfjs-dist";
import { opens } from "./actions";
import { opensOut } from "./docformat";
import { useI18n, type Key } from "./i18n";
import { OfficeSkeleton } from "./OfficeView";
import {
  canvasOf,
  layOut,
  maxPdf,
  openPdf,
  placeAt,
  places,
  scrollOf,
  sharp,
  tall,
  whyNotPdf,
  type Layout,
  type Pdf,
  type PdfPlace,
  type Size,
} from "./pdf";
import { keepPdf } from "./place";
import { printable } from "./pdfprint";
import { copying, pageAt, selecting } from "./pdftext";

// usePdf is the PDF at src, read again when its file changes (version):
// the one before stays on the screen until the new one is there.
function usePdf(src: string, version: string, size: number) {
  const [pdf, setPdf] = useState<Pdf>();
  const [why, setWhy] = useState<Key>();
  useEffect(() => {
    if (size > maxPdf) {
      setPdf(undefined);
      setWhy("tooLargeToShow");
      return;
    }
    const abort = new AbortController();
    openPdf(src, abort.signal).then(
      (p) => {
        if (abort.signal.aborted) return p.close();
        setWhy(undefined);
        setPdf(p);
      },
      (err) => {
        if (abort.signal.aborted) return;
        console.warn("PDF not shown:", err);
        setPdf(undefined);
        setWhy(whyNotPdf(err));
      },
    );
    return () => abort.abort();
  }, [src, version, size]);
  useEffect(() => pdf && (() => pdf.close()), [pdf]);
  return { pdf, why };
}

const restMs = 5000;

// PdfView is a PDF read: its pages one under the other, nothing around
// them (1/1, Antonio: no bar in the chat's panel), the same on every
// system. Each is as wide as the panel, never larger than it is.
export function PdfView({
  id,
  src,
  version,
  size,
  title,
}: {
  id: string;
  src: string;
  // version: the file's, another as it changes
  version: string;
  size: number;
  title: string;
}) {
  const { t } = useI18n();
  const { pdf, why } = usePdf(src, version, size);
  if (why) return <p className="muted artifact-note">{t(why)}</p>;
  if (!pdf)
    return (
      <div className="pdf-view">
        <OfficeSkeleton name="" />
      </div>
    );
  return <PdfPages id={id} pdf={pdf} title={title} />;
}

function PdfPages({ id, pdf, title }: { id: string; pdf: Pdf; title: string }) {
  const { t } = useI18n();
  const box = useRef<HTMLDivElement>(null);
  const [room, setRoom] = useState(0);
  const [screen, setScreen] = useState(0);
  const layout = useMemo(() => layOut(pdf.sizes, room), [pdf, room]);
  const laid = useRef(layout);
  const { near, see } = useNear(box);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const measure = () => {
      if (el.clientWidth) setRoom(el.clientWidth);
      setScreen(el.clientHeight);
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(el);
    return () => watch.disconnect();
  }, []);
  // a choice ends with the file it was made in
  useEffect(() => (box.current ? selecting(box.current) : undefined), [pdf]);
  useEffect(
    () =>
      box.current
        ? copying(box.current, pdf.sizes.length, (n) => textOf(pdf, n))
        : undefined,
    [pdf],
  );
  useEffect(() => printable(id, pdf), [id, pdf]);

  // the same place on the page, whatever its width now
  useLayoutEffect(() => {
    laid.current = layout;
    const place = places.get(id);
    if (room && place && box.current)
      box.current.scrollTop = scrollOf(layout, place);
  }, [id, layout, room]);
  useLayoutEffect(() => {
    if (room) see(layout);
  }, [see, layout, room, screen]);

  // the pages at rest: what the engine kept of the others is let go
  useEffect(() => {
    const rest = setTimeout(
      // refused while a page is drawn: the next rest does it
      () => void pdf.doc.cleanup().catch(() => {}),
      restMs,
    );
    return () => clearTimeout(rest);
  }, [pdf, near]);
  const goTo = useCallback(
    async (dest: unknown) => {
      const place = await placeOf(pdf, dest).catch(() => undefined);
      if (!place || !box.current) return;
      // the link goes with its page: the keys stay here
      box.current.focus({ preventScroll: true });
      box.current.scrollTop = scrollOf(laid.current, place);
    },
    [pdf],
  );
  return (
    <div
      ref={box}
      className="pdf-view"
      role="region"
      aria-label={title}
      tabIndex={0} // scrolled with the keys
      onScroll={(e) => {
        keepPdf(id, placeAt(laid.current, e.currentTarget.scrollTop));
        see(laid.current);
      }}
    >
      {room > 0 && (
        <div className="pdf-pages" style={{ height: tall(layout) }}>
          {near
            .filter((n) => n <= pdf.sizes.length) // the file before had more
            .map((n) => (
              <PdfPage
                key={n}
                pdf={pdf}
                n={n}
                size={pdf.sizes[n - 1]}
                scale={layout.scales[n - 1]}
                top={layout.tops[n - 1]}
                height={layout.heights[n - 1]}
                label={pageLabel(t, n, pdf.sizes.length)}
                goTo={goTo}
              />
            ))}
        </div>
      )}
    </div>
  );
}

const pageLabel = (t: (key: Key) => string, n: number, total: number) =>
  t("pdfPage").replace("{n}", String(n)).replace("{total}", String(total));

// useNear is the pages on the screen and those a screen away, by their
// number: the only ones there are (each of 10,000 with an element of its
// own, watched, stopped the app half a minute). see looks again.
function useNear(box: RefObject<HTMLElement | null>) {
  const [near, setNear] = useState<number[]>([]);
  const see = useCallback(
    (layout: Layout) => {
      const el = box.current;
      if (!el) return;
      const { scrollTop: top, clientHeight: screen } = el;
      const first = placeAt(layout, top - screen).page;
      const last = placeAt(layout, top + 2 * screen).page;
      const now = new Set<number>();
      for (let i = first; i <= last; i++) now.add(i + 1);
      // the pages a choice begins and ends in stay, or it is lost; those
      // between are read as it is copied (pdftext.ts)
      const chosen = document.getSelection();
      for (const n of [chosen?.anchorNode, chosen?.focusNode])
        if (n && el.contains(n) && pageAt(n)) now.add(pageAt(n));
      const all = [...now].sort((a, b) => a - b);
      setNear((was) => (was.join() === all.join() ? was : all));
    },
    [box],
  );
  return { near, see };
}

// textOf is the whole text of page n, its lines as they are.
async function textOf({ doc }: Pdf, n: number): Promise<string> {
  const { items } = await (await doc.getPage(n)).getTextContent();
  return items
    .map((i) => ("str" in i ? i.str + (i.hasEOL ? "\n" : "") : ""))
    .join("");
}

// placeOf is where a link of the file's leads, one of its names or a page.
async function placeOf(
  { doc, sizes }: Pdf,
  dest: unknown,
): Promise<PdfPlace | undefined> {
  const to = typeof dest === "string" ? await doc.getDestination(dest) : dest;
  if (!Array.isArray(to)) return;
  const [ref, kind, ...at] = to as [unknown, { name?: string }, ...unknown[]];
  const page =
    typeof ref === "number"
      ? ref
      : await doc.getPageIndex(ref as { num: number; gen: number });
  if (!sizes[page]) return;
  // only these two say how far down the page
  const named = kind?.name;
  const x = named === "XYZ" ? at[0] : 0;
  const y =
    named === "XYZ"
      ? at[1]
      : named?.startsWith("FitH") || named === "FitBH"
        ? at[0]
        : null;
  if (typeof y !== "number") return { page, part: 0 };
  const view = (await doc.getPage(page + 1)).getViewport({ scale: 1 });
  const [, down] = view.convertToViewportPoint(
    typeof x === "number" ? x : 0,
    y,
  );
  const part = down / sizes[page].height;
  return { page, part: Math.min(Math.max(part, 0), 1) };
}

type PageProps = {
  pdf: Pdf;
  n: number;
  size: Size;
  scale: number;
  top: number;
  height: number;
  label: string;
  goTo: (dest: unknown) => void;
};

const PdfPage = memo(function PdfPage(p: PageProps) {
  const style = {
    top: p.top,
    width: Math.round(p.size.width * p.scale),
    height: p.height,
    "--total-scale-factor": p.scale,
  };
  return (
    <div
      className="pdf-page"
      data-page={p.n}
      role="region"
      aria-label={p.label}
      style={style}
    >
      <PageDrawn {...p} />
    </div>
  );
});

// PageDrawn is a page near the screen: its picture, its text over it to
// choose and to be read aloud, its links.
function PageDrawn({ pdf, n, size, scale, goTo }: PageProps) {
  const [page, setPage] = useState<PDFPageProxy>();
  useEffect(() => {
    let gone = false;
    pdf.doc.getPage(n).then(
      (p) => !gone && setPage(p),
      (err) => console.warn("PDF page not read:", err),
    );
    return () => void (gone = true);
  }, [pdf, n]);
  useEffect(() => page && (() => void page.cleanup()), [page]);
  if (!page) return null;
  return (
    <>
      <Picture page={page} size={size} scale={scale} />
      <Text pdf={pdf} page={page} />
      <Links pdf={pdf} page={page} goTo={goTo} />
    </>
  );
}

function Picture({
  page,
  size,
  scale,
}: {
  page: PDFPageProxy;
  size: Size;
  scale: number;
}) {
  const holder = useRef<HTMLDivElement>(null);
  const at = sharp(size, scale, useDensity());
  useEffect(() => {
    let task: ReturnType<PDFPageProxy["render"]> | undefined;
    // as the panel is dragged the picture drawn is stretched, then drawn
    // again once it stands still; the first one at once
    const wait = setTimeout(
      () => {
        const viewport = page.getViewport({ scale: at });
        const drawn = canvasOf(viewport);
        task = page.render({ canvas: drawn, viewport });
        task.promise.then(
          () => {
            const old = holder.current?.firstElementChild;
            holder.current?.replaceChildren(drawn);
            free(old);
          },
          (err: { name?: string }) => {
            free(drawn);
            if (err?.name !== "RenderingCancelledException")
              console.warn("PDF page not drawn:", err);
          },
        );
      },
      holder.current?.firstElementChild ? 150 : 0,
    );
    return () => {
      clearTimeout(wait);
      task?.cancel();
    };
  }, [page, at]);
  useEffect(() => {
    const el = holder.current;
    return () => free(el?.firstElementChild);
  }, []);
  return <div ref={holder} className="pdf-picture" aria-hidden="true" />;
}

// free gives a canvas's memory back at once (WebKit keeps it else).
function free(el: Element | null | undefined) {
  if (el instanceof HTMLCanvasElement) el.width = el.height = 0;
}

// useDensity is the screen's pixels in one of the page's: another as the
// window moves to another screen.
function useDensity() {
  const [density, setDensity] = useState(() => window.devicePixelRatio || 1);
  useEffect(() => {
    const query = matchMedia(`(resolution: ${density}dppx)`);
    const changed = () => setDensity(window.devicePixelRatio || 1);
    query.addEventListener("change", changed);
    return () => query.removeEventListener("change", changed);
  }, [density]);
  return density;
}

function Text({ pdf, page }: { pdf: Pdf; page: PDFPageProxy }) {
  const holder = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = holder.current;
    if (!el) return;
    let gone = false;
    const text = new pdf.engine.TextLayer({
      textContentSource: page.streamTextContent(),
      container: el,
      viewport: page.getViewport({ scale: 1 }),
    });
    text
      .render()
      .catch((err) => !gone && console.warn("PDF text not read:", err));
    return () => {
      gone = true;
      text.cancel();
      el.replaceChildren();
    };
  }, [pdf, page]);
  return <div ref={holder} className="pdf-text" />;
}

type Link = { style: CSSProperties; name: string } & (
  { url: string } | { dest: unknown; page?: number }
);

const maxLinksPerPage = 500;

function Links({
  pdf,
  page,
  goTo,
}: {
  pdf: Pdf;
  page: PDFPageProxy;
  goTo: (dest: unknown) => void;
}) {
  const { t } = useI18n();
  const [links, setLinks] = useState<Link[]>([]);
  useEffect(() => {
    let gone = false;
    const read = async () => {
      const view = page.getViewport({ scale: 1 });
      const all = await page.getAnnotations();
      const found = all
        .flatMap((a) => linkOf(a, view) ?? [])
        .slice(0, maxLinksPerPage);
      // over a picture, with no words: named as the page it leads to
      for (const l of found)
        if (!l.name && "dest" in l)
          l.page = (await placeOf(pdf, l.dest).catch(() => undefined))?.page;
      if (!gone) setLinks(found);
    };
    read().catch((err) => !gone && console.warn("PDF links not read:", err));
    return () => void (gone = true);
  }, [pdf, page]);
  return links.map((l, i) =>
    "url" in l ? (
      <a
        key={i}
        className="pdf-link"
        style={l.style}
        href={l.url}
        target="_blank"
        rel="noreferrer"
        aria-label={l.name || l.url}
      />
    ) : (
      <button
        {...opens()}
        key={i}
        type="button"
        className="pdf-link"
        style={l.style}
        aria-label={l.name || pageLabel(t, (l.page ?? 0) + 1, pdf.sizes.length)}
        onClick={() => goTo(l.dest)}
      />
    ),
  );
}

// linkOf is an annotation that leads somewhere: out of the app to a site,
// a mail or a phone, or to a page of the file; nothing else of its acts.
export function linkOf(
  a: {
    subtype?: string;
    rect?: number[];
    url?: string;
    dest?: unknown;
    overlaidText?: string;
  },
  view: Pick<PageViewport, "width" | "height" | "convertToViewportPoint">,
): Link | undefined {
  // a form's button (Widget) may lead to a site too
  if (a.subtype !== "Link" && !(a.subtype === "Widget" && a.url)) return;
  if (a.rect?.length !== 4) return;
  const [x0, y0] = view.convertToViewportPoint(a.rect[0], a.rect[1]);
  const [x1, y1] = view.convertToViewportPoint(a.rect[2], a.rect[3]);
  const part = (n: number, of: number) => `${(100 * n) / of}%`;
  const style = {
    left: part(Math.min(x0, x1), view.width),
    top: part(Math.min(y0, y1), view.height),
    width: part(Math.abs(x1 - x0), view.width),
    height: part(Math.abs(y1 - y0), view.height),
  };
  const name = a.overlaidText?.trim() ?? "";
  if (a.url) return opensOut(a.url) ? { style, name, url: a.url } : undefined;
  if (a.dest) return { style, name, dest: a.dest };
}
