// The window: the rail of places, the section it shows, toasts and questions. It follows deep
// links (studio:app:open), outside edits (studio:project:changed) and quitting (studio:app:quit).
import { DirectionProvider } from "@base-ui/react/direction-provider";
import { useEffect } from "react";
import { startDesign } from "../flows/design-project.ts";
import { Arrivals, dropped } from "../flows/arrivals.tsx";
import { openShare, shareWorn } from "../flows/share.tsx";
import { finish as finishMusic } from "../flows/music/index.tsx";
import { finish as finishVideo } from "../flows/video/index.tsx";
import { AssistantSidebar, AssistantToggle } from "../assistant/index.tsx";
import { pick } from "../sections/binder/state.ts";
import { sectionFor, sections } from "../sections/registry.ts";
import * as core from "../shared/api/core.ts";
import { listen } from "../shared/bridge.ts";
import { tr, useWords, wordsDir } from "../shared/i18n.ts";
import { checkSchema } from "../shared/limits.ts";
import { store } from "../store/index.ts";
import { Button } from "../ui/button";
import { TooltipProvider } from "../ui/tooltip";
import { ask, DialogHost } from "./dialogs.tsx";
import { followLook } from "./look.ts";
import { planOpen } from "./open-target.ts";
import { runQuit } from "./quit.ts";
import { RyokuMark } from "./mark.tsx";
import { navigate, useRoute } from "./router.ts";
import { toast, Toasts } from "./toasts.tsx";

declare global {
  // scripts/shot.mjs waits for one of these
  interface Window { __harnessReady?: boolean; __harnessError?: string; __harnessInfo?: unknown }
}

const fail = (error: Error) => toast(error.message, { error: true });

function go({ section, project, files }: core.Target) {
  const plan = planOpen(section, project, store.id);
  if (plan.place === "binder") pick(null); // every card, not the last one looked at
  navigate(plan.place, true);
  // the open design is saved first; when it cannot be, it stays open and the reason shows
  if (plan.share) (project ? openShare(project) : shareWorn()).catch(fail);
  else if (plan.load) store.open(plan.load).catch(fail);
  else if (plan.start) startDesign().catch(fail);
  if (files?.length) dropped([]).catch(fail); // opened in a file manager: main holds them like a drop
}

// Quit waits for the design to reach the disk, then for the Video and Music dialogs' jobs; when it cannot, the person chooses. A conflict
// or a deleted design offers the copy (R21), never an export.
function quit() {
  return runQuit({
    flush: () => store.flush(),
    finish: [finishVideo, finishMusic],
    quitReady: core.quitReady,
    ask: async reason => {
      const copy = !!store.conflict;
      // main's watchdog waits while the question is on screen
      await core.quitAsking(true).catch(() => undefined);
      try {
        return await ask({
          title: tr("Your latest changes are not saved"),
          body: reason,
          actions: [copy ? (store.conflict?.gone ? tr("Save as a new design") : tr("Save mine as a copy")) : tr("Try again"), tr("Quit without saving"), tr("Keep open")],
        });
      } finally {
        await core.quitAsking(false).catch(() => undefined);
      }
    },
    retry: async () => {
      if (store.conflict) await store.resolve("copy").catch(fail);
    },
  });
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
            tooltipSide="inline-end" aria-current={(current?.id === "resources" ? "design" : current?.id) === section.id ? "page" : undefined} onClick={() => go({ section: section.id, project: null })}>
            <section.icon weight="fill" />
            <span>{section.title}</span>
          </Button>
        ))}
        <AssistantToggle />
      </nav>
      <main className="section">{current && <current.Component />}</main>
      <AssistantSidebar store={store} />
    </div>
    <Arrivals />
    <Toasts />
    <DialogHost />
  </TooltipProvider></DirectionProvider>;
}
