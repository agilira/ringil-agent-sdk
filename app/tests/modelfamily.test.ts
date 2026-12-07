import { describe, expect, it } from "vitest";
import { modelFamily } from "../src/modelFamily";
import { modelLogos } from "../src/modelLogos";

describe("modelFamily", () => {
  it("names a model's own family, its provider's for none", () => {
    for (const [model, family] of [
      ["google:gemini-nano-banana-2.1", "nanobanana"],
      ["google:gemini-2.5-flash-image", "nanobanana"],
      ["google:gemini-3-pro-image-preview", "nanobanana"],
      ["google:veo-3.1", "deepmind"],
      ["google:imagen-4", "deepmind"],
      ["google:gemini-2.5-pro", "gemini"],
      ["anthropic:claude-haiku-5-5", "claude"],
      ["minimax:hailuo-02", "hailuo"],
      ["minimax:minimax-m2", "minimax"],
      ["bytedance:seedance-1-pro", "doubao"],
      ["fal:kling-v2.1", "kling"],
      ["qwen3:8b", "qwen"],
      ["anthropic.claude-3-5-sonnet-20240620-v1:0", "claude"],
      ["lmstudio-community/gemma-3-12b-it-GGUF", ""],
      ["fal-ai/veo3", "deepmind"],
      ["fal-ai/wan/v2.2", "qwen"],
      ["ray-flash-2", "luma"],
      ["udio-v1", "udio"],
      ["chatgpt:gpt-6-luna", ""],
      ["", ""],
    ])
      expect(modelFamily(model)).toBe(family);
  });
  it("has a logo for every family it names", () => {
    for (const m of [
      "nano-banana",
      "veo",
      "gemini",
      "claude",
      "dall-e",
      "sora",
      "grok",
      "qwen",
      "doubao",
      "kling",
      "hailuo",
      "minimax",
      "suno",
      "udio",
      "flux",
      "midjourney",
      "ideogram",
      "recraft",
      "runway",
      "pika",
      "luma",
      "vidu",
      "pixverse",
      "hunyuan",
      "stability",
    ])
      expect(modelLogos[modelFamily(m)]).toBeDefined();
  });
});
