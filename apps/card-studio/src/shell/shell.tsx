// The window: the rail of places, the section it shows, toasts and questions. It follows deep
// links (studio:app:open), outside edits (studio:project:changed) and quitting (studio:app:quit).
import { DirectionProvider } from "@base-ui/react/direction-provider";
import { CardsIcon } from "@phosphor-icons/react";
import { useEffect } from "react";
import { startDesign } from "../flows/design-project.ts";
import { openShare } from "../flows/share.tsx";
import { finish as finishMusic } from "../flows/music/index.tsx";
import { finish as finishVideo } from "../flows/video/index.tsx";
import { AssistantSidebar, AssistantToggle } from "../assistant/index.tsx";
import { sectionFor, sections } from "../sections/registry.ts";
import * as core from "../shared/api/core.ts";
import * as shared from "../shared/api/share.ts";
import { listen } from "../shared/bridge.ts";
import { tr, useWords, wordsDir } from "../shared/i18n.ts";
import { checkSchema } from "../shared/limits.ts";
import { store } from "../store/index.ts";
import { Button } from "../ui/button";
import { TooltipProvider } from "../ui/tooltip";
import { ask, DialogHost } from "./dialogs.tsx";
import { followLook } from "./look.ts";
import { planOpen } from "./open-target.ts";
import { finishMedia } from "./quit.ts";
import { RyokuMark } from "./mark.tsx";
import { railTarget } from "./rail.ts";
import { navigate, useRoute } from "./router.ts";
import { toast, Toasts } from "./toasts.tsx";

declare global {
  // scripts/shot.mjs waits for one of these
  interface Window { __harnessReady?: boolean; __harnessError?: string; __harnessInfo?: unknown }
}

const fail = (error: Error) => toast(error.message, { error: true });

function go({ section, project }: core.Target) {
  const plan = planOpen(section, project, store.id);
  navigate(plan.place);
  // the open design is saved first; when it cannot be, it stays open and the reason shows
  if (plan.load) store.open(plan.load).then(() => { if (plan.share) openShare(store); }, fail);
  else if (plan.share) openShare(store);
  else if (plan.start) startDesign().catch(fail);
}

// A click on the rail: Share is the design's share dialog when the open or worn design has a video (G30)
async function railTo(place: string) {
  const target = await railTarget(place, { open: { id: store.id, video: !!store.video }, worn: shared.state });
  if (target.project) go(target);
  else navigate(place, true);
}

// Quit waits for the design to reach the disk, then for the Video and Music dialogs' jobs; when it cannot, the person chooses. A conflict
// or a deleted design offers the copy (R21), never an export.
async function quit() {
  for (;;) {
    const reason = await store.flush().then(() => null, (error: Error) => error.message);
    if (reason === null) {
      await finishMedia([finishVideo, finishMusic]);
      return core.quitReady(true);
    }
    const copy = !!store.conflict;
    const choice = await ask({
      title: tr("Your latest changes are not saved"),
      body: reason,
      actions: [copy ? (store.conflict?.gone ? tr("Save as a new design") : tr("Save mine as a copy")) : tr("Try again"), tr("Quit without saving"), tr("Keep open")],
    });
    if (choice === 1) return core.quitReady(true);
    if (choice !== 0) return core.quitReady(false);
    if (copy) await store.resolve("copy").catch(fail);
  }
}

export function Shell() {
  const route = useRoute();
  useWords(); // a language change redraws every word
  useEffect(() => {
    const stops: (() => void)[] = [];
    void (async () => {
      stops.push(await followLook());
      stops.push(listen<core.Target>("studio:app:open", go));
      // the open design's project.json changed, stopped validating or went (R20, R21)
      stops.push(listen<core.ProjectChanged>("studio:project:changed", event => store.disk(event)));
      stops.push(listen("studio:app:quit", () => void quit().catch(fail)));
      const first = await core.ready();
      go({ ...first, section: first.section || "create" });
      core.schema().then(schema => {
        const problems = checkSchema(schema);
        if (problems.length) toast(tr("This ryoku-hub does not match Card Studio (%1). Run ryoku update.", problems[0]), { error: true });
      }, fail);
      // every face now, so no text waits invisible for its font (font-display: block)
      await Promise.all(Array.from(document.fonts, face => face.load().catch(() => undefined)));
      requestAnimationFrame(() => requestAnimationFrame(() => { window.__harnessReady = true; }));
    })().catch(error => {
      window.__harnessError = String(error?.message ?? error);
      fail(error);
    });
    return () => { for (const stop of stops) stop(); };
  }, []);

  const current = route ? sectionFor(route) : null;
  // Base UI reads the direction from here, not from dir: popups at inline-end and arrow keys follow it
  return <DirectionProvider direction={wordsDir()}><TooltipProvider delay={400}>
    <div className="app-shell" dir={wordsDir()}>
      <nav className="activity-rail" aria-label={tr("Places")}>
        <Button className="rail-mark" variant="ghost-muted" size="icon" title={tr("Create")} aria-label={tr("Create")} tooltipSide="inline-end"
          onClick={() => navigate("create", true)}><RyokuMark /></Button>
        {sections.filter(section => section.order >= 0).map(section => (
          <Button key={section.id} className="rail-action" variant="ghost-muted" size="icon" title={section.title}
            tooltipSide="inline-end" aria-current={(current?.id === "resources" ? "design" : current?.id) === section.id ? "page" : undefined} onClick={() => void railTo(section.id).catch(fail)}>
            <section.icon weight="fill" />
            <span>{section.title}</span>
          </Button>
        ))}
        <Button className="rail-action rail-end" variant="ghost-muted" size="icon" title={tr("Classic card")} tooltipSide="inline-end"
          onClick={() => core.openClassic("picture").catch(fail)}>
          <CardsIcon weight="fill" />
          <span>{tr("Classic")}</span>
        </Button>
        <AssistantToggle />
      </nav>
      <main className="section">{current && <current.Component />}</main>
      <AssistantSidebar store={store} />
    </div>
    <Toasts />
    <DialogHost />
  </TooltipProvider></DirectionProvider>;
}
