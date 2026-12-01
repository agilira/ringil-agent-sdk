import { describe, it, expect } from "vitest";
import { link, planned, safe, size, type Pending } from "../src/Attach";

const file = (name: string, type = "application/zip") =>
  new File(["x"], name, { type });

describe("what is sent with a message", () => {
  it("names a file as the server takes it", () => {
    expect(safe("a/b\\c")).toBe("a_b_c");
    expect(safe("bad\u0085name\u0007")).toBe("bad_name_"); // C1 too
    expect(safe("..")).toBe("_");
    const long = safe("é".repeat(150) + "😀");
    expect(new TextEncoder().encode(long).length).toBeLessThanOrEqual(200);
    expect(() => encodeURIComponent(safe("😀".repeat(60)))).not.toThrow();
  });
  it("gives two names that differ only in their form two places", () => {
    const plan = planned([
      { kind: "file", file: file("café.zip") },
      { kind: "file", file: file("café.zip") },
      { kind: "file", file: file("CAFÉ.zip") },
    ]);
    expect(plan.map((p) => p.name)).toEqual([
      "café.zip",
      "café (2).zip",
      "CAFÉ (3).zip",
    ]);
  });
  it("never gives a name taken in the batch again, a send cut half way too", () => {
    const taken = new Set(["pack.zip", "f"]);
    const plan = planned(
      [
        { kind: "file", file: file("pack.zip") },
        {
          kind: "folder",
          name: "F",
          files: [
            { file: file("a"), path: "x\\y" },
            { file: file("b"), path: "x_y" },
          ],
        },
      ],
      taken,
    );
    expect(plan[0].name).toBe("pack (2).zip");
    expect(plan[1].files.map((f) => f.path)).toEqual([
      "F (2)/x_y",
      "F (2)/x_y (2)",
    ]);
    expect(taken.has("f (2)")).toBe(true); // kept for the next try
  });
  it("cleans what the server would refuse wherever it runs", () => {
    expect(safe("a\uD800b")).toBe("a_b"); // half a character
    expect(() => encodeURIComponent(safe("x\uDC00"))).not.toThrow();
    expect([
      safe("con"),
      safe("NUL.txt"),
      safe("com1.log"),
      safe("console"),
    ]).toEqual(["_con", "_NUL.txt", "_com1.log", "console"]);
  });
  it("leaves images and PDFs to go as themselves", () => {
    expect(
      planned([{ kind: "file", file: file("a.png", "image/png") }]),
    ).toEqual([]);
  });
  it("refuses a folder too deep before anything is sent", () => {
    const deep: Pending = {
      kind: "folder",
      name: "node_modules",
      files: [
        { file: file("x.js"), path: Array(40).fill("d").join("/") + "/x.js" },
      ],
    };
    expect(() => planned([deep])).toThrow(/too deep/);
  });
  it("takes a web address whole, nothing else", () => {
    expect(link(" https://example.com/a?b=c ")).toBe(
      "https://example.com/a?b=c",
    );
    for (const bad of [
      "javascript:alert(1)",
      "file:///etc",
      "a b",
      "example.com",
    ])
      expect(link(bad)).toBe("");
  });
  it("says sizes as people read them", () => {
    expect([size(5), size(3_200_000), size(5 * 2 ** 30)]).toEqual([
      "5 B",
      "3.1 MB",
      "5.0 GB",
    ]);
  });
});
