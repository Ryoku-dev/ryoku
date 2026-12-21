// TradingCard.qml at 1f47947a0. Badge status can reach the network and
// change private wear. Read it once at startup and after wear, never on a tick.
import { app } from "electron";
import { watchFile, unwatchFile, type Stats } from "node:fs";
import { uptime } from "node:os";
import { join } from "node:path";
import { cardCodeFlags, cardFacts } from "../card-facts.mts";
import { badgePacks, currentMedia, listedCards } from "../card-protocol.mts";
import { run, studio } from "../hub.mts";
import { xdg } from "../paths.mts";
import type { Context } from "./context.mts";

export function register(ctx: Context): void {
  let badge: unknown = null;
  let badgeRead: Promise<void> | undefined;
  let generation = 0;
  const notify = () => ctx.send("studio:card:changed", snapshot());

  function readBadge() {
    badgeRead ??= run(["badge", "status"], { timeout: 45_000 }).then(status => {
      badgePacks(status as Parameters<typeof badgePacks>[0]);
      badge = status;
      if (current) notify();
    }).finally(() => { badgeRead = undefined; });
    return badgeRead;
  }

  // ProfileStore.qml reads an unreadable profile.json as an empty one
  async function readProfile() {
    const [facts, profile, worn] = await Promise.all([
      cardFacts(), run(["profile", "get"]).catch(() => ({})), studio("worn").catch(() => ({ live: null })),
    ]);
    const argv = ["profile", "code", ...cardCodeFlags(facts)];
    const [code, designCode] = await Promise.all([run(argv).catch(() => null), run([...argv, "--design"]).catch(() => null)]);
    return { facts, profile: profile as { hero?: { kind?: string; source?: string } }, worn, code, designCode };
  }

  let current: Awaited<ReturnType<typeof readProfile>> | undefined;
  const snapshot = () => current && { ...current, media, badge, facts: { ...current.facts, upSeconds: Math.floor(uptime()) } };
  let pending: Promise<void> | undefined;
  function refresh() {
    const own = ++generation;
    pending = readProfile().then(value => {
      if (own !== generation) return pending;
      current = value;
      const hero = value.profile.hero;
      const source = hero?.kind === "custom" ? String(hero.source || "") : "";
      if (source === wanted) return notify();
      wanted = source;
      watchPicture();
      inspect();
    }).finally(() => { if (own === generation) pending = undefined; });
    return pending;
  }

  // CardMedia.qml: one media current at a time. A new request clears the
  // picture and waits for a running one, and only the newest answer for the
  // picture still asked for counts. ProfileStore asks again when it changes.
  let media: Parameters<typeof currentMedia>[0] & { source?: string } = {};
  let wanted = "", asked = 0, busy = false, queued = false, picture = "";
  function inspect() {
    const own = ++asked;
    currentMedia(media = {});
    if (current) notify();
    if (busy) return void (queued = true);
    if (!wanted) return;
    busy = true;
    queued = false;
    void run(["media", "current"], { timeout: 35_000 }).catch(() => null).then(answer => {
      busy = false;
      const checked = answer as typeof media | null;
      if (own === asked && checked?.source === wanted && /^[0-9a-f]{64}$/.test(String(checked.digest))) {
        currentMedia(media = checked);
        notify();
      }
      if (queued) inspect();
    });
  }
  function watchPicture() {
    if (picture) unwatchFile(picture, replaced);
    picture = /^[a-z0-9_-]+\.[a-z0-9]+$/.test(wanted) ? join(xdg.config(), "ryoku", "profile", wanted) : "";
    if (picture) watchFile(picture, { interval: 500, persistent: false }, replaced);
  }
  // watchFile also calls once for a file that is missing from the start
  const existed = (now: Stats, before: Stats) => !!(now.mtimeMs || before.mtimeMs);
  const replaced = (now: Stats, before: Stats) => { if (existed(now, before)) inspect(); };

  let timer: NodeJS.Timeout | undefined;
  function changed(now: Stats, before: Stats) {
    if (!existed(now, before)) return;
    clearTimeout(timer);
    timer = setTimeout(() => { void refresh().catch(() => {}); }, 400);
  }
  const profile = join(xdg.config(), "ryoku", "profile.json");
  const worn = join(xdg.data(), "ryoku", "card-studio", "worn.json");
  watchFile(profile, { interval: 500, persistent: false }, changed);
  watchFile(worn, { interval: 500, persistent: false }, changed);
  const tick = setInterval(() => { if (current) notify(); }, 60_000).unref();
  app.once("will-quit", () => {
    clearInterval(tick);
    clearTimeout(timer);
    unwatchFile(profile, changed);
    unwatchFile(worn, changed);
    if (picture) unwatchFile(picture, replaced);
  });
  void readBadge().catch(() => {});
  ctx.handle("studio:card:profile", async () => {
    if (!current || pending) await (pending ?? refresh());
    return snapshot();
  });
  ctx.handle("studio:card:after-wear", async () => {
    await badgeRead?.catch(() => {});
    await Promise.all([readBadge(), refresh()]);
    return snapshot();
  });
  // an older list that lands last must not replace the served pictures
  let lists = 0, listed = 0;
  ctx.handle("studio:card:list", async () => {
    const own = ++lists;
    const list = await run(["cards", "list"], { timeout: 45_000 }) as { cards: Parameters<typeof listedCards>[0] };
    list.cards ??= [];
    if (own > listed) {
      listed = own;
      listedCards(list.cards);
    }
    return list;
  });
}
