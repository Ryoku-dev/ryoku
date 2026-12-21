// The window: the rail of places, the section it shows, toasts and questions. It follows deep
// links (studio:app:open), outside edits (studio:project:changed) and quitting (studio:app:quit).
import { DirectionProvider } from "@base-ui/react/direction-provider";
import { CardsIcon } from "@phosphor-icons/react";
import { useEffect } from "react";
import { AssistantSidebar, AssistantToggle, asProjectStore } from "../assistant/index.tsx";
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
import { navigate, useRoute } from "./router.ts";
import { toast, Toasts } from "./toasts.tsx";

declare global {
  // scripts/shot.mjs waits for one of these
  interface Window { __harnessReady?: boolean; __harnessError?: string; __harnessInfo?: unknown }
}

const fail = (error: Error) => toast(error.message, { error: true });

function go({ section, project }: core.Target) {
  navigate(section);
  if (project) store.open(project).then(ok => { if (!ok) toast(tr("The open design could not be saved, so it stays open.")); }, fail);
}

// Quit waits for the design to reach the disk; when it cannot, the person chooses.
async function quit() {
  let saved = await store.flush();
  if (!saved && !store.snapshot().error) saved = await store.flush();
  while (!saved) {
    const choice = await ask({
      title: tr("Your latest changes are not saved"),
      body: store.snapshot().error ?? undefined,
      actions: [tr("Try again"), tr("Quit without saving"), tr("Keep open")],
    });
    if (choice === 0) saved = await store.flush();
    else if (choice === 1) break;
    else return core.quitReady(false);
  }
  return core.quitReady(true);
}

export function Shell() {
  const route = useRoute();
  useWords(); // a language change redraws every word
  useEffect(() => {
    const stops: (() => void)[] = [];
    void (async () => {
      stops.push(await followLook());
      stops.push(listen<core.Target>("studio:app:open", go));
      stops.push(listen<core.ProjectChanged>("studio:project:changed", ({ id, md5 }) => {
        if (id === store.snapshot().id) store.outside(md5 ?? "").catch(fail); // WP6 replaces this store (R20, R21)
      }));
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
        {sections.filter(section => section.order >= 0).map(section => (
          <Button key={section.id} className="rail-action" variant="ghost-muted" size="icon" title={section.title}
            tooltipSide="inline-end" aria-current={current?.id === section.id ? "page" : undefined} onClick={() => navigate(section.id)}>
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
      <AssistantSidebar store={asProjectStore(store)} />
    </div>
    <Toasts />
    <DialogHost />
  </TooltipProvider></DirectionProvider>;
}
