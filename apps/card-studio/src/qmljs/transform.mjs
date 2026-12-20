// The Hub's QML JavaScript as ES modules (design.md R3), shared by the Vite plugin in
// vite.config.ts and the Node hook in hook.mjs, so the app and its tests run the Hub's own files
// from this desktop tree. Every line keeps its number: an error points at the Hub file's line.
import { fileURLToPath } from "node:url";
import { parseAst } from "vite";

export const hub = fileURLToPath(new URL("../../../../ryoku/hub/quickshell/", import.meta.url));

// the file an `@hub/<path>` import names, or null for any other import
export function hubFile(specifier) {
  return specifier.startsWith("@hub/") ? hub + specifier.slice(5) : null;
}

// every Qt call the Hub's plain JS makes; vectors arrive as plain objects
const qt = {
  vector3d: "(x, y, z) => ({ x, y, z })",
  vector4d: "(x, y, z, w) => ({ x, y, z, w })",
};

export function toModule(source, file) {
  const code = source
    .replace(/^\.pragma library.*$/m, "")
    .replace(/^\.import "([^"]+)" as (\w+).*$/gm, 'import * as $2 from "./$1";');
  let ast;
  try {
    ast = parseAst(code);
  } catch (error) {
    throw new Error(`${file}: ${error.message}`, { cause: error });
  }
  const names = new Set();
  for (const node of ast.body) {
    if (node.type === "FunctionDeclaration" || node.type === "ClassDeclaration") names.add(node.id.name);
    for (const { id } of node.type === "VariableDeclaration" ? node.declarations : []) {
      if (id.type !== "Identifier") throw new Error(`${file}: a top-level ${id.type} has no export here`);
      names.add(id.name);
    }
  }
  const uses = new Set();
  (function walk(node) {
    if (node?.type === "MemberExpression" && node.object.name === "Qt") uses.add(node.property.name);
    if (node && typeof node === "object") Object.values(node).forEach(walk);
  })(ast);
  for (const name of uses) if (!qt[name]) throw new Error(`${file}: Qt.${name} has no shim`);
  const shim = uses.size ? `const Qt = { ${[...uses].map(name => `${name}: ${qt[name]}`).join(", ")} }; ` : "";
  return shim + code + (names.size ? `\nexport { ${[...names].join(", ")} };\n` : "");
}
