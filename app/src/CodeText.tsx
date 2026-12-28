// CodeText.tsx: a file's code, coloured, a line under the other: in its
// view (Artifacts.tsx) and in its card's picture (cardpage.tsx)
import { Markdown } from "./ui";

export function CodeText({
  text,
  language,
}: {
  text: string;
  language: string;
}) {
  return <Markdown lines text={fenced(text.replace(/\r?\n$/, ""), language)} />;
}

function fenced(text: string, language = "") {
  const longest = Math.max(
    2,
    ...(text.match(/`+/g) ?? []).map((s) => s.length),
  );
  const fence = "`".repeat(longest + 1);
  return `${fence}${language.replace(/[^a-z0-9_-]/gi, "")}\n${text}\n${fence}`;
}
