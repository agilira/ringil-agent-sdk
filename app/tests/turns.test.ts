import { describe, expect, it } from "vitest";
import { turns, summary, stepWords, segments, waitLabel } from "../src/Turns";
import type { Message } from "../src/types";
import it_ from "../src/locales/it.json";

const t = (k: string) => (it_ as Record<string, string>)[k] ?? k;
const call = (id: string, name: string, input: unknown) => ({
  id,
  name,
  input,
});

describe("turns", () => {
  it("says who answered, and every reserve on the way", () => {
    const m: Message[] = [
      { role: "user", text: "ciao" },
      {
        role: "assistant",
        calls: [call("a", "read_file", { path: "x" })],
        model: "gpt-x",
        provider: "openai",
      },
      { role: "tool", result: { call_id: "a", content: "ok" } },
      {
        role: "assistant",
        text: "Ciao.",
        model: "claude-x",
        provider: "anthropic",
        switched: [
          { from: "openai:gpt-x", to: "anthropic:claude-x", reason: "429" },
        ],
      },
      { role: "user", text: "senza" },
      { role: "assistant", text: "Ok." },
    ];
    const [one, two] = turns(m);
    expect(one.by).toEqual({
      model: "claude-x",
      provider: "anthropic",
      switched: [
        { from: "openai:gpt-x", to: "anthropic:claude-x", reason: "429" },
      ],
    });
    expect(two.by).toBeUndefined();
  });
  it("adds up what each answer of a turn cost, as it kept it", () => {
    const [one, two] = turns([
      { role: "user", text: "leggi" },
      { role: "assistant", calls: [call("a", "read_file", {})], cost: 0.01 },
      { role: "tool", result: { call_id: "a", content: "ok" } },
      { role: "assistant", text: "Fatto.", cost: 0.0037 },
      { role: "user", text: "gratis" },
      { role: "assistant", text: "Ok." },
    ]);
    expect(one.cost).toBeCloseTo(0.0137);
    expect(two.cost).toBeUndefined();
  });
  it("groups a question, the steps on the way and the answer", () => {
    const m: Message[] = [
      { role: "user", text: "fammi un file" },
      {
        role: "assistant",
        text: "Lo scrivo.",
        calls: [call("a", "write_file", { path: "x.md" })],
      },
      { role: "tool", result: { call_id: "a", content: "ok" } },
      { role: "assistant", text: "Fatto." },
      { role: "user", text: "grazie" },
      { role: "assistant", text: "Prego." },
    ];
    const [one, two] = turns(m);
    expect(one.user?.text).toBe("fammi un file");
    expect(one.steps).toEqual([
      { kind: "note", text: "Lo scrivo." },
      {
        kind: "call",
        call: m[1].calls![0],
        result: { call_id: "a", content: "ok" },
      },
    ]);
    expect(one.answer).toBe("Fatto.");
    expect(two.steps).toEqual([]);
    expect(two.answer).toBe("Prego.");
  });
  it("leaves no answer when the last thing done is a call", () => {
    const [one] = turns([
      { role: "user", text: "q" },
      { role: "assistant", calls: [call("a", "bash", { command: "ls" })] },
    ]);
    expect(one.answer).toBeUndefined();
    expect(one.steps).toHaveLength(1);
  });
  it("starts a turn without a question for a page cut mid-turn", () => {
    const [one] = turns([{ role: "assistant", text: "fine" }]);
    expect(one.user).toBeUndefined();
    expect(one.answer).toBe("fine");
  });
});

describe("summary", () => {
  it("says each verb with how many of what, in order", () => {
    const steps = [
      { kind: "call" as const, call: call("1", "write_file", { path: "a" }) },
      { kind: "call" as const, call: call("2", "add_artifact", { path: "a" }) },
      { kind: "call" as const, call: call("3", "add_artifact", { path: "b" }) },
      { kind: "call" as const, call: call("4", "grep", { pattern: "TODO" }) },
      { kind: "call" as const, call: call("5", "list_directory", {}) },
      { kind: "call" as const, call: call("6", "mystery", {}) },
    ];
    expect(summary(steps, t as never)).toBe(
      "Creato un file, condiviso 2 file, eseguito una ricerca, elencato una cartella, usato uno strumento",
    );
  });
  it("leaves out what failed, unless nothing else was done", () => {
    const failed = {
      kind: "call" as const,
      call: call("1", "write_file", { path: "a" }),
      result: { content: "no", is_error: true },
    };
    const ok = {
      kind: "call" as const,
      call: call("2", "read_file", { path: "a" }),
    };
    expect(summary([failed, ok], t as never)).toBe("Letto un file");
    expect(summary([failed], t as never)).toBe("Creato un file");
  });
  it("is thinking when there was no call", () => {
    expect(summary([{ kind: "note", text: "x" }], t as never)).toBe(
      "Ragionamento",
    );
  });
});

describe("stepWords", () => {
  it("shows a command's first line, shortened", () => {
    const w = stepWords(
      call("1", "bash", { command: "a".repeat(100) + "\nls" }),
      t as never,
    );
    expect(w.verb).toBe("Eseguito");
    expect(w.object).toHaveLength(80);
  });
  it("falls back to . for list_directory without path, else the tool's name", () => {
    expect(stepWords(call("1", "list_directory", {}), t as never)).toEqual({
      verb: "Elencato",
      object: ".",
    });
    expect(stepWords(call("2", "custom", { x: 1 }), t as never)).toEqual({
      verb: "Usato",
      object: "custom",
    });
  });
});

// 02/12: what the agent says between its calls stays in its place, shown;
// only calls one after the other share a closed line.
describe("segments", () => {
  it("keep the notes between the calls", () => {
    const call = (id: string) => ({
      kind: "call" as const,
      call: { id, name: "bash", input: {} },
    });
    const got = segments([
      { kind: "note", text: "I write the file:" },
      call("a"),
      call("b"),
      { kind: "note", text: "Now I run it:" },
      call("c"),
    ]);
    expect(
      got.map((s) => (s.kind === "note" ? s.text : s.steps.length)),
    ).toEqual(["I write the file:", 2, "Now I run it:", 1]);
  });
});

// 02/12: a silent model shows whom it waits for and for how long.
describe("waitLabel", () => {
  const t = (k: string) =>
    ({ waitingFor: "Waiting for {p}", waitingModel: "Waiting for the model" })[
      k
    ] ?? k;
  it("is nothing for the first seconds", () => {
    expect(waitLabel(2, "cloudflare", t as never)).toBeUndefined();
  });
  it("names the provider and counts", () => {
    expect(waitLabel(23, "cloudflare", t as never)).toEqual({
      who: "Waiting for cloudflare",
      secs: 23,
    });
    expect(waitLabel(5, "", t as never)?.who).toBe("Waiting for the model");
  });
});

