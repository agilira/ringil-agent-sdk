import { describe, expect, it } from "vitest";
import { buildEditorFromExtensions } from "@lexical/extension";
import {
  $createLineBreakNode,
  $createParagraphNode,
  $createTextNode,
  $getRoot,
  FORMAT_ELEMENT_COMMAND,
  defineExtension,
  type LexicalNode,
  type TextNode,
} from "lexical";
import { $createLinkNode } from "@lexical/link";
import { INSERT_TABLE_COMMAND } from "@lexical/table";
import { $readMarkdown, $writeMarkdown, pageExtensions } from "../src/docmd";
import {
  $insertRule,
  $readAt,
  $removeLink,
  $setCodeBlock,
  $setColour,
  $setFormat,
  $setLink,
  $setList,
  $setQuote,
  $isolateLines,
  $setChosenSpace,
  $setStyle,
  can,
  countWords,
  emptyAt,
  linkHref,
  opensOut,
  addressOf,
  decodeAnchor,
  headingsOf,
  slugOf,
} from "../src/docformat";
import { palette } from "../src/docpalette";
import { textStyle } from "../src/docmd";

// a page with text, the place put on a word of it (find: the text the
// place starts at, length: how much is chosen)
function page(md: string) {
  const editor = buildEditorFromExtensions(
    defineExtension({
      name: "[root]",
      namespace: "test",
      dependencies: pageExtensions,
    }),
  );
  editor.update(() => $readMarkdown(md), { discrete: true });
  const at = (find: string, length = 0, end = false) =>
    editor.update(
      () => {
        const all = $getRoot().getAllTextNodes();
        const node = (all.find((t) => t.getTextContent() === find) ??
          all.find((t) => t.getTextContent().includes(find))) as TextNode;
        if (!node) throw new Error("no " + find);
        const o = node.getTextContent().indexOf(find) + (end ? find.length : 0);
        node.select(o, o + length);
      },
      { discrete: true },
    );
  const run = (f: () => void) => editor.update(f, { discrete: true });
  const md_ = () => editor.read($writeMarkdown);
  const read = () => editor.read($readAt);
  return { editor, at, run, md: md_, read };
}

describe("docformat: what is at the person's place", () => {
  it("says a heading, a list, a quote, code, a cell", () => {
    const p = page(
      "# Titolo\n\n- uno\n\n1. due\n\n- [ ] tre\n\n> cita\n\n```\ncodice\n```\n\n| a | b |\n| - | - |\n| c | d |\n",
    );
    p.at("Titolo");
    expect(p.read().style).toBe("h1");
    p.at("uno");
    expect(p.read().list).toBe("bullet");
    p.at("due");
    expect(p.read().list).toBe("number");
    p.at("tre");
    expect(p.read().list).toBe("check");
    p.at("cita");
    expect(p.read().quote).toBe(true);
    p.at("codice");
    expect(p.read().codeBlock).toBe(true);
    p.at("d");
    expect(p.read().inTable).toBe(true);
  });

  it("says the text's marks, colour and link", () => {
    const p = page(
      'Un **forte** e <span style="color: #b91c1c">rosso</span> e [qui](https://x.it).\n',
    );
    p.at("forte", 2);
    expect(p.read().bold).toBe(true);
    p.at("rosso", 3);
    expect(p.read().color).toBe("#b91c1c");
    p.at("qui", 1);
    expect(p.read().link).toBe("https://x.it");
    p.at("ui");
    expect(p.read().text).toBe("qui");
  });

  it("says an alignment, left as none", () => {
    const p = page('<div align="center">\n\nAl centro\n\n</div>\n\nNormale\n');
    p.at("centro");
    expect(p.read().align).toBe("center");
    p.at("Normale");
    expect(p.read().align).toBe("");
  });

  it("turns off what the Markdown would not keep there", () => {
    const at = { ...emptyAt, there: true };
    expect(can(at)).toEqual({
      style: true,
      marks: true,
      link: true,
      align: true,
      list: true,
      block: true,
    });
    // a cell: a line of text, its marks and links only
    expect(can({ ...at, inTable: true })).toEqual({
      style: false,
      marks: true,
      link: true,
      align: false,
      list: false,
      block: false,
    });
    // code: nothing of the text's own
    const code = can({ ...at, codeBlock: true });
    expect([code.marks, code.link, code.align]).toEqual([false, false, false]);
    expect(code.style).toBe(true);
    // a list's item has no alignment of its own
    expect(can({ ...at, list: "bullet" }).align).toBe(false);
    // nothing chosen on the page: all off
    expect(Object.values(can(emptyAt)).some(Boolean)).toBe(false);
  });
});

describe("docformat: what the bar does", () => {
  it("makes a heading and normal text again", () => {
    const p = page("Uno\n\nDue\n");
    p.at("Uno");
    p.run(() => $setStyle("h2"));
    expect(p.md()).toBe("## Uno\n\nDue\n");
    p.run(() => $setStyle("normal"));
    expect(p.md()).toBe("Uno\n\nDue\n");
  });

  it("makes lists, changes their kind, and text again", () => {
    const p = page("uno\n");
    p.at("uno");
    p.run(() => $setList("bullet", ""));
    expect(p.md()).toBe("- uno\n");
    p.run(() => $setList("number", "bullet"));
    expect(p.md()).toBe("1. uno\n");
    p.run(() => $setList("number", "number"));
    expect(p.md()).toBe("uno\n");
  });

  it("makes a whole list a checklist from the bar (not the item alone)", () => {
    const p = page("- uno\n- due\n- tre\n");
    p.at("due");
    p.run(() => $setList("check", "bullet"));
    expect(p.md()).toBe("- [ ] uno\n- [ ] due\n- [ ] tre\n");
  });

  it("makes a quote and text again", () => {
    const p = page("Detto\n");
    p.at("Detto");
    p.run(() => $setQuote(false));
    expect(p.md()).toBe("> Detto\n");
    p.run(() => $setQuote(true));
    expect(p.md()).toBe("Detto\n");
  });

  it("makes code of the chosen lines, and lines of code again, the place kept", () => {
    const p = page("uno\n\ndue\n");
    p.run(() => {
      const [a, b] = $getRoot().getAllTextNodes();
      const sel = a.select(0, 0);
      sel.focus.set(b.getKey(), 3, "text");
    });
    p.run(() => $setCodeBlock(false));
    expect(p.md()).toBe("```\nuno\ndue\n```\n");
    p.at("du", 0, true);
    p.run(() => $setCodeBlock(true));
    expect(p.md()).toBe("uno\n\ndue\n");
    // the place on "due", after "du"
    const place = p.editor.read(() => {
      const s = p.editor.getEditorState()._selection;
      if (!s || !("anchor" in s)) return "";
      const a = (
        s as { anchor: { getNode: () => LexicalNode; offset: number } }
      ).anchor;
      return a.getNode().getTextContent() + "@" + a.offset;
    });
    expect(place).toBe("due@2");
  });

  it("makes a whole paragraph code when a word of it is chosen", () => {
    const p = page("Una parola qui.\n");
    p.at("parola", 6);
    p.run(() => $setCodeBlock(false));
    expect(p.md()).toBe("```\nUna parola qui.\n```\n");
  });

  it("is not in a link at its very start or end (the next letter goes outside)", () => {
    const p = page("Vai [qui](https://a.it) ora.\n");
    p.at("qui");
    expect(p.read().link).toBe("");
    p.at("qui", 0, true);
    expect(p.read().link).toBe("");
    p.at("ui");
    expect(p.read().link).toBe("https://a.it");
  });

  it("puts a divider after the paragraph", () => {
    const p = page("Uno\n\nDue\n");
    p.at("Uno", 0, true);
    p.run(() => $insertRule());
    expect(p.md()).toMatch(/^Uno\n\n(\*\*\*|---|___)\n\nDue\n$/);
  });

  it("marks the chosen text: bold, strike, inline code, underline", () => {
    const p = page("Una parola qui\n");
    p.at("parola", 6);
    p.run(() => $setFormat("bold"));
    expect(p.md()).toBe("Una **parola** qui\n");
    p.run(() => $setFormat("bold"));
    p.run(() => $setFormat("strikethrough"));
    expect(p.md()).toBe("Una ~~parola~~ qui\n");
    p.run(() => $setFormat("strikethrough"));
    p.run(() => $setFormat("code"));
    expect(p.md()).toBe("Una `parola` qui\n");
    p.run(() => $setFormat("code"));
    p.run(() => $setFormat("underline"));
    expect(p.md()).toBe("Una <u>parola</u> qui\n");
  });

  it("colours the chosen text and its highlight, and takes them off", () => {
    const p = page("Una parola qui\n");
    p.at("parola", 6);
    p.run(() => $setColour("color", "#b91c1c"));
    expect(p.md()).toBe('Una <span style="color: #b91c1c">parola</span> qui\n');
    p.run(() => $setColour("background-color", "#fef08a"));
    expect(p.md()).toBe(
      'Una <span style="color: #b91c1c; background-color: #fef08a">parola</span> qui\n',
    );
    p.run(() => $setColour("color", ""));
    p.run(() => $setColour("background-color", ""));
    expect(p.md()).toBe("Una parola qui\n");
  });

  it("links the chosen text, changes the link, takes it away", () => {
    const p = page("Vai qui ora\n");
    p.at("qui", 3);
    p.run(() => $setLink("https://a.it", "qui"));
    expect(p.md()).toBe("Vai [qui](https://a.it) ora\n");
    p.at("qu", 0, true);
    expect(p.read().link).toBe("https://a.it");
    p.run(() => $setLink("https://b.it", "lì"));
    expect(p.md()).toBe("Vai [lì](https://b.it) ora\n");
    p.at("lì", 1);
    p.run(() => $removeLink());
    expect(p.md()).toBe("Vai lì ora\n");
  });

  it("links a piece of a link apart, the rest keeping its address", () => {
    const p = page("Vai [qui dentro](https://a.it) ora.\n");
    p.at("dentro", 6);
    p.run(() => $setLink("https://b.it", "dentro"));
    expect(p.md()).toBe(
      "Vai [qui ](https://a.it)[dentro](https://b.it) ora.\n",
    );
    // the whole link chosen: its address changed, one link still
    const q = page("Vai [qui](https://a.it) ora.\n");
    q.at("qui", 3);
    q.run(() => $setLink("https://b.it", "qui"));
    expect(q.md()).toBe("Vai [qui](https://b.it) ora.\n");
  });

  it("writes a link where nothing is chosen, its text or its address", () => {
    const p = page("Vedi .\n");
    p.at("Vedi ", 0, true);
    p.run(() => $setLink("https://a.it", "il sito"));
    expect(p.md()).toBe("Vedi [il sito](https://a.it).\n");
    const q = page("Vedi .\n");
    q.at("Vedi ", 0, true);
    q.run(() => $setLink("https://a.it", ""));
    expect(q.md()).toBe("Vedi <https://a.it>.\n");
  });

  it("counts the words as Docs does, the chosen ones apart", () => {
    expect(countWords("L'agente scrive l'e-mail: 3 righe, 2026.")).toBe(6);
    expect(countWords("  ")).toBe(0);
    const p = page("Una parola qui.\n\nE due.\n");
    p.at("parola", 6);
    const at = p.read();
    expect(at.words).toBe(5);
    expect(at.chosenWords).toBe(1);
  });

  it("inserts a table with its header row, as GitHub's", () => {
    const p = page("Prima\n");
    p.at("Prima", 0, true);
    p.editor.dispatchCommand(INSERT_TABLE_COMMAND, {
      rows: "3",
      columns: "2",
      includeHeaders: { rows: true, columns: false },
    });
    expect(p.md()).toMatch(/^Prima\n\n\|.*\|\n\| -+ \| -+ \|\n(\|.*\|\n){2}$/);
  });
});

describe("docformat: an address as a link keeps it", () => {
  it("adds what the person leaves out", () => {
    expect(linkHref("ringil.ai")).toBe("https://ringil.ai");
    expect(linkHref(" https://ringil.ai/x?y=1 ")).toBe(
      "https://ringil.ai/x?y=1",
    );
    expect(linkHref("http://a.it")).toBe("http://a.it");
    expect(linkHref("mario@posta.it")).toBe("mailto:mario@posta.it");
    expect(linkHref("mailto:a@b.it")).toBe("mailto:a@b.it");
    expect(linkHref("+39 333 123 4567")).toBe("tel:+393331234567");
    expect(linkHref("localhost:8080/x")).toBe("http://localhost:8080/x");
    expect(linkHref("#capitolo")).toBe("#capitolo");
    expect(linkHref("333 1234567")).toBe("tel:3331234567");
    // numbers that are no phone (audit 17/12)
    expect(linkHref("192.168.1.1")).toBe("https://192.168.1.1");
    expect(linkHref("2026-12-17")).toBe("https://2026-12-17");
  });

  it("refuses what is no address a page should open", () => {
    expect(linkHref("javascript:alert(1)")).toBeNull();
    expect(linkHref("data:text/html,x")).toBeNull();
    expect(linkHref("vbscript:x")).toBeNull();
    expect(linkHref("")).toBeNull();
    expect(linkHref("due parole")).toBeNull();
  });
});

describe("docpalette: the colours offered", () => {
  it("are kept as they are by the file (none taken for ink or paper)", () => {
    for (const c of palette) {
      expect(textStyle(`color: ${c.text}`)).toBe(`color: ${c.text}`);
      expect(textStyle(`background-color: ${c.highlight}`)).toBe(
        `background-color: ${c.highlight}`,
      );
    }
  });

  it("read on the white page, each on its own highlight too (WCAG AA)", () => {
    const lum = (hex: string) => {
      const [r, g, b] = [1, 3, 5].map((i) => {
        const s = parseInt(hex.slice(i, i + 2), 16) / 255;
        return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
      });
      return 0.2126 * r + 0.7152 * g + 0.0722 * b;
    };
    const ratio = (a: string, b: string) => {
      const [x, y] = [lum(a), lum(b)];
      return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
    };
    for (const c of palette) {
      expect(ratio(c.text, "#ffffff")).toBeGreaterThanOrEqual(4.5);
      expect(ratio(c.text, c.highlight)).toBeGreaterThanOrEqual(4.5);
      // the page's ink on every highlight
      expect(ratio("#1f2937", c.highlight)).toBeGreaterThanOrEqual(7);
    }
  });

  it("has ten colours, each named once", () => {
    expect(palette).toHaveLength(10);
    expect(new Set(palette.map((c) => c.name)).size).toBe(10);
  });
});

describe("docformat: the colour of text chosen", () => {
  it("is one, none, or mixed", () => {
    const p = page(
      'Un <span style="color: #b91c1c">rosso</span> e <span style="color: #1d4ed8">blu</span>\n',
    );
    p.at("rosso", 5);
    expect(p.read().color).toBe("#b91c1c");
    p.at("Un ", 2);
    expect(p.read().color).toBe("");
    p.run(() => {
      const t = $getRoot().getAllTextNodes();
      const sel = t[1].select(0, 0);
      sel.focus.set(t[3].getKey(), 2, "text");
    });
    expect(p.read().color).toBe("mixed");
  });
});

describe("docformat: link edges and table boundary", () => {
  it("inserts beside an existing link when collapsed at its start or end", () => {
    const p = page("Vai [qui](https://a.it) ora.\n");
    p.at("qui", 0, false); // offset 0 of link text
    expect(p.read().link).toBe("");
    p.run(() => $setLink("https://b.it", "prima "));
    expect(p.md()).toBe("Vai [prima ](https://b.it)[qui](https://a.it) ora.\n");

    const q = page("Vai [qui](https://a.it) ora.\n");
    q.at("qui", 0, true); // end of link text
    expect(q.read().link).toBe("");
    q.run(() => $setLink("https://b.it", " poi"));
    expect(q.md()).toBe("Vai [qui](https://a.it)[ poi](https://b.it) ora.\n");
  });

  it("reports inTable when selection spans from outside into a cell", () => {
    const p = page("Prima\n\n| a | b |\n| - | - |\n| c | d |\n");
    p.run(() => {
      const all = $getRoot().getAllTextNodes();
      const outside = all.find((t) => t.getTextContent() === "Prima")!;
      const inside = all.find((t) => t.getTextContent() === "a")!;
      const sel = outside.select(0, 0);
      sel.focus.set(inside.getKey(), 1, "text");
    });
    expect(p.read().inTable).toBe(true);
  });
});

// 18/12, Antonio: one field for a link pasted or a heading looked for.
describe("a link's field", () => {
  it("takes an address for one, put right", () => {
    expect(addressOf("dolceforno.it")).toBe("https://dolceforno.it");
    expect(addressOf("https://x.it/a b")).toBeNull();
    expect(addressOf("info@dolceforno.it")).toBe("mailto:info@dolceforno.it");
    expect(addressOf("+39 051 234567")).toBe("tel:+39051234567");
    expect(addressOf("localhost:5173/x")).toBe("http://localhost:5173/x");
    expect(addressOf("#ordini")).toBe("#ordini");
  });
  it("takes words for a heading looked for", () => {
    for (const w of ["ordini", "come ordinare", "1 kg", "panettone.", ""])
      expect(addressOf(w)).toBeNull();
  });
  it("anchors the headings as GitHub does, one of a kind", () => {
    expect(slugOf(" Ordini entro il 20 dicembre! ")).toBe(
      "ordini-entro-il-20-dicembre",
    );
    expect(slugOf("Perché è buono?")).toBe("perché-è-buono");
    expect(
      headingsOf([
        { text: "Prezzi", level: 1 },
        { text: "Prezzi", level: 2 },
        { text: "Prezzi", level: 2 },
      ]).map((h) => h.slug),
    ).toEqual(["prezzi", "prezzi-1", "prezzi-2"]);
    expect(
      headingsOf([
        { text: "Prezzi", level: 1 },
        { text: "Prezzi 1", level: 2 },
        { text: "Prezzi", level: 2 },
        { text: "🎉", level: 2 },
        { text: "???", level: 2 },
      ]).map((h) => h.slug),
    ).toEqual(["prezzi", "prezzi-1", "prezzi-2"]);
  });
  it("decodes heading anchors without throwing on malformed percent encoding", () => {
    expect(decodeAnchor("#perch%C3%A9-%C3%A8-buono")).toBe("perché-è-buono");
    expect(decodeAnchor("#100%")).toBe("100%");
  });
});

// 18/12, Antonio: «Nasce una libreria…» chosen and aligned, the whole
// note moved: its lines were one paragraph. The lines chosen go apart.
describe("an alignment of lines chosen", () => {
  const align = (p: ReturnType<typeof page>, a: "center" | "right") =>
    p.run(() => {
      $isolateLines();
      p.editor.dispatchCommand(FORMAT_ELEMENT_COMMAND, a);
    });
  it("moves only the line chosen in a paragraph of lines", () => {
    const p = page("Uno\nDue\nTre\n");
    p.at("Due", 1);
    align(p, "center");
    expect(p.md()).toBe(
      '<div style="margin-bottom: 0">\n\nUno\n\n</div>\n\n' +
        '<div align="center" style="margin-top: 0; margin-bottom: 0">\n\nDue\n\n</div>\n\n' +
        '<div style="margin-top: 0">\n\nTre\n\n</div>\n',
    );
  });
  it("moves the lines a choice runs over, and the caret's alone", () => {
    const p = page("Uno\nDue\nTre\nQuattro\n");
    p.run(() => {
      const t = $getRoot().getAllTextNodes();
      const due = t.find((n) => n.getTextContent() === "Due")!;
      const tre = t.find((n) => n.getTextContent() === "Tre")!;
      const s = due.select(1, 1);
      s.focus.set(tre.getKey(), 2, "text");
    });
    align(p, "right");
    expect(p.md()).toBe(
      '<div style="margin-bottom: 0">\n\nUno\n\n</div>\n\n' +
        '<div align="right" style="margin-top: 0; margin-bottom: 0">\n\nDue\nTre\n\n</div>\n\n' +
        '<div style="margin-top: 0">\n\nQuattro\n\n</div>\n',
    );
    const q = page("Uno\nDue\n");
    q.at("Uno");
    align(q, "center");
    expect(q.md()).toBe(
      '<div align="center" style="margin-bottom: 0">\n\nUno\n\n</div>\n\n' +
        '<div style="margin-top: 0">\n\nDue\n\n</div>\n',
    );
  });
  it("leaves out a line a drag only reaches the start of", () => {
    const p = page("Uno\nDue\nTre\n");
    p.run(() => {
      const t = $getRoot().getAllTextNodes();
      const uno = t.find((n) => n.getTextContent() === "Uno")!;
      const due = t.find((n) => n.getTextContent() === "Due")!;
      const s = uno.select(0, 0);
      s.focus.set(due.getKey(), 0, "text");
    });
    align(p, "center");
    expect(p.md()).toBe(
      '<div align="center" style="margin-bottom: 0">\n\nUno\n\n</div>\n\n' +
        '<div style="margin-top: 0">\n\nDue\nTre\n\n</div>\n',
    );
  });
  it("keeps a paragraph whole when all its lines are chosen, and its marks", () => {
    const p = page("**Uno**\nDue\n\nAltro\n");
    p.run(() => {
      const t = $getRoot().getAllTextNodes();
      const s = t[0].select(0, 0);
      s.focus.set(t[1].getKey(), 3, "text");
    });
    align(p, "center");
    expect(p.md()).toBe(
      '<div align="center">\n\n**Uno**\nDue\n\n</div>\n\nAltro\n',
    );
  });
});

// 18/12, Antonio: with text chosen the lines and the space before and
// after are the chosen paragraphs' own; with none, the document's
describe("a spacing of text chosen", () => {
  const doc = { line: 1.5, before: false, after: true };
  it("is the chosen paragraphs' own, kept in the file and read back", () => {
    const p = page("Uno\n\nDue\n\nTre\n");
    p.at("Due", 2);
    p.run(() => $setChosenSpace({ line: 2 }, doc));
    p.run(() => $setChosenSpace({ after: false }, doc));
    const md =
      '<div style="line-height: 2; margin-bottom: 0">\n\nDue\n\n</div>';
    expect(p.md()).toBe(`Uno\n\n${md}\n\nTre\n`);
    expect(page(p.md()).md()).toBe(p.md());
    expect(p.read().space).toEqual({ line: 2, after: false });
    expect(p.read().chosen).toBe(true);
  });
  it("comes back to the document's, unsaid, and runs over the blocks chosen", () => {
    const p = page("Uno\n\nDue\n\nTre\n");
    p.run(() => {
      const t = $getRoot().getAllTextNodes();
      const s = t[0].select(1, 1);
      s.focus.set(t[1].getKey(), 1, "text");
    });
    p.run(() => $setChosenSpace({ line: 1.15 }, doc));
    expect(p.md()).toBe(
      '<div style="line-height: 1.15">\n\nUno\nDue\n\n</div>\n\nTre\n'.replace(
        "Uno\nDue",
        "Uno\n\nDue",
      ),
    );
    p.run(() => $setChosenSpace({ line: 1.5 }, doc));
    expect(p.md()).toBe("Uno\n\nDue\n\nTre\n");
  });
  it("does nothing with nothing chosen (the document's then)", () => {
    const p = page("Uno\n\nDue\n");
    p.at("Due");
    p.run(() => $setChosenSpace({ line: 2 }, doc));
    expect(p.md()).toBe("Uno\n\nDue\n");
  });
  it("reads a page's own <div> and leaves another as it is", () => {
    const p = page(
      '<div align="right" style="margin-top: 0.75em">\n\nA\n\n</div>\n\n<div class="x">\n\nB\n\n</div>\n',
    );
    expect(p.md()).toBe(
      '<div align="right" style="margin-top: 0.75em">\n\nA\n\n</div>\n\n<div class="x">\n\nB\n\n</div>\n',
    );
    expect(
      page('<div style="line-height: 9; color: red">\n\nA\n\n</div>\n').md(),
    ).toBe('<div style="line-height: 9; color: red">\n\nA\n\n</div>\n');
  });
});

// 18/12, Antonio: the commands that make a block of the text (a heading,
// a list, a quote, a block of code, a divider) take the lines chosen
// alone, not the whole paragraph; a spacing runs over a list or a table
describe("a block made of lines chosen", () => {
  const made = (f: () => void) => {
    const p = page("Uno\nDue\nTre\n");
    p.at("Due", 3);
    p.run(f);
    return p.md();
  };
  it("is the lines chosen alone, with its own space", () => {
    expect(made(() => $setStyle("h2"))).toBe("Uno\n\n## Due\n\nTre\n");
    expect(made(() => $setList("bullet", ""))).toBe("Uno\n\n- Due\n\nTre\n");
    expect(made(() => $setList("number", ""))).toBe("Uno\n\n1. Due\n\nTre\n");
    expect(made(() => $setQuote(false))).toBe("Uno\n\n> Due\n\nTre\n");
    expect(made(() => $setCodeBlock(false))).toBe(
      "Uno\n\n```\nDue\n```\n\nTre\n",
    );
  });
  it("puts a divider after the caret's line, no break left", () => {
    expect(made(() => $insertRule())).toBe("Uno\nDue\n\n***\n\nTre\n");
  });
  it("spaces a list or a table chosen, whole", () => {
    const doc = { line: 1.5, before: false, after: true };
    for (const md of [
      "- uno\n- due\n\nFine\n",
      "| a | b |\n| - | - |\n| c | d |\n\nFine\n",
    ]) {
      const p = page(md);
      p.run(() => {
        const t = $getRoot().getAllTextNodes();
        // in a table, a choice in a cell (across cells, the cells')
        if (md.startsWith("|")) t[0].select(0, 1);
        else t[0].select(0, 0).focus.set(t[1].getKey(), 1, "text");
      });
      p.run(() => $setChosenSpace({ line: 2 }, doc));
      expect(p.md()).toBe(
        `<div style="line-height: 2">\n\n${md.replace("\n\nFine", "\n\n</div>\n\nFine")}`,
      );
      expect(page(p.md()).md()).toBe(p.md());
    }
  });
});

// audit 18/12: a block made anew keeps its own spacing; a divider in a
// table goes after it, nothing left in the cell; the place after it is
// in the text
describe("a block made anew", () => {
  const doc = { line: 1.5, before: false, after: true };
  it("keeps its own spacing, a heading, a list and back", () => {
    const p = page(
      '<div align="center" style="line-height: 2">\n\nUno\n\n</div>\n',
    );
    p.at("Uno");
    p.run(() => $setStyle("h2"));
    expect(p.md()).toBe(
      '<div align="center" style="line-height: 2">\n\n## Uno\n\n</div>\n',
    );
    const q = page("Uno\n\nDue\n");
    q.at("Uno", 3);
    q.run(() => $setChosenSpace({ line: 2 }, doc));
    q.run(() => $setList("number", ""));
    expect(q.md()).toBe(
      '<div style="line-height: 2">\n\n1. Uno\n\n</div>\n\nDue\n',
    );
    q.at("Uno");
    q.run(() => $setList("number", "number"));
    expect(q.md()).toBe(
      '<div style="line-height: 2">\n\nUno\n\n</div>\n\nDue\n',
    );
  });
  it("puts a divider after a table, the place after it in the text", () => {
    const p = page("| c | d |\n| - | - |\n| e | f |\n");
    p.at("c", 0, true);
    p.run(() => $insertRule());
    expect(p.md()).toBe("| c | d |\n| - | - |\n| e | f |\n\n***\n");
    p.run(() => $getRoot().getLastChild());
    expect(p.read().there).toBe(true);
    const q = page("Uno\n\n***\n");
    q.at("Uno", 0, true);
    q.run(() => $insertRule());
    // an empty paragraph between the two, to write in, as Docs'
    expect(q.md()).toBe("Uno\n\n***\n\n\n\n***\n");
    expect(q.read().there).toBe(true);
    const r = page("Uno\n\n| a | b |\n| - | - |\n| c | d |\n");
    r.at("Uno", 0, true);
    r.run(() => $insertRule());
    expect(r.read().inTable).toBe(false);
    expect(r.read().there).toBe(true);
  });
});

// 18/12, Antonio: a block of code keeps the spacing too, made and undone
describe("a block of code's own spacing", () => {
  const doc = { line: 1.5, before: false, after: true };
  it("is kept, one block, several, and back to paragraphs", () => {
    const p = page("Uno\n\nDue\n");
    p.at("Uno", 3);
    p.run(() => $setChosenSpace({ line: 2 }, doc));
    p.at("Uno");
    p.run(() => $setCodeBlock(false));
    const one =
      '<div style="line-height: 2">\n\n```\nUno\n```\n\n</div>\n\nDue\n';
    expect(p.md()).toBe(one);
    expect(page(one).md()).toBe(one);
    p.at("Uno");
    p.run(() => $setCodeBlock(true));
    expect(p.md()).toBe(
      '<div style="line-height: 2">\n\nUno\n\n</div>\n\nDue\n',
    );
    const q = page('<div style="line-height: 2">\n\nUno\n\n</div>\n\nDue\n');
    q.run(() => {
      const t = $getRoot().getAllTextNodes();
      t[0].select(0, 0).focus.set(t[1].getKey(), 3, "text");
    });
    q.run(() => $setCodeBlock(false));
    expect(q.md()).toBe(
      '<div style="line-height: 2">\n\n```\nUno\nDue\n```\n\n</div>\n',
    );
  });
  it("spaces a chosen code block directly, and keeps multi-line table cells intact", () => {
    const c = page("```\nUno\n```\n");
    c.at("Uno", 3);
    c.run(() => $setChosenSpace({ line: 2 }, doc));
    expect(c.md()).toBe(
      '<div style="line-height: 2">\n\n```\nUno\n```\n\n</div>\n',
    );

    const tbl = page("| a | b |\n| - | - |\n| c | d |\n");
    tbl.run(() => {
      const a = $getRoot().getAllTextNodes()[0];
      const p = a.getParent()!;
      const br = $createLineBreakNode();
      const b2 = $createTextNode("e");
      p.append(br, b2);
      a.select(0, 1);
    });
    tbl.run(() => $setChosenSpace({ line: 2 }, doc));
    expect(tbl.md()).toBe(
      '<div style="line-height: 2">\n\n| a<br>e | b |\n| ------ | - |\n| c      | d |\n\n</div>\n',
    );
  });
  it("leaves out the next line when selection ends at offset 0 of a link after a line break", () => {
    const p = page("");
    p.run(() => {
      const para = $createParagraphNode();
      const uno = $createTextNode("Uno");
      const br = $createLineBreakNode();
      const link = $createLinkNode("https://example.com");
      const due = $createTextNode("Due");
      link.append(due);
      para.append(uno, br, link);
      $getRoot().clear().append(para);
      uno.select(0, 0).focus.set(due.getKey(), 0, "text");
    });
    p.run(() => $isolateLines(false));
    p.run(() => $setStyle("h1"));
    expect(p.md()).toBe("# Uno\n\n[Due](https://example.com)\n");
  });
});

// audit 20/12: a document read opens a site, a mail, a phone; a file's
// name is no site, a script nothing
describe("docformat: what a link of a page read opens", () => {
  it("opens a site, a mail, a phone", () => {
    for (const u of [
      "https://ringil.ai",
      "http://x.it/a",
      "mailto:a@b.c",
      "tel:+39123",
    ])
      expect(opensOut(u)).toBe(true);
  });
  it("never a file's name, a script, an empty page", () => {
    for (const u of [
      "altro.md",
      "./a/b.md",
      "javascript:alert(1)",
      "about:blank",
      "",
      "#t",
    ])
      expect(opensOut(u)).toBe(false);
  });
});
