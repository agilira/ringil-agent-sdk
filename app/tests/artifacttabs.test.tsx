import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import {
  besides,
  groupsOf,
  linked,
  named,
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

// 14/12, Antonio: arrows go through the files of the work shown only,
// its main one first as its tabs; the chat's works are its menu's
describe("the files beside the one shown", () => {
  const page = made("page", "/w/site/index.html", "html");
  const css = made("css", "/w/site/style.css", "code");
  const js = made("js", "/w/site/app.js", "code");
  const doc = made("doc", "/w/notes/a.md", "markdown");
  const chat = [css, page, js, doc];
  it("are its work's files, in its tabs' order", () => {
    expect(besides(chat, page)).toEqual({ prev: undefined, next: css });
    expect(besides(chat, css)).toEqual({ prev: page, next: js });
    expect(besides(chat, js)).toEqual({ prev: css, next: undefined });
  });
  it("are none for a work of one file", () => {
    expect(besides(chat, doc)).toEqual({ prev: undefined, next: undefined });
  });
});

// the panel's badge counts the works its arrows go through: a work's
// files once (audit 14/12: it counted each file)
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

// 14/12, Antonio: a work of many files is a heading over its files' cards,
// each by its own name; a work of one file is its card alone
describe("a turn's cards in their works", () => {
  const many = (a: Artifact) => ({
    ...a,
    work: { id: "/w/site", dir: "/w/site", title: "Site", files: 2 },
  });
  const css = many(made("css", "/w/site/style.css", "code"));
  const page = many(made("page", "/w/site/index.html", "html"));
  const doc = made("doc", "/w/notes/a.md", "markdown");
  it("groups a work's files, its main one first, where it first came", () => {
    expect(groupsOf([css, doc, page])).toEqual([
      { work: true, files: [page, css] },
      { work: false, files: [doc] },
    ]);
  });
  it("keeps a work of one file a card alone", () => {
    expect(groupsOf([doc])).toEqual([{ work: false, files: [doc] }]);
  });
  it("heads a work of many files even with one of them in the turn", () => {
    expect(groupsOf([css])).toEqual([{ work: true, files: [css] }]);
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
