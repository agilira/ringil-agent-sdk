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
  docExtensions,
  normalized,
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

  it("drops a pasted colour, highlight, alignment and indent", () => {
    const e = editor();
    e.update(
      () => {
        const p = $createParagraphNode();
        const t = $createTextNode("Incollato").setStyle(
          "color: red; font-size: 30px",
        );
        t.toggleFormat("highlight");
        t.toggleFormat("bold");
        p.append(t).setFormat("center").setIndent(2);
        $getRoot().clear().append(p);
      },
      { discrete: true },
    );
    e.read(() => {
      const p = $getRoot().getFirstChildOrThrow() as ParagraphNode;
      const t = p.getFirstChildOrThrow() as TextNode;
      expect([
        t.getStyle(),
        t.hasFormat("highlight"),
        t.hasFormat("bold"),
      ]).toEqual(["", false, true]);
      expect([p.getFormatType(), p.getIndent()]).toEqual(["", 0]);
    });
    expect(e.read($writeMarkdown)).toBe("**Incollato**\n");
  });
});
