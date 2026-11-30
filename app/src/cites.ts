// cites.ts: lines of a file the person points the agent to, from the code
// view to the composer: a chip there, and with the message sent, the
// file's path, the lines and their text (the agent finds them even if the
// file has changed since).

// Cite is some lines of a file.
export type Cite = {
  path: string;
  name: string; // the file's name, on the chip
  from: number; // its first line, from 1
  to: number;
  text: string; // the lines themselves
  language: string;
};

type Listener = (c: Cite) => void;
let listener: Listener | null = null;
let pending: Cite[] = [];

// cite hands c to the composer on screen; with none (the Artifacts page),
// to the next one shown.
export function cite(c: Cite) {
  if (listener) listener(c);
  else pending.push(c);
}

// onCite makes fn the composer's: it gets those waiting, then each new
// one. It returns its undoing.
export function onCite(fn: Listener): () => void {
  listener = fn;
  const waiting = pending;
  pending = [];
  waiting.forEach(fn);
  return () => {
    if (listener === fn) listener = null;
  };
}

// citeLabel is a chip's: "404.html · lines 8–12".
export function citeLabel(
  c: Pick<Cite, "name" | "from" | "to">,
  lines: string,
  line: string,
) {
  return c.from === c.to
    ? `${c.name} · ${line} ${c.from}`
    : `${c.name} · ${lines} ${c.from}–${c.to}`;
}

// withCites is the message sent: what the person wrote, then each cite as
// the file's path, its lines and their text in a fence that holds them.
export function withCites(text: string, cites: Cite[]): string {
  if (!cites.length) return text;
  const blocks = cites.map((c) => {
    const longest = Math.max(
      2,
      ...(c.text.match(/`+/g) ?? []).map((s) => s.length),
    );
    const fence = "`".repeat(longest + 1);
    const where =
      c.from === c.to ? `line ${c.from}` : `lines ${c.from}-${c.to}`;
    return `${c.path}, ${where}:\n${fence}${c.language.replace(/[^a-z0-9_-]/gi, "")}\n${c.text}\n${fence}`;
  });
  return [text.trim(), ...blocks].filter(Boolean).join("\n\n");
}
