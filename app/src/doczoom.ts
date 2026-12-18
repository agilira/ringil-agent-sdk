import { useSyncExternalStore } from "react";

// A Canvas's zoom (18/12, Antonio): the sheet's scale, never the app's;
// the sheet stays an A4, only its size on the screen changes. Chosen
// once for the app (as Docs keeps it), kept between runs.

// sheetWidth is an A4's width at 96 dpi, the sheet at 100%.
export const sheetWidth = 794;

// zooms are the menu's sizes, in percent.
export const zooms = [50, 75, 90, 100, 125, 150, 200];

// Zoom is what the person chose: a size in percent, the sheet as wide as
// the room ("fit"), or nothing yet (null: 100%, less where it would not
// fit, as the sheet always was).
export type Zoom = number | "fit" | null;

const key = "ringil.docZoom";
const least = zooms[0];
const most = zooms[zooms.length - 1];

// zoomOf is a kept value read back; anything else, nothing chosen.
export function zoomOf(raw: string | null): Zoom {
  if (raw === "fit") return "fit";
  const n = Number(raw);
  return raw && Number.isFinite(n) && n >= least && n <= most ? n : null;
}

// scaleOf is the sheet's scale for zoom, room being the width it has.
export function scaleOf(zoom: Zoom, room: number): number {
  const fits = Math.max(room, 1) / sheetWidth;
  if (zoom === "fit") return fits;
  if (zoom === null) return Math.min(1, fits);
  return zoom / 100;
}

// stepped is the next size of the menu's from the one shown (percent),
// up or down; at the ends it stays.
export function stepped(shown: number, up: boolean): number {
  if (up) return zooms.find((z) => z > shown + 0.5) ?? most;
  return [...zooms].reverse().find((z) => z < shown - 0.5) ?? least;
}

let chosen: Zoom = null;
try {
  chosen = zoomOf(localStorage.getItem(key));
} catch {
  // no storage (a test): nothing chosen
}
let shown = 100;
const listeners = new Set<() => void>();
const tell = () => listeners.forEach((l) => l());
const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => listeners.delete(l);
};

// setZoom chooses the zoom, kept for the app.
export function setZoom(z: Zoom) {
  chosen = z;
  try {
    if (z === null) localStorage.removeItem(key);
    else localStorage.setItem(key, String(z));
  } catch {
    // kept for this run only
  }
  tell();
}

// zoomBy steps the zoom from the size shown (Ctrl+wheel, Ctrl+= and −).
export function zoomBy(up: boolean) {
  setZoom(stepped(shown, up));
}

// showZoom says the size the sheet is shown at (percent), for the menu.
export function showZoom(percent: number) {
  const p = Math.round(percent);
  if (p === shown) return;
  shown = p;
  tell();
}

const getChosen = () => chosen;
const getShown = () => shown;

// useZoom is the zoom chosen and the size shown.
export function useZoom(): { chosen: Zoom; shown: number } {
  const c = useSyncExternalStore(subscribe, getChosen, getChosen);
  const s = useSyncExternalStore(subscribe, getShown, getShown);
  return { chosen: c, shown: s };
}
