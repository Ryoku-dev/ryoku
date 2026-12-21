// `node --import ./src/qmljs/hook.mjs` (the test script): `@hub/` imports, and the imports
// between Hub files, load through the same transform as the Vite build. A Hub file imported
// with `?raw` (Moonfang's shaders) is its text, as Vite gives it.
import { readFileSync } from "node:fs";
import { registerHooks } from "node:module";
import { fileURLToPath, pathToFileURL } from "node:url";
import { hub, hubFile, toModule } from "./transform.mjs";

const root = pathToFileURL(hub).href;

registerHooks({
  resolve(specifier, context, nextResolve) {
    const file = hubFile(specifier);
    if (!file) return nextResolve(specifier, context);
    const [path, query] = file.split("?");
    return { url: pathToFileURL(path).href + (query === undefined ? "" : "?" + query), shortCircuit: true };
  },
  load(url, context, nextLoad) {
    if (!url.startsWith(root)) return nextLoad(url, context);
    const file = fileURLToPath(url);
    if (url.endsWith("?raw")) return { format: "module", source: `export default ${JSON.stringify(readFileSync(file, "utf8"))};`, shortCircuit: true };
    if (!url.endsWith(".js")) return nextLoad(url, context);
    return { format: "module", source: toModule(readFileSync(file, "utf8"), file), shortCircuit: true };
  },
});
