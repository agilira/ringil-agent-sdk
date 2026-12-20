import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import {
  byFile,
  linked,
  heldAt,
  named,
  slideAt,
  slideFor,
  slides,
  stepTo,
  Tab,
  tabsOf,
  workName,
  worksOf,
} from "../src/ArtifactTabs";
import type { Artifact } from "../src/types";

// made: a file of the chat; a text a work's, as the server says of one
// in a folder of the working folder, its main page the folder's
// index.html, as the server says (mainPage)
const made = (id: string, path: string, kind = "text") =>
  ({
    id,
    path,
    kind,
    title: id,
    scope: "c1",
    work: ["image", "video", "audio"].includes(kind)
      ? undefined
      : {
          id: path.replace(/[\\/][^\\/]*$/, ""),
          dir: path.replace(/[\\/][^\\/]*$/, ""),
          title: "w",
          files: 1,
          main: path.replace(/[^\\/]*$/, "index.html"),
        },
  }) as Artifact;

// 13/12, Antonio: an artifact is a work, the folder an agent writes in:
// its text files are its tabs, by name; a picture is the gallery's
describe("a work's tabs", () => {
  const page = made("page", "/w/site/index.html", "html");
  const css = made("css", "/w/site/style.css", "code");
  const icon = made("icon", "/w/site/favicon.svg", "svg");
  const pic = made("pic", "/w/site/foto.png", "image");
  const notes = made("notes", "/w/site/notes.md", "markdown");
  const about = made("about", "/w/site/about.html", "html");
  const other = made("other", "/w/elsewhere/style.css", "code");
  const chat = [css, notes, pic, about, other, icon, page];
  it("are its folder's texts: the home page, the pages, the rest", () => {
    expect(tabsOf(chat, css).map((a) => a.id)).toEqual([
      "page",
      "about",
      "css",
      "notes",
      "icon",
    ]);
  });
  it("lead with the main page the server chose, index.html or not", () => {
    const at = (a: Artifact) => ({
      ...a,
      work: {
        id: "/w/site",
        dir: "/w/site",
        title: "w",
        files: 2,
        main: "/w/site/about.html",
      },
    });
    expect(tabsOf([at(css), at(about)], at(css)).map((a) => a.id)).toEqual([
      "about",
      "css",
    ]);
  });
  // T3 (Antonio 19/12: a new tab never opens on the left): of one rank,
  // the one made first first, the chat's order (newest first) whatever;
  // renamed, a file keeps its place (its Created kept)
  it("put the one made last at the end, whatever the chat's order", () => {
    const at = (id: string, created: string) => ({
      ...made(id, `/w/libro/${id}.md`),
      kind: "markdown",
      created,
    });
    const uno = at("uno", "2026-12-19T10:00:00Z");
    const due = at("due", "2026-12-19T11:00:00Z");
    const nuovo = at("nuovo", "2026-12-19T12:00:00Z");
    expect(tabsOf([nuovo, due, uno], uno).map((a) => a.id)).toEqual([
      "uno",
      "due",
      "nuovo",
    ]);
  });
  // T3 #20-#22 (Antonio 19/12: tabs are dragged): the order its work
  // says first, the others after as made
  it("follow the order its work keeps, the others after as made", () => {
    const at = (id: string, created: string) => ({
      ...made(id, `/w/libro/${id}.md`),
      kind: "markdown",
      created,
    });
    const order = ["/w/libro/tre.md", "/w/libro/uno.md"];
    const work = (a: Artifact) => ({ ...a, work: { ...a.work!, order } });
    const uno = work(at("uno", "2026-12-19T10:00:00Z"));
    const due = work(at("due", "2026-12-19T11:00:00Z"));
    const tre = work(at("tre", "2026-12-19T12:00:00Z"));
    const quattro = work(at("quattro", "2026-12-19T13:00:00Z"));
    expect(tabsOf([quattro, tre, due, uno], uno).map((a) => a.id)).toEqual([
      "tre",
      "uno",
      "due",
      "quattro",
    ]);
  });
  it("leave a picture alone, and have the one opened, read or not", () => {
    expect(tabsOf(chat, pic).map((a) => a.id)).toEqual(["pic"]);
    expect(tabsOf([], page).map((a) => a.id)).toEqual(["page"]);
  });
  it("say a file by its name, the one shown marked, no tooltip", () => {
    const tab = (active: boolean) =>
      renderToStaticMarkup(
        <Tab
          a={{ ...css, title: "Stile" }}
          active={active}
          onOpen={() => {}}
        />,
      );
    expect(tab(false)).toContain(">style.css<");
    expect(tab(false)).not.toContain("Stile");
    expect(tab(true)).toContain('class="artifact-tab active"');
    expect(tab(true)).toContain('aria-current="page"');
    expect(tab(true)).not.toContain("title=");
  });
  it("go under the work's title, its own else", () => {
    expect(
      named({
        ...page,
        work: { id: "/w/site", dir: "/w/site", title: "Café", files: 3 },
      }),
    ).toBe("Café");
    expect(named(pic)).toBe("pic");
  });
  // 19/12, Antonio: a document is renamed by its file; a page's file never
  // alone, its links name it
  it("rename a document by its file, a page's file never", () => {
    expect(byFile({ ...page, kind: "markdown" })).toBe(true);
    for (const kind of ["html", "code", "svg", "text"])
      expect(byFile({ ...page, kind })).toBe(false);
  });
  // 16/12, Antonio: an HTML5 boilerplate's css/ and js/ were artifacts
  // of their own: a file in a folder of the work is its tab, by its path
  // in the work
  it("have the files in folders of the work, by their path in it", () => {
    const inSite = (id: string, path: string, kind: string) => ({
      ...made(id, path, kind),
      work: {
        id: "/w/site",
        dir: "/w/site",
        title: "w",
        files: 3,
        main: "/w/site/index.html",
      },
    });
    const home = inSite("home", "/w/site/index.html", "html");
    const style = inSite("style", "/w/site/css/style.css", "code");
    const main = inSite("main", "/w/site/js/main.js", "code");
    expect(tabsOf([style, main, home, other], style).map((a) => a.id)).toEqual([
      "home",
      "style",
      "main",
    ]);
    expect(workName(style)).toBe("css/style.css");
    expect(workName(home)).toBe("index.html");
    expect(workName({ ...style, work: undefined })).toBe("style.css");
    const win = {
      ...style,
      path: "C:\\w\\site\\css\\style.css",
      work: { id: "C:\\w\\site", dir: "C:\\w\\site", title: "w", files: 1 },
    };
    expect(workName(win)).toBe("css/style.css");
    const tab = renderToStaticMarkup(<Tab a={style} onOpen={() => {}} />);
    expect(tab).toContain(">css/style.css<");
  });
  it("leave a file of no work alone (out of the working folder)", () => {
    const loose = { ...css, work: undefined };
    expect(tabsOf(chat, loose).map((a) => a.id)).toEqual(["css"]);
  });
});

// 13/12: a link in a page opens the page it names, from the page's folder
describe("a page's link", () => {
  const home = made("home", "/w/site/index.html", "html");
  const about = made("about", "/w/site/chi siamo.html", "html");
  const blog = made("blog", "/w/site/blog/post.html", "html");
  const chat = [home, about, blog];
  it("names a page beside it, below it, above it", () => {
    expect(linked(chat, home, "chi%20siamo.html#team")?.id).toBe("about");
    expect(linked(chat, home, "./blog/post.html?x=1")?.id).toBe("blog");
    expect(linked(chat, blog, "../index.html")?.id).toBe("home");
  });
  it("names nothing it does not have", () => {
    expect(linked(chat, home, "contatti.html")).toBeUndefined();
    expect(linked(chat, home, "%E0%A4%A")).toBeUndefined();
  });
  it("works with a Windows folder", () => {
    const win = made("w", "C:\\w\\index.html", "html");
    const two = made("t", "C:\\w\\two.html", "html");
    expect(linked([win, two], win, "two.html")?.id).toBe("t");
  });
});

// 13/12: a work counts as one artifact in the chat's panel, as the list

// the panel's badge counts the works: a work's files once (audit 14/12:
// it counted each file)
describe("a chat's works", () => {
  it("counts a work once, whatever its files", () => {
    const page = made("page", "/w/site/index.html", "html");
    const css = made("css", "/w/site/style.css", "code");
    const notes = made("notes", "/w/notes/notes.md", "markdown");
    const works = worksOf([page, css, page, notes]);
    expect(works.map((a) => a.id)).toEqual(["page", "notes"]);
    expect(worksOf([])).toEqual([]);
  });
});

// 18/12, Antonio: a set of files kept together (a workspace's CV and its
// letter) has no folder: its files are told by the work's ID, never by
// a folder (two sets, none, are two works), each named by its own name.
describe("a set's files", () => {
  const ofSet = (id: string, path: string, set: string) => ({
    ...made(id, path, "markdown"),
    work: { id: set, title: "CV", files: 2 },
  });
  const cv = ofSet("cv", "/home/a/cv.md", "s-1");
  const letter = ofSet("letter", "/home/a/lettere/lettera.md", "s-1");
  const other = ofSet("other", "/home/a/altro.md", "s-2");
  it("are one work's tabs, the other set's not", () => {
    expect(tabsOf([cv, letter, other], cv).map((a) => a.id)).toEqual([
      "cv",
      "letter",
    ]);
    expect(worksOf([cv, letter, other]).map((a) => a.id)).toEqual([
      "cv",
      "other",
    ]);
  });
  it("go by their own names", () => {
    expect(workName(letter)).toBe("lettera.md");
  });
});

// P1 (20/12, Antonio): the row's arrows show one tab more each click,
// whole, clear of the fade at the side that still has more
describe("a row's arrows", () => {
  // four tabs of 100 after the row's 4 of padding, 150 seen of 408, a
  // tab whole 24 in from a side
  const tabs = [0, 1, 2, 3].map((i) => ({
    from: 4 + i * 100,
    to: 104 + i * 100,
  }));
  const step = (at: number, dir: 1 | -1) => stepTo(tabs, at, 150, 258, dir, 24);
  it("bring the next tab in whole, clear of the fade, then the end", () => {
    expect(step(0, 1)).toBe(78);
    expect(step(78, 1)).toBe(178);
    expect(step(178, 1)).toBe(258);
    expect(step(258, 1)).toBe(258);
  });
  it("bring the one before in whole, then the start", () => {
    expect(step(258, -1)).toBe(180);
    expect(step(180, -1)).toBe(80);
    expect(step(80, -1)).toBe(0);
    expect(step(0, -1)).toBe(0);
  });
  it("go on from a place between tabs", () => {
    expect(step(100, 1)).toBe(178);
    expect(step(100, -1)).toBe(0);
  });
  // 20/12, seen in WebKit: at the end, the first click back moved 4 px,
  // then 16: a tab under the fade alone is seen
  it("count a tab under the fade as seen, a click moves on", () => {
    expect(step(184, -1)).toBe(80);
    expect(step(194, -1)).toBe(80);
    // cut by under a pixel: seen (audit 20/12)
    expect(step(153.5, 1)).toBe(258);
    expect(step(104.5, -1)).toBe(0);
    expect(step(64, 1)).toBe(178);
    expect(step(74, 1)).toBe(178);
    // only the last few pixels left: the end, never a click for nothing
    expect(step(250, 1)).toBe(258);
    expect(step(6, -1)).toBe(0);
  });
  // audit 20/12: the threshold of a wide tab is the room clear of both
  // fades, not of one
  it("take a tab wider than the clear room for wide, if narrower than the row", () => {
    const mid = [
      { from: 4, to: 104 },
      { from: 104, to: 214 },
      { from: 214, to: 314 },
    ];
    expect(stepTo(mid, 0, 150, 168, 1, 24)).toBe(80);
  });
  it("go to the ends when nothing is left that way but room", () => {
    expect(stepTo(tabs, 268, 150, 270, 1, 24)).toBe(270);
    const late = tabs.map((x) => ({ from: x.from + 26, to: x.to + 26 }));
    expect(stepTo(late, 10, 150, 284, -1, 24)).toBe(0);
  });
  it("show a tab wider than the clear room by its start, then its end", () => {
    const wide = [
      { from: 4, to: 104 },
      { from: 104, to: 344 },
      { from: 344, to: 444 },
    ];
    const go = (at: number, dir: 1 | -1) => stepTo(wide, at, 150, 298, dir, 24);
    expect(go(0, 1)).toBe(80);
    expect(go(80, 1)).toBe(218);
    expect(go(218, 1)).toBe(298);
    expect(go(298, -1)).toBe(218);
    expect(go(218, -1)).toBe(80);
    expect(go(80, -1)).toBe(0);
  });
});

// 20/12, Antonio: never in jerks; the slide is ours (WebKitGTK's
// smooth scroll may jump)
describe("an arrow's slide", () => {
  it("goes from its place to the tab's, fast then slowing, there at its end", () => {
    expect(slideAt(0, 100, 0)).toBe(0);
    expect(slideAt(0, 100, -16)).toBe(0); // a frame stamped before the click
    expect(slideAt(0, 100, slideFor / 2)).toBe(87.5); // ease out, cubic
    expect(slideAt(0, 100, slideFor)).toBe(100);
    expect(slideAt(0, 100, slideFor * 2)).toBe(100);
    expect(slideAt(180, 80, slideFor)).toBe(80);
  });
  it("moves at each frame, never back", () => {
    let was = -1;
    for (let ms = 0; ms <= slideFor; ms += 16) {
      const x = slideAt(0, 100, ms);
      expect(x).toBeGreaterThan(was);
      was = x;
    }
  });
  // 20/12 night: a step to the row's end left nothing sliding, and the
  // row never got there
  it("slides to the row's ends as to any tab", () => {
    expect(slides(false, true, 270, 270)).toBe(true);
    expect(slides(false, true, 0, 270)).toBe(true);
    expect(slides(false, false, 163, 270)).toBe(true);
  });
  it("with less movement, is kept only for a press with somewhere to go", () => {
    expect(slides(true, false, 163, 270)).toBe(false);
    expect(slides(true, true, 163, 270)).toBe(true);
    expect(slides(true, true, 270, 270)).toBe(false);
    expect(slides(true, true, 0, 270)).toBe(false);
  });
  it("held, goes on evenly, never past the row's ends or backwards", () => {
    expect(heldAt(100, 1, 1000, 500)).toBe(500);
    expect(heldAt(100, 1, 100, 500)).toBeCloseTo(148);
    expect(heldAt(100, -1, 100, 500)).toBeCloseTo(52);
    expect(heldAt(10, -1, 100, 500)).toBe(0);
    // a rAF timestamp stamped before performance.now() never scrolls back
    expect(heldAt(100, 1, -16, 500)).toBe(100);
    expect(heldAt(100, -1, -16, 500)).toBe(100);
  });
});
