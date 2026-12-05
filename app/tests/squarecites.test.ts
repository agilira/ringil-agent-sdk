import { describe, expect, it } from "vitest";
import { squareCites } from "../src/ui";

describe("a source in lenticular brackets", () => {
  it("is a Markdown link, its chip without the brackets", () => {
    expect(
      squareCites("Gemini 4 【The Rundown AI】(https://therundown.ai/x)."),
    ).toBe("Gemini 4 [The Rundown AI](https://therundown.ai/x).");
    expect(squareCites("【注意】 as 【Unite.AI】 says")).toBe(
      "【注意】 as 【Unite.AI】 says",
    );
    expect(squareCites("【a [b】(x)")).toBe("【a [b】(x)");
  });
  it("leaves code as written", () => {
    const code =
      "`【a】(x)` ``a`【b】(x)`` and\n```\n【b】(x)\n```\n~~~\n【c】(x)\n~~~";
    expect(squareCites(code)).toBe(code);
  });
});
