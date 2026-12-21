// TradingCard.qml at 1f47947a0. Badge status can reach the network and
// change private wear. Read it once at startup and after wear, never on a tick.
import { app } from "electron";
import { watchFile, unwatchFile } from "node:fs";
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

  async function readProfile() {
    const [facts, profile, media, worn] = await Promise.all([
      cardFacts(), run(["profile", "get"]), run(["media", "current"], { timeout: 195_000 }).catch(() => ({})),
      studio("worn").catch(() => ({ live: null })),
    ]);
    const argv = ["profile", "code", ...cardCodeFlags(facts)];
    const [code, designCode] = await Promise.all([run(argv).catch(() => null), run([...argv, "--design"]).catch(() => null)]);
    return { facts, profile, media, worn, code, designCode };
  }

  let current: Awaited<ReturnType<typeof readProfile>> | undefined;
  const snapshot = () => current && { ...current, badge, facts: { ...current.facts, upSeconds: Math.floor(uptime()) } };
  let pending: Promise<void> | undefined;
  function refresh() {
    const own = ++generation;
    pending = readProfile().then(value => {
      if (own !== generation) return pending;
      currentMedia(value.media as Parameters<typeof currentMedia>[0]);
      current = value;
      notify();
    }).finally(() => { if (own === generation) pending = undefined; });
    return pending;
  }

  let timer: NodeJS.Timeout | undefined;
  function changed() {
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
  ctx.handle("studio:card:list", async () => {
    const list = await run(["cards", "list"], { timeout: 45_000 }) as { cards: Parameters<typeof listedCards>[0] };
    list.cards ??= [];
    listedCards(list.cards);
    return list;
  });
}
