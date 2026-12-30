import { expect, test } from "vitest";
import { inline } from "../src/Attach";

// 21/12: an image up to 20 MB goes to the model as itself (the server
// shows it at the model's bounds); past it, as a file.
test("inline", () => {
  const f = (type: string, size: number) =>
    ({ type, size, name: "x" }) as unknown as File;
  expect(inline(f("image/png", 12 << 20))).toBe(true);
  expect(inline(f("image/png", 21 << 20))).toBe(false);
  expect(inline(f("application/pdf", 10))).toBe(false); // read by our own tool
  expect(inline(f("text/plain", 10))).toBe(false);
});
