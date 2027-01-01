import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import allowed from "./pages.whole.json";

const src = join(__dirname, "../src");

// one: the address of one thing by its id, or the settings, set up by hand.
const one = /\/(\{\})+$|^\/v1\/settings|^\/v1\/$|^\/v1\/.*\/$/;
const any = /^\/v1\/(\{\})$/; // `/v1/${kind}`: a list, whichever it is

// named is what a name says where it is used: the constant of the nearest
// block around it.
function named(use: ts.Identifier): ts.Expression | undefined {
  for (let at: ts.Node = use.parent; at; at = at.parent) {
    let found: ts.Expression | undefined;
    const look = (n: ts.Node) => {
      if (
        ts.isVariableDeclaration(n) &&
        n.name.getText() === use.text &&
        n.initializer
      )
        found = n.initializer;
    };
    if (ts.isBlock(at) || ts.isSourceFile(at))
      for (const s of at.statements)
        if (ts.isVariableStatement(s))
          s.declarationList.declarations.forEach(look);
    if (found) return found;
  }
}

// addresses are what is written of an address, its values as {}: each side
// of a choice, words and values one after the other.
function addresses(n: ts.Expression, deep = 0): string[] {
  const join = (a: string[], b: string[]) =>
    a.flatMap((x) => b.map((y) => x + y));
  if (deep > 12) return ["{}"];
  const said = (e: ts.Expression) => addresses(e, deep + 1);
  if (ts.isStringLiteralLike(n)) return [n.text];
  if (ts.isParenthesizedExpression(n) || ts.isAsExpression(n))
    return said(n.expression);
  if (ts.isConditionalExpression(n))
    return [...said(n.whenTrue), ...said(n.whenFalse)];
  if (ts.isTemplateExpression(n))
    return n.templateSpans.reduce(
      (a, s) => join(join(a, said(s.expression)), [s.literal.text]),
      [n.head.text],
    );
  if (ts.isBinaryExpression(n)) {
    const sign = n.operatorToken.kind;
    if (sign === ts.SyntaxKind.PlusToken)
      return join(said(n.left), said(n.right));
    if (
      sign === ts.SyntaxKind.QuestionQuestionToken ||
      sign === ts.SyntaxKind.BarBarToken
    )
      return [...said(n.left), ...said(n.right)];
  }
  if (
    ts.isCallExpression(n) &&
    /^page(Ask|Query)$/.test(n.expression.getText())
  )
    return ["&limit="];
  const kept = ts.isIdentifier(n) && named(n);
  return kept ? said(kept) : ["{}"];
}

// writes: a call's method changes something, there or by a name.
function writes(how: ts.Expression | undefined): boolean {
  if (!how) return false;
  if (/["'](POST|PUT|PATCH|DELETE)["']/.test(how.getText())) return true;
  const kept = ts.isIdentifier(how) && named(how);
  return kept ? writes(kept) : false;
}

// whole are the lists a file's code reads with no page asked: api, response
// or fetch, no method that writes, no limit in the address.
function whole(code: string, name = "x.tsx"): string[] {
  const file = ts.createSourceFile(name, code, ts.ScriptTarget.Latest, true);
  const out: string[] = [];
  const visit = (node: ts.Node) => {
    if (
      ts.isCallExpression(node) &&
      /^(window\.)?(api|response|fetch)$/.test(node.expression.getText()) &&
      node.arguments[0] &&
      !writes(node.arguments[1])
    )
      for (const at of addresses(node.arguments[0])) {
        const path = at.split("?")[0].replace(/(\w)(\{\})+$/, "$1");
        if (!path.startsWith("/v1/") || /[?&]limit=/.test(at)) continue;
        if (any.test(path) || !one.test(path)) out.push(path);
      }
    ts.forEachChild(node, visit);
  };
  visit(file);
  return out;
}

const code = readdirSync(src, { recursive: true, encoding: "utf8" })
  .filter((f) => /\.tsx?$/.test(f))
  .map((f) => ({
    name: f.replaceAll("\\", "/"),
    text: readFileSync(join(src, f), "utf8"),
  }));

// 26/12, Antonio: the menus and the search read every list whole, and with
// long ones the app froze. One way for the lists of today and tomorrow.
describe("the app's lists", () => {
  it("are read a page at a time", () => {
    const found = new Set(code.flatMap((f) => whole(f.text, f.name)));
    expect(
      [...found].sort(),
      "a list read whole: ask it by pages (usePages, pageAsk: src/pages.tsx). One that never grows: say why in tests/pages.whole.json. One read whole no more: take it out of there",
    ).toEqual(Object.keys(allowed).sort());
  }, 30_000); // it parses the whole app: slow on a busy machine

  it("have one way to read on as they scroll", () => {
    const own = code.filter((f) => f.text.includes("new IntersectionObserver"));
    expect(
      own.map((f) => f.name).sort(),
      "a scroll of its own: use PageEnd (src/pages.tsx)",
    ).toEqual(["Media.tsx", "PdfView.tsx", "pages.tsx"]); // the first loads a picture near the sight; the second draws a PDF's pages near the screen
  });

  it("are found when read whole, however written", () => {
    for (const [bad, path] of [
      ['api<X[]>("/v1/things")', "/v1/things"],
      ["api(`/v1/things?project=${id}`)", "/v1/things"],
      ["api(`/v1/things${q}`)", "/v1/things"],
      ["api(`/v1/a/${enc(id)}/b`)", "/v1/a/{}/b"],
      ['const u = "/v1/things"; api(u)', "/v1/things"],
      ["const b = `/v1/a/${id}`; api(`${b}/things`)", "/v1/a/{}/things"],
      ['const b = "/v1/a/" + id; api(b + "/things")', "/v1/a/{}/things"],
      ['api(x ? "/v1/things" : `/v1/a/${id}`)', "/v1/things"],
      ['fetch("/v1/things")', "/v1/things"],
      ["api(`/v1/${kind}`)", "/v1/{}"],
      ['const u = x ? "/v1/things" : "/v1/a/" + id; api(u)', "/v1/things"],
      ['api(x ?? "/v1/things")', "/v1/things"],
      ['api("/v1/things" as string)', "/v1/things"],
      ['api("/v1/usage-limits")', "/v1/usage-limits"],
      // two of one name: each its own
      [
        'function a() { const p = "/v1/things"; api(p) }' +
          'function b() { const p = "/v1/x?limit=9"; api(p) }',
        "/v1/things",
      ],
    ])
      expect(whole(bad), bad).toEqual([path]);
    for (const good of [
      "api(`/v1/things?${pageAsk(ask)}`)",
      "api(`/v1/things?q=${q}&limit=${n}`)",
      "const q = `/v1/things?limit=${n}` + more; response(q)",
      'api("/v1/things", "POST", x)',
      'response("/v1/things", { method: "POST" })',
      "api(`/v1/things/${enc(id)}`)",
      'api("/v1/things/" + enc(id))',
      "api('/v1/things', 'POST', x)",
      'const how = { method: "POST" }; response("/v1/things", how)',
    ])
      expect(whole(good), good).toEqual([]);
  });
});
