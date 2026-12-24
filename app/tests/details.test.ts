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
  contextFiles,
  detailsChanged,
  fieldsOf,
  refusedFile,
  refusedText,
  linkedKeys,
  keptOf,
  saveDetails,
  toggled,
  workKey,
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
  // 21/12: pictures, which the server keeps as a model is shown them;
  // not a picture no model takes
  it("is a picture models take", () => {
    for (const n of ["a.jpg", "b.JPEG", "c.png", "d.gif", "e.webp"])
      expect(refusedFile({ kind: "file", file: file(n) })).toBeNull();
    for (const n of ["f.heic", "g.tiff", "i.svg"])
      expect(refusedFile({ kind: "file", file: file(n) })).toBe(
        "contextKindRefused",
      );
  });
  // 23/12: sounds and videos, which the server transcribes
  it("is a recording", () => {
    for (const n of ["a.mp3", "b.OPUS", "c.m4a", "d.mp4", "e.webm"])
      expect(refusedFile({ kind: "file", file: file(n) })).toBeNull();
    expect(refusedFile({ kind: "file", file: file("f.mkv") })).toBe(
      "contextKindRefused",
    );
  });
  it("is taken at 20 MB exactly, refused a byte past", () => {
    expect(
      refusedFile({ kind: "file", file: file("a.pdf", 20 << 20) }),
    ).toBeNull();
    expect(
      refusedFile({ kind: "file", file: file("a.pdf", (20 << 20) + 1) }),
    ).toBe("contextTooLarge");
  });
  it("is too large, of this computer and of a kind read, whatever its size said", () => {
    expect(
      refusedFile({
        kind: "local",
        path: "/x/a.md",
        name: "a.md",
        folder: false,
      }),
    ).toBe("contextTooLarge");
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
  const c = {
    title: "x",
    description: "prima",
    keep: ["k1"],
    add: [],
    link: [],
  };
  it("say none when nothing changed", () =>
    expect(detailsChanged(was, c)).toBe(false));
  it("say a description, a file taken off or added", () => {
    expect(detailsChanged(was, { ...c, description: "dopo" })).toBe(true);
    expect(detailsChanged(was, { ...c, keep: [] })).toBe(true);
    expect(detailsChanged(was, { ...c, add: [file("b.txt")], link: [] })).toBe(
      true,
    );
  });
});

// T3b #3, #5, #6, #9: one Save: the title first, so one refused saves
// nothing; then the details, on its new ID
describe("a context changed meanwhile", () => {
  const file = (id: string) => ({ id, name: id, size: 1 });
  it("keeps what the person kept and what a chat added", () => {
    const was = [file("a"), file("b")];
    // the person took off b; a chat took off a and added c
    expect(keptOf(was, ["a"], [file("b"), file("c")])).toEqual(["c"]);
    expect(keptOf(was, ["b", "a"], [...was, file("c")])).toEqual([
      "b",
      "a",
      "c",
    ]);
  });
});

describe("a save", () => {
  it("renames a document by its own file, then sends its details", async () => {
    const y = await saveDetails(doc, none, {
      title: "Nuovo",
      description: " Un libro ",
      keep: [],
      add: [file("n.txt")],
      link: [],
    });
    expect(y?.id).toBe("new");
    expect(sent).toEqual([
      'PATCH /v1/artifacts/a?only=file {"title":"Nuovo"}',
      'PUT /v1/artifacts/new/details {"description":"Un libro","keep":[],"add":[{"name":"n.txt","data":"AAAA"}],"link":[]}',
    ]);
  });
  it("renames a page's file by its work, sends no details", async () => {
    await saveDetails(page, none, {
      title: "Altro",
      description: "",
      keep: [],
      add: [],
      link: [],
    });
    expect(sent).toEqual(['PATCH /v1/artifacts/p {"title":"Altro"}']);
  });
  it("renames a work from the artifacts' page", async () => {
    await saveDetails(
      doc,
      none,
      { title: "Ricette", description: "", keep: [], add: [], link: [] },
      true,
    );
    expect(sent).toEqual(['PATCH /v1/artifacts/a {"title":"Ricette"}']);
  });
  it("renames a lone document's file from the artifacts' page", async () => {
    await saveDetails(
      note,
      none,
      { title: "Nota Due", description: "", keep: [], add: [], link: [] },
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
      link: [],
    });
    expect(y).toBeUndefined();
    expect(sent).toEqual([
      'PUT /v1/artifacts/a/details {"description":"nuova","keep":[],"add":[],"link":[]}',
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
        link: [],
      }),
    ).rejects.toThrow("taken");
    expect(sent.filter((x) => x.startsWith("PUT"))).toEqual([]);
  });
});

// 20/12, Antonio: files and folders, never a link; a folder by its files,
// each read or said; of this computer, no more read than there is room
describe("a context's files given", () => {
  const io = (names: [string, number][]) => {
    const read: string[] = [];
    return {
      read,
      io: {
        list: async (path: string) =>
          names.map(([name, bytes]) => ({
            path: path + "/" + name,
            name,
            bytes,
          })),
        read: async (path: string, name: string) => {
          read.push(path);
          const found = names.find(([n]) => n.endsWith(name));
          return file(name, found ? found[1] : 3);
        },
      },
    };
  };
  it("takes files and a folder's files, says the others", async () => {
    const got = await contextFiles(
      [
        { kind: "file", file: file("a.md") },
        { kind: "file", file: file("x.exe") },
        {
          kind: "folder",
          name: "Ricette",
          files: [
            { file: file("b.pdf"), path: "b.pdf" },
            { file: file("foto.heic"), path: "sub/foto.heic" },
            { file: file("big.docx", (20 << 20) + 1), path: "big.docx" },
          ],
        },
        { kind: "link", url: "https://x" },
      ],
      20,
      io([]).io,
    );
    expect(got.files.map((f) => f.name)).toEqual(["a.md", "b.pdf"]);
    expect(got.refused).toEqual([
      { key: "contextKindRefused", name: "x.exe" },
      { key: "contextKindRefused", name: "foto.heic" },
      { key: "contextTooLarge", name: "big.docx" },
      { key: "contextKindRefused", name: "https://x" },
    ]);
  });
  it("reads a folder of this computer file by file, within the room", async () => {
    const { io: fake, read } = io([
      ["note.txt", 4],
      ["sub/tabella.csv", 9],
      ["film.mkv", 9],
      ["sub/terzo.md", 3],
    ]);
    const got = await contextFiles(
      [{ kind: "local", path: "/home/x/Libro", name: "Libro", folder: true }],
      2,
      fake,
    );
    expect(got.files.map((f) => f.name)).toEqual(["note.txt", "tabella.csv"]);
    expect(read).toEqual([
      "/home/x/Libro/note.txt",
      "/home/x/Libro/sub/tabella.csv",
    ]);
    expect(got.refused).toEqual([
      { key: "contextKindRefused", name: "film.mkv" },
    ]);
    // the one past the room counted, never lost without a word (audit 20/12)
    expect(got.over).toBe(1);
  });
  it("takes the others when one cannot be read, and says it", async () => {
    const got = await contextFiles(
      [{ kind: "local", path: "/x", name: "x", folder: true }],
      20,
      {
        list: async () => [
          { path: "/x/a.md", name: "a.md", bytes: 3 },
          { path: "/x/b.md", name: "b.md", bytes: 3 },
        ],
        read: async (_path: string, name: string) => {
          if (name === "a.md") throw new Error("EACCES");
          return file(name);
        },
      },
    );
    expect(got.files.map((f) => f.name)).toEqual(["b.md"]);
    expect(got.refused).toEqual([{ key: "contextUnreadable", name: "a.md" }]);
  });
  it("counts all past a full context", async () => {
    const { io: fake, read } = io([
      ["a.md", 3],
      ["b.md", 3],
    ]);
    const got = await contextFiles(
      [{ kind: "local", path: "/x", name: "x", folder: true }],
      0,
      fake,
    );
    expect([got.files.length, got.over, read.length]).toEqual([0, 2, 0]);
  });
  it("skips reading local files that exceed the batch byte budget", async () => {
    const { io: fake, read } = io([
      ["one.pdf", 10 << 20],
      ["two.pdf", 10 << 20],
      ["three.pdf", 4 << 20],
    ]);
    const got = await contextFiles(
      [{ kind: "local", path: "/x", name: "x", folder: true }],
      20,
      fake,
      15 << 20,
    );
    expect(read).toEqual(["/x/one.pdf", "/x/three.pdf"]);
    expect(got.batchOver).toBe(true);
    expect(got.files.map((f) => f.name)).toEqual(["one.pdf", "three.pdf"]);
  });
  it("is said in a line a kind: by name alone, counted when more", () => {
    const t = (k: string) =>
      ({
        contextKindRefused: "{name}: no",
        contextSkipped: "{n} left out",
        contextTooLarge: "{name} too large",
        contextTooLargeMany: "{n} too large",
      })[k]!;
    expect(refusedText([], t as never)).toBe("");
    expect(
      refusedText([{ key: "contextKindRefused", name: "a.exe" }], t as never),
    ).toBe("a.exe: no");
    expect(
      refusedText(
        [
          { key: "contextKindRefused", name: "a.exe" },
          { key: "contextKindRefused", name: "b.exe" },
          { key: "contextTooLarge", name: "c.pdf" },
        ],
        t as never,
      ),
    ).toBe("2 left out · c.pdf too large");
  });
});

// 23/12: what a context links to in the library and the gallery: chosen
// again it is taken off, kept or new; full, it takes no more
describe("a context's links", () => {
  const kept = [
    { id: "k1", name: "a.txt", size: 1 },
    { id: "k2", name: "Listino", size: 0, artifact: "/w/l.md" },
  ];
  const oven = { key: "g1", name: "Forno", gallery: "g1" };
  const price = { key: "/w/l.md", name: "Listino", artifact: "a9" };
  it("adds one, and takes it off", () => {
    const on = toggled(kept, [], oven, 0)!;
    expect(linkedKeys(on.kept, on.links)).toEqual(["/w/l.md", "g1"]);
    expect(toggled(on.kept, on.links, oven, 0)).toEqual({ kept, links: [] });
  });
  it("takes off one kept, a file given stays", () =>
    expect(toggled(kept, [], price, 0)?.kept).toEqual([kept[0]]));
  it("takes no more when full, and still takes off", () => {
    expect(toggled(kept, [], oven, 18)).toBeNull();
    expect(toggled(kept, [], price, 18)).not.toBeNull();
  });
  it("are sent by their IDs alone", async () => {
    await saveDetails(doc, none, {
      title: "Uno",
      description: "",
      keep: [],
      add: [],
      link: [price, oven],
    });
    expect(sent).toEqual([
      'PUT /v1/artifacts/a/details {"description":"","keep":[],"add":[],"link":[{"artifact":"a9"},{"gallery":"g1"}]}',
    ]);
  });
});

// audit 23/12: files given counted the ones kept, never the links
it("gives files the room the links leave", () => {
  const files = Array.from({ length: 5 }, (_, i) => file(i + ".txt"));
  expect(addedTo([], files, [], 18)).toHaveLength(2);
});

it("links to a work by its folder, its set, else its file", () => {
  const work = { title: "Libro", files: 2 };
  expect(workKey({ ...doc, work: { ...work, id: "d-1", dir: "/w/l" } })).toBe(
    "/w/l",
  );
  expect(workKey({ ...doc, work: { ...work, id: "s-1" } })).toBe("s-1");
  expect(workKey({ ...doc, work: undefined })).toBe(doc.path);
});
