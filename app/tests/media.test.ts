import { expect, test } from "vitest";
import { sizedPlace } from "../src/Artifacts";

// An image of known shape has its place before it loads: never wider
// than itself; alone, the column's width while it fits the window's
// height, whatever its shape (21/12, Antonio: the bound is on the height).
test("sizedPlace", () => {
  expect(sizedPlace({}, true)).toEqual({});
  expect(sizedPlace({ width: 800, height: 400 }, false)).toEqual({
    maxWidth: "min(100%, 800px)",
  });
  expect(sizedPlace({ width: 800, height: 400 }, true)).toEqual({
    width: "min(100%, 800px, calc((100vh - 200px) * 2))",
    maxWidth: "100%",
  });
  expect(sizedPlace({ width: 1000, height: 1000 }, true).width).toBe(
    "min(100%, 1000px, calc((100vh - 200px) * 1))",
  );
});
