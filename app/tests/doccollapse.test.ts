import { describe, expect, it } from "vitest";
import { buildEditorFromExtensions } from "@lexical/extension";
import {
  $getRoot,
  defineExtension,
  KEY_BACKSPACE_COMMAND,
  $getSelection,
  $isRangeSelection,
  type ElementNode,
} from "lexical";
import { $readMarkdown, $writeMarkdown, pageExtensions } from "../src/docmd";
import { $headings, $insertRule, $readAt, can } from "../src/docformat";
import {
  $insertCollapsible,
  $isCollapsibleNode,
  type CollapsibleNode,
} from "../src/doccollapse";

// 18/12, Antonio: collapse.png, Docs' collapsible list, as <details>
function page(md: string) {
  const editor = buildEditorFromExtensions(
    defineExtension({
      name: "[root]",
      namespace: "t",
      dependencies: pageExtensions,
    }),
  );
  editor.update(() => $readMarkdown(md), { discrete: true });
  const run = (f: () => void) => editor.update(f, { discrete: true });
  return { editor, run, md: () => editor.read($writeMarkdown) };
}

describe("a collapsible section", () => {
  it("is a <details> in the file, read back the same", () => {
    const md =
      "Prima\n\n<details open>\n<summary>Ingredienti</summary>\n\n- farina\n- burro\n\n**Nota**: tutto bio.\n\n</details>\n\nDopo\n";
    const p = page(md);
    expect(p.md()).toBe(md);
    const box = p.editor.read(() =>
      $getRoot().getChildren().find($isCollapsibleNode),
    );
    expect(box).toBeTruthy();
  });
  it("keeps closed, an escaped title, and one inside another", () => {
    const md =
      "<details>\n<summary>A &lt;b&gt; &amp; c</summary>\n\nTesto\n\n<details open>\n<summary>Dentro</summary>\n\nAncora\n\n</details>\n\n</details>\n";
    expect(page(md).md()).toBe(md);
  });
  it("reads GitHub's ways of writing it", () => {
    expect(
      page("<details><summary>T</summary>\n\nX\n\n</details>\n").md(),
    ).toBe("<details>\n<summary>T</summary>\n\nX\n\n</details>\n");
    expect(
      page("<details>\n\n<summary>T</summary>\n\nX\n\n</details>\n").md(),
    ).toBe("<details>\n<summary>T</summary>\n\nX\n\n</details>\n");
  });
  it("leaves a <details> never closed as the page's HTML", () => {
    const md = "<details>\n<summary>T</summary>\n\nX\n";
    expect(page(md).md()).toBe(md);
  });
  it("is put after the place's block, its title chosen, a paragraph after", () => {
    const p = page("Uno\n");
    p.run(() => $getRoot().getAllTextNodes()[0].select(1, 1));
    p.run(() => $insertCollapsible("Elenco comprimibile"));
    expect(p.md()).toBe(
      "Uno\n\n<details open>\n<summary><b>Elenco comprimibile</b></summary>\n\n</details>\n",
    );
    const chosen = p.editor.read(() => {
      const box = $getRoot()
        .getChildren()
        .find($isCollapsibleNode) as CollapsibleNode;
      return box.getNextSibling() !== null;
    });
    expect(chosen).toBe(true);
    const q = page("");
    q.run(() => $getRoot().selectStart());
    q.run(() => $insertCollapsible("T"));
    expect(q.md()).toBe(
      "<details open>\n<summary><b>T</b></summary>\n\n</details>\n",
    );
  });
});

// audit 18/12: an alignment in a section kept; a <b> in a summary its
// words; Backspace at the title's start undoes the section
describe("a collapsible section's insides", () => {
  it("keeps an alignment and a spacing in it", () => {
    const md =
      '<details open>\n<summary>T</summary>\n\n<div align="center">\n\nCentrato\n\n</div>\n\n<div style="line-height: 2">\n\nAlto\n\n</div>\n\n</details>\n';
    const p = page(md);
    expect(p.md()).toBe(md);
    const align = p.editor.read(() =>
      (
        $getRoot().getAllTextNodes()[1].getParent() as ElementNode
      ).getFormatType(),
    );
    expect(align).toBe("center");
  });
  it("keeps a title's marks, other tags its words", () => {
    const md =
      "<details>\n<summary><b>Ricetta</b> <i>della nonna</i> &amp; <code>x</code></summary>\n\nX\n\n</details>\n";
    expect(page(md).md()).toBe(md);
    expect(
      page(
        '<details>\n<summary><strong>T</strong><span class="a">u</span></summary>\n\nX\n\n</details>\n',
      ).md(),
    ).toBe("<details>\n<summary><b>T</b>u</summary>\n\nX\n\n</details>\n");
  });
  it("is undone by Backspace at its title's start", () => {
    const p = page(
      "Prima\n\n<details open>\n<summary>Titolo</summary>\n\nDentro\n\n</details>\n",
    );
    p.run(() => {
      const t = $getRoot()
        .getAllTextNodes()
        .find((n) => n.getTextContent() === "Titolo")!;
      t.select(0, 0);
    });
    p.run(() => {
      p.editor.dispatchCommand(
        KEY_BACKSPACE_COMMAND,
        null as unknown as KeyboardEvent,
      );
    });
    expect(p.md()).toBe("Prima\n\nTitolo\n\nDentro\n");
  });
});

describe("a collapsible section's end", () => {
  it("leaves out the empty paragraphs it ends with", () => {
    const p = page(
      "<details open>\n<summary>T</summary>\n\nUno\n\n</details>\n",
    );
    p.run(() => {
      const t = $getRoot()
        .getAllTextNodes()
        .find((n) => n.getTextContent() === "Uno")!;
      t.select(3, 3);
    });
    p.run(() => $insertRule());
    expect(p.md()).toBe(
      "<details open>\n<summary>T</summary>\n\nUno\n\n***\n\n</details>\n",
    );
  });
});

describe("a collapsible section's title", () => {
  it("is bold, the section's text under it not", () => {
    const p = page("");
    p.run(() => $getRoot().selectStart());
    p.run(() => $insertCollapsible("T"));
    p.run(() => {
      const sel = $getSelection();
      if ($isRangeSelection(sel)) {
        sel.insertText("Titolo");
        sel.insertParagraph();
      }
    });
    p.run(() => {
      const sel = $getSelection();
      if ($isRangeSelection(sel)) sel.insertText("Dentro");
    });
    expect(p.md()).toBe(
      "<details open>\n<summary><b>Titolo</b></summary>\n\nDentro\n\n</details>\n",
    );
  });

  it("keeps sup and sub marks in a summary", () => {
    const md =
      "<details>\n<summary>x<sup>2</sup> e H<sub>2</sub>O</summary>\n\nFormula\n\n</details>\n";
    expect(page(md).md()).toBe(md);
  });

  it("parses consecutive details blocks without a blank line between them", () => {
    const md =
      "<details open>\n<summary>Uno</summary>\n\nA\n\n</details>\n<details>\n<summary>Due</summary>\n\nB\n\n</details>\n";
    const p = page(md);
    const count = p.editor.read(
      () => $getRoot().getChildren().filter($isCollapsibleNode).length,
    );
    expect(count).toBe(2);
    expect(p.md()).toBe(
      "<details open>\n<summary>Uno</summary>\n\nA\n\n</details>\n\n<details>\n<summary>Due</summary>\n\nB\n\n</details>\n",
    );
  });

  it("splits lines for a divider inside a collapsible section, lists its headings, and disables links in its title", () => {
    const p = page(
      "<details open>\n<summary>Titolo</summary>\n\nUno\nDue\n\n## Sezione interna\n\n</details>\n",
    );
    p.run(() => {
      const title = $getRoot()
        .getAllTextNodes()
        .find((n) => n.getTextContent() === "Titolo")!;
      title.select(1, 1);
    });
    const atTitle = p.editor.read(() => ({
      ...$readAt(),
      canUndo: false,
      canRedo: false,
    }));
    expect(can(atTitle).link).toBe(false);

    const slugs = p.editor.read(() => $headings().map((h) => h.slug));
    expect(slugs).toEqual(["sezione-interna"]);

    p.run(() => {
      const uno = $getRoot()
        .getAllTextNodes()
        .find((n) => n.getTextContent() === "Uno")!;
      uno.select(3, 3);
    });
    p.run(() => $insertRule());
    expect(p.md()).toBe(
      "<details open>\n<summary>Titolo</summary>\n\nUno\n\n***\n\nDue\n\n## Sezione interna\n\n</details>\n",
    );
  });
});
