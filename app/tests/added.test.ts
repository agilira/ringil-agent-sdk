import { describe, it, expect } from "vitest";
import { addedBy, goneBy, movedBy, stillThere } from "../src/added";
import type { Artifact } from "../src/types";

const art = (path: string) => ({ id: path, title: path, path }) as Artifact;
const all = [art("/w/a.html"), art("/w/b.txt"), art("/w/c.png")];

describe("artifacts a call added", () => {
  it("are those the server says the call added, its answer aside", () => {
    const by = (path: string, call: string) => ({ ...art(path), call });
    const list = [by("/w/a/index.html", "c1"), by("/w/b/news.html", "c2")];
    const answer = {
      content: "Wrote index.html. Shown to the user (index.html).",
    };
    expect(
      addedBy({ id: "c1", name: "write_file" }, answer, list).map(
        (a) => a.path,
      ),
    ).toEqual(["/w/a/index.html"]);
    expect(addedBy({ id: "c3", name: "write_file" }, answer, list)).toEqual([]);
    expect(
      addedBy(
        { id: "c1", name: "write_file" },
        { ...answer, is_error: true },
        list,
      ),
    ).toEqual([]);
  });
  it("are there before the answer, for an image alone", () => {
    // 28/12, audit: images made together stayed grey until the slowest
    const list = [{ ...art("/w/a.png"), call: "c1" }];
    const by = (name: string, id = "c1") =>
      addedBy({ id, name }, undefined, list).length;
    expect(by("generate_image")).toBe(1);
    expect(by("generate_image", "c2")).toBe(0);
    expect(by("write_file")).toBe(0);
  });
  it("are in the order they were made, the list having the latest first", () => {
    const by = (path: string, at: number) => ({
      ...art(path),
      call: "c1",
      created: `2026-12-28T10:00:0${at}.123456789Z`,
    });
    const answer = { content: "" };
    const paths = (name: string, list: Artifact[]) =>
      addedBy({ id: "c1", name }, answer, list).map((a) => a.path);
    expect(
      paths("generate_image", [by("/a", 3), by("/c", 2), by("/b", 1)]),
    ).toEqual(["/b", "/c", "/a"]);
    // no time said: the list's, turned
    expect(
      paths("generate_image", [
        { ...art("/2"), call: "c1" },
        { ...art("/1"), call: "c1" },
      ]),
    ).toEqual(["/1", "/2"]);
    expect(
      paths("bash", [
        by("/t-2.png", 3),
        by("/t-10.png", 2),
        by("/t.png", 1),
        by("/t-1.png", 1),
      ]),
    ).toEqual(["/t.png", "/t-1.png", "/t-2.png", "/t-10.png"]);
  });
  it("are those a bash command made, as its answer names them", () => {
    const answer = {
      content:
        "done\nShown to the user (/w/b.txt).\nShown to the user (/w/a.html).",
    };
    expect(
      addedBy({ id: "x", name: "bash" }, answer, all).map((a) => a.path),
    ).toEqual(["/w/b.txt", "/w/a.html"]);
  });
  it("are never what a command prints in brackets", () => {
    const answer = {
      content:
        "# Post\n![logo](/w/c.png)\nsee (/w/a.html)\nShown to the user (/w/b.txt).",
    };
    expect(
      addedBy({ id: "x", name: "bash" }, answer, all).map((a) => a.path),
    ).toEqual(["/w/b.txt"]);
    expect(
      addedBy(
        { id: "x", name: "add_artifact" },
        { content: 'Added "c" (/w/c.png)' },
        all,
      ),
    ).toHaveLength(1);
  });
  it("are none for a failed call or a tool that adds none", () => {
    const answer = { content: "Shown to the user (/w/a.html)." };
    expect(
      addedBy({ id: "x", name: "bash" }, { ...answer, is_error: true }, all),
    ).toEqual([]);
    expect(addedBy({ id: "x", name: "read_file" }, answer, all)).toEqual([]);
    expect(addedBy({ id: "x", name: "write_file" }, answer, all)).toHaveLength(
      1,
    );
  });
  it("are not found by a path that is another's now (audit 14/12)", () => {
    const moved = { ...art("/w/P/x/a.html"), before: ["/w/x/a.html"] };
    const again = art("/w/x/a.html");
    const answer = { content: 'Added "a" (/w/x/a.html)' };
    expect(
      addedBy({ id: "x", name: "add_artifact" }, answer, [moved, again]),
    ).toEqual([again]);
  });
  it("are found by a path they had, moved since (13/12)", () => {
    const moved = { ...art("/w/P/x/a.html"), before: ["/w/x/a.html"] };
    const answer = { content: 'Added "a" (/w/x/a.html)' };
    expect(addedBy({ id: "x", name: "add_artifact" }, answer, [moved])).toEqual(
      [moved],
    );
    expect(
      addedBy({ id: "x", name: "add_artifact" }, answer, [
        art("/w/P/x/a.html"),
      ]),
    ).toEqual([]);
  });
});

// 19/12, Antonio: a file deleted keeps its place in the chat, a card
// that says it was deleted (the chat never jumps, it is its story)
describe("a file a call added, deleted since", () => {
  const call = { id: "c1", name: "add_artifact" };
  const answer = {
    content:
      'Added "Nota lancio" (/w/nota/nota.md): the user finds it among their artifacts.',
  };
  it("is said gone, by its title and path", () => {
    expect(goneBy(call, answer, [])).toEqual([
      { path: "/w/nota/nota.md", title: "Nota lancio" },
    ]);
  });
  it("is not gone while it is there, by its call or its path", () => {
    // renamed since, by its call: there (its path another now)
    const there = { ...art("/w/nota/Nota due.md"), call: "c1" };
    expect(goneBy(call, answer, [there])).toEqual([]);
    expect(goneBy(call, answer, [art("/w/nota/nota.md")])).toEqual([]);
  });
  it("is not gone when moved: a path it had", () => {
    const moved = { ...art("/w/n2/nota.md"), before: ["/w/nota/nota.md"] };
    expect(goneBy(call, answer, [moved])).toEqual([]);
  });
  it("only add_artifact's, a call that did not fail", () => {
    expect(goneBy({ id: "c2", name: "write_file" }, answer, [])).toEqual([]);
    expect(goneBy(call, { ...answer, is_error: true }, [])).toEqual([]);
    expect(goneBy(call, undefined, [])).toEqual([]);
    expect(goneBy(call, { content: "something else" }, [])).toEqual([]);
  });
  it("reads a title with quotes in it", () => {
    const q = {
      content: 'Added "Il \\"mio\\" testo" (/w/a.md): the user finds it.',
    };
    expect(goneBy(call, q, [])).toEqual([
      { path: "/w/a.md", title: 'Il "mio" testo' },
    ]);
  });
});

describe("files shown that moved, or are gone", () => {
  it("reads the list again after a command that moved some", () => {
    const said =
      "done\n10 shown to the user before moved with it: still shown.";
    expect(movedBy("bash", said)).toBe(true);
    expect(movedBy("bash", said + "\nShown to the user (/w/a.html).")).toBe(
      true,
    );
    expect(movedBy("organize_files", said)).toBe(true);
    expect(movedBy("run_python", said)).toBe(true);
    expect(movedBy("bash", "done")).toBe(false);
    expect(movedBy("read_file", said)).toBe(false);
    expect(movedBy("bash", undefined)).toBe(false);
  });
  it("leaves out a media whose file is gone, no other", () => {
    const states = [undefined, "present", "changed", "missing"] as const;
    expect(
      states.map((state) => stillThere({ ...art("/w/c.png"), state })),
    ).toEqual([true, true, true, false]);
  });
});
