// cardpage.tsx: a document or a file of code, drawn for its card
//
// The server has a card's picture taken of a page (serve/previews.go); a
// document has none of its own, the app draws it. This is the app's own
// reader, alone, built in one file (vite.card.config.ts) for a page of no
// origin and no network (serve/drawn_text.go): the card looks as the
// document opens (28/12).
import "./nostorage";
import { createRoot } from "react-dom/client";
import { flushSync } from "react-dom";
import { CodeText } from "./CodeText";
import { DocReader } from "./DocEditor";
import { DocStyle, type DocStyleStore } from "./docstylestore";
import type { Style } from "./docstyle.gen";
import type { Artifact } from "./types";
import "./style.css";
import "./fonts.css";
import "./cardpage.css";

type Shown = { kind: string; text: string; language: string; style: Style };

// still is a style that no one changes.
const still = (style: Style): DocStyleStore => ({
  style: () => style,
  set: async () => {},
  reload: async () => {},
  hook: () => {},
  subscribe: () => () => {},
});

function Card({ kind, text, language, style }: Shown) {
  if (kind !== "markdown")
    return (
      <div className="artifact-code">
        <CodeText text={text} language={language} />
      </div>
    );
  return (
    <DocStyle.Provider value={still(style)}>
      <DocReader a={{ id: "card", title: "" } as Artifact} text={text} />
    </DocStyle.Provider>
  );
}

const shown = JSON.parse(
  document.getElementById("ringil-shown")!.textContent!,
) as Shown;
document.documentElement.dataset.theme = "light";
flushSync(() =>
  createRoot(document.getElementById("root")!).render(<Card {...shown} />),
);
