// `node --import ./src/qmljs/hook.mjs` (the test script): `@hub/` imports, and the imports
// between Hub files, load through the same transform as the Vite build.
import { readFileSync } from "node:fs";
import { registerHooks } from "node:module";
import { fileURLToPath, pathToFileURL } from "node:url";
import { hub, hubFile, toModule } from "./transform.mjs";

const root = pathToFileURL(hub).href;

registerHooks({
  resolve(specifier, context, nextResolve) {
    const file = hubFile(specifier);
    return file ? { url: pathToFileURL(file).href, shortCircuit: true } : nextResolve(specifier, context);
  },
  load(url, context, nextLoad) {
    if (!url.startsWith(root) || !url.endsWith(".js")) return nextLoad(url, context);
    const file = fileURLToPath(url);
    return { format: "module", source: toModule(readFileSync(file, "utf8"), file), shortCircuit: true };
  },
});
