// model-logos.mjs: src/modelLogos.ts from lobe-icons' SVGs
//
// Usage: node scripts/model-logos.mjs <the package's icons folder>
// (npm pack @lobehub/icons-static-svg, unpacked: package/icons).
// Each model family's colour logo when it draws with what Logo holds
// (paths, linear gradients), else its plain one (the text's colour).
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const dir = process.argv[2];
if (!dir) throw new Error("give the icons folder");

// families: a model family and its logo's name in lobe-icons.
const families = [
  "nanobanana",
  "gemini",
  "deepmind",
  "claude",
  "dalle",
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
];

const attr = (tag, name) => tag.match(new RegExp(`\\s${name}="([^"]*)"`))?.[1];

function parse(svg) {
  if (
    /<(radialGradient|mask|clipPath|circle|rect|ellipse|polygon|g|use|image|text)\b/.test(
      svg,
    )
  )
    return null;
  if (/\sstyle="[^"]*(blend|filter)/.test(svg.replace(/^<svg\b[^>]*>/, "")))
    return null; // a blend Logo does not draw
  if (!/viewBox="0 0 24 24"/.test(svg)) return null;
  const ids = [];
  const gradients = [];
  for (const m of svg.matchAll(
    /<linearGradient\b([^>]*)>([\s\S]*?)<\/linearGradient>/g,
  )) {
    const tag = m[1];
    if (/gradientTransform/.test(tag)) return null;
    ids.push(attr(tag, "id"));
    const g = { stops: [] };
    if (attr(tag, "gradientUnits") === "userSpaceOnUse") g.user = true;
    for (const k of ["x1", "y1", "x2", "y2"])
      if (attr(tag, k) !== undefined) g[k] = attr(tag, k);
    for (const s of m[2].matchAll(/<stop\b([^>]*)\/?>/g)) {
      const stop = {};
      if (attr(s[1], "offset") !== undefined)
        stop.offset = attr(s[1], "offset");
      if (attr(s[1], "stop-color") !== undefined)
        stop.color = attr(s[1], "stop-color");
      if (attr(s[1], "stop-opacity") !== undefined)
        stop.opacity = Number(attr(s[1], "stop-opacity"));
      g.stops.push(stop);
    }
    gradients.push(g);
  }
  const paths = [];
  for (const m of svg.matchAll(/<path\b([^>]*)\/?>/g)) {
    const tag = m[1];
    if (/transform=/.test(tag)) return null;
    const p = { d: attr(tag, "d") };
    const fill = attr(tag, "fill");
    const url = fill?.match(/^url\(#(.+)\)$/);
    if (url) {
      const i = ids.indexOf(url[1]);
      if (i < 0) return null;
      p.gradient = i;
    } else if (fill !== undefined && fill !== "currentColor") p.fill = fill;
    if (attr(tag, "fill-opacity") ?? attr(tag, "opacity"))
      p.opacity = Number(attr(tag, "fill-opacity") ?? attr(tag, "opacity"));
    if (attr(tag, "fill-rule") === "evenodd") p.even = true;
    paths.push(p);
  }
  if (!paths.length) return null;
  // the root's fill-rule is every path's (Kling's hole, audit 07/12)
  const root = svg.match(/^<svg\b([^>]*)>/)?.[1] ?? "";
  const logo = { even: attr(root, "fill-rule") === "evenodd", paths };
  if (gradients.length) logo.gradients = gradients;
  return logo;
}

const out = {};
const used = {};
for (const f of families) {
  for (const file of [`${f}-color.svg`, `${f}.svg`]) {
    let svg;
    try {
      svg = readFileSync(join(dir, file), "utf8");
    } catch {
      continue;
    }
    const logo = parse(svg);
    if (logo) {
      out[f] = logo;
      used[f] = file;
      break;
    }
  }
  if (!out[f]) throw new Error("no logo drawn for " + f);
}

const head = `// Model families' logos, from lobe-icons (github.com/lobehub/lobe-icons,
// @lobehub/icons-static-svg 1.107.0), made by scripts/model-logos.mjs:
// each family's colour logo, or its plain one (the text's colour) where
// the colour one draws with more than Logo holds. Veo and Imagen have
// none there: DeepMind's (they are its models) until they do.
//
// MIT License. Copyright (c) 2023 LobeHub. (The notice in full: logos.ts,
// and public/THIRD-PARTY-NOTICES.txt, which ships with the app.)
import type { Logo } from "./logos";

// files: ${Object.entries(used)
  .map(([k, v]) => k + "=" + v)
  .join(", ")}
export const modelLogos: Record<string, Logo> = ${JSON.stringify(out, null, 2)};
`;
writeFileSync(new URL("../src/modelLogos.ts", import.meta.url), head);
console.log(
  Object.entries(used)
    .map(([k, v]) => k + " " + v)
    .join("\n"),
);
