// docbar.ts: how much of a document's bar fits its width
//
// The bar's groups go into its ⋯ from the last, as Docs' (16/12): never
// cut at the edge, never on two rows.

// fitGroups is how many of the groups, from the first, fit in room (the
// gaps between them counted), at least least of them whatever the room.
export function fitGroups(
  widths: number[],
  room: number,
  gap: number,
  least: number,
): number {
  let used = 0;
  let n = 0;
  for (const w of widths) {
    const next = used + (n > 0 ? gap : 0) + w;
    if (next > room) break;
    used = next;
    n++;
  }
  return Math.max(n, Math.min(least, widths.length));
}
