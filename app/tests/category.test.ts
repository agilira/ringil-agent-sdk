import { describe, expect, it } from "vitest";
import { categoryOf, extension } from "../src/category";

describe("categoryOf", () => {
  it.each([
    ["markdown", "/w/notes.md", "document"],
    ["text", "/w/a.txt", "document"],
    ["pdf", "/w/a.pdf", "document"],
    ["file", "/w/report.docx", "document"],
    ["html", "/w/404.html", "web"],
    ["code", "/w/main.go", "code"],
    ["code", "/w/data.json", "data"],
    ["text", "/w/table.csv", "data"],
    ["file", "/w/sheet.xlsx", "data"],
    ["image", "/w/photo.PNG", "media"],
    ["svg", "/w/logo.svg", "media"],
    ["mermaid", "/w/flow.mmd", "media"],
    ["file", "/w/song.mp3", "media"],
    ["file", "/w/pack.zip", "other"],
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
