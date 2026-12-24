import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { appMap } from "../src/appmap";

// 24/12, Antonio: never a list kept by hand. The map Ringil reads is made
// from the app's own; a page added, renamed or gone changes it here, and
// `npx vitest run -u tests/appmap.test.ts` writes it.
describe("the map of the app Ringil has", () => {
  it("is the app's own", async () => {
    await expect(JSON.stringify(appMap(), null, 2) + "\n").toMatchFileSnapshot(
      join(__dirname, "../../cmd/ringil/appmap.json"),
    );
  });
});
