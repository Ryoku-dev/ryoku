// Your card's profile writes, apart from the IPC envelope (WP10a). Go owns profile.json, the
// picture beside it, and the card record, so this only builds what ryoku-hub runs and asks for a
// publish afterwards. R34: one publish at a time, 3 s after the last change, only while the card
// is online, and with a still of the card only for a custom figure. Pure Node, so the tests run
// it against a fake ryoku-hub on PATH.
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { dirname, join } from "node:path";
import { cardCodeFlags, cardFacts } from "./card-facts.mts";
import { run } from "./hub.mts";
import { xdg } from "./paths.mts";

const DEBOUNCE = 3000;      // Badge.qml's settle timer
const SYNC = 45_000;        // badge sync waits on the card service
const RENDER = 90_000;      // Go draws the sync picture for 60 s of its own

// path=value as `profile set` takes it; the editor only ever writes these shapes
export const PATH = /^[a-zA-Z][a-zA-Z0-9]*(\.[a-zA-Z][a-zA-Z0-9]*)?$/;
const LIST = new Set(["text.epithets", "text.verse"]);

// text.* stays words to Go, so a name may read as a number; everything else is JSON
export function argument(path: string, value: unknown): string {
  if (typeof value === "string" && path.startsWith("text.") && !LIST.has(path)) return `${path}=${value}`;
  return `${path}=${JSON.stringify(value ?? null)}`;
}

// badge status writes this flag and reads it back; it is the only cheap answer to "online"
const online = () => readFile(join(xdg.data(), "ryoku", "badge", "online"), "utf8")
  .then(text => text.trim() === "on", () => false);

// CardShare's "sync" job: the approved design alone, no live wear and no seal
async function syncPicture(): Promise<string> {
  const dir = await mkdtemp(join(xdg.runtime(), "card-studio-sync-"));
  const file = join(dir, "card.png");
  try {
    await run(["cards", "render", "own", "sync", file], { timeout: RENDER });
    return file;
  } catch (error) {
    await rm(dir, { recursive: true, force: true }).catch(() => undefined);
    throw error;
  }
}

export function publisher(log: (why: unknown) => void = () => undefined) {
  let timer: NodeJS.Timeout | undefined, syncing = false, again = false;

  async function publish() {
    if (syncing) return void (again = true);
    syncing = true;
    let picture = "";
    try {
      if (!(await online())) return;
      const hero = await run(["profile", "get", "hero"]).catch(() => null) as { kind?: string } | null;
      picture = hero?.kind === "custom" ? await syncPicture().catch(() => "") : "";
      await run(["badge", "sync", ...cardCodeFlags(await cardFacts()), ...(picture ? ["--picture", picture] : [])], { timeout: SYNC });
    } catch (error) {
      log(error);
    } finally {
      if (picture) await rm(dirname(picture), { recursive: true, force: true }).catch(() => undefined);
      syncing = false;
      if (again) { again = false; schedule(); }
    }
  }

  /** One publish for a run of changes: every call moves the same timer (Badge.qml's scheduleSync). */
  function schedule() {
    clearTimeout(timer);
    timer = setTimeout(() => void publish(), DEBOUNCE);
    timer.unref();
  }
  return { schedule, publish, running: () => syncing };
}

// One publisher for the whole app, and the one way to write the profile: Your card, Back to stock
// and its undo, a received card's picture, and the Badge tab all change what the card shows, so
// each asks for the same debounced publish, as the QML's ProfileStore.onDataChanged does.
export const published = publisher(error => console.error("card-studio: publish:", error));
export async function profileRun(args: string[], options: Parameters<typeof run>[1] = {}) {
  const answer = await run(["profile", ...args], options);
  published.schedule();
  return answer;
}
