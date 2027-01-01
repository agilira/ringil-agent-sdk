// The text of a PDF's pages chosen with the mouse. Its words are laid one
// by one over the picture, with nothing between them: where the pointer is
// on no word a browser chooses to the page's end, or some lines further,
// each engine its own way. So a drag is followed here, and takes the word
// nearest to the pointer; two or three clicks are the browser's.

type Point = { x: number; y: number };
type Box = Pick<DOMRect, "left" | "right" | "top" | "bottom">;

// nearest is the one of boxes closest to the pointer, -1 for none: beside
// counts less than above or under, as a short line's end is still on it;
// not so little that, between two paragraphs, the next column is taken.
export function nearest(boxes: Box[], { x, y }: Point): number {
  let best = -1;
  let least = Infinity;
  boxes.forEach((b, i) => {
    const aside = Math.max(b.left - x, x - b.right, 0);
    const away = Math.max(b.top - y, y - b.bottom, 0);
    const far = aside + 4 * away;
    if (far < least) [best, least] = [i, far];
  });
  return best;
}

// letterAt is the place in the text of box's pages nearest to p.
function letterAt(box: HTMLElement, p: Point): [Text, number] | undefined {
  const words = [...box.querySelectorAll(".pdf-text span")].filter(
    (w) => w.firstChild instanceof Text,
  );
  const boxes = words.map((w) => w.getBoundingClientRect());
  const at = nearest(boxes, p);
  const text = words[at]?.firstChild;
  if (!(text instanceof Text)) return;
  const b = boxes[at];
  const inside = (n: number, from: number, to: number) =>
    Math.min(Math.max(n, from + 0.5), to - 0.5);
  const letter = document.caretRangeFromPoint(
    inside(p.x, b.left, b.right),
    inside(p.y, b.top, b.bottom),
  );
  // beside the word, its start or its end, whole letters
  if (p.x > b.right) return [text, text.length];
  if (letter?.startContainer === text) return [text, letter.startOffset];
  return [text, p.x < (b.left + b.right) / 2 ? 0 : text.length];
}

// selecting follows the mouse in box, a PDF's pages, until undone.
export function selecting(box: HTMLElement): () => void {
  const listening = new AbortController();
  const { signal } = listening;
  let at: Point | undefined; // the pointer, while it drags
  let frame = 0;

  const extend = () => {
    const to = at && letterAt(box, at);
    if (to) document.getSelection()?.extend(...to);
  };
  // past an edge the pages come along, as in any text
  const scroll = () => {
    if (!at) return;
    const edge = box.getBoundingClientRect();
    const past = Math.min(at.y - edge.top, 0) + Math.max(at.y - edge.bottom, 0);
    if (past) {
      box.scrollTop += Math.max(-40, Math.min(past / 2, 40));
      extend();
    }
    frame = requestAnimationFrame(scroll);
  };
  const release = () => {
    at = undefined;
    cancelAnimationFrame(frame);
    box.classList.remove("selecting");
  };

  box.addEventListener(
    "mousedown",
    (e) => {
      if (e.button !== 0 || e.detail > 1) return;
      if (e.target instanceof Element && e.target.closest(".pdf-link")) return;
      if (e.target === box && e.offsetX >= box.clientWidth) return; // its bar
      e.preventDefault(); // not the browser's own drag
      box.focus({ preventScroll: true });
      at = { x: e.clientX, y: e.clientY };
      box.classList.add("selecting"); // no link under the pointer
      const from = letterAt(box, at);
      const chosen = document.getSelection();
      // with Shift, on from where the choice began
      if (e.shiftKey && box.contains(chosen?.anchorNode ?? null)) extend();
      else if (from) chosen?.collapse(...from);
      else chosen?.removeAllRanges();
      frame = requestAnimationFrame(scroll);
    },
    { signal },
  );
  window.addEventListener(
    "mousemove",
    (e) => {
      if (!at) return;
      if (!(e.buttons & 1)) return release(); // let go out of the window
      at = { x: e.clientX, y: e.clientY };
      extend();
    },
    { signal },
  );
  box.addEventListener(
    "keydown",
    (e) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
      if (e.key.toLowerCase() !== "a") return;
      e.preventDefault(); // this file's text, not the whole app's
      document.getSelection()?.selectAllChildren(box);
    },
    { signal },
  );
  window.addEventListener("mouseup", release, { signal });
  window.addEventListener("blur", release, { signal });
  return () => {
    release();
    listening.abort();
  };
}

// pageAt is the number of the page node is in, 0 for none.
export const pageAt = (node: Node | null | undefined): number => {
  const el = node instanceof Element ? node : node?.parentElement;
  return Number(el?.closest<HTMLElement>("[data-page]")?.dataset.page ?? 0);
};

// copying copies a choice over many pages whole: those between its ends
// are not all in the page (PdfView's useNear), so their text is asked of
// the file (textOf) as they are chosen. Until undone.
export function copying(
  box: HTMLElement,
  textOf: (page: number) => Promise<string>,
): () => void {
  const listening = new AbortController();
  const { signal } = listening;
  const texts = new Map<number, string>();

  // chosen is the choice's range and the pages in it, when over many
  const chosen = () => {
    const selection = document.getSelection();
    if (!selection?.rangeCount || selection.isCollapsed) return;
    const range = selection.getRangeAt(0);
    if (!box.contains(range.commonAncestorContainer)) return;
    const pages = [...box.querySelectorAll<HTMLElement>("[data-page]")];
    const from = pageAt(range.startContainer) || 1;
    const to = pageAt(range.endContainer) || pages.length;
    return from < to ? { range, pages, from, to } : undefined;
  };
  type Chosen = NonNullable<ReturnType<typeof chosen>>;

  // read asks the file for the pages between, one after another
  const read = async ({ from, to }: Chosen, wanted: () => boolean) => {
    for (let n = from; n <= to && wanted(); n++)
      if (!texts.has(n)) texts.set(n, await textOf(n).catch(() => ""));
  };
  // parts are the ends' own text, taken at once: the choice may move
  const parts = ({ range, pages, from, to }: Chosen) => {
    const part = (n: number, edge: "start" | "end") => {
      const inside = pageAt(
        edge === "start" ? range.startContainer : range.endContainer,
      );
      if (!inside) return; // the whole page
      const r = document.createRange();
      r.selectNodeContents(pages[n - 1]);
      if (edge === "start") r.setStart(range.startContainer, range.startOffset);
      else r.setEnd(range.endContainer, range.endOffset);
      return written(r);
    };
    const [first, last] = [part(from, "start"), part(to, "end")];
    return () =>
      Array.from({ length: to - from + 1 }, (_, i) => {
        const n = from + i;
        const own = n === from ? first : n === to ? last : undefined;
        return own ?? texts.get(n) ?? "";
      }).join("\n");
  };

  let turn = 0;
  document.addEventListener(
    "selectionchange",
    () => {
      const mine = ++turn;
      const c = chosen();
      // at rest, not at each word the drag passes
      if (c)
        setTimeout(() => {
          const wanted = () => mine === turn && !signal.aborted;
          if (wanted()) void read(c, wanted);
        }, 150);
    },
    { signal },
  );
  box.addEventListener(
    "copy",
    (e) => {
      const c = chosen();
      if (!c) return; // on one page: the browser's
      e.preventDefault();
      const whole = parts(c);
      let ready = true;
      for (let n = c.from; n <= c.to; n++) ready &&= texts.has(n);
      if (ready) return e.clipboardData?.setData("text/plain", whole());
      const text = read(c, () => !signal.aborted).then(
        () => new Blob([whole()], { type: "text/plain" }),
      );
      navigator.clipboard
        .write([new ClipboardItem({ "text/plain": text })])
        .catch((err) => console.warn("PDF text not copied:", err));
    },
    { signal },
  );
  return () => listening.abort();
}

// written is a range's text, its lines as the page's.
function written(range: Range): string {
  const copy = range.cloneContents();
  copy.querySelectorAll("br").forEach((br) => br.replaceWith("\n"));
  return copy.textContent ?? "";
}
