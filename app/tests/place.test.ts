import { beforeEach, expect, test, vi } from "vitest";
import { newKept, type Pending } from "../src/Attach";
import {
  cameBack,
  dropWriting,
  filesBack,
  filesKept,
  filesLost,
  keepWriting,
  landed,
  type Writing,
} from "../src/place";

const link: Pending = { kind: "link", url: "https://example.com/" };
const there: Pending = { kind: "file", file: new File(["abc"], "voce.mp3") };
const here: Pending = { kind: "file", file: new File(["abc"], "foto.png") };
const local: Pending = {
  kind: "local",
  path: "/home/x/conti.xlsx",
  name: "conti.xlsx",
  folder: false,
};

function written(): Writing {
  const kept = newKept();
  kept.batch = "b1";
  kept.taken.add("voce.mp3");
  kept.done.set(there, { path: "b1/voce.mp3" });
  kept.named.add(there);
  return {
    conversation: "c-1",
    project: "p-1",
    mode: "plan",
    memoryOff: true,
    mentions: [],
    draft: "Una riga\nun'altra",
    cites: [],
    work: "",
    files: filesKept([link, there, here, local], kept),
    lost: filesLost([link, there, here, local], kept),
    batch: kept.batch,
    taken: [...kept.taken],
    side: true,
    canvas: "a1",
    file: "a1",
    sent: null,
  };
}

// the tab: its storage and its address
let at = new URL("http://127.0.0.1/");
beforeEach(() => {
  const box = new Map<string, string>();
  vi.stubGlobal("sessionStorage", {
    getItem: (k: string) => box.get(k) ?? null,
    setItem: (k: string, v: string) => box.set(k, v),
    removeItem: (k: string) => box.delete(k),
  });
  at = new URL("http://127.0.0.1/chat/c-1");
  vi.stubGlobal("location", {
    get search() {
      return at.search;
    },
    get pathname() {
      return at.pathname;
    },
  });
  vi.stubGlobal("history", {
    state: null,
    replaceState: (_: unknown, __: string, to: string) =>
      (at = new URL(to, at)),
  });
});

test("a page loaded again has the same chat as it was", () => {
  keepWriting(written());
  expect(cameBack("c-1")).toEqual({
    fell: false,
    writing: JSON.parse(JSON.stringify(written())),
  });
  expect(cameBack("c-2").writing).toBeUndefined();
  dropWriting();
  expect(cameBack("c-1").writing).toBeUndefined();
});

test("a storage with nothing whole, or refused, opens the page anyway", () => {
  const halves = ["", "null", "{", "{}", '{"conversation":"c-1","draft":"x"}'];
  for (const bad of halves) {
    sessionStorage.setItem("ringil.writing", bad);
    expect(cameBack("c-1"), bad).toEqual({ fell: false });
  }
  const no = () => {
    throw new Error("refused");
  };
  vi.stubGlobal("sessionStorage", { getItem: no, setItem: no, removeItem: no });
  keepWriting(written());
  dropWriting();
  expect(cameBack("c-1")).toEqual({ fell: false });
});

test("a file that made it fall twice stays closed, the text comes back", () => {
  keepWriting(written());
  at = new URL("http://127.0.0.1/chat/c-1?file=closed");
  const got = cameBack("c-1");
  expect(got.fell).toBe(true);
  expect(got.writing).toMatchObject({
    draft: written().draft,
    side: false,
    canvas: "",
    file: "",
  });
  expect(at.href).toBe("http://127.0.0.1/chat/c-1"); // said once
});

test("attachments on the server come back, never sent again", () => {
  keepWriting(written());
  const { files, kept } = filesBack(cameBack("c-1").writing);
  expect(
    files.map((f) => (f.kind === "link" ? f.url : "name" in f && f.name)),
  ).toEqual(
    ["https://example.com/", "voce.mp3", "conti.xlsx"], // the image was the page's alone
  );
  expect(kept.done.get(files[1])).toEqual({ path: "b1/voce.mp3" });
  expect(kept.done.has(files[2])).toBe(false);
  // sent as the page fell: never to be deleted there
  expect([...kept.named]).toEqual([files[1]]);
  expect(written().lost).toEqual(["foto.png"]);
  expect([kept.batch, [...kept.taken]]).toEqual(["b1", ["voce.mp3"]]);
});

// A page that fell as its message went (audit 2/1: it was sent, answered,
// and there to be sent again).
test.each([
  ["going", "running", [], false, true],
  [
    "answered",
    "done",
    [{ role: "user", text: "Una riga\nun'altra " }],
    false,
    true,
  ],
  ["not there", "done", [{ role: "user", text: "Altro" }], false, false],
  // the one before said the same: written again, never lost
  [
    "as before",
    "done",
    [{ role: "user", text: "Una riga\nun'altra" }],
    true,
    false,
  ],
])("a message on its way: %s", async (_, state, messages, again, there) => {
  const fetched = vi.fn(async (path: string) => ({
    ok: true,
    status: 200,
    text: async () =>
      JSON.stringify(
        path.startsWith("/v1/runs")
          ? [{ id: "r", conversation: "c-1", state }]
          : { messages },
      ),
  }));
  vi.stubGlobal("fetch", fetched);
  const w = written();
  keepWriting({
    ...w,
    posting: { conversation: "c-1", text: w.draft, again },
  });
  await landed();
  const back = cameBack("c-1").writing!;
  expect(back.posting).toBeUndefined();
  expect(back.draft).toBe(there ? "" : w.draft);
  expect(back.files).toHaveLength(there ? 0 : w.files.length);
});

test("nothing on its way asks nothing", async () => {
  const fetched = vi.fn();
  vi.stubGlobal("fetch", fetched);
  keepWriting(written());
  await landed();
  expect(fetched).not.toHaveBeenCalled();
});
