import { expect, test } from "vitest";
import { sizedPlace } from "../src/Artifacts";

// An image of known shape has its place before it loads: never wider
// than itself; alone, as wide as it is 60vh tall at most.
test("sizedPlace", () => {
  expect(sizedPlace({}, true)).toEqual({});
  expect(sizedPlace({ width: 800, height: 400 }, false)).toEqual({
    maxWidth: "min(100%, 800px)",
  });
  expect(sizedPlace({ width: 800, height: 400 }, true)).toEqual({
    width: "min(100%, 800px, calc(60vh * 2))",
    maxWidth: "100%",
  });
});
