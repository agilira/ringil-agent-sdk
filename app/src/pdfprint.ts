import { useSyncExternalStore } from "react";
import { canvasOf, sharp, type Pdf, type Size } from "./pdf";
import type { Sheet } from "./printing";

// A PDF printed with the system's own dialog, as a Canvas is: every page
// drawn for paper, each on a sheet of its own. The PDF shown is the one
// printed (one panel, one PDF).
type Shown = { id: string; pdf: Pdf; closed: AbortSignal };

let shown: Shown | undefined;
const listeners = new Set<() => void>();
const tell = () => listeners.forEach((l) => l());
const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => void listeners.delete(l);
};
const ready = () => !!shown;
// usePrintable: there is a PDF to print.
export const usePrintable = () => useSyncExternalStore(subscribe, ready, ready);

// printable makes pdf, the file of that ID, the one Print prints, until
// undone.
export function printable(id: string, pdf: Pdf): () => void {
  const closing = new AbortController();
  const mine = { id, pdf, closed: closing.signal };
  shown = mine;
  tell();
  return () => {
    closing.abort();
    if (shown === mine) shown = undefined;
    tell();
  };
}

// The pictures of the last print, read by the dialog until the next one.
let pictures: string[] = [];

// pdfSheet is the PDF shown, to be printed: none when it is closed first.
export async function pdfSheet(): Promise<Sheet | undefined> {
  const id = shown?.id;
  while (shown && shown.id === id) {
    const sheet = await sheetOfPdf(shown);
    if (sheet) return sheet;
    // its file changed meanwhile: the new one
  }
}

// maxPrintPages bounds the pages rendered into memory at once for printing.
export const maxPrintPages = 500;

// sheetOfPdf is one PDF's pages: none when it was closed before their end.
async function sheetOfPdf({ pdf, closed }: Shown): Promise<Sheet | undefined> {
  if (pdf.sizes.length === 0) return;
  if (pdf.sizes.length > maxPrintPages)
    throw new Error("too many pages to print");
  const made: string[] = [];
  let kept = false;
  try {
    const sheets = document.createElement("div");
    sheets.className = "pdf-sheets";
    const scale = paperScale(pdf.sizes.length);
    for (const [i, size] of pdf.sizes.entries()) {
      // a page of a PDF closed may never answer
      const page = await orClosed(drawn(pdf, i + 1, scale), closed);
      const src = URL.createObjectURL(page);
      made.push(src);
      const sheet = sheetOf(size, src);
      await sheet.querySelector("img")?.decode();
      sheets.append(sheet);
    }
    if (closed.aborted) return;
    pictures.forEach((u) => URL.revokeObjectURL(u));
    pictures = made;
    kept = true;
    return { el: sheets, page: paper(pdf.sizes) };
  } catch (err) {
    if (closed.aborted) return;
    throw err;
  } finally {
    if (!kept) made.forEach((u) => URL.revokeObjectURL(u));
  }
}

function orClosed<T>(work: Promise<T>, closed: AbortSignal): Promise<T> {
  return new Promise((done, failed) => {
    const gone = () => failed(closed.reason);
    if (closed.aborted) gone();
    closed.addEventListener("abort", gone, { once: true });
    work
      .then(done, failed)
      .finally(() => closed.removeEventListener("abort", gone));
  });
}

// paperScale is how finely the pages are drawn, in pixels a point: 300
// to the inch, less for a long file, whose pictures are all kept.
export function paperScale(pages: number) {
  return (pages <= 20 ? 300 : pages <= 100 ? 200 : 150) / 72;
}

async function drawn(pdf: Pdf, n: number, scale: number): Promise<Blob> {
  const page = await pdf.doc.getPage(n);
  const at = sharp(pdf.sizes[n - 1], scale, 1);
  const viewport = page.getViewport({ scale: at });
  const canvas = canvasOf(viewport);
  await page.render({ canvas, viewport, intent: "print" }).promise;
  const blob = await new Promise<Blob | null>((r) => canvas.toBlob(r));
  canvas.width = canvas.height = 0; // WebKit keeps its memory else
  if (!blob) throw new Error("a page was not drawn");
  return blob;
}

// Chromium (Windows' window too) gives each page a sheet of its size.
// WebKit (Linux's, the Mac's) prints on the paper chosen in the dialog:
// there a page is at its own size, or smaller where the paper is.
const ownPaper = () => !/^apple/i.test(navigator.vendor);

// WebKit lays a print out on 1.25 times the paper's width, then shrinks
// it: a point of its is 16/15 of a real one.
const webkitPoint = 15 / 16;

const round = (n: number) => Math.round(n * 100) / 100;
const named = (s: Size) =>
  `pdf-${Math.round(s.width * 100)}-${Math.round(s.height * 100)}`;

function sheetOf(s: Size, src: string): HTMLElement {
  const sheet = document.createElement("div");
  sheet.className = "pdf-sheet";
  const img = document.createElement("img");
  img.src = src;
  img.alt = "";
  if (ownPaper()) {
    sheet.style.setProperty("page", named(s));
    sheet.style.width = img.style.width = `${round(s.width)}pt`;
    sheet.style.height = img.style.height = `${round(s.height)}pt`;
  } else {
    img.style.width = `${round(s.width * webkitPoint)}pt`;
  }
  sheet.append(img);
  return sheet;
}

// paper is the sheets' sizes, one rule for each.
export function paper(sizes: Size[]): string {
  if (sizes.length === 0) return "";
  const rule = (name: string, s: Size) =>
    `@page ${name} { size: ${round(s.width)}pt ${round(s.height)}pt; margin: 0; }`;
  const each = new Map(sizes.map((s) => [named(s), s]));
  return [
    rule("", sizes[0]),
    ...[...each].map(([name, s]) => rule(name, s)),
  ].join("\n");
}
