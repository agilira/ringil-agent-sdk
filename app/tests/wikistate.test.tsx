import { describe, it, expect } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { WikiState } from "../src/Projects";
import { oneAtATime } from "../src/oneAtATime";

// 10/12: a second click on "Try again" sends no second request while the
// first is on its way (the server would refuse it, 409, said as an error).
describe("oneAtATime", () => {
  it("sends one request for two quick clicks, the control off meanwhile", async () => {
    const states: boolean[] = [];
    const run = oneAtATime((on) => states.push(on));
    let calls = 0;
    let answer = () => {};
    const request = () => {
      calls++;
      return new Promise<void>((done) => (answer = done));
    };
    const first = run(request);
    void run(request);
    expect(calls).toBe(1);
    expect(states).toEqual([true]);
    answer();
    await first;
    expect(states).toEqual([true, false]);
    void run(request);
    expect(calls).toBe(2); // once answered, a click sends again
  });
  it("is on again after a request that failed", async () => {
    const states: boolean[] = [];
    const run = oneAtATime((on) => states.push(on));
    await expect(run(() => Promise.reject(new Error("409")))).rejects.toThrow(
      "409",
    );
    expect(states).toEqual([true, false]);
    let calls = 0;
    await run(async () => void calls++);
    expect(calls).toBe(1);
  });
});

describe("WikiState", () => {
  const retry = () => Promise.resolve();
  it("says the wiki being written, with no button", () => {
    const html = renderToStaticMarkup(
      <WikiState state="writing" onRetry={retry} />,
    );
    expect(html).toContain('role="status"');
    expect(html).not.toContain("<button");
  });
  it("offers a retry, on, when it failed", () => {
    const html = renderToStaticMarkup(
      <WikiState state="failed" onRetry={retry} />,
    );
    expect(html).toContain("<button");
    expect(html).not.toContain("disabled");
  });
  it("says nothing once the wiki is there", () =>
    expect(renderToStaticMarkup(<WikiState onRetry={retry} />)).toBe(""));
});
