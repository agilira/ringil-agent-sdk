import type { PDFDocumentProxy, PDFPageProxy } from "pdfjs-dist";
import workerSrc from "pdfjs-dist/legacy/build/pdf.worker.min.mjs?url";
import { ApiError, response } from "./api";
import type { Key } from "./i18n";

// A PDF read by PDF.js: its engine alone, never its viewer. It comes with
// the first PDF opened, works in a worker of its own, and runs no script
// of the file's (its scripting part is not in the app).

type Engine = typeof import("pdfjs-dist");

let coming: Promise<Engine> | undefined;
function engine(): Promise<Engine> {
  coming ??= import("pdfjs-dist/legacy/build/pdf.mjs").then((e: Engine) => {
    e.GlobalWorkerOptions.workerSrc = workerSrc;
    return e;
  });
  coming.catch(() => (coming = undefined)); // asked again at the next PDF
  return coming;
}

// Size is a page's as it is seen (turned, cropped), in points.
export type Size = { width: number; height: number };

export type Pdf = {
  engine: Engine;
  doc: PDFDocumentProxy;
  sizes: Size[];
  close: () => void;
};

// maxPdf is the largest file the server shows (serve: maxShown).
export const maxPdf = 256 << 20;

// maxPages is how many pages are shown: each is read for its size before
// the first is, and a file of 1 KB may say it has millions (1/1, audit: one
// stopped the whole app).
export const maxPages = 10_000;

// NotShown is a PDF read but not shown, and what the person is told.
class NotShown extends Error {
  constructor(readonly why: Key) {
    super(why);
  }
}

// openPdf reads the PDF at src: every page's size with it, so that
// nothing moves as the pages are drawn.
export async function openPdf(src: string, signal: AbortSignal): Promise<Pdf> {
  const [e, data] = await Promise.all([
    engine(),
    response(src, { signal }).then((r) => r.arrayBuffer()),
  ]);
  signal.throwIfAborted();
  const at = (dir: string) => new URL(`/pdfjs/${dir}/`, location.href).href;
  const task = e.getDocument({
    data: new Uint8Array(data),
    useWasm: false, // the app's policy: the JavaScript readers instead
    wasmUrl: at("wasm"),
    cMapUrl: at("cmaps"),
    cMapPacked: true,
    standardFontDataUrl: at("standard_fonts"),
    enableXfa: false,
  });
  const close = () => void task.destroy().catch(() => {});
  signal.addEventListener("abort", close, { once: true });
  try {
    const doc = await task.promise;
    if (doc.numPages < 1) throw new NotShown("pdfBroken");
    if (doc.numPages > maxPages) throw new NotShown("tooLargeToShow");
    const sizes = await sizesOf(doc);
    signal.throwIfAborted();
    return { engine: e, doc, sizes, close };
  } catch (err) {
    close();
    throw err;
  } finally {
    signal.removeEventListener("abort", close);
  }
}

async function sizesOf(doc: PDFDocumentProxy): Promise<Size[]> {
  const sizes: Size[] = [];
  const step = 100; // asked together, never thousands at once
  for (let from = 1; from <= doc.numPages; from += step) {
    const some = Array.from(
      { length: Math.min(step, doc.numPages - from + 1) },
      (_, i) => doc.getPage(from + i).then(sizeOf),
    );
    sizes.push(...(await Promise.all(some)));
  }
  return sizes;
}

function sizeOf(page: PDFPageProxy): Size {
  const { width, height } = page.getViewport({ scale: 1 });
  return { width: Math.max(1, width), height: Math.max(1, height) };
}

// whyNotPdf is what the person is told of a PDF not shown.
export function whyNotPdf(err: unknown): Key {
  if (err instanceof ApiError) {
    if (err.status === 404 || err.status === 410) return "artifactGone";
    if (err.status === 400 || err.status === 413) return "tooLargeToShow";
    return "officeFailed";
  }
  if (err instanceof NotShown) return err.why;
  const name = (err as { name?: unknown } | null)?.name;
  if (name === "PasswordException") return "pdfPassword";
  if (name === "InvalidPDFException" || name === "FormatError")
    return "pdfBroken";
  return "officeFailed";
}

// trueSize is a point in the screen's pixels: a page at 100%.
export const trueSize = 96 / 72;

// Layout is where the pages are, one under the other, in whole pixels:
// each as wide as the room, never larger than it is.
export type Layout = { scales: number[]; tops: number[]; heights: number[] };
export const gap = 12;
export const edge = 16;

export function layOut(sizes: Size[], room: number): Layout {
  const out: Layout = { scales: [], tops: [], heights: [] };
  let top = edge;
  for (const s of sizes) {
    const scale = Math.min(trueSize, Math.max(room - 2 * edge, 1) / s.width);
    const height = Math.max(1, Math.round(s.height * scale));
    out.scales.push(scale);
    out.tops.push(top);
    out.heights.push(height);
    top += height + gap;
  }
  return out;
}

// tall is the height of them all, one under the other.
export const tall = (l: Layout) =>
  l.tops.length ? l.tops[l.tops.length - 1] + l.heights.at(-1)! + edge : 0;

// PdfPlace is where the person is: a page, and how far down it.
export type PdfPlace = { page: number; part: number };

export function placeAt(l: Layout, scroll: number): PdfPlace {
  let low = 0;
  let high = l.tops.length - 1;
  while (low < high) {
    const mid = (low + high + 1) >> 1;
    if (l.tops[mid] <= scroll) low = mid;
    else high = mid - 1;
  }
  return { page: low, part: (scroll - l.tops[low]) / l.heights[low] };
}

export function scrollOf(l: Layout, p: PdfPlace): number {
  if (!l.tops.length) return 0;
  const page = Math.max(0, Math.min(Math.floor(p.page), l.tops.length - 1));
  return Math.round(l.tops[page] + p.part * l.heights[page]);
}

// places is where the person was in each PDF, by its ID: kept as the
// panel closes, goes full screen or the file changes under it.
export const places = new Map<string, PdfPlace>();

// samePlace opens the PDF to where the person is in from: its copy takes
// its place in the panel. from keeps its own.
export function samePlace(from: string, to: string) {
  const place = places.get(from);
  if (place) places.set(to, place);
  else places.delete(to);
}

// maxPixels bounds a page drawn, on the screen or for paper: a large
// poster on a dense screen fills the memory, and WebKit draws nothing on
// a canvas larger than this. maxSide is the longest a canvas is.
const maxPixels = 16_700_000;
const maxSide = 16_000;

// sharp is the scale a page is drawn at, for a screen of that density.
export function sharp(s: Size, scale: number, density: number) {
  const w = Math.max(1, s.width);
  const h = Math.max(1, s.height);
  return Math.min(
    scale * Math.max(density, 1),
    Math.sqrt(maxPixels / (w * h)),
    maxSide / Math.max(w, h),
  );
}

// canvasOf is a canvas for viewport, of a pixel at least.
export function canvasOf(viewport: Size): HTMLCanvasElement {
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.floor(viewport.width));
  canvas.height = Math.max(1, Math.floor(viewport.height));
  return canvas;
}
