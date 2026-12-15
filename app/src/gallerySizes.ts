// gallerySizes.ts: a gallery's picture at a size, or as a WebP, as the
// gallery's window adds it (15/12, Antonio: a 4K in a site weighs a ton).
// The server makes it (GET /v1/gallery/{id}/content?size=&webp); here
// what is offered, what is chosen first, and its name.
import { enc } from "./api";
import type { GalleryItem } from "./types";

export type Size = "small" | "medium" | "large" | "original";
// Shape is a picture's size, and whether it is turned into a WebP: the
// one format worth turning into, for a site (15/12, Antonio).
export type Shape = { size: Size; webp: boolean };

// sides are the sizes' long sides, in pixels, as the phones give theirs.
const sides: [Size, number][] = [
  ["small", 800],
  ["medium", 1600],
  ["large", 2560],
];

const exts: Record<string, string> = {
  "image/jpeg": ".jpg",
  "image/png": ".png",
  "image/webp": ".webp",
};

// maxPixels is the largest picture made smaller here (the server's
// bound on what it decodes, gallery/thumb.go maxThumbPixels).
const maxPixels = 64 << 20;

// sizable: a picture made smaller here (not a GIF, its frames; not an
// SVG; not a video or a sound; not one past the bound).
function sizable(it: GalleryItem) {
  return (
    it.kind === "image" &&
    !!exts[it.media_type] &&
    !!it.width &&
    !!it.height &&
    it.width * it.height <= maxPixels
  );
}

// sizesFor are the sizes a picture is offered at, each smaller than it
// (never made larger), with its own last, each with its shape.
export function sizesFor(
  it: GalleryItem,
): { size: Size; width: number; height: number }[] {
  if (!sizable(it)) return [];
  const w = it.width!;
  const h = it.height!;
  const long = Math.max(w, h);
  return [
    ...sides
      .filter(([, side]) => side < long)
      .map(([size, side]) => ({
        size,
        width: Math.max(1, Math.floor((w * side) / long)),
        height: Math.max(1, Math.floor((h * side) / long)),
      })),
    { size: "original" as Size, width: w, height: h },
  ];
}

// webpOffered: a WebP is something else only for a picture not one yet.
export const webpOffered = (it: GalleryItem) =>
  sizable(it) && it.media_type !== "image/webp";

// defaultShape is what is chosen first: the picture as it is, its own
// size and format; a smaller one is chosen by the person (15/12,
// Antonio: a picture added smaller unasked confused). None for one not
// made smaller here.
export function defaultShape(it: GalleryItem): Shape | undefined {
  if (!sizable(it)) return undefined;
  return { size: "original", webp: false };
}

// own: shape asks for the item's own file.
const own = (it: GalleryItem, shape: Shape) =>
  shape.size === "original" && (!shape.webp || !webpOffered(it));

// shapedURL is where the picture is read at shape: its own file when
// shape is its own size and format.
export function shapedURL(it: GalleryItem, shape?: Shape): string {
  const base = `/v1/gallery/${enc(it.id)}/content`;
  if (!shape || own(it, shape)) return base;
  return (
    `${base}?size=${shape.size}` +
    (shape.webp && webpOffered(it) ? "&webp" : "")
  );
}

// shapedName is the picture's file name at shape: its long side after
// its name, a WebP's extension when turned into one; its own name at its
// own.
export function shapedName(it: GalleryItem, shape: Shape) {
  if (own(it, shape)) return it.name;
  const dot = it.name.lastIndexOf(".");
  const base = dot > 0 ? it.name.slice(0, dot) : it.name;
  const side = sides.find(([s]) => s === shape.size)?.[1];
  const long = Math.max(it.width ?? 0, it.height ?? 0);
  const type = shape.webp ? "image/webp" : it.media_type;
  return base + (side && side < long ? `-${side}` : "") + exts[type];
}
