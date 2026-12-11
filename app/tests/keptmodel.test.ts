import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  keepModel,
  keepThinking,
  keptFrom,
  keptModel,
  keptModelKey,
  keptOnceSaved,
  keptThinking,
  preferredModel,
} from "../src/keptmodel";

// 11/12 audit: the model last chosen starts the next new chat, but never
// over an agent's own, a default changed in Settings, or a conversation
// going on; and it is kept only once the choice has held.
describe("the model kept for a new chat", () => {
  let store: Map<string, string>;
  beforeEach(() => {
    store = new Map();
    vi.stubGlobal("localStorage", {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
    });
  });
  afterEach(() => vi.unstubAllGlobals());

  it("starts a new chat of the same agent from it", () => {
    keepModel("openai:gpt-5", "default", "anthropic:claude");
    expect(keptModel("default", "anthropic:claude")).toBe("openai:gpt-5");
  });
  it("leaves an agent its own model", () => {
    keepModel("openai:gpt-5", "default", "anthropic:claude");
    expect(keptModel("writer", "google:gemini")).toBe("");
  });
  it("lets a default changed in Settings apply again", () => {
    keepModel("openai:gpt-5", "default", "anthropic:claude");
    expect(keptModel("default", "google:gemini")).toBe("");
  });
  it("reads none from an older app's plain model, or junk", () => {
    expect(keptFrom("openai:gpt-5", "default", "")).toBe("");
    expect(keptFrom("null", "default", "")).toBe("");
    expect(keptFrom(null, "default", "")).toBe("");
  });
  it("never gives a conversation going on the kept one", () => {
    keepModel("openai:gpt-5", "default", "");
    const kept = () => keptModel("default", "");
    // its line not come yet (modelOf undefined): no model, its own holds
    expect(preferredModel("c-1", "", kept)).toBe("");
    expect(preferredModel("c-1", "x:y", kept)).toBe("x:y");
    expect(preferredModel("", "", kept)).toBe("openai:gpt-5");
    expect(preferredModel("", "x:y", kept)).toBe("x:y");
  });
  it("keeps a choice only once its PATCH succeeds", async () => {
    const keep = () => keepModel("openai:gpt-5", "default", "");
    await expect(
      keptOnceSaved(Promise.reject(new Error("refused")), keep),
    ).rejects.toThrow("refused");
    expect(store.has(keptModelKey)).toBe(false);
    await keptOnceSaved(Promise.resolve(), keep);
    expect(keptModel("default", "")).toBe("openai:gpt-5");
  });
  it("keeps a new chat's choice at once", async () => {
    await keptOnceSaved(undefined, () => keepModel("a:b", "default", ""));
    expect(keptModel("default", "")).toBe("a:b");
  });
});

// live test 11/12: the thinking level chosen went back to Auto in a new
// chat; it is kept as the model is, per agent and its own level.
describe("the thinking level kept for a new chat", () => {
  let store: Map<string, string>;
  beforeEach(() => {
    store = new Map();
    vi.stubGlobal("localStorage", {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
    });
  });
  afterEach(() => vi.unstubAllGlobals());

  it("starts a new chat of the same agent from it", () => {
    keepThinking("high", "default", "");
    expect(keptThinking("default", "")).toBe("high");
    expect(preferredModel("", "", () => keptThinking("default", ""))).toBe(
      "high",
    );
  });
  it("leaves another agent, or an agent's level changed since, its own", () => {
    keepThinking("high", "default", "");
    expect(keptThinking("writer", "")).toBe("");
    expect(keptThinking("default", "low")).toBe("");
  });
  it("keeps the agent's own level chosen again, and reads no junk", () => {
    keepThinking("high", "default", "");
    keepThinking("", "default", "");
    expect(keptThinking("default", "")).toBe("");
    store.set("ringil.thinking", "{");
    expect(keptThinking("default", "")).toBe("");
  });
  it("is the model's: kept beside it, never over it", () => {
    keepModel("openai:gpt-5", "default", "");
    keepThinking("low", "default", "");
    expect(keptModel("default", "")).toBe("openai:gpt-5");
    expect(keptThinking("default", "")).toBe("low");
  });
});
