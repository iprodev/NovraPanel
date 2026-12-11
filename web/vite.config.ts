// SPDX-License-Identifier: AGPL-3.0-or-later
import { writeFileSync } from "node:fs";
import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";

// dist/.keep is in the repository, so that the program builds before the
// page is; emptying dist takes it, and it is put back.
const keep: Plugin = {
  name: "keep",
  closeBundle() {
    writeFileSync("dist/.keep", "");
  },
};

// The page is built into dist, which the Go program embeds. Nothing is
// inlined: the panel's Content-Security-Policy allows its own files alone.
export default defineConfig({
  plugins: [react(), keep],
  // Relative, so that the page works under the secret path the panel
  // serves it at.
  base: "./",
  build: {
    outDir: "dist",
    emptyOutDir: true,
    assetsInlineLimit: 0,
    chunkSizeWarningLimit: 700,
  },
  server: {
    proxy: { "/api": "http://127.0.0.1:7080" },
  },
});
