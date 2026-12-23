import { describe, expect, it } from "vitest";
import { ApiError, goneIsDone, message } from "../src/api";

describe("what an error says", () => {
  it("never shows its code", () => {
    const said = (m: string) => message(new ApiError(404, "PROJECT", m));
    expect(said("[PROJECT_NOT_FOUND]: no project x")).toBe("no project x");
    expect(said("[A_B]: [C_D]: twice")).toBe("twice");
    expect(said("[draft]: a file's name")).toBe("[draft]: a file's name");
    expect(said("[PROJECT_NOT_FOUND]: ")).toBe("[PROJECT_NOT_FOUND]: ");
    expect(message("plain")).toBe("plain");
  });
  it("takes what is gone as done, and nothing else", () => {
    expect(() => goneIsDone(new ApiError(404, "PROJECT", "x"))).not.toThrow();
    expect(() => goneIsDone(new ApiError(409, "PROJECT", "x"))).toThrow("x");
    expect(() => goneIsDone(new Error("net"))).toThrow("net");
  });
});
