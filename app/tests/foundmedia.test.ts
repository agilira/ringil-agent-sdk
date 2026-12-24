import { describe, expect, it } from "vitest";
import { foundMedia } from "../src/FoundMedia";
import type { Step } from "../src/Turns";

const call = (input: object, content: string, more = {}): Step => ({
  kind: "call",
  call: { id: "1", name: "details", input },
  result: { content },
  ...more,
});
const two =
  'The user sees them.\n[{"id":"a","number":1},{"id":"b","number":2}]\nMore.';

describe("foundMedia", () => {
  const find = { kind: "media", find: "cornetto" };
  it("shows those the server numbered, in their order", () => {
    expect(foundMedia([call(find, two)])).toEqual(["a", "b"]);
  });
  it("shows none that is not numbered, a worker's or no media", () => {
    expect(foundMedia([call(find, '[{"id":"a"}]')])).toEqual([]);
    expect(foundMedia([call(find, "None found")])).toEqual([]);
    expect(foundMedia([call(find, two, { worker: "w" })])).toEqual([]);
    expect(foundMedia([call({ kind: "library", find: "x" }, two)])).toEqual([]);
  });
  it("shows the last search alone, none once one was changed", () => {
    const last = call(find, '[{"id":"c","number":1}]');
    expect(foundMedia([call(find, two), last])).toEqual(["c"]);
    const set = call(
      { kind: "media", id: "a", set: { favourite: true } },
      "{}",
    );
    expect(foundMedia([call(find, two), set])).toEqual([]);
  });
});
