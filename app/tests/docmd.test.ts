import { describe, expect, it } from "vitest";
import { buildEditorFromExtensions } from "@lexical/extension";
import {
  $createParagraphNode,
  $createTextNode,
  $getRoot,
  defineExtension,
  type ParagraphNode,
  type TextNode,
} from "lexical";
import type { ListItemNode, ListNode } from "@lexical/list";
import {
  $readMarkdown,
  $showMarkdown,
  $writeMarkdown,
  cssColor,
  docExtensions,
  normalized,
  textStyle,
  readableInk,
} from "../src/docmd";

// The Markdown is the document (16/12): the editor reads it and writes
// it back as it was; what it cannot draw yet stays the text it was.
describe("docmd: Markdown in and out", () => {
  const doc = [
    "# Nota lancio",
    "",
    "Un paragrafo con **grassetto**, *corsivo*, `codice`, ~~barrato~~ e un [link](https://x.it).",
    "Riga due dello stesso paragrafo.",
    "",
    "## Elenco",
    "",
    "* uno",
    "* due",
    "  * annidato",
    "",
    "- [ ] da fare",
    "- [x] fatto",
    "",
    "1. primo",
    "2. secondo",
    "",
    "> citazione",
    "",
    "```go",
    "func main() {}",
    "```",
    "",
    "---",
    "",
    "Prezzo 2*3*4 e snake_case_name.",
    "",
  ].join("\n");

  it("writes back what it read, as it was written", () => {
    expect(normalized(doc)).toBe(doc);
  });

  it("writes its own writing back the same (a save of a save)", () => {
    const once = normalized(doc + "\n| a | b |\n|---|---|\n| 1 | 2 |\n");
    expect(normalized(once)).toBe(once);
  });

  it("keeps, letter for letter, what it does not draw yet", () => {
    const kept = [
      "![logo](logo.png){width=40% align=center}",
      "",
      "Nota[^1] e <u>sotto</u>, <!-- un commento -->.",
      "",
      "<div align=center>centrato</div>",
      "",
      "[^1]: la nota.",
      "",
    ].join("\n");
    expect(normalized(kept)).toBe(kept);
  });

  it("keeps a table's cells (its padding its own)", () => {
    expect(normalized("| a | b |\n|---|---|\n| 1 | 2 |\n")).toBe(
      "| a | b |\n| - | - |\n| 1 | 2 |\n",
    );
  });

  it("ends the file with its last line, and an empty one empty", () => {
    expect(normalized("# T")).toBe("# T\n");
    expect(normalized("")).toBe("");
  });
});

describe("docmd: the agent's writing comes in", () => {
  const editor = () =>
    buildEditorFromExtensions(
      defineExtension({ name: "[root]", dependencies: docExtensions }),
    );
  const keys = (e: ReturnType<typeof editor>) =>
    e.read(() =>
      $getRoot()
        .getChildren()
        .map((n) => n.getKey()),
    );

  it("changes only the blocks that differ, the others the same nodes", () => {
    const e = editor();
    const was = "# Titolo\n\nUno.\n\nDue.\n\n- a\n- b\n";
    e.update(() => $readMarkdown(was), { discrete: true });
    const [h, one, two, list] = keys(e);
    const now = "# Titolo\n\nZero.\n\nUno.\n\nDue, cambiato.\n\n- a\n- b\n";
    e.update(() => $showMarkdown(now), { discrete: true });
    expect(e.read($writeMarkdown)).toBe(now);
    const after = keys(e);
    expect(after[0]).toBe(h);
    expect(after[2]).toBe(one);
    expect(after[3]).not.toBe(two);
    expect(after[4]).toBe(list);
  });

  it("empties and fills the page", () => {
    const e = editor();
    e.update(() => $readMarkdown("Uno.\n"), { discrete: true });
    e.update(() => $showMarkdown(""), { discrete: true });
    expect(keys(e).length).toBeGreaterThan(0);
    expect(e.read($writeMarkdown)).toBe("");
    e.update(() => $showMarkdown("# A\n\nB.\n"), { discrete: true });
    expect(e.read($writeMarkdown)).toBe("# A\n\nB.\n");
  });
});

describe("docmd: a task its own", () => {
  it('makes only the item "[ ] " was typed in a task, not the bullets', () => {
    const e = buildEditorFromExtensions(
      defineExtension({ name: "[root]", dependencies: docExtensions }),
    );
    e.update(() => $readMarkdown("- lunedi\n- martedi\n- ordinare\n"), {
      discrete: true,
    });
    // as the shortcut does: the item's list turned, the cursor in it
    e.update(
      () => {
        const list = $getRoot().getFirstChildOrThrow() as ListNode;
        const item = list.getLastChildOrThrow() as ListItemNode;
        item.selectEnd();
        list.setListType("check");
        item.setChecked(false);
      },
      { discrete: true },
    );
    expect(e.read($writeMarkdown)).toBe(
      // two lists: the next one's bullet tells them apart, as Markdown does
      "- lunedi\n- martedi\n\n* [ ] ordinare\n",
    );
  });
});

// audit 17/12: what the file lost on a save
describe("docmd: nothing lost on a save", () => {
  it.each([
    ["front matter", "---\ntitle: Ciao\n---\n\n# T\n"],
    ["an image by reference", "![c][ref]\n\n[ref]: c.png\n"],
    [
      "a row with more cells than its head",
      "| a | b |\n|---|---|\n| 1 | 2 | 3 |\n",
    ],
    ["emphasis inside a word", "2*x*y e *corsivo*.\n"],
  ])("keeps %s", (_, text) => {
    expect(normalized(text)).toBe(text);
  });
});

// 17/12, Antonio: what is seen is what is saved
describe("docmd: the page shows only what the file keeps", () => {
  const editor = () =>
    buildEditorFromExtensions(
      defineExtension({ name: "[root]", dependencies: docExtensions }),
    );

  it("reads and writes underline as <u>", () => {
    const text = "Una <u>parola</u> e **<u>due</u>**.\n";
    expect(normalized(text)).toBe(text);
    const e = editor();
    e.update(() => $readMarkdown(text), { discrete: true });
    const under = e.read(() =>
      $getRoot()
        .getAllTextNodes()
        .filter((n) => n.hasFormat("underline"))
        .map((n) => n.getTextContent()),
    );
    expect(under).toEqual(["parola", "due"]);
  });

  it.each([
    ["superscript and subscript", "x<sup>2</sup> e H<sub>2</sub>O\n"],
    ["a tag inside a strikethrough", "~~barrata <u>sotto</u>~~\n"],
    ["nested tags", "<u>ciao <sup>2</sup></u>\n"],
  ])("keeps %s", (_, text) => {
    expect(normalized(text)).toBe(text);
  });

  it("keeps an unpaired <u> as written", () => {
    expect(normalized("Solo <u>aperto.\n")).toBe("Solo <u>aperto.\n");
  });

  it("keeps a pasted colour and alignment, drops its size and indent", () => {
    const e = editor();
    e.update(
      () => {
        const p = $createParagraphNode();
        const t = $createTextNode("Incollato").setStyle(
          "color: rgb(192, 0, 0); font-size: 30px; font-family: Arial",
        );
        t.toggleFormat("bold");
        p.append(t).setFormat("center").setIndent(2);
        $getRoot().clear().append(p);
      },
      { discrete: true },
    );
    e.read(() => {
      const p = $getRoot().getFirstChildOrThrow() as ParagraphNode;
      const t = p.getFirstChildOrThrow() as TextNode;
      expect([t.getStyle(), t.hasFormat("bold")]).toEqual([
        "color: #c00000",
        true,
      ]);
      expect([p.getFormatType(), p.getIndent()]).toEqual(["center", 0]);
    });
    expect(e.read($writeMarkdown)).toBe(
      '<div align="center">\n\n**<span style="color: #c00000">Incollato</span>**\n\n</div>\n',
    );
  });
});

// 17/12 night, Antonio: colours and alignments are kept (a page pasted
// in as context stays as it was)
describe("docmd: colours and alignments", () => {
  it.each([
    ["a colour", 'Testo <span style="color: #c00000">rosso</span>.\n'],
    ["a colour in bold", '**<span style="color: #c00000">rosso</span>**\n'],
    [
      "two colours side by side",
      '<span style="color: #c00000">uno</span><span style="color: #0000ff">due</span>\n',
    ],
    [
      "a highlight",
      '<span style="color: #c00000; background-color: #ffff00">evid</span>\n',
    ],
    [
      "a colour round an underline",
      '<span style="color: #c00000"><u>sotto</u></span>\n',
    ],
    [
      "a centred heading",
      '<div align="center">\n\n# Titolo\n\n</div>\n\nNormale.\n',
    ],
    [
      "blocks centred together",
      '<div align="center">\n\nUno.\n\nDue.\n\n</div>\n',
    ],
    [
      "two alignments",
      '<div align="center">\n\nUno.\n\n</div>\n\n<div align="right">\n\nDue.\n\n</div>\n',
    ],
    ["a <div> never closed", '<div align="center">\n\nAperto\n'],
    [
      "nested colours, each its own",
      'A <span style="color: #ff0000">r </span><span style="color: #0000ff">b</span><span style="color: #ff0000"> r</span> z.\n',
    ],
  ])("keeps %s", (_, text) => {
    expect(normalized(text)).toBe(text);
  });

  it("reads colours as #rrggbb, none for what is no colour", () => {
    expect(cssColor("rgb(192, 0, 0)")).toBe("#c00000");
    expect(cssColor("rgba(0 128 255 / 50%)")).toBe("#0080ff");
    expect(cssColor("#C00")).toBe("#cc0000");
    expect(cssColor("#ff000000")).toBeNull();
    expect(cssColor("rgba(1, 2, 3, 0)")).toBeNull();
    expect(cssColor("transparent")).toBeNull();
    expect(cssColor("var(--x)")).toBeNull();
    expect(cssColor("windowtext")).toBeNull();
    expect(cssColor("canvastext")).toBeNull();
    expect(cssColor("revert")).toBeNull();
    expect(cssColor("red")).toBe("red");
  });

  it("keeps a text's colour and highlight only, black ink and white paper none", () => {
    expect(
      textStyle("font-size: 30px; color: #c00; background-color: yellow"),
    ).toBe("color: #cc0000; background-color: yellow");
    expect(textStyle("color: rgb(0, 0, 0); background-color: #fff")).toBe("");
    // a web page's near-black ink and near-white paper are none either
    expect(textStyle("color: #212529; background-color: #f8f9fa")).toBe("");
    expect(textStyle("color: #333; background-color: #f5f5f5")).toBe("");
    // ink that would not read on its ground: none
    expect(textStyle("color: #ffffff; background-color: #ffffff")).toBe("");
    expect(textStyle("color: #d4d4d4")).toBe("");
    expect(textStyle("color: #fff; background-color: #202020")).toBe(
      "color: #ffffff; background-color: #202020",
    );
    // the last said wins, as in CSS
    expect(textStyle("color: red; color: #00f")).toBe("color: #0000ff");
  });

  it("gives a dark highlight white ink, the page's would not read (audit 18/12)", () => {
    expect(textStyle("background-color: #000000")).toBe(
      "color: #ffffff; background-color: #000000",
    );
    expect(textStyle("background-color: #1e3a8a")).toBe(
      "color: #ffffff; background-color: #1e3a8a",
    );
    // dark ink on a dark highlight would not read either: white ink instead
    expect(textStyle("color: #1e3a8a; background-color: #000000")).toBe(
      "color: #ffffff; background-color: #000000",
    );
    // a soft one keeps the page's ink; gone, white on the sheet goes too
    expect(textStyle("background-color: #fef08a")).toBe(
      "background-color: #fef08a",
    );
    expect(textStyle("color: #ffffff")).toBe("");
  });

  it("says which text colours read on the white sheet or a highlight", () => {
    expect(readableInk("#b91c1c")).toBe(true);
    expect(readableInk("#ffff99")).toBe(false);
    expect(readableInk("#aaaaaa")).toBe(false);
    expect(readableInk("#ffffff", "#000000")).toBe(true);
    expect(readableInk("#1e3a8a", "#000000")).toBe(false);
  });
});

// audit 17/12 night: what an agent or a page writes, nested or run on
describe("docmd: colours and alignments written by others", () => {
  it.each([
    [
      "a colour inside a colour: the inner one",
      'A <span style="color: #ff0000">r <span style="color: #0000ff">b</span> r</span> z.\n',
      'A <span style="color: #ff0000">r </span><span style="color: #0000ff">b</span><span style="color: #ff0000"> r</span> z.\n',
    ],
    [
      "an alignment inside another: each its own",
      '<div align="center">\n\nA\n\n<div align="right">\n\nB\n\n</div>\n\nC\n\n</div>\n',
      '<div align="center">\n\nA\n\n</div>\n\n<div align="right">\n\nB\n\n</div>\n\n<div align="center">\n\nC\n\n</div>\n',
    ],
    [
      "</div> and <div> with no blank line between",
      '<div align="center">\n\nC\n\n</div>\n<div align="right">\n\nR\n\n</div>\n',
      '<div align="center">\n\nC\n\n</div>\n\n<div align="right">\n\nR\n\n</div>\n',
    ],
    [
      "an alignment in a list's item: its blocks alone",
      '* uno\n\n  <div align="center">\n\n  due\n\n  </div>\n',
      "* uno\n\n  due\n",
    ],
    [
      "a span in single quotes",
      "<span style='color:red'>x</span>\n",
      '<span style="color: red">x</span>\n',
    ],
    [
      "nested colour spans followed by the inner colour",
      '<span style="color: #0000ff">a <span style="color: #ff0000">b</span></span><span style="color: #ff0000">c</span>\n',
      '<span style="color: #0000ff">a </span><span style="color: #ff0000">bc</span>\n',
    ],
  ])("reads %s, then keeps it", (_, text, once) => {
    expect(normalized(text)).toBe(once);
    expect(normalized(once)).toBe(once);
  });

  it("does not apply saved alignment onto lists inside <div align>", () => {
    const e = buildEditorFromExtensions(
      defineExtension({ name: "[root]", dependencies: docExtensions }),
    );
    e.update(() => $readMarkdown('<div align="center">\n\n* uno\n\n</div>\n'), {
      discrete: true,
    });
    e.read(() => {
      const list = $getRoot().getFirstChildOrThrow() as ListNode;
      expect(list.getFormatType()).toBe("");
    });
    expect(e.read($writeMarkdown)).toBe("* uno\n");
  });
});

// 18/12, Antonio: a post's #NataleBologna came back \#NataleBologna once
// saved; a # escaped only where it would make a title.
describe("docmd: a # at a line's start", () => {
  it("stays as written where it makes no title", () => {
    for (const t of [
      "#NataleBologna #Panettone #DolceForno\n",
      "Testo.\\\n#tag dopo un a capo\n",
      "- #tag in un elenco\n",
      "> #tag in una citazione\n",
      "##due\n",
      "#**Natale** in grassetto\n",
      "#*x* #[a](b) #`c`\n",
      "#\\*x\n",
      "#\u00a0spazio che non va a capo\n",
    ])
      expect(normalized(t)).toBe(t);
  });
  it("keeps its escape where it would make a title", () => {
    for (const t of ["\\# non un titolo\n", "\\#\n", "\\## anche questo\n"])
      expect(normalized(t)).toBe(t);
  });
  it("never touches code", () => {
    const t = "```\n\\#x\n#y\n```\n";
    expect(normalized(t)).toBe(t);
  });
});
