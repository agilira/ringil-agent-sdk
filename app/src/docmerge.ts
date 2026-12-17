// docmerge.ts: the person's writing and the agent's turn, both kept
//
// Two writing the same document at once is rare by construction (the
// agent writes in its turn, the person mostly between them): when it
// happens, the agent's turn is a step of its own (Back finds it) and
// what the person is writing stays theirs. merge3 joins the two by line:
// a line only one of them changed is taken from that one; a line both
// changed is the person's (17/12, Antonio: no dialog to choose).

// most is the largest diff merge3 works out line by line (its table's
// cells); past it, the person's text whole (the agent's in its step).
const most = 4_000_000;

// merge3 is base changed as ours and as theirs, both: theirs' changes
// where ours left base as it was, ours everywhere else.
export function merge3(base: string, ours: string, theirs: string): string {
  if (ours === theirs || theirs === base) return ours;
  if (ours === base) return theirs;
  const b = base.split("\n");
  const o = ours.split("\n");
  const t = theirs.split("\n");
  const bo = matches(b, o);
  const bt = matches(b, t);
  if (!bo || !bt) return ours;
  const out: string[] = [];
  let i = 0;
  let j = 0;
  let k = 0;
  for (;;) {
    // the next line of base both kept, past where each one is
    let n = i;
    while (n < b.length && (bo[n] < j || bt[n] < k)) n++;
    const end = n === b.length;
    const oe = end ? o.length : bo[n];
    const te = end ? t.length : bt[n];
    out.push(...hunk(b.slice(i, n), o.slice(j, oe), t.slice(k, te)));
    if (end) break;
    out.push(b[n]);
    i = n + 1;
    j = oe + 1;
    k = te + 1;
  }
  return out.join("\n");
}

// hunk is one place both may have changed: the side that changed it;
// both, what each added around the other's (audit 17/12: both writing at
// the end, the agent's lines were lost); line by line where each changed
// lines of its own; the person's where both changed the same line.
function hunk(b: string[], o: string[], t: string[]): string[] {
  if (same(o, b)) return t;
  if (same(t, b) || same(o, t)) return o;
  if (b.length === 0) return [...o, ...t];
  const ta = around(t, b);
  if (ta) return [...ta[0], ...o, ...ta[1]];
  const oa = around(o, b);
  if (oa) return [...oa[0], ...t, ...oa[1]];
  if (o.length === b.length && t.length === b.length)
    return b.map((line, i) => (o[i] === line ? t[i] : o[i]));
  return o;
}

// around is x as b with lines added before and after it, those lines; null
// when b is not in x whole.
function around(x: string[], b: string[]): [string[], string[]] | null {
  for (let i = 0; i + b.length <= x.length; i++)
    if (b.every((line, k) => x[i + k] === line))
      return [x.slice(0, i), x.slice(i + b.length)];
  return null;
}

function same(x: string[], y: string[]): boolean {
  return x.length === y.length && x.every((v, i) => v === y[i]);
}

// matches pairs the lines of a with the same lines of b, in order (their
// longest common run): for each line of a, its line in b, or -1. Null
// when too large to work out. (docmd pairs a page's blocks with it too.)
export function matches(a: string[], b: string[]): Int32Array | null {
  const at = new Int32Array(a.length).fill(-1);
  let lo = 0;
  while (lo < a.length && lo < b.length && a[lo] === b[lo]) {
    at[lo] = lo;
    lo++;
  }
  let ha = a.length;
  let hb = b.length;
  while (ha > lo && hb > lo && a[ha - 1] === b[hb - 1]) {
    ha--;
    hb--;
    at[ha] = hb;
  }
  const n = ha - lo;
  const m = hb - lo;
  if (n === 0 || m === 0) return at;
  if (n * m > most) return null;
  // the longest common run's lengths, from the end
  const w = m + 1;
  const len = new Uint32Array((n + 1) * w);
  for (let x = n - 1; x >= 0; x--)
    for (let y = m - 1; y >= 0; y--)
      len[x * w + y] =
        a[lo + x] === b[lo + y]
          ? len[(x + 1) * w + y + 1] + 1
          : Math.max(len[(x + 1) * w + y], len[x * w + y + 1]);
  let x = 0;
  let y = 0;
  while (x < n && y < m) {
    if (a[lo + x] === b[lo + y]) {
      at[lo + x] = lo + y;
      x++;
      y++;
    } else if (len[(x + 1) * w + y] >= len[x * w + y + 1]) x++;
    else y++;
  }
  return at;
}
