import { describe, expect, it } from "vitest";
import {
  turns,
  summary,
  stepWords,
  compactedStep,
  segments,
  waitLabel,
  memories,
  remembered,
} from "../src/Turns";
import type { Message } from "../src/types";
import it_ from "../src/locales/it.json";

const t = (k: string) => (it_ as Record<string, string>)[k] ?? k;
const call = (id: string, name: string, input: unknown) => ({
  id,
  name,
  input,
});

describe("turns", () => {
  it("tells one project made, not the start of its workflow too", () => {
    const steps = turns([
      { role: "user", text: "creiamo un progetto" },
      {
        role: "assistant",
        calls: [
          call("a", "create_project", {}),
          call("b", "start_project", { name: "B&B" }),
        ],
      },
    ] as Message[])[0].steps;
    expect(steps.map((s) => s.kind === "call" && s.call.id)).toEqual(["b"]);
  });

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
  it("tells no step of a tool that does not exist", () => {
    const [one] = turns([
      { role: "user", text: "fai" },
      {
        role: "assistant",
        calls: [call("a", "made_up", {}), call("b", "read_file", {})],
      },
      {
        role: "tool",
        result: {
          call_id: "a",
          content: "No tool named made_up. [TOOL_UNKNOWN]",
          is_error: true,
        },
      },
      { role: "tool", result: { call_id: "b", content: "ok" } },
      { role: "assistant", text: "Fatto." },
    ]);
    expect(one.steps.map((s) => s.kind === "call" && s.call.name)).toEqual([
      "read_file",
    ]);
    expect(one.calls).toHaveLength(1);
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
  // 21/12: the agent looking at a picture says so, never the tool's name
  it("says a picture or a video looked at, by its path", () => {
    expect(
      stepWords(call("1", "view_media", { path: "foto.jpg" }), t as never),
    ).toEqual({ verb: "Guardato", object: "foto.jpg" });
  });
  it("keeps the summary's row in the session, before its answer (10/12)", () => {
    const [turn] = turns([
      { role: "user", text: "q" },
      { role: "assistant", text: "a", summarized: true },
    ] as Message[]);
    expect(turn.steps.map((s) => s.kind === "call" && s.call.name)).toEqual([
      compactedStep,
    ]);
    expect(turn.answer).toBe("a");
  });
  it("says a conversation summarized to fit, as a row of its own (10/12)", () => {
    expect(stepWords(call("3", compactedStep, {}), t as never)).toEqual({
      verb: "Ha riassunto la conversazione",
      object: "",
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

// 02/12: a silent model shows for how long; 24/12: never whom it waits for.
describe("waitLabel", () => {
  const t = (k: string) => k;
  it("is nothing for the first seconds", () => {
    expect(waitLabel(2, t as never)).toBeUndefined();
  });
  it("says it is working and counts", () => {
    expect(waitLabel(23, t as never)).toEqual({ who: "working", secs: 23 });
  });
});

describe("memory", () => {
  const saved = {
    kind: "call" as const,
    call: call("1", "remember", {
      content: "Il cliente preferisce il mattino",
    }),
    result: { content: "Remembered as m1." },
  };
  const found = {
    kind: "call" as const,
    call: call("2", "recall", { query: "cliente" }),
    result: {
      content:
        "[m1] Il cliente preferisce il mattino (2026-12-05)\n[m2] Fattura (a fine mese) (2026-11-30)\n",
    },
  };
  const deleted = {
    kind: "call" as const,
    call: call("3", "forget", { id: "m2" }),
    result: { content: "Forgotten." },
  };
  it("says what was done to the memory, as a person does", () => {
    expect(summary([saved], t as never)).toBe("Salvato in memoria");
    expect(summary([saved, found, deleted], t as never)).toBe(
      "Salvato in memoria, cercato in memoria, eliminato dalla memoria",
    );
    expect(summary([saved, saved, found, found], t as never)).toBe(
      "Salvato 2 ricordi, cercato in memoria 2 volte",
    );
  });
  it("reads the facts a recall found", () => {
    expect(memories(found.result.content)).toEqual([
      { id: "m1", content: "Il cliente preferisce il mattino" },
      { id: "m2", content: "Fattura (a fine mese)" },
    ]);
    expect(memories("Nothing remembered matches.")).toEqual([]);
  });
  it("names the fact a forget deleted, not its id", () => {
    const known = remembered([saved, found, deleted]);
    expect(stepWords(deleted.call, t as never, known)).toEqual({
      verb: "Eliminato dalla memoria",
      object: "Fattura (a fine mese)",
    });
    expect(stepWords(deleted.call, t as never)).toEqual({
      verb: "Eliminato dalla memoria",
      object: "",
    });
    expect(stepWords(call("4", "recall", {}), t as never)).toEqual({
      verb: "Cercato in memoria",
      object: "",
    });
    expect(stepWords(saved.call, t as never).object).toBe(
      "Il cliente preferisce il mattino",
    );
  });
  it("shows the memories recalled with a turn, which they are", () => {
    const [one, two] = turns([
      {
        role: "user",
        index: 0,
        text: "venerdì?",
        recalled: [
          { id: "p1", text: "Vive a Torino", always: true },
          { id: "a1", text: "Scadenza fattura (2026-12-20)", project: "x" },
        ],
      },
      { role: "assistant", text: "Meglio di no." },
      {
        role: "user",
        index: 2,
        text: "ok",
        // about the person: with every chat, not told
        recalled: [{ id: "p1", text: "Vive a Torino", always: true }],
      },
    ]);
    const step = one.steps[0];
    expect(step.kind === "call" && step.call.id).toBe("recalled-0");
    expect(summary(one.steps, t as never)).toBe(
      "Si è ricordato: Scadenza fattura (2026-12-20)",
    );
    expect(step.kind === "call" && step.memories).toEqual([
      {
        id: "a1",
        content: "Scadenza fattura (2026-12-20)",
        ofProject: true,
      },
    ]);
    expect(one.calls).toEqual([]);
    expect(two.steps).toEqual([]);
  });
  it("says a fact corrected, and the memory's files by their name", () => {
    const updated = call("5", "remember", {
      id: "m1",
      content: "Bellini: anche venerdì",
    });
    expect(stepWords(updated, t as never)).toEqual({
      verb: "Aggiornato in memoria",
      object: "Bellini: anche venerdì",
    });
    const wrote = call("6", "notes", {
      command: "create",
      path: "/memory/ferretti-srl.md",
      file_text: "x",
    });
    const read = call("7", "notes", {
      command: "view",
      path: "/memory/ferretti-srl.md",
    });
    expect(stepWords(wrote, t as never)).toEqual({
      verb: "Scritto il file della memoria",
      object: "ferretti-srl.md",
    });
    expect(stepWords(read, t as never).verb).toBe(
      "Letto il file della memoria",
    );
    const steps = [updated, wrote, read].map((c) => ({
      kind: "call" as const,
      call: c,
    }));
    expect(summary(steps, t as never)).toBe(
      "Aggiornato in memoria, scritto un file della memoria, letto un file della memoria",
    );
    expect(
      stepWords(
        call("9", "notes", { command: "view", path: "memory/a.md" }),
        t as never,
      ),
    ).toEqual({ verb: "Letto il file della memoria", object: "a.md" });
    expect(
      stepWords(
        call("10", "notes", { command: "view", path: "/memory" }),
        t as never,
      ).verb,
    ).toBe("Letto il file della memoria");
    // the other notebooks stay as they were
    expect(
      stepWords(
        call("8", "notes", { command: "view", path: "/project/a.md" }),
        t as never,
      ),
    ).toEqual({ verb: "Usato", object: "notes" });
  });
});

describe("a /compact in the chat", () => {
  it("is a line of its own, its summary, no bubble nor answer", () => {
    const got = turns([
      { role: "user", text: "ciao", index: 0 },
      { role: "assistant", text: "ciao!", index: 1 },
      {
        role: "user",
        notice: true,
        compaction: "asked",
        text: "/compact",
        index: 2,
      },
      { role: "assistant", compaction: "summary", text: "RIASSUNTO", index: 3 },
      { role: "user", text: "dopo", index: 4 },
    ]);
    expect(got).toHaveLength(3);
    expect(got[1].user).toBeUndefined();
    expect(got[1].answer).toBeUndefined();
    expect(got[1].compaction).toBe("RIASSUNTO");
    expect(got[1].focus).toBeUndefined();
    expect(got[2].user?.text).toBe("dopo");
  });
  it("is written while the summary is not there yet", () => {
    const got = turns([
      {
        role: "user",
        notice: true,
        compaction: "asked",
        text: "/compact la parola",
      },
    ]);
    expect(got[0].compaction).toBe("");
    expect(got[0].focus).toBe("la parola");
  });
  it("keeps a summary when a page starts on it", () => {
    const got = turns([
      { role: "assistant", compaction: "summary", text: "RIASSUNTO", index: 3 },
      { role: "user", text: "dopo", index: 4 },
    ]);
    expect(got).toHaveLength(2);
    expect(got[0].compaction).toBe("RIASSUNTO");
    expect(got[1].user?.text).toBe("dopo");
  });
});
