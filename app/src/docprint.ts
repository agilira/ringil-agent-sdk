import { printPage } from "./desktop";

// A Canvas printed (18/12, Antonio: the system's own dialog): a copy of
// the sheet, with the document's style, put alone at the page's top
// (#print-sheet), the app hidden by the print styles (style.css). Laid
// out free of the app's panels, long text runs on to the next sheets.
// The copy stays, unseen on the screen, until the next print.
export function printSheet() {
  const page = document.querySelector<HTMLElement>(
    ".doc-sheet:not(#print-sheet) .doc-page",
  );
  if (!page) return;
  document.getElementById("print-sheet")?.remove();
  const sheet = document.createElement("div");
  sheet.id = "print-sheet";
  sheet.className = "doc-sheet";
  // the document's fonts, sizes and spacing (DocEditor's variables)
  sheet.setAttribute(
    "style",
    page.closest(".doc-sheet")?.getAttribute("style") ?? "",
  );
  const copy = page.cloneNode(true) as HTMLElement;
  copy.removeAttribute("contenteditable");
  copy.removeAttribute("role");
  copy.removeAttribute("aria-label");
  copy.removeAttribute("spellcheck");
  // at its own size, whatever the zoom on the screen
  sheet.style.setProperty("--doc-zoom", "1");
  sheet.append(copy);
  document.body.append(sheet);
  printPage();
}
