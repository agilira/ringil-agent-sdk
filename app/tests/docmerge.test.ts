import { describe, expect, it } from "vitest";
import { merge3 } from "../src/docmerge";

const doc = (...l: string[]) => l.join("\n");

// 17/12, Antonio: the agent's turn and the person's writing at once is
// rare; both are kept, the person's where both changed the same lines.
describe("docmerge: both writers kept", () => {
  const base = doc("# Titolo", "", "Uno.", "", "Due.", "", "Tre.");

  it("takes the one side that changed", () => {
    const ours = doc("# Titolo", "", "Uno!", "", "Due.", "", "Tre.");
    expect(merge3(base, ours, base)).toBe(ours);
    expect(merge3(base, base, ours)).toBe(ours);
    expect(merge3(base, ours, ours)).toBe(ours);
  });

  it("joins changes to different lines", () => {
    const ours = doc(
      "# Titolo",
      "",
      "Uno, scritto da me.",
      "",
      "Due.",
      "",
      "Tre.",
    );
    const theirs = doc(
      "# Titolo",
      "",
      "Uno.",
      "",
      "Due.",
      "",
      "Tre, dell'agente.",
    );
    expect(merge3(base, ours, theirs)).toBe(
      doc(
        "# Titolo",
        "",
        "Uno, scritto da me.",
        "",
        "Due.",
        "",
        "Tre, dell'agente.",
      ),
    );
  });

  it("joins lines added on both sides at different places", () => {
    const ours = doc(
      "# Titolo",
      "",
      "Zero.",
      "",
      "Uno.",
      "",
      "Due.",
      "",
      "Tre.",
    );
    const theirs = doc(
      "# Titolo",
      "",
      "Uno.",
      "",
      "Due.",
      "",
      "Tre.",
      "",
      "Quattro.",
    );
    expect(merge3(base, ours, theirs)).toBe(
      doc(
        "# Titolo",
        "",
        "Zero.",
        "",
        "Uno.",
        "",
        "Due.",
        "",
        "Tre.",
        "",
        "Quattro.",
      ),
    );
  });

  it("keeps a line one side removed, the other untouched, removed", () => {
    const ours = doc("# Titolo", "", "Uno.", "", "Tre.");
    const theirs = doc("# Nuovo titolo", "", "Uno.", "", "Due.", "", "Tre.");
    expect(merge3(base, ours, theirs)).toBe(
      doc("# Nuovo titolo", "", "Uno.", "", "Tre."),
    );
  });

  it("gives the person's text where both changed the same line", () => {
    const ours = doc("# Titolo", "", "Uno, mio.", "", "Due.", "", "Tre.");
    const theirs = doc(
      "# Titolo",
      "",
      "Uno, suo.",
      "",
      "Due.",
      "",
      "Tre, suo.",
    );
    expect(merge3(base, ours, theirs)).toBe(
      doc("# Titolo", "", "Uno, mio.", "", "Due.", "", "Tre, suo."),
    );
  });

  it("works from an empty document", () => {
    expect(merge3("", "Mio.", "Suo.")).toBe("Mio.");
    expect(merge3("", "", "Suo.")).toBe("Suo.");
  });

  it("gives the person's whole text past its limit", () => {
    const big = (s: string) =>
      Array.from({ length: 3000 }, (_, i) => `${s}${i}`).join("\n");
    expect(merge3(big("b"), big("o"), big("t"))).toBe(big("o"));
  });
});

// audit 17/12: the agent's lines lost beside the person's
describe("docmerge: lines beside each other's", () => {
  it("keeps both when both add at the end", () => {
    expect(merge3("a", "a\nmia", "a\nsua")).toBe("a\nmia\nsua");
  });

  it("keeps changes to lines next to each other", () => {
    expect(merge3("a\nb\nc\nd", "a\nB\nc\nd", "a\nb\nC\nd")).toBe("a\nB\nC\nd");
  });

  it("keeps a paragraph the agent added before the person's line", () => {
    expect(merge3("x\n\nb\n", "x\n\nB\n", "x\n\nNuovo.\n\nb\n")).toBe(
      "x\n\nNuovo.\n\nB\n",
    );
  });

  it("keeps lines the person added around a line the agent changed", () => {
    expect(merge3("a\nb\nc", "a\nmia\nb\nc", "a\nB\nc")).toBe("a\nmia\nB\nc");
  });
});
