import { afterEach, describe, expect, it, vi } from "vitest";
import {
  drop,
  gone,
  newKept,
  release,
  upload,
  uploadAhead,
  type Pending,
} from "../src/Attach";

// server answers the uploads' calls and keeps them, in order.
function server(fails = 0) {
  const calls: string[] = [];
  let now = 0;
  vi.stubGlobal("fetch", async (path: string, init: RequestInit) => {
    const u = new URL(path, "http://x");
    if (++now > 1) throw new Error("two at once");
    await new Promise((r) => setTimeout(r, 2));
    now--;
    calls.push(
      `${init.method} ${u.searchParams.get("path")} ${u.searchParams.get("batch") ?? ""}`.trim(),
    );
    if (fails-- > 0) return new Response("{}", { status: 500 });
    if (init.method === "DELETE") return new Response(null, { status: 204 });
    return Response.json({
      path: "b/" + u.searchParams.get("path"),
      batch: "b",
      bytes: 1,
    });
  });
  return calls;
}
const item = (name: string): Pending => ({
  kind: "file",
  file: new File(["x"], name),
});
const settled = async (k: ReturnType<typeof newKept>) => {
  await k.queue;
};

describe("a recording goes as it is attached", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("once, the other files with the message, one after the other", async () => {
    const calls = server();
    const kept = newKept();
    const [voice, zip, film] = ["voce.mp3", "a.zip", "clip.mp4"].map(item);
    uploadAhead([voice, zip], kept);
    uploadAhead([film], kept);
    const sent = await upload([voice, zip, film], kept);
    expect(calls).toEqual(["POST voce.mp3", "POST clip.mp4 b", "POST a.zip b"]);
    expect(sent.files.map((f) => f.path)).toEqual([
      "b/voce.mp3",
      "b/a.zip",
      "b/clip.mp4",
    ]);
  });
  it("goes again with the message when it failed", async () => {
    const calls = server(1);
    const kept = newKept();
    const voice = item("voce.mp3");
    uploadAhead([voice], kept);
    const sent = await upload([voice], kept);
    expect(calls.length).toBe(2);
    expect(sent.files.length).toBe(1);
  });
  it("is skipped before sending when its chip is removed in time", async () => {
    const calls = server();
    const kept = newKept();
    const voice = item("voce.mp3");
    uploadAhead([voice], kept);
    drop([voice], kept);
    await settled(kept);
    expect(calls).toEqual([]);
    expect(kept.done.size).toBe(0);
  });
  it("skips a queued recording dropped while an earlier one uploads", async () => {
    const calls = server();
    const kept = newKept();
    const [first, second] = ["uno.mp3", "due.mp3"].map(item);
    uploadAhead([first, second], kept);
    drop([second], kept);
    await settled(kept);
    expect(calls).toEqual(["POST uno.mp3"]);
  });
  it("is taken away though a message without it goes meanwhile", async () => {
    const calls = server();
    const kept = newKept();
    const [voice, zip] = ["voce.mp3", "a.zip"].map(item);
    uploadAhead([voice], kept);
    drop([voice], kept);
    kept.named = new Set([zip]);
    await upload([zip], kept);
    await settled(kept);
    expect(calls).toEqual(["POST a.zip"]);
  });
  it("goes when its chip is removed once uploaded", async () => {
    const calls = server();
    const kept = newKept();
    const voice = item("voce.mp3");
    uploadAhead([voice], kept);
    await settled(kept);
    drop([voice], kept);
    await settled(kept);
    expect(calls).toEqual(["POST voce.mp3", "DELETE b/voce.mp3"]);
    expect(kept.done.size).toBe(0);
  });
  it("is taken away at the next try when the first failed", async () => {
    const calls = server();
    const kept = newKept();
    const voice = item("voce.mp3");
    uploadAhead([voice], kept);
    await settled(kept);
    vi.stubGlobal("fetch", async () => new Response("{}", { status: 500 }));
    drop([voice], kept);
    await settled(kept);
    expect(kept.done.size).toBe(1);
    const again = server();
    drop([...kept.done.keys()], kept);
    await settled(kept);
    expect(calls).toEqual(["POST voce.mp3"]);
    expect(again).toEqual(["DELETE b/voce.mp3"]);
  });
  it("stays the next message's when attached while one goes", async () => {
    const calls = server();
    const kept = newKept();
    const [one, two] = ["uno.mp3", "due.mp3"].map(item);
    uploadAhead([one], kept);
    kept.named = new Set([one]);
    await upload([one], kept);
    uploadAhead([two], kept); // the message is going
    const next = gone([one], [two], kept);
    expect((await upload([two], next)).files).toEqual([{ path: "b/due.mp3" }]);
    drop([one, two], next); // the chat left: the message's file stays
    await settled(next);
    expect(calls).toEqual([
      "POST uno.mp3",
      "POST due.mp3 b",
      "DELETE b/due.mp3",
    ]);
    expect(gone([], [], newKept()).batch).toBe("");
  });
  it("goes with its folder", async () => {
    const calls = server();
    const kept = newKept();
    const f = item("a.mp3");
    kept.done.set(f, { path: "b/note", folder: true });
    drop([f], kept);
    await settled(kept);
    expect(calls).toEqual(["DELETE b/note"]);
    expect(kept.done.size).toBe(0);
  });
  it("does not hold a message that has nothing to upload", async () => {
    const calls = server();
    const kept = newKept();
    uploadAhead([item("voce.mp3")], kept);
    await upload([], kept);
    expect(calls).toEqual([]);
    await settled(kept);
  });
  it("stays once a message names it, unless the message fails", async () => {
    const calls = server();
    const kept = newKept();
    const voice = item("voce.mp3");
    uploadAhead([voice], kept);
    kept.named = new Set([voice]);
    drop([voice], kept);
    await settled(kept);
    expect(calls).toEqual(["POST voce.mp3"]);
    release(kept);
    await settled(kept);
    expect(calls).toEqual(["POST voce.mp3", "DELETE b/voce.mp3"]);
  });
});
