// poster.ts: a video's frame, kept by the server as its picture
//
// The gallery's grid showed each video as a player, loading its head
// each time it was opened (12/12, Antonio: twenty videos, twenty loads).
// The first time a video is seen its frame is drawn here (no decoder of
// videos on the server) and sent: from then on the grid shows that
// picture, and the video is loaded only once opened.

import { enc, response } from "./api";
import type { GalleryItem } from "./types";

// posterWidth is the frame's width at most, as the server keeps it
// (gallery.PosterWidth): sharp enough on the whole screen while the
// video loads.
export const posterWidth = 960;

// tried: the videos sent once in this visit, kept or not: never twice
// (a server that refused it refuses it again).
const tried = new Set<string>();

// drawn is v's frame now as a JPEG, at most posterWidth wide; null where
// it has none to show (no size yet).
export function drawn(v: HTMLVideoElement): Promise<Blob | null> {
  const w = Math.min(v.videoWidth, posterWidth);
  if (!w || !v.videoHeight) return Promise.resolve(null);
  const c = document.createElement("canvas");
  c.width = w;
  c.height = Math.max(1, Math.round((v.videoHeight * w) / v.videoWidth));
  const g = c.getContext("2d");
  if (!g) return Promise.resolve(null);
  try {
    g.drawImage(v, 0, 0, c.width, c.height);
  } catch {
    return Promise.resolve(null); // a frame it may not read
  }
  return new Promise((done) => c.toBlob(done, "image/jpeg", 0.85));
}

// frameWait: how long a frame is waited for (an error, a tile gone).
const frameWait = 10000;

// framed resolves once v shows its frame at a tenth of a second (the
// grid's #t=0.1: never a first frame black), false on an error or past
// frameWait.
function framed(v: HTMLVideoElement): Promise<boolean> {
  return new Promise((done) => {
    const at = () => v.readyState >= 2 && v.currentTime >= 0.05;
    if (at()) return done(true);
    const end = (ok: boolean) => {
      clearTimeout(wait);
      for (const n of ["loadeddata", "seeked"]) v.removeEventListener(n, check);
      v.removeEventListener("error", fail);
      done(ok);
    };
    const check = () => {
      if (at()) end(true);
      else if (v.readyState >= 2 && !v.seeking) v.currentTime = 0.1;
    };
    const fail = () => end(false);
    const wait = setTimeout(fail, frameWait);
    for (const n of ["loadeddata", "seeked"]) v.addEventListener(n, check);
    v.addEventListener("error", fail);
    check();
  });
}

// keepPoster sends v's frame as its picture, once, as soon as v has a
// frame; the item kept, or null.
export async function keepPoster(
  it: GalleryItem,
  v: HTMLVideoElement,
): Promise<GalleryItem | null> {
  if (it.poster || tried.has(it.id)) return null;
  tried.add(it.id);
  if (!(await framed(v))) {
    tried.delete(it.id); // another visit of the grid tries again
    return null;
  }
  const frame = await drawn(v);
  if (!frame) return null;
  try {
    const r = await response(`/v1/gallery/${enc(it.id)}/poster`, {
      method: "PUT",
      headers: { "Content-Type": "image/jpeg" },
      body: frame,
    });
    return (await r.json()) as GalleryItem;
  } catch {
    return null; // the video again, the next visit
  }
}
