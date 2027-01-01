import { useSyncExternalStore } from "react";
import { printPage } from "./desktop";

// What the app prints, asked with its one button (PrintButton): one print
// at a time, whatever the clicks.

// Sheet is what is printed: el, on the paper page says (each print its
// own: a Canvas's an A4 with margins, a PDF's its pages' sizes).
export type Sheet = { el: HTMLElement; page: string };

// Printing is how far the print asked is: its sheet being made, "slow"
// once that takes long enough to be shown, the system's dialog opening.
type Printing = "" | "making" | "slow" | "opening";
const slowAfter = 200; // less, and the sign would only flash

let printing: Printing = "";
const listeners = new Set<() => void>();
const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => void listeners.delete(l);
};
const now = () => printing;
function become(next: Printing) {
  printing = next;
  listeners.forEach((l) => l());
}
export const usePrinting = () => useSyncExternalStore(subscribe, now, now);

// print prints what make gives, nothing when it gives none.
export async function print(
  make: () => Sheet | undefined | Promise<Sheet | undefined>,
) {
  if (printing) return;
  become("making");
  const slow = setTimeout(() => become("slow"), slowAfter);
  try {
    const sheet = await make();
    clearTimeout(slow);
    if (!sheet) return;
    become("opening");
    // the sign goes before the dialog is asked: some engines stop the page
    // until it is closed, and the sign would turn on behind it
    await painted();
    await printAlone(sheet);
  } finally {
    clearTimeout(slow);
    become("");
  }
}

// painted is when the screen shows what the page is now.
const painted = () =>
  new Promise<void>((done) => {
    requestAnimationFrame(() => requestAnimationFrame(() => done()));
    setTimeout(done, 100); // a window not seen draws no frames
  });

// printAlone prints the sheet and nothing of the app (style.css hides it on
// paper). It stays, unseen on the screen, until the next print: the
// window's dialog reads it later.
async function printAlone({ el, page }: Sheet) {
  document.querySelectorAll("[data-print]").forEach((old) => old.remove());
  el.dataset.print = "";
  const paper = document.createElement("style");
  paper.textContent = page;
  el.append(paper);
  document.body.append(el);
  // the window asks its system: until then a click would open another
  const opened = new Promise<void>((done) => {
    window.addEventListener("beforeprint", () => done(), { once: true });
    setTimeout(done, 1000); // a system that does not say it
  });
  printPage();
  await opened;
}
