import { readdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import type { Plugin } from "vite";

const from = dirname(
  createRequire(import.meta.url).resolve("pdfjs-dist/package.json"),
);

// pdfFiles are the files PDF.js asks for as it draws, by their address:
// the Asian writings' tables, the fonts a PDF names and does not carry,
// and the readers of JPEG 2000 and JBIG2 pictures in JavaScript (the
// app's policy lets no WebAssembly run). Their licences are in the
// third parties' notices (scripts/notices.mjs).
function pdfFiles(): Map<string, string> {
  const files = new Map<string, string>();
  const take = (dir: string, wanted: RegExp) => {
    for (const f of readdirSync(join(from, dir)))
      if (wanted.test(f)) files.set(`pdfjs/${dir}/${f}`, join(from, dir, f));
  };
  take("cmaps", /\.bcmap$/);
  take("standard_fonts", /\.(pfb|ttf)$/);
  take("wasm", /_nowasm_fallback\.js$/);
  return files;
}

// pdfAssets puts them beside the app's, built or served while developing.
export function pdfAssets(): Plugin {
  return {
    name: "ringil-pdf-assets",
    generateBundle() {
      for (const [fileName, path] of pdfFiles())
        this.emitFile({ type: "asset", fileName, source: readFileSync(path) });
    },
    configureServer(server) {
      const files = pdfFiles();
      server.middlewares.use((req, res, next) => {
        const path = files.get((req.url ?? "").split("?")[0].slice(1));
        if (!path) return next();
        if (path.endsWith(".js"))
          res.setHeader("Content-Type", "text/javascript");
        res.end(readFileSync(path));
      });
    },
  };
}
