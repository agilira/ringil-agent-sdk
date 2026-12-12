// cover.ts: what the app draws for a sound or a video of its own (12/12,
// Antonio's design): a wavy disc and a player's wave, in one of the
// icons' colours. The colour and the shapes come from the media's id: the
// same media looks the same each time, two side by side differ. Nothing
// read from the file to draw them: light SVG.

// tones are the icons' colours a cover takes (category.tsx's kind-*):
// those with a colour, not code's grey.
export const tones = [
  "document",
  "web",
  "data",
  "media",
  "video",
  "audio",
  "archive",
  "folder",
  "link",
] as const;

// seed is a number of an id, the same each time (FNV-1a).
export function seed(id: string) {
  let h = 0x811c9dc5;
  for (let i = 0; i < id.length; i++) {
    h ^= id.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0;
}

// random is a sequence from a seed, the same each time (mulberry32).
function random(s: number) {
  let a = s >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

// tone is the colour of a sound's cover.
export const tone = (id: string) => tones[seed(id) % tones.length];

// coverClass is a sound's cover's colour class: the one a person gave it
// (a project's colour, 12/12), else its own from its id.
export const coverClass = (id: string, color?: string) =>
  color ? `mc-${color}` : `kind-${tone(id)}`;

// paces are how fast each of the disc's waves runs, in radians a second.
const paces = [1.3, -1.8, 2.4];

// lift is how much deeper the waves grow while the disc breathes.
export const lift = 1.5;

// hole is the radius of the disc's hole, the play's place, in a box of 100.
export const hole = 30;

// disc is the cover's wavy disc in a box of 100: a circle whose edge three
// waves move, of sizes and phases the seed's, its centre a little off as
// a hand drawn one; never inside the hole nor out of the box.
// At t seconds its waves have run round the edge, each its own way and
// pace: the disc breathing under the pointer and while it plays (12/12).
export function disc(s: number, t = 0, deep = 1) {
  const r = random(s);
  const waves = [
    [2, 0.03 + 0.02 * r(), r() * Math.PI * 2],
    [3, 0.02 + 0.02 * r(), r() * Math.PI * 2],
    [5, 0.01 + 0.01 * r(), r() * Math.PI * 2],
  ];
  const cx = 50 + (r() - 0.5) * 3;
  const cy = 50 + (r() - 0.5) * 3;
  const n = 36;
  const points = Array.from({ length: n }, (_, k) => {
    const a = (k / n) * Math.PI * 2;
    const f = waves.reduce(
      (x, [m, size, at], i) =>
        x + deep * size * Math.sin(m * a + at + t * paces[i]),
      1,
    );
    return [cx + 39 * f * Math.cos(a), cy + 39 * f * Math.sin(a)];
  });
  // through every point, smooth (Catmull-Rom as cubic Béziers)
  const p = (k: number) => points[(k + n) % n];
  const num = (x: number) => x.toFixed(1);
  let d = `M${num(p(0)[0])} ${num(p(0)[1])}`;
  for (let k = 0; k < n; k++) {
    const [a, b, c, e] = [p(k - 1), p(k), p(k + 1), p(k + 2)];
    d +=
      `C${num(b[0] + (c[0] - a[0]) / 6)} ${num(b[1] + (c[1] - a[1]) / 6)}` +
      ` ${num(c[0] - (e[0] - b[0]) / 6)} ${num(c[1] - (e[1] - b[1]) / 6)}` +
      ` ${num(c[0])} ${num(c[1])}`;
  }
  return d + "Z";
}

// bars are a player's wave, n bars, each a height from 0.2 to 1: a slow
// swell and some grain, the seed's (a picture, not the sound's).
export function bars(s: number, n: number) {
  const r = random(s ^ 0x9e3779b9);
  const at = r() * Math.PI * 2;
  return Array.from({ length: n }, (_, k) => {
    const v = 0.55 + 0.3 * Math.sin(k * 0.45 + at) + (r() - 0.5) * 0.5;
    return Math.round(Math.min(1, Math.max(0.2, v)) * 100) / 100;
  });
}

// length is a duration as a player says it: 1:05, 1:02:03.
export function length(seconds?: number) {
  if (!seconds || !isFinite(seconds)) return "";
  const s = Math.round(seconds);
  const two = (n: number) => String(n).padStart(2, "0");
  const h = Math.floor(s / 3600);
  const m = Math.floor(s / 60) % 60;
  return h ? `${h}:${two(m)}:${two(s % 60)}` : `${m}:${two(s % 60)}`;
}
