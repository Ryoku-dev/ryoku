// Where a launch, a second launch or the shell bus asks Card Studio to open.

// The places of ryoku/shell/ipc/control.go studioSection; anything else becomes design there too.
export const SECTIONS = ["create", "current", "assistant", "binder", "import", "design", "resources", "picture", "adjust",
  "words", "layout", "badge", "share"] as const;
const PROJECT = /^[0-9a-f]{12}$/;

// section "" keeps the one the window shows (a cold start shows create)
// files are cards and designs opened from a file manager
export interface Target { section: string; project: string | null; files?: string[] }

const OPENS = /^\/.*\.(ryocard|ryokucard|ryokuproject)$/is;
const filesOf = (names: readonly unknown[]) => names.filter((name): name is string => typeof name === "string" && OPENS.test(name)).slice(0, 8);

export function section(name: string): string {
  return name === "" || (SECTIONS as readonly string[]).includes(name) ? name : "design";
}

// "", "design" or "design/0123456789ab": what the daemon's studio.open(section) carries
export function parseOpen(arg: unknown): Target {
  if (typeof arg !== "string" || arg.length > 64) return { section: "", project: null };
  const slash = arg.indexOf("/");
  const id = slash < 0 ? "" : arg.slice(slash + 1);
  return { section: section(slash < 0 ? arg : arg.slice(0, slash)), project: PROJECT.test(id) ? id : null };
}

function flag(argv: readonly string[], name: string): string | undefined {
  const at = argv.indexOf(name);
  const value = at >= 0 ? argv[at + 1] : argv.find(arg => arg.startsWith(name + "="))?.slice(name.length + 1);
  return value === undefined || value.startsWith("-") ? undefined : value;
}

// --section <s> [--project <12hex>] [files], with = also allowed and <s> also in the section/<12hex> form
export function argvTarget(argv: readonly string[]): Target {
  const target = parseOpen(flag(argv, "--section") ?? "");
  const project = flag(argv, "--project");
  if (project !== undefined && PROJECT.test(project)) target.project = project;
  const files = filesOf(argv);
  return files.length ? { ...target, files } : target;
}

// a second launch sends its target as additionalData; check it like any other input
export function checkTarget(value: unknown): Target | null {
  if (!value || typeof value !== "object") return null;
  const { section: name, project, files } = value as Record<string, unknown>;
  if (typeof name !== "string" || (project !== null && (typeof project !== "string" || !PROJECT.test(project)))) return null;
  const opened = Array.isArray(files) ? filesOf(files) : [];
  return { section: section(name), project: project as string | null, ...opened.length ? { files: opened } : {} };
}
