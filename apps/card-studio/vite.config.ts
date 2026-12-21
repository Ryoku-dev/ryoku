import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import tailwind from "@tailwindcss/vite";
import { defineConfig, type Plugin } from "vite";
import { hub, hubFile, toModule } from "./src/qmljs/transform.mjs";

// `@hub/<path>` is the Hub's own ryoku/hub/quickshell/<path> in this tree, as a module (src/qmljs)
const hubJs: Plugin = {
  name: "ryoku-hub-js",
  enforce: "pre",
  resolveId: id => hubFile(id),
  transform: (code, id) => (id.startsWith(hub) && id.endsWith(".js") ? { code: toModule(code, id), map: null } : null),
};

// Loaded from studio://app/ (electron/protocol.mts), so every URL stays relative.
export default defineConfig({
  base: "./",
  // node_modules is shared between worktrees, so each keeps its own cache
  cacheDir: ".vite",
  plugins: [hubJs, tailwind()],
  resolve: { alias: { "~": fileURLToPath(new URL("./src", import.meta.url)) } },
  // the dev server's dependency scan reads each source with esbuild, past the plugin above
  optimizeDeps: {
    esbuildOptions: {
      plugins: [{
        name: "ryoku-hub-js",
        setup: build => build.onLoad({ filter: /\.js$/ }, ({ path }) =>
          path.startsWith(hub) ? { contents: toModule(readFileSync(path, "utf8"), path), loader: "js" } : undefined),
      }],
    },
  },
  // ponytail: one chunk with three.js inside; split when start-up time says so
  build: {
    chunkSizeWarningLimit: 4096,
    // Base UI marks its modules "use client" for React Server Components, which a window has none of
    rollupOptions: { onwarn: (warning, warn) => { if (warning.code !== "MODULE_LEVEL_DIRECTIVE") warn(warning); } },
  },
});
