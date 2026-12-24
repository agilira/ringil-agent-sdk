import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import list from "../../cmd/ringil/appactions.json";
import before from "./actions.unlisted.json";

const src = join(__dirname, "../src");

// unlisted counts, in a file's code, what one clicks (a button, or
// anything with an onClick) that says neither its action (act) nor that it
// only opens a part of the page (opens).
function unlisted(code: string, name = "x.tsx"): number {
  const file = ts.createSourceFile(
    name,
    code,
    ts.ScriptTarget.Latest,
    true,
    ts.ScriptKind.TSX,
  );
  let n = 0;
  const visit = (node: ts.Node) => {
    if (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) {
      const props = node.attributes.properties;
      const clicked =
        node.tagName.getText() === "button" ||
        props.some(
          (p) => ts.isJsxAttribute(p) && p.name.getText() === "onClick",
        );
      const said = props.some(
        (p) =>
          ts.isJsxSpreadAttribute(p) &&
          ts.isCallExpression(p.expression) &&
          ["act", "opens"].includes(p.expression.expression.getText()),
      );
      if (clicked && !said) n++;
    }
    ts.forEachChild(node, visit);
  };
  visit(file);
  return n;
}

// 23/12, Antonio: Ringil knows every button. Those of before the list are
// counted in actions.unlisted.json, file by file: a new one is given its
// action, and the count goes down as the old ones are.
describe("the app's actions", () => {
  it("have no button added outside the list", () => {
    const now: Record<string, number> = {};
    for (const f of readdirSync(src, { recursive: true, encoding: "utf8" })) {
      if (!f.endsWith(".tsx")) continue;
      const n = unlisted(readFileSync(join(src, f), "utf8"), f);
      if (n) now[f.replaceAll("\\", "/")] = n;
    }
    expect(
      now,
      "a button not in the list: give it act(id), its action in cmd/ringil/appactions.json, or opens() when it only opens a part of the page. Fewer than before: lower its number in tests/actions.unlisted.json",
    ).toEqual(before);
  }, 30_000); // it parses the whole app: slow on a busy machine

  it("counts what is clicked and not said", () => {
    expect(unlisted(`const a = <button onClick={() => x > 1} />;`)).toBe(1);
    expect(unlisted(`const a = <Row onClick={go}><button /></Row>;`)).toBe(2);
    expect(unlisted(`const a = <button {...act("place.choose")} />;`)).toBe(0);
    expect(unlisted(`const a = <button {...opens()}>x</button>;`)).toBe(0);
    expect(unlisted(`const a = <button {...rest} />;`)).toBe(1);
  });

  it("say where they are, what they do and whose the last click is", () => {
    for (const [id, a] of Object.entries(list)) {
      expect(id).toMatch(/^[a-z]+\.[a-z]+$/);
      expect(a.screens.length, id).toBeGreaterThan(0);
      expect(a.does.trim().endsWith("."), id).toBe(true);
      expect(["agent", "person"], id).toContain(a.last_click);
    }
  });

  it("are each done by a button", () => {
    const code = readdirSync(src, { recursive: true, encoding: "utf8" })
      .filter((f) => f.endsWith(".tsx"))
      .map((f) => readFileSync(join(src, f), "utf8"))
      .join("\n");
    for (const id of Object.keys(list)) expect(code).toContain(`"${id}"`);
  });
});
