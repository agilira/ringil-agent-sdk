import { beforeEach, describe, expect, it, vi } from "vitest";

// what is sent, in its order
const sent: string[] = [];
let fail: { path: string; status: number } | null = null;
vi.mock("../src/api", () => {
  class ApiError extends Error {
    constructor(
      public status: number,
      public code: string,
      message: string,
    ) {
      super(message);
    }
  }
  return {
    ApiError,
    enc: encodeURIComponent,
    artifactContent: (id: string) => `/v1/artifacts/${id}/content`,
    message: (e: unknown) => String(e),
    api: vi.fn(async (path: string, method = "GET", body?: unknown) => {
      sent.push(`${method} ${path}${body ? " " + JSON.stringify(body) : ""}`);
      if (fail && path.startsWith(fail.path))
        throw new ApiError(fail.status, "X", "refused");
      if (method === "POST") return { id: "new-item" };
      return { id: "g1", tags: ["natale"], color: "teal" };
    }),
  };
});

import { saveWords, wordsOf } from "../src/MediaMenu";
import type { Artifact } from "../src/types";

const media = (kind: string, gallery?: string) =>
  ({ id: "a1", title: "Panettone", kind, gallery }) as unknown as Artifact;
// a rename gives a new ID, as the server's does
const rename = vi.fn(async (a: Artifact, title: string) => ({
  ...a,
  id: "a2",
  title,
}));
const onRenamed = vi.fn();

beforeEach(() => {
  sent.length = 0;
  fail = null;
  rename.mockClear();
  onRenamed.mockClear();
});

// 20/12, Antonio: a chat's media has the gallery's window, its name, its
// tags and, for a video or a sound, its colour, its item's
describe("a chat's media's words", () => {
  it("are its name and its item's tags; a colour only for a video or a sound", async () => {
    expect((await wordsOf(media("image", "g1"))).words).toEqual({
      title: "Panettone",
      tags: ["natale"],
    });
    expect((await wordsOf(media("video", "g1"))).words).toEqual({
      title: "Panettone",
      tags: ["natale"],
      color: "teal",
    });
    expect(sent).toEqual(["GET /v1/gallery/g1", "GET /v1/gallery/g1"]);
  });
  it("are its name alone, of one the gallery has not, asking nothing", async () => {
    expect((await wordsOf(media("audio"))).words).toEqual({
      title: "Panettone",
      tags: [],
      color: "",
    });
    expect(sent).toEqual([]);
  });
  it("open all the same when its item was deleted since: of it without one", async () => {
    fail = { path: "/v1/gallery/g1", status: 404 };
    const got = await wordsOf(media("image", "g1"));
    expect(got.words).toEqual({ title: "Panettone", tags: [] });
    expect(got.of.gallery).toBeUndefined();
  });
  it("are not guessed when the item cannot be read: the error said", async () => {
    fail = { path: "/v1/gallery/g1", status: 500 };
    await expect(wordsOf(media("image", "g1"))).rejects.toThrow("refused");
  });
});

describe("a chat's media's words saved", () => {
  const was = { title: "Panettone", tags: ["natale"] };
  it("renames it alone when only its name changed, said at once", async () => {
    const item = await saveWords(
      media("image", "g1"),
      was,
      { title: "Pandoro", tags: ["natale"] },
      rename,
      onRenamed,
    );
    expect(rename).toHaveBeenCalledWith(media("image", "g1"), "Pandoro");
    expect(onRenamed).toHaveBeenCalledWith(
      expect.objectContaining({ id: "a2", title: "Pandoro" }),
    );
    expect(item).toBeUndefined();
    expect(sent).toEqual([]);
  });
  it("writes its tags and colour on its item, nothing renamed", async () => {
    const item = await saveWords(
      media("video", "g1"),
      { ...was, color: "" },
      { title: "Panettone", tags: ["natale", "blog"], color: "red" },
      rename,
      onRenamed,
    );
    expect(rename).not.toHaveBeenCalled();
    expect(sent).toEqual([
      'PATCH /v1/gallery/g1 {"tags":["natale","blog"],"color":"red"}',
    ]);
    expect(item).toBeUndefined();
  });
  it("writes a colour changed alone", async () => {
    await saveWords(
      media("audio", "g1"),
      { ...was, color: "teal" },
      { ...was, color: "pink" },
      rename,
      onRenamed,
    );
    expect(sent).toEqual([
      'PATCH /v1/gallery/g1 {"tags":["natale"],"color":"pink"}',
    ]);
  });
  it("keeps one the gallery has not, then writes its tags; its item said", async () => {
    const item = await saveWords(
      media("image"),
      { title: "Panettone", tags: [] },
      { title: "Panettone", tags: ["blog"] },
      rename,
      onRenamed,
    );
    expect(sent).toEqual([
      'POST /v1/gallery {"artifact":"a1"}',
      'PATCH /v1/gallery/new-item {"tags":["blog"]}',
    ]);
    expect(item).toBe("new-item");
  });
  // audit 20/12: kept by its ID after the rename, never the old one
  it("keeps one renamed by its new ID", async () => {
    await saveWords(
      media("image"),
      { title: "Panettone", tags: [] },
      { title: "Pandoro", tags: ["blog"] },
      rename,
      onRenamed,
    );
    expect(sent[0]).toBe('POST /v1/gallery {"artifact":"a2"}');
  });
  it("says the rename even when its tags then fail", async () => {
    fail = { path: "/v1/gallery/g1", status: 500 };
    await expect(
      saveWords(
        media("image", "g1"),
        was,
        { title: "Pandoro", tags: ["blog"] },
        rename,
        onRenamed,
      ),
    ).rejects.toThrow("refused");
    expect(onRenamed).toHaveBeenCalledTimes(1);
  });
  it("retries only the gallery patch after a rename succeeded", async () => {
    fail = { path: "/v1/gallery/g1", status: 500 };
    let cur = media("image", "g1");
    let curWords = was;
    const sync = (y: Artifact) => {
      cur = y;
      curWords = { ...curWords, title: y.title };
    };
    await expect(
      saveWords(
        cur,
        curWords,
        { title: "Pandoro", tags: ["blog"] },
        rename,
        sync,
      ),
    ).rejects.toThrow("refused");
    expect(rename).toHaveBeenCalledTimes(1);
    expect(cur.id).toBe("a2");
    fail = null;
    rename.mockClear();
    await saveWords(
      cur,
      curWords,
      { title: "Pandoro", tags: ["blog"] },
      rename,
      sync,
    );
    expect(rename).not.toHaveBeenCalled();
    expect(sent).toContain('PATCH /v1/gallery/g1 {"tags":["blog"]}');
  });
  it("saves nothing when nothing changed", async () => {
    await saveWords(media("image"), was, { ...was }, rename, onRenamed);
    expect(rename).not.toHaveBeenCalled();
    expect(sent).toEqual([]);
  });
});
