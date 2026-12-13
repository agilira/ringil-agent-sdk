import { afterEach, expect, test, vi } from "vitest";
import { seen, seenSaid } from "../src/opened";

afterEach(() => vi.unstubAllGlobals());

// audit 13/12: a list read again right after a close waits for the
// "looked at" asked, else it reads the old order.
test("seenSaid waits for the looked at asked", async () => {
  let answer: (r: Response) => void = () => {};
  vi.stubGlobal(
    "fetch",
    vi.fn(() => new Promise<Response>((r) => (answer = r))),
  );
  seen("/v1/artifacts/a1");
  let said = false;
  const done = seenSaid().then(() => (said = true));
  await Promise.resolve();
  expect(said).toBe(false);
  answer(new Response(null, { status: 204 }));
  await done;
  expect(said).toBe(true);
  await seenSaid(); // none pending: at once
});
