// office.js: a Word, Excel or PowerPoint file in its page (office.go), of
// no origin and no network, drawn by Office Viewer's library beside it.
//
// The app has no way in but messages: this page says its sheets and what
// went wrong, and is told which sheet to show. No bar of the library's
// (28/12, Antonio: in the chat a file shows alone).
const box = document.getElementById("ringil-office");
const { kind, fonts } = box.dataset;
const pages = Number(box.dataset.pages) || 0;
const printed = "print" in box.dataset; // all of it, for a PDF
const said = document.getElementById("ringil-file");
const say = (what) => parent !== window && parent.postMessage({ ringilOffice: what }, "*");
const bytes = () => {
  const text = atob(said.textContent);
  const data = new Uint8Array(text.length);
  for (let i = 0; i < text.length; i++) data[i] = text.charCodeAt(i);
  said.remove();
  return data.buffer;
};

// A link of the file's: this page opens nothing, the app does.
globalThis.open = (url) => {
  say({ link: String(url) });
  return null;
};

// A page of no origin starts no worker from an address, and Chrome's
// engine (the app's on Windows) none that is a module, not even of the
// page's own (29/12): it starts a plain one of its own, which imports the
// library's. What is said to it before that is ready is kept, in order.
const importing = (url) => `const early = [];
const keep = (e) => { e.stopImmediatePropagation(); early.push(e); };
addEventListener("message", keep);
import(${JSON.stringify(url)}).then(() => {
  removeEventListener("message", keep);
  for (const { data, ports } of early) dispatchEvent(new MessageEvent("message", { data, ports: [...ports] }));
}, (e) => setTimeout(() => { throw e; }));`;
const Theirs = Worker;
globalThis.Worker = class extends Theirs {
  constructor(at, how) {
    const own = URL.createObjectURL(new Blob([importing(String(at))], { type: "text/javascript" }));
    super(own, { ...how, type: "classic" });
    setTimeout(() => URL.revokeObjectURL(own), 60000);
  }
};

const options = async (library) => {
  const extras = [["math", "math"], ["three-d", "threeD"], ["region-map", "regionMap"], ["chart-ex", "chartEx"], ["tiff", "tiff"]];
  const found = await Promise.all(extras.map(async ([file, name]) => [name, (await import(`./${file}.mjs`))[name]]));
  const own = Object.fromEntries(found);
  if (fonts)
    own.fonts = [library.fontCssApi({
      urlTemplate: fonts + "fonts.googleapis.com/css2?family={family}:{query}&display=swap",
      query: "ital,wght@0,400;0,700;1,400;1,700",
      substitutions: library.googleFontsSubstitutions,
    })];
  return own;
};

// still draws the first pages one under the other, for a picture
const still = async (count, draw) => {
  box.className = "still";
  for (let i = 0; i < count; i++) {
    const page = document.createElement("canvas");
    box.append(page);
    await draw(page, i);
  }
};

// zooming obeys the app's zoom: a size in percent, "fit" the room's width,
// null as it opens (fits says how). It gives what settles it again.
const zooming = (viewer, fits) => {
  let zoom = null;
  const settle = async () => {
    if (typeof zoom === "number") await viewer.setScale(zoom / 100);
    else if (zoom === "fit") await viewer.fitWidth();
    else await fits();
    say({ scale: viewer.getScale() });
  };
  addEventListener("message", (e) => {
    const to = e.source === parent ? e.data?.ringilOffice?.zoom : undefined;
    if (to !== null && to !== "fit" && !(typeof to === "number" && to >= 10 && to <= 400)) return;
    zoom = to;
    void settle();
  });
  let later = 0;
  addEventListener("resize", () => {
    clearTimeout(later);
    later = setTimeout(settle, 120);
  });
  return settle;
};

// scrolled is laid out beside the page, which goes on answering: a long Word
// file held it for a second and a half (30/12).
const scrolled = async (Viewer, own, most, more) => {
  // no shadow round the pages: WebKit draws it anew each frame, and a Word
  // file scrolled at 14 frames a second (29/12)
  const viewer = new Viewer(box, { ...own, ...more, maxFitScale: most, enableTextSelection: true, enableZoom: false, refitOnResize: false, mode: "worker", background: "transparent", pageShadow: false });
  await viewer.load(bytes());
  const settle = zooming(viewer, async () => {
    await viewer.fitWidth();
    if (viewer.getScale() > most) await viewer.setScale(most); // a sheet of paper is never larger than it is
  });
  if (Number.isFinite(most)) say({ scale: viewer.getScale() }); // it opened so: a second drawing could wait seconds behind a long table
  else await settle();
};

// soon gives a Word file's first pages at once, the others laid out
// meanwhile: a contract of 5000 paragraphs was a white page for 34 seconds
// (29/12)
const soon = { progressiveLayout: true, sliceLayout: true };

const word = async (library, own) => {
  if (!pages) return scrolled(library.DocxScrollViewer, own, 1, soon);
  const doc = await library.DocxDocument.load(bytes(), { ...own, ...soon });
  // the pages of the picture, not all: a long one took over its 20 seconds
  while (!doc.layoutComplete && doc.pageCount < pages) await new Promise((r) => setTimeout(r, 20));
  await still(Math.min(pages, doc.pageCount), (page, i) => doc.renderPage(page, i, { width: innerWidth }));
  doc.destroy();
};

const slides = async (library, own) => {
  if (!pages) return scrolled(library.PptxScrollViewer, own, Infinity);
  const deck = await library.PptxPresentation.load(bytes(), own);
  await deck.waitUntilLayoutComplete();
  await still(Math.min(pages, deck.slideCount), (page, i) => deck.renderSlide(page, i, { width: innerWidth, skipMediaControls: true }));
};

// enough is what a sheet may have: a public one of 300,000 cells was over the
// library's own bound (30/12); with four times as many it opens in 5 seconds.
const enough = { xlsxWorksheetLimits: { maxCells: 1000000, maxRows: 400000 } };

const sheets = async (library, own) => {
  const book = await library.XlsxWorkbook.load(bytes(), pages ? { ...own, ...enough } : { ...own, ...enough, mode: "worker" }); // drawn beside the page: scrolled, it takes a seventh of the time a frame (29/12)
  // a hidden sheet is not shown, nor named
  const seen = book.sheetNames.map((name, at) => ({ name, at })).filter(({ at }) => !book.isHidden(at));
  const sheet = (options) => {
    const page = document.createElement("canvas");
    page.className = "sheet";
    const room = document.createElement("div");
    room.className = "room";
    room.append(page);
    box.append(room);
    return library.XlsxSheetViewer.fromWorkbook(page, book, { hiddenSheetMode: "skip", showScrollbars: !pages, comments: !pages, ...options });
  };
  if (pages) {
    box.className = "still";
    for (const { at } of seen.slice(0, pages)) await sheet({}).goToSheet(at);
    return;
  }
  const tell = (at) => say({ sheets: seen, sheet: at });
  let settle = null;
  const viewer = sheet({ onSheetChange: (at) => (tell(at), settle?.()) }); // each sheet has a width of its own to fit
  const first = seen[0]?.at ?? 0;
  await viewer.goToSheet(first);
  tell(first);
  addEventListener("message", (e) => {
    const to = e.source === parent && e.data?.ringilOffice?.sheet;
    if (seen.some((s) => s.at === to)) void viewer.goToSheet(to);
  });
  unselecting(viewer);
  following(viewer);
  settle = zooming(viewer, () => viewer.setScale(1));
  await settle();
};

// unselecting takes a selection away (29/12, Antonio: there was no way):
// a click on what is selected, Esc, a click out of the page.
const unselecting = (viewer) => {
  const now = () => JSON.stringify(viewer.selectionState);
  const none = () => viewer.selectionState && viewer.setSelection(null);
  let was = "";
  let from = null;
  addEventListener("pointerdown", (e) => {
    was = now();
    from = e;
  }, true);
  addEventListener("click", (e) => {
    const still = from && Math.hypot(e.clientX - from.clientX, e.clientY - from.clientY) < 4;
    if (still && !e.shiftKey && !e.ctrlKey && !e.metaKey && was === now()) none();
  });
  addEventListener("keydown", (e) => e.key === "Escape" && none());
  addEventListener("blur", none);
};

// following keeps the sheet as large as the page: the library gives its
// canvas a size of its own and keeps it.
const following = (viewer) => {
  const page = box.querySelector(".sheet");
  let asked = 0;
  new ResizeObserver(() => {
    cancelAnimationFrame(asked);
    asked = requestAnimationFrame(() => {
      page.style.width = box.clientWidth + "px";
      page.style.height = box.clientHeight + "px";
      void viewer.relayout();
    });
  }).observe(box);
};

// longest is how long a file is waited for: one made to take minutes is given
// up, and the app takes its page away with all it was doing.
const longest = 60000;
const waited = setTimeout(() => say({ failed: true }), longest);

// show is a function, not awaits at the top of the module: WebKitGTK (2.52.6)
// runs for ever, and the whole app with it, when a page is taken away while
// its module's own await is waiting (2/1).
const show = async () => {
  try {
    const printer = printed && (await import("./ringil-print.js")); // before the library: it is to draw with its pens
    const library = await import(`./${kind}.mjs`);
    if (printer) await printer.print(box, kind, library, await options(library), bytes());
    else await { docx: word, pptx: slides, xlsx: sheets }[kind](library, await options(library));
    clearTimeout(waited);
    say({ ready: true });
  } catch (e) {
    clearTimeout(waited);
    console.error(e);
    box.replaceChildren();
    say({ failed: true });
  }
  document.getElementById("ringil-hold").remove();
};
void show();
