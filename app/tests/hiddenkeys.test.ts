import { describe, expect, it } from "vitest";
import { dotted } from "../src/hiddenkeys";

describe("a hidden key", () => {
  it("is dots, and the rest stays", () => {
    expect(
      dotted(
        "put [hidden-key:github:h5b7cm] and [hidden-key:api-key:abc234] in x",
      ),
    ).toBe("put •••••• and •••••• in x");
    expect(dotted("[hidden-key:x] [a] hidden-key")).toBe(
      "[hidden-key:x] [a] hidden-key",
    );
  });
});
