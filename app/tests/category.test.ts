import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { pendingMark, sentMark } from "../src/Attach";
import { categoryOf, extension, markOf, mediaCategory } from "../src/category";
import { WordIcon } from "../src/icons";

describe("categoryOf", () => {
  it.each([
    ["markdown", "/w/notes.md", "document"],
    ["text", "/w/a.txt", "document"],
    ["pdf", "/w/a.pdf", "document"],
    ["email", "/w/news.eml", "document"],
    ["file", "/w/report.docx", "document"],
    ["html", "/w/404.html", "web"],
    ["code", "/w/main.go", "code"],
    ["code", "/w/data.json", "data"],
    ["text", "/w/table.csv", "data"],
    ["file", "/w/sheet.xlsx", "data"],
    ["image", "/w/photo.PNG", "media"],
    ["svg", "/w/logo.svg", "media"],
    ["mermaid", "/w/flow.mmd", "document"],
    ["file", "/w/song.mp3", "audio"],
    ["file", "/w/pack.zip", "archive"],
    ["file", "/w/clip.mov", "video"],
    ["file", "/w/main.go", "code"],
    ["file", "/w/notes.txt", "document"],
    ["file", "/w/Makefile", "other"],
  ])("%s %s is %s", (kind, path, want) => {
    expect(categoryOf({ kind, path })).toBe(want);
  });
});

// 30/12: an Office file or a PDF has its own icon, its category the same.
describe("markOf", () => {
  it.each([
    ["office", "/w/a.DOCX", "word"],
    ["office", "/w/a.docm", "word"],
    ["file", "/w/a.odt", "word"],
    ["office", "/w/a.xlsx", "excel"],
    ["office", "/w/a.pptx", "powerpoint"],
    ["pdf", "/w/a.pdf", "pdf"],
    ["pdf", "/w/no-name", "pdf"],
    ["", "a.pdf", "pdf"],
    ["markdown", "/w/notes.md", "document"],
    ["text", "/w/table.csv", "data"],
    ["file", "/w/Makefile", "other"],
  ])("%s %s is %s", (kind, path, want) => {
    expect(markOf({ kind, path })).toBe(want);
  });
});

describe("extension", () => {
  it("is the last one, lower case, none for a dotfile", () => {
    expect(extension("C:\\w\\A.Tar.GZ")).toBe("gz");
    expect(extension("/w/.env")).toBe("");
  });
});

// The server's cases (artifact/testdata/categories.json): the artifacts'
// filter runs there, the cards here, and they never disagree.
describe("categoryOf, as the server's", () => {
  const cases = JSON.parse(
    readFileSync(
      new URL("../../artifact/testdata/categories.json", import.meta.url),
      "utf8",
    ),
  ) as { kind: string; path: string; category: string }[];
  it.each(cases.map((c) => [c.kind, c.path, c.category]))(
    "%s %s is %s",
    (kind, path, want) => {
      expect(categoryOf({ kind, path })).toBe(want);
    },
  );
});

// 12/12: the artifacts' list holds documents; a media is its chat's.
describe("mediaCategory", () => {
  it("is a picture, a video or a sound, never a document or a diagram", () => {
    expect(mediaCategory({ kind: "image", path: "/w/a.png" })).toBe(true);
    expect(mediaCategory({ kind: "file", path: "/w/a.mov" })).toBe(true);
    expect(mediaCategory({ kind: "audio", path: "/w/a.mp3" })).toBe(true);
    expect(mediaCategory({ kind: "mermaid", path: "/w/a.mmd" })).toBe(false);
    expect(mediaCategory({ kind: "html", path: "/w/a.html" })).toBe(false);
  });
});

describe("Sheet mask IDs across React roots", () => {
  it("generates distinct mask ids for separate renders of WordIcon", () => {
    const first = renderToString(createElement(WordIcon));
    const second = renderToString(createElement(WordIcon));
    const id1 = first.match(/<mask id="([^"]+)"/)?.[1];
    const id2 = second.match(/<mask id="([^"]+)"/)?.[1];
    expect(id1).toBeTruthy();
    expect(id2).toBeTruthy();
    expect(id1).not.toBe(id2);
  });
});

describe("PDF MIME fallback without .pdf extension", () => {
  it("returns pdf for sentMark and pendingMark when MIME is application/pdf", () => {
    expect(
      sentMark({ type: "file", name: "fattura", mime: "application/pdf" }),
    ).toBe("pdf");
    expect(
      sentMark({ type: "file", name: "note.txt", mime: "text/plain" }),
    ).toBe("document");
    expect(
      pendingMark({
        kind: "file",
        file: new File(["%PDF"], "fattura", { type: "application/pdf" }),
      }),
    ).toBe("pdf");
    expect(
      pendingMark({
        kind: "file",
        file: new File(["hi"], "note.txt", { type: "text/plain" }),
      }),
    ).toBe("document");
  });
});
