import { describe, it, expect } from "vitest";
import { addedBy } from "../src/added";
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
