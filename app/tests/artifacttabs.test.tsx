import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import {
  besides,
  linked,
  named,
  Tab,
  tabsOf,
  worksOf,
} from "../src/ArtifactTabs";
import type { Artifact } from "../src/types";

// made: a file of the chat; a text a work's, as the server says of one
// in a folder of the working folder
const made = (id: string, path: string, kind = "text") =>
  ({
    id,
    path,
    kind,
    title: id,
    scope: "c1",
    work: ["image", "video", "audio"].includes(kind)
      ? undefined
      : { title: "w", files: 1 },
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
    expect(named({ ...page, work: { title: "Café", files: 3 } })).toBe("Café");
    expect(named(pic)).toBe("pic");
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

// 13/12, Antonio: arrows go from one work of the chat to the next, in
// its order; a work's other files are the same work
describe("the works beside the one shown", () => {
  const page = made("page", "/w/site/index.html", "html");
  const css = made("css", "/w/site/style.css", "code");
  const doc = made("doc", "/w/notes/a.md", "markdown");
  const mail = made("mail", "/w/mail/n.html", "html");
  const cards = [page, css, doc, page, mail];
  it("are the one before and after, one per work", () => {
    expect(besides(cards, doc)).toEqual({ prev: page, next: mail });
    expect(besides(cards, css)).toEqual({ prev: undefined, next: doc });
    expect(besides(cards, mail)).toEqual({ prev: doc, next: undefined });
  });
  it("are none for one alone, or one not among them", () => {
    expect(besides([doc], doc)).toEqual({ prev: undefined, next: undefined });
    expect(besides(cards, made("x", "/w/x/y.md", "markdown"))).toEqual({});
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
