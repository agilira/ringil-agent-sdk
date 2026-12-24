import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { capabilities } from "../src/capabilities";

// 24/12, Antonio: never a list kept by hand. A Canvas or an app of
// Creative added changes it here, and
// `npx vitest run -u tests/capabilities.test.ts` writes it.
describe("what Ringil knows it can do", () => {
  it("is what the app offers", async () => {
    await expect(
      JSON.stringify(capabilities(), null, 2) + "\n",
    ).toMatchFileSnapshot(
      join(__dirname, "../../cmd/ringil/capabilities.json"),
    );
  });
});
