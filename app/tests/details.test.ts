import { beforeEach, describe, expect, it, vi } from "vitest";

// what is sent, in its order
const sent: string[] = [];
let refuse = "";
vi.mock("../src/docsaved", () => ({
  saved: vi.fn(async () => {}),
  follow: vi.fn(),
}));
vi.mock("../src/api", () => ({
  enc: encodeURIComponent,
  api: vi.fn(async (path: string, method: string, body: unknown) => {
    sent.push(`${method} ${path} ${JSON.stringify(body)}`);
    if (refuse && path.includes(refuse)) throw new Error("taken");
    return method === "PATCH"
      ? { id: "new", title: "Nuovo", moved: { a: "new" } }
      : { description: "", context: [] };
  }),
}));

import {
  addedTo,
  batchTooLarge,
  detailsChanged,
  fieldsOf,
  refusedFile,
  saveDetails,
  titleOf,
  type Details,
} from "../src/details";
import { named } from "../src/ArtifactTabs";
import type { Artifact } from "../src/types";

const doc = {
  id: "a",
  kind: "markdown",
  path: "/w/libro/uno.md",
  title: "Uno",
  work: { id: "d-1", dir: "/w/libro", title: "Libro", files: 2 },
} as Artifact;
const page = {
  id: "p",
  kind: "html",
  path: "/w/sito/style.css",
  title: "style",
  work: { id: "d-2", dir: "/w/sito", title: "Sito", files: 3 },
} as unknown as Artifact;
// a folder of one document: a document to a reader (19/12, Antonio)
const note = {
  id: "n",
  kind: "markdown",
  path: "/w/nota/Nota Lancio.md",
  title: "Nota Lancio",
  work: { id: "d-3", dir: "/w/nota", title: "nota-lancio", files: 1 },
} as Artifact;
const none: Details = { description: "", context: [] };
const file = (name: string, size = 3) => new File([new Uint8Array(size)], name);

beforeEach(() => {
  sent.length = 0;
  refuse = "";
});

// T3b #2 (Antonio 19/12): a document asks its title, its description
// and its context; any other its title alone, until its Canvas has its
// own
describe("a Canvas's details", () => {
  it("are a document's three, another's title", () => {
    expect(fieldsOf(doc)).toEqual({ description: true, context: true });
    expect(fieldsOf(page)).toEqual({ description: false, context: false });
  });
  // T3 rules: a document by its own file, a page's file by its work; the
  // artifacts' page (a row a work) by its work always
  it("start from the title it is renamed by", () => {
    expect(titleOf(doc)).toBe("Uno");
    expect(titleOf(page)).toBe("Sito");
    expect(titleOf(doc, true)).toBe("Libro");
  });
  // 19/12 (Antonio): a work of one document is that document, its row's
  // name and rename its file's
  it("are a lone document's own, on the artifacts' page too", () => {
    expect(named(note)).toBe("Nota Lancio");
    expect(named(doc)).toBe("Libro");
    expect(named(page)).toBe("Sito");
    expect(titleOf(note, true)).toBe("Nota Lancio");
  });
});

// T3b #13: notes, drafts, PDFs, sheets and CSVs; never a folder, a link,
// another kind, one past 20 MB
describe("a context's file", () => {
  it("is one the server reads", () => {
    for (const n of ["a.txt", "b.MD", "c.csv", "d.pdf", "e.docx", "f.xlsx"])
      expect(refusedFile({ kind: "file", file: file(n) })).toBeNull();
  });
  it("is refused otherwise, said why", () => {
    expect(refusedFile({ kind: "file", file: file("x.exe") })).toBe(
      "contextKindRefused",
    );
    expect(refusedFile({ kind: "file", file: file("senza") })).toBe(
      "contextKindRefused",
    );
    expect(
      refusedFile({ kind: "local", path: "/x", name: "x", folder: true }),
    ).toBe("contextKindRefused");
    expect(refusedFile({ kind: "link", url: "https://x" })).toBe(
      "contextKindRefused",
    );
    expect(
      refusedFile({ kind: "file", file: file("big.pdf", (20 << 20) + 1) }),
    ).toBe("contextTooLarge");
    expect(
      refusedFile({
        kind: "local",
        path: "/x/big.pdf",
        name: "big.pdf",
        folder: false,
        bytes: 40 << 20,
      }),
    ).toBe("contextTooLarge");
    expect(
      refusedFile({
        kind: "local",
        path: "/x/big.exe",
        name: "big.exe",
        folder: false,
        bytes: 40 << 20,
      }),
    ).toBe("contextKindRefused");
  });
  it("flags batches past 45 MB raw", () => {
    const sized = (bytes: number) =>
      ({ name: "a.pdf", size: bytes }) as unknown as File;
    expect(
      batchTooLarge([sized(15 << 20), sized(15 << 20), sized(15 << 20)]),
    ).toBe(false);
    expect(
      batchTooLarge([
        sized(15 << 20),
        sized(15 << 20),
        sized(15 << 20),
        sized(15 << 20),
      ]),
    ).toBe(true);
  });
  // T3b #14: dropped twice, one; within the room the kept ones leave
  it("is added once, within the room left", () => {
    const a = file("a.txt");
    const same = file("a.txt");
    expect(addedTo([a], [same, file("b.txt")], []).map((f) => f.name)).toEqual([
      "a.txt",
      "b.txt",
    ]);
    // one kept of its name and size already
    const kept = [{ id: "k", name: "c.txt", size: 3 }];
    expect(addedTo([], [file("c.txt"), file("c.txt", 4)], kept)).toHaveLength(
      1,
    );
    const full = Array.from({ length: 19 }, (_, i) => ({
      id: "k" + i,
      name: i + ".txt",
      size: 1,
    }));
    expect(addedTo([], [file("x.txt"), file("y.txt")], full)).toHaveLength(1);
    expect(addedTo([], [file("x.txt")], [...full, ...kept])).toHaveLength(0);
  });
});

describe("details changed", () => {
  const was: Details = {
    description: "prima",
    context: [{ id: "k1", name: "a.txt", size: 1 }],
  };
  const c = { title: "x", description: "prima", keep: ["k1"], add: [] };
  it("say none when nothing changed", () =>
    expect(detailsChanged(was, c)).toBe(false));
  it("say a description, a file taken off or added", () => {
    expect(detailsChanged(was, { ...c, description: "dopo" })).toBe(true);
    expect(detailsChanged(was, { ...c, keep: [] })).toBe(true);
    expect(detailsChanged(was, { ...c, add: [file("b.txt")] })).toBe(true);
  });
});

// T3b #3, #5, #6, #9: one Save: the title first, so one refused saves
// nothing; then the details, on its new ID
describe("a save", () => {
  it("renames a document by its own file, then sends its details", async () => {
    const y = await saveDetails(doc, none, {
      title: "Nuovo",
      description: " Un libro ",
      keep: [],
      add: [file("n.txt")],
    });
    expect(y?.id).toBe("new");
    expect(sent).toEqual([
      'PATCH /v1/artifacts/a?only=file {"title":"Nuovo"}',
      'PUT /v1/artifacts/new/details {"description":"Un libro","keep":[],"add":[{"name":"n.txt","data":"AAAA"}]}',
    ]);
  });
  it("renames a page's file by its work, sends no details", async () => {
    await saveDetails(page, none, {
      title: "Altro",
      description: "",
      keep: [],
      add: [],
    });
    expect(sent).toEqual(['PATCH /v1/artifacts/p {"title":"Altro"}']);
  });
  it("renames a work from the artifacts' page", async () => {
    await saveDetails(
      doc,
      none,
      { title: "Ricette", description: "", keep: [], add: [] },
      true,
    );
    expect(sent).toEqual(['PATCH /v1/artifacts/a {"title":"Ricette"}']);
  });
  it("renames a lone document's file from the artifacts' page", async () => {
    await saveDetails(
      note,
      none,
      { title: "Nota Due", description: "", keep: [], add: [] },
      true,
    );
    expect(sent).toEqual([
      'PATCH /v1/artifacts/n?only=file {"title":"Nota Due"}',
    ]);
  });
  it("renames nothing when the title stayed", async () => {
    const y = await saveDetails(doc, none, {
      title: " Uno ",
      description: "nuova",
      keep: [],
      add: [],
    });
    expect(y).toBeUndefined();
    expect(sent).toEqual([
      'PUT /v1/artifacts/a/details {"description":"nuova","keep":[],"add":[]}',
    ]);
  });
  it("saves no details when the title is refused", async () => {
    refuse = "/v1/artifacts/a?only=file";
    await expect(
      saveDetails(doc, none, {
        title: "Nuovo",
        description: "x",
        keep: [],
        add: [],
      }),
    ).rejects.toThrow("taken");
    expect(sent.filter((x) => x.startsWith("PUT"))).toEqual([]);
  });
});
