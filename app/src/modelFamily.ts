// modelFamily.ts: a model's family, for its own logo (modelLogos.ts)

// families: a model's family by its name, the first that matches: Gemini's
// image models are Nano Banana; Veo and Imagen are DeepMind's (no logo of
// their own in lobe-icons yet).
const families: [RegExp, string][] = [
  [/nano-?banana|gemini-[\w.-]*-image/, "nanobanana"],
  [/(^|[/:])veo|imagen/, "deepmind"],
  [/gemini/, "gemini"],
  [/claude/, "claude"],
  [/dall-?e/, "dalle"],
  [/sora/, "sora"],
  [/grok/, "grok"],
  [/qwen|(^|[/:])wan[\d./-]/, "qwen"],
  [/doubao|seedream|seedance/, "doubao"],
  [/kling/, "kling"],
  [/hailuo/, "hailuo"],
  [/minimax|abab/, "minimax"],
  [/suno/, "suno"],
  [/(^|[/:_-])udio/, "udio"],
  [/flux/, "flux"],
  [/midjourney/, "midjourney"],
  [/ideogram/, "ideogram"],
  [/recraft/, "recraft"],
  [/runway|(^|[/:])gen-?\d/, "runway"],
  [/pika/, "pika"],
  [/luma|dream-?machine|(^|[/:])ray-/, "luma"],
  [/vidu/, "vidu"],
  [/pixverse/, "pixverse"],
  [/hunyuan/, "hunyuan"],
  [/stable-?diffusion|sdxl|stability/, "stability"],
];

// modelFamily is the family of model (its id, or provider:model: read
// whole, as an id may hold a colon itself, Ollama's qwen3:8b), "" for one
// whose provider's logo stands for it.
export function modelFamily(model?: string): string {
  const id = (model ?? "").toLowerCase();
  return families.find(([re]) => re.test(id))?.[1] ?? "";
}
