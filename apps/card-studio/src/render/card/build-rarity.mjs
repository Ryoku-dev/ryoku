// Ship the main process the same Hub module as the renderer. Only the
// build machine has the desktop checkout and Vite's JavaScript parser.
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { hubFile, toModule } from "../../qmljs/transform.mjs";

const source = hubFile("@hub/registry/rarity.js");
writeFileSync(join(process.argv[2] || "dist-electron", "card-rarity.mjs"), toModule(readFileSync(source, "utf8"), source));
