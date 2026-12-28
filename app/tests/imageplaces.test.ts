import { describe, expect, it } from "vitest";
import { placesOf, ratioOf, type Made } from "../src/imageplaces";
import { inRows } from "../src/rows";
import type { Artifact, Call } from "../src/types";

const call = (id: string, input: object = {}, name = "generate_image") =>
  ({ id, name, input }) as Call;
const image = (id: string, width = 1024, height = 1024) =>
  ({ id, width, height, kind: "image" }) as Artifact;
const made = (c: Call, ...ids: string[]): Made => ({
  call: c,
  ok: true,
  listed: ids.length > 0,
  images: ids.map((id) => {
    const r = ratioOf((c.input as { aspect?: string }).aspect) ?? 1;
    return image(id, 1000, Math.round(1000 / r));
  }),
});
const making = (c: Call): Made => ({ call: c, running: true, images: [] });
const held = (c: Call): Made => ({ ...making(c), held: true });
const failed = (c: Call): Made => ({ call: c, images: [] });
const other = (id: string): Made => made(call(id, {}, "bash"));
// places as the image's ID, or the shape of one to come
const places = (calls: Made[], waiting: Call[] = [], live = true) =>
  placesOf(calls, waiting, live).places.map(
    (p) => p.image?.id ?? String(+p.r.toFixed(2)) + (p.still ? " still" : ""),
  );
const set = ["16:9", "9:16", "1:1", "1:1"];
const [a, b, c, d] = set.map((aspect, i) => call("c" + i, { aspect, set }));

describe("the places of a turn's images", () => {
  it("are all there from the first call, when it says how many", () => {
    expect(places([making(a)])).toEqual(["1.78", "0.56", "1", "1"]);
    expect(places([made(a, "x"), making(b)])).toEqual(["x", "0.56", "1", "1"]);
    const done = [made(a, "x"), made(b, "y"), made(c, "z"), made(d, "w")];
    expect(places(done)).toEqual(["x", "y", "z", "w"]);
    // the turn over: the images alone
    expect(places([made(a, "x")], [], false)).toEqual(["x"]);
  });
  it("hold those asked for together, the first alone started", () => {
    const calls = ["1:1", "4:5", "3:2"].map((aspect, i) =>
      call("c" + i, { aspect }),
    );
    expect(places([making(calls[0])], calls)).toEqual(["1", "0.8", "1.5"]);
    expect(places([made(calls[0], "x"), making(calls[1])], calls)).toEqual([
      "x",
      "0.8",
      "1.5",
    ]);
  });
  // 28/12, audit: a permission or a failure made the whole grid again
  it("never move, whatever happens to a call", () => {
    const all = [a, b, c, d];
    const w = made(a, "x");
    const story: [Made[], Call[]][] = [
      [[making(a)], all],
      [[made(a)], all], // not in the list yet
      [[w, held(b)], all],
      [[w, making(b)], all],
      [[w, failed(b)], all],
      [[w, failed(b), making(c)], all],
      [[w, failed(b), made(c, "z"), made(d, "w")], []],
      [[w, failed(b), made(c, "z"), made(d, "w"), other("1")], []],
      [
        [
          w,
          failed(b),
          made(c, "z"),
          made(d, "w"),
          making(call("e", { aspect: "9:16", set })),
        ],
        [],
      ],
      [
        [
          w,
          failed(b),
          made(c, "z"),
          made(d, "w"),
          made(call("e", { aspect: "9:16", set }), "y"),
        ],
        [],
      ],
    ];
    const laid = (calls: Made[], waiting: Call[]) => {
      const { places, growing } = placesOf(calls, waiting, true);
      return inRows(
        places.map((p) => p.r),
        growing,
      );
    };
    const first = laid(...story[0]);
    for (const [i, s] of story.entries())
      expect(laid(...s), `step ${i}`).toEqual(first);
    // tried again, it has its place; and the turn over, and read again
    expect(places(...story[9])).toEqual(["x", "y", "z", "w"]);
    expect(places(story[9][0], [], false)).toEqual(["x", "y", "z", "w"]);
    expect(places(...story[2])).toEqual([
      "x",
      "0.56 still",
      "1 still",
      "1 still",
    ]);
  });
  it("take a plan that says what is left, a longer one, or the same again", () => {
    const of = (id: string, n: number) =>
      call(id, { aspect: "1:1", set: Array(n).fill("1:1") });
    const left = placesOf(
      [made(of("a", 3), "x"), making(of("b", 2))],
      [],
      true,
    );
    expect(left.places).toHaveLength(3);
    expect(left.growing).toBe(false);
    const more = placesOf(
      [made(of("a", 3), "x"), making(of("b", 5))],
      [],
      true,
    );
    expect(more.places).toHaveLength(6);
    expect(more.growing).toBe(true);
    const again = [made(of("a", 2), "x"), made(of("b", 2), "y")];
    expect(places([...again, making(of("c", 2))])).toEqual([
      "x",
      "y",
      "1",
      "1",
    ]);
  });
  it("are not awaited for ever", () => {
    // never in the list, though made
    expect(places([made(call("a", { aspect: "16:9" }))])).toEqual(["1.78"]);
    const on = (n: number) =>
      Array.from({ length: n }, (_, i) => other("o" + i));
    expect(places([made(call("a")), ...on(2)])).toEqual(["1"]);
    expect(places([made(call("a")), ...on(3)])).toEqual([]);
    // deleted since
    expect(places([{ ...made(call("a")), listed: true }])).toEqual([]);
    // planned, and the agent went on with something else
    expect(places([made(a, "x"), ...on(5)])).toHaveLength(4);
    expect(places([made(a, "x"), ...on(6)])).toEqual(["x"]);
  });
  it("are not shown for a first permission, nor for a worker's", () => {
    expect(places([held(a)])).toEqual([]);
    expect(places([held(a)], [a, b, c])).toEqual([]);
    expect(places([{ ...making(a), worker: "w" }])).toEqual([]);
  });
  // 28/12, audit: six made together end together, before the list is read
  it("stay when those made together end at once, each there when ready", () => {
    const six = Array.from({ length: 6 }, (_, i) =>
      call("s" + i, { aspect: "1:1" }),
    );
    expect(places(six.map((x) => made(x)))).toEqual(Array(6).fill("1"));
    const some = six.map((x, i) => (i === 0 ? made(x) : made(x, "i" + i)));
    expect(places(some.slice(0, 3))).toEqual(["1", "i1", "i2"]);
    const going = six.map((x, i) =>
      i === 2 ? { ...made(x, "x"), ok: false, running: true } : making(x),
    );
    expect(places(going)).toEqual(["1", "1", "x", "1", "1", "1"]);
  });
  it("have the shape the plan says when their own call says none", () => {
    // 28/12: the tall one was said in the plan alone
    const [p, q] = ["p", "q"].map((id) => call(id, { set: ["16:9", "2:3"] }));
    expect(places([making(p)])).toEqual(["1.78", "0.67"]);
    expect(places([made(p, "x"), making(q)])).toEqual(["x", "0.67"]);
  });
  it("keep each image once, another tool's after those there", () => {
    const x = made(a, "x");
    const bash = { ...other("o"), images: [image("x"), image("n")] };
    expect(places([x, bash])).toEqual(["x", "n", "0.56", "1", "1"]);
  });
  it("take what a model may write", () => {
    const one = (input: unknown) =>
      places([making({ ...call("a"), input } as Made["call"])]);
    expect(one({ aspect: "wide", count: 99 })).toEqual(Array(4).fill("1"));
    expect(one('{"aspect":"4:')).toEqual(["1"]);
    expect(one({ set: Array(500).fill("1:1") })).toHaveLength(24);
    expect(one({ set: "1:1" })).toEqual(["1"]);
    for (const x of ["0:1", "1:0", "1:99", "", 3, null])
      expect(ratioOf(x)).toBeUndefined();
  });
  it("say the shape asked for, the image's own when it came otherwise", () => {
    const m = made(call("a", { aspect: "16:9", count: 3 }));
    m.listed = true;
    m.images = [
      image("near", 1344, 768),
      image("other"),
      image("unsaid", 0, 0),
    ];
    const all = placesOf([m], [], false).places;
    expect(all.map((p) => [p.key, p.r, !!p.sure])).toEqual([
      ["near", 16 / 9, true],
      ["other", 1, true],
      ["unsaid", 16 / 9, false],
    ]);
  });
});
