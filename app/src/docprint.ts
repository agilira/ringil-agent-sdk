import type { Sheet } from "./printing";

// A Canvas printed (18/12, Antonio: the system's own dialog): a copy of
// the sheet, with the document's style, put alone at the page's top
// (#print-sheet), the app hidden by the print styles (style.css). Laid
// out free of the app's panels, long text runs on to the next sheets.
export function documentSheet(): Sheet | undefined {
  const page = document.querySelector<HTMLElement>(
    ".doc-sheet:not(#print-sheet) .doc-page",
  );
  if (!page) return;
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
  return { el: sheet, page: "@page { size: A4; margin: 20mm; }" };
}
