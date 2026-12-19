// docfresh.ts: a document new or empty, as a form (T3, Antonio 19/12):
// its placeholders, and the title its first line gives its file, once.

// Block is what a placeholder needs of a line of the page: its kind and
// whether it is empty.
export type Block = { kind: "heading" | "paragraph" | "other"; empty: boolean };

// placeholdersOf says each line's placeholder: "title" on an empty
// title at the top; "start" on the empty line under it when it is the
// page's last (nothing written yet under the title), or on a page of one
// empty line. They are no text: shown while their line is empty.
export function placeholdersOf(
  blocks: Block[],
): ("title" | "start" | undefined)[] {
  const out: ("title" | "start" | undefined)[] = blocks.map(() => undefined);
  const [first, second] = blocks;
  if (blocks.length === 1 && first.kind === "paragraph" && first.empty)
    out[0] = "start";
  if (first?.kind !== "heading") return out;
  if (first.empty) out[0] = "title";
  if (blocks.length === 2 && second.kind === "paragraph" && second.empty)
    out[1] = "start";
  return out;
}

// stillShown says whether a page gone at at (ms) may stand for the
// next one while it loads, at now: only just gone (a tab renamed,
// deleted, changed), never one from long ago.
export const leftFor = 1000;
export const stillShown = (at: number, now: number) =>
  now >= at && now - at < leftFor;
