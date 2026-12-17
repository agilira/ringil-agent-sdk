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
