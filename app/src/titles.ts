// A new chat's title, while the one written for it is coming (11/12: the
// whole first message stood in the list and the bar as a paragraph for
// 20-30 s, then changed). Until it comes the server keeps the message as
// its title: the app shows a quiet place of a title's width, and where
// words are needed (the tab, screen readers) the message's first ones.

// words folds a text's spaces, as the server's titles are kept.
function words(text: string) {
  return text.replace(/\s+/g, " ").trim();
}

// shortTitle is text's first words, at most max characters, cut where a
// word ends and closed by an ellipsis.
export function shortTitle(text: string, max = 40): string {
  const s = words(text);
  if (s.length <= max) return s;
  const cut = s.slice(0, max);
  const end = cut.lastIndexOf(" ");
  return (
    (end >= max / 2 ? cut.slice(0, end) : cut).replace(/[\s.,;:!?-]+$/, "") +
    "…"
  );
}

// excerpt is text's first words, at most max of them, closed by an
// ellipsis when cut: a new chat's row in the list until its title comes
// (Antonio 11/12: the words say which chat it is, a bar did not).
export function excerpt(text: string, max = 10): string {
  const all = words(text).split(" ");
  if (all.length <= max) return all.join(" ");
  return (
    all
      .slice(0, max)
      .join(" ")
      .replace(/[\s.,;:!?-]+$/, "") + "…"
  );
}

// titleWaits are the waits between the reads of a new chat's title,
// while its first run goes: the title is written beside it, in a few
// seconds, and the list read at the run's end comes long after (30 s
// in all, the server's bound for a title).
export const titleWaits = [1000, 2000, 4000, 8000, 15000];
