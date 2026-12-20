import { fileURLToPath } from "node:url";
import tailwind from "@tailwindcss/vite";
import { defineConfig } from "vite";

// Loaded from studio://app/ (electron/protocol.mts), so every URL stays relative.
export default defineConfig({
  base: "./",
  plugins: [tailwind()],
  resolve: { alias: { "~": fileURLToPath(new URL("./src", import.meta.url)) } },
  // ponytail: one chunk with three.js inside; split when start-up time says so
  build: {
    chunkSizeWarningLimit: 4096,
    // Base UI marks its modules "use client" for React Server Components, which a window has none of
    rollupOptions: { onwarn: (warning, warn) => { if (warning.code !== "MODULE_LEVEL_DIRECTIVE") warn(warning); } },
  },
});
