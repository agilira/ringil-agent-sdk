import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import { pdfAssets } from "./vite.pdf";
export default defineConfig({
  plugins: [react(), pdfAssets()],
  test: { environment: "node", include: ["tests/**/*.test.{ts,tsx}"] },
  // the actions' list is the program's too (src/actions.ts)
  server: { fs: { allow: [".", "../cmd/ringil/appactions.json"] } },
  build: { chunkSizeWarningLimit: 1500 },
});
