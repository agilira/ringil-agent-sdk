import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { categoryOf, extension } from "../src/category";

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
    ["mermaid", "/w/flow.mmd", "media"],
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
