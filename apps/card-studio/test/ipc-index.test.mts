// Every IPC area file is registered in index.mts, or its calls fail with "No handler registered".
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

test("index.mts registers every ipc area", () => {
  const dir = new URL("../electron/ipc/", import.meta.url);
  const index = readFileSync(new URL("index.mts", dir), "utf8");
  const areas = readdirSync(dir).filter(f => f.endsWith(".mts") && !["index.mts", "context.mts"].includes(f));
  for (const file of areas) {
    const name = file.replace(/\.mts$/, "");
    assert.match(index, new RegExp(`import \\* as ${name} from "\\./${name}\\.mts"`), `${file} is not imported`);
    assert.match(index, new RegExp(`for \\(const area of \\[[^\\]]*\\b${name}\\b`), `${file} is not registered`);
  }
});
