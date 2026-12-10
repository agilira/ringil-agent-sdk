import { describe, it, expect } from "vitest";
import { approvalsAfter, decisionBody } from "../src/state";
import type { Approval } from "../src/types";
const a: Approval = {
  id: "a1",
  call_id: "c1",
  tool: "bash",
  input: { command: "pwd" },
};
describe("approval lifecycle", () => {
  it("uses approval id, deduplicates replay and closes decisions", () => {
    const pending = approvalsAfter([a], {
      id: 2,
      kind: "approval",
      approval: a,
    });
    expect(pending).toEqual([a]);
    expect(
      approvalsAfter(pending, {
        id: 3,
        kind: "approval_decided",
        decision: { id: "a1", allowed: false },
      }),
    ).toEqual([]);
  });
  it("clears all outstanding requests at run_end", () =>
    expect(approvalsAfter([a], { id: 5, kind: "run_end" })).toEqual([]));
  it("does not close on an unrelated tool result", () =>
    expect(approvalsAfter([a], { id: 3, kind: "tool_end" })).toEqual([a]));
});
describe("approval request contract", () => {
  it("keeps one-call approval compatible with servers without rule support", () =>
    expect(decisionBody(a, true)).toEqual({ allow: true }));
  it("remembers only a permission rule advertised by the server", () => {
    expect(() => decisionBody(a, true, "always")).toThrow();
    expect(
      decisionBody({ ...a, rule: "write_file(notes/*)" }, true, "always"),
    ).toEqual({ allow: true, remember: "always" });
  });
  it("sends a refusal explanation only when supported", () => {
    expect(decisionBody(a, false, undefined, "Try reading first")).toEqual({
      allow: false,
    });
    expect(
      decisionBody(
        { ...a, explain: true },
        false,
        undefined,
        "Try reading first",
      ),
    ).toEqual({ allow: false, message: "Try reading first" });
    expect(() => decisionBody({ ...a, rule: "x" }, false, "session")).toThrow();
    expect(() =>
      decisionBody({ ...a, rule: "x", session: false }, true, "session"),
    ).toThrow();
  });
});
