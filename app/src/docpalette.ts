// docpalette.ts: the colours a document's text is given from its bar
//
// Ten, as Docs' row of colours (17/12, Antonio: colours are kept, word by
// word): each a deep shade for the text, readable on the white page
// (WCAG AA, 4.5:1), and a soft one of the same for the highlight, under
// which the page's ink and the text's colour read as well. None is near
// black or white, which the file takes for no colour (docmd.textStyle).

import type { Key } from "./i18n";

export type Swatch = { name: Key; text: string; highlight: string };

export const palette: Swatch[] = [
  { name: "docColourGrey", text: "#4b5563", highlight: "#e5e7eb" },
  { name: "docColourRed", text: "#b91c1c", highlight: "#fee2e2" },
  { name: "docColourOrange", text: "#c2410c", highlight: "#ffedd5" },
  { name: "docColourYellow", text: "#975a07", highlight: "#fef08a" },
  { name: "docColourGreen", text: "#15803d", highlight: "#dcfce7" },
  { name: "docColourTeal", text: "#0f766e", highlight: "#ccfbf1" },
  { name: "docColourBlue", text: "#1d4ed8", highlight: "#dbeafe" },
  { name: "docColourIndigo", text: "#4338ca", highlight: "#e0e7ff" },
  { name: "docColourPurple", text: "#7e22ce", highlight: "#f3e8ff" },
  { name: "docColourPink", text: "#be185d", highlight: "#fce7f3" },
];

// Hsv is a colour as one chooses it: its hue (0–360), its saturation and
// its brightness (0–1)
export type Hsv = [number, number, number];

export function hsvOf(hex: string): Hsv {
  const [r, g, b] = [1, 3, 5].map(
    (i) => parseInt(hex.slice(i, i + 2), 16) / 255,
  );
  const max = Math.max(r, g, b);
  const d = max - Math.min(r, g, b);
  let h = 0;
  if (d) {
    if (max === r) h = ((g - b) / d) % 6;
    else if (max === g) h = (b - r) / d + 2;
    else h = (r - g) / d + 4;
    h *= 60;
    if (h < 0) h += 360;
  }
  return [h, max ? d / max : 0, max];
}

export function hexOf([h, s, v]: Hsv): string {
  const f = (n: number) => {
    const k = (n + h / 60) % 6;
    return v - v * s * Math.max(0, Math.min(k, 4 - k, 1));
  };
  return (
    "#" +
    [f(5), f(3), f(1)]
      .map((x) =>
        Math.round(x * 255)
          .toString(16)
          .padStart(2, "0"),
      )
      .join("")
  );
}

// hexIn is a colour's code as written (with its # or not, three digits or
// six), as #rrggbb; null when it is none
export function hexIn(v: string): string | null {
  const m = /^#?([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(v.trim());
  if (!m) return null;
  const h = m[1].length === 3 ? [...m[1]].map((c) => c + c).join("") : m[1];
  return "#" + h.toLowerCase();
}
