import { beforeEach, describe, expect, it, vi } from "vitest";

// the order things are done in: the documents saved, then the rename
const done: string[] = [];
vi.mock("../src/docsaved", () => ({
  saved: vi.fn(async () => {
    await Promise.resolve();
    done.push("saved");
  }),
  follow: vi.fn((moved: Record<string, string>) =>
    done.push(`follow ${JSON.stringify(moved)}`),
  ),
}));
vi.mock("../src/api", () => ({
  enc: encodeURIComponent,
  api: vi.fn(async (path: string, method: string, body: unknown) => {
    done.push(`${method} ${path} ${JSON.stringify(body)}`);
    return { id: "new", moved: { old: "new" } };
  }),
}));

import {
  deleteFile,
  followed,
  renameArtifact,
  renamedFrom,
} from "../src/renamed";
import type { Artifact } from "../src/types";

beforeEach(() => {
  done.length = 0;
});

// T2 (Antonio 18/12: a title changed renames the file; its ID is its
// place's): what is written is saved first, never sent to an ID gone
describe("a rename", () => {
  it("saves the documents being written, then renames", async () => {
    const got = await renameArtifact({ id: "a b" } as Artifact, "Inizio");
    expect(done).toEqual([
      "saved",
      'PATCH /v1/artifacts/a%20b {"title":"Inizio"}',
      'follow {"old":"new"}',
    ]);
    expect(got.moved).toEqual({ old: "new" });
  });
});

// 19/12: a page on its new ID is the same page: the Canvas keeps the
// focus where it is (the chat beside it moved as for a page opened)
describe("renamedFrom", () => {
  it("knows a renamed file's new ID by its old, and nothing else", async () => {
    // the module is the page's: renames of the tests before are in it
    await renameArtifact({ id: "old" } as Artifact, "Inizio");
    expect(renamedFrom("old", "new")).toBe(true);
    expect(renamedFrom("new", "old")).toBe(false);
    expect(renamedFrom("other", "new")).toBe(false);
  });
});

// T3 #11: a Canvas's tab renamed, its file alone (never its work)
describe("a tab renamed", () => {
  it("saves first, then renames its file alone", async () => {
    await renameArtifact({ id: "a" } as Artifact, "Inizio", true);
    expect(done).toEqual([
      "saved",
      'PATCH /v1/artifacts/a?only=file {"title":"Inizio"}',
      'follow {"old":"new"}',
    ]);
  });
});

// T3 #12: a tab's file deleted alone
describe("deleteFile", () => {
  it("is its file's path, alone", () => {
    expect(deleteFile({ id: "a b" } as Artifact)).toBe(
      "/v1/artifacts/a%20b?only=file",
    );
  });
});

// the tabs open follow the files moved: by their new IDs, the others as
// they were
describe("followed", () => {
  it("is an ID moved's new one, else itself", () => {
    const moved = { old: "new" };
    expect(followed("old", moved)).toBe("new");
    expect(followed("other", moved)).toBe("other");
    expect(followed("", moved)).toBe("");
    expect(followed("old", undefined)).toBe("old");
  });
});
