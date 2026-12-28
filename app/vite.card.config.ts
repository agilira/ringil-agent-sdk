import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The reader alone (src/cardpage.tsx), one script and one stylesheet with
// all in them: its page has no network (serve/drawn_text.go).
export default defineConfig({
  plugins: [
    {
      // a document shows a diagram as its text: its megabytes stay out
      name: "no-mermaid",
      enforce: "pre",
      resolveId: (id) => (id === "mermaid" ? "\0mermaid" : undefined),
      load: (id) => (id === "\0mermaid" ? "export default {}" : undefined),
    },
    react(),
  ],
  publicDir: false,
  build: {
    outDir: "dist/card",
    assetsInlineLimit: () => true,
    cssCodeSplit: false,
    chunkSizeWarningLimit: 3000,
    rollupOptions: {
      input: "src/cardpage.tsx",
      output: {
        format: "iife",
        inlineDynamicImports: true,
        entryFileNames: "card.js",
        assetFileNames: "card[extname]",
      },
    },
  },
});
