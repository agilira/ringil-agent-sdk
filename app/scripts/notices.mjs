// notices.mjs: public/THIRD-PARTY-NOTICES.txt, which ships with the app
//
// Usage: node scripts/notices.mjs (after npm ci). The logos' notices
// (scripts/notices-head.txt, by hand), Lucide's, then every package the
// app's bundle may take (npm's production tree), each with its licence's
// text as the package gives it.
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const app = new URL("..", import.meta.url).pathname;
const lucide = `The icons drawn in app/src/icons.tsx follow Lucide (https://lucide.dev).

ISC License. Copyright (c) for portions of Lucide are held by Cole Bemis
2013-2022 as part of Feather (MIT). All other copyright (c) for Lucide are
held by Lucide Contributors 2022.
Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies. THE
SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH
REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY
AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR ANY SPECIAL,
DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER
RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF
CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF OR IN
CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
`;

// carried are the licences of what PDF.js brings and the app ships with it
// (vite.pdf.ts): the Asian writings' tables, the fonts, the pictures'
// readers.
function carried(dir) {
  const shipped = {
    cmaps: /^LICENSE$/,
    standard_fonts: /^LICENSE_/,
    wasm: /^LICENSE_(PDFJS_)?(JBIG2|OPENJPEG)$/,
  };
  return Object.entries(shipped)
    .flatMap(([part, wanted]) =>
      readdirSync(join(dir, part))
        .filter((f) => wanted.test(f))
        .map(
          (f) =>
            `\npdfjs-dist/${part}, ${f}:\n` +
            readFileSync(join(dir, part, f), "utf8").trim() +
            "\n",
        ),
    )
    .join("");
}

const dirs = execFileSync("npm", ["ls", "--omit=dev", "--all", "--parseable"], {
  cwd: app,
  encoding: "utf8",
})
  .split("\n")
  .filter(
    (d) =>
      d && d !== app.replace(/\/$/, "") && existsSync(join(d, "package.json")),
  );
const seen = new Set();
const parts = [];
for (const dir of dirs.sort()) {
  const pkg = JSON.parse(readFileSync(join(dir, "package.json"), "utf8"));
  const id = `${pkg.name}@${pkg.version}`;
  // PDF.js's drawing for Node: installed for no one, never in the app
  if (pkg.name.startsWith("@napi-rs/canvas")) continue;
  if (seen.has(id)) continue;
  seen.add(id);
  const file = readdirSync(dir).find((f) =>
    /^(licen[cs]e|copying|notice)(\.|$)/i.test(f),
  );
  const licence =
    typeof pkg.license === "string"
      ? pkg.license
      : (pkg.license?.type ?? "see the package");
  parts.push(
    `${id} (${licence})\n` +
      (file ? readFileSync(join(dir, file), "utf8").trim() + "\n" : "") +
      (pkg.name === "pdfjs-dist" ? carried(dir) : ""),
  );
}
const head = readFileSync(
  join(app, "scripts", "notices-head.txt"),
  "utf8",
).trim();
writeFileSync(
  join(app, "public", "THIRD-PARTY-NOTICES.txt"),
  [
    head,
    lucide.trim(),
    `Packages in the app (${parts.length}):`,
    ...parts,
  ].join("\n\n" + "-".repeat(72) + "\n\n") + "\n",
);
console.log(parts.length + " packages");
