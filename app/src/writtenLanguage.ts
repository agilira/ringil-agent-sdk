// writtenLanguage: the language a text is written in, of the app's two,
// by the words most used in each: "" when neither leads. For the
// window's spell checker (desktop.ts), which checks with that language's
// dictionary first. Words both languages use ("a", "i", "in") count for
// neither.
const commonWords: Record<string, Set<string>> = {
  it: new Set(
    "il lo la gli le un una di da con su per che non è e ma come sono questo questa ciao anche più del della nel ho hai mi ti si ci io tu mio mia tuo tua sei fare bene grazie buongiorno sì cosa perché quando dove molto tutto oggi".split(
      " ",
    ),
  ),
  en: new Set(
    "the an of to and is are that this it for with not but you be have was hello on my your we they what thanks please good how why when where very all today hi from at by just do can".split(
      " ",
    ),
  ),
};

export function writtenLanguage(text: string): string {
  const words = text.toLowerCase().match(/\p{L}+/gu) ?? [];
  let best = "";
  let bestScore = 0; // at least one common word, more than the others
  for (const [lang, set] of Object.entries(commonWords)) {
    const score = words.filter((w) => set.has(w)).length;
    if (score > bestScore) {
      best = lang;
      bestScore = score;
    } else if (score === bestScore) best = "";
  }
  return best;
}
