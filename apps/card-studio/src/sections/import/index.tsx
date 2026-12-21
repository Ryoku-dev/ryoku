// StudioImport.qml at 3dd4b8264. Received prints go to Binder, archives to a new Design;
// neither path turns another person's signed print into an editable project.
import { CardsIcon, DownloadSimpleIcon, ImageIcon, StackIcon, type Icon } from "@phosphor-icons/react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { takeEditable, saveEditable } from "../../flows/archive.ts";
import { openBinder } from "../../flows/binder.tsx";
import { flush, makeDesign, openDesign } from "../../flows/design-project.ts";
import { useFlowOpen } from "../../flows/host.tsx";
import { CardCanvas } from "../../render/core/canvas.tsx";
import { createRenderContext } from "../../render/core/context.ts";
import { loadTemplate } from "../../render/core/harness.ts";
import { scenes } from "../../render/scenes/registry.ts";
import { choose, importProject } from "../../shared/api/flows.ts";
import { tr } from "../../shared/i18n.ts";
import type { Project } from "../../shared/project.ts";
import { useLook } from "../../shell/look.ts";
import { useStore } from "../../store/index.ts";
import { Button } from "../../ui/button.tsx";
import type { Section } from "../registry.ts";
import { tr } from "../../shared/i18n.ts";

function ImportSample() {
  const [project, setProject] = useState<Project | null>(null);
  const [hovered, setHovered] = useState(false);
  const reduced = !!useLook()?.reduceMotion;
  const covered = useFlowOpen();
  useEffect(() => {
    if (scenes.pond) void loadTemplate(createRenderContext(), "pond").then(setProject, () => {});
  }, []);
  const active = hovered && !reduced;
  return <figure className="flow-import-sample" onPointerEnter={() => setHovered(true)} onPointerLeave={() => setHovered(false)}>
    {project && !covered ? <CardCanvas className="flow-sample-card" source={{ kind: "design", projectId: "", project }} playing={active} interactive={!reduced && hovered} />
      : <img src="studio://posters/pond.webp" alt="" />}
    <figcaption>{project && !covered ? tr("Crane Pool · Drag to explore") : tr("Crane Pool · Sample")}</figcaption>
  </figure>;
}

function Block({ title, detail, icon: Glyph, children }: { title: string; detail: string; icon: Icon; children: ReactNode }) {
  return <section className="flow-import-block"><h2><Glyph aria-hidden="true" />{title}</h2><p>{detail}</p><div className="flow-actions">{children}</div></section>;
}

function Import() {
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState("");
  const [failed, setFailed] = useState(false);
  const [wide, setWide] = useState(false);
  const host = useRef<HTMLElement>(null);
  const notice = useRef<HTMLParagraphElement>(null);
  const readOnly = useStore(s => s.readOnly);
  const saving = useStore(s => s.saving);
  const binder = (action?: "file" | "paste") => { if (!busy && !document.querySelector("[aria-modal=true]")) openBinder(action); };
  async function act(job: () => Promise<string | void>) {
    if (busy) return;
    setBusy(true); setStatus(""); setFailed(false);
    try { setStatus(await job() || ""); }
    catch (error) { setFailed(true); setStatus((error as Error).message || tr("The project could not be transferred.")); }
    finally { setBusy(false); }
  }
  const save = () => act(() => saving ? Promise.reject(new Error(tr("Wait for the project to finish loading, then save a copy."))) : saveEditable());
  useEffect(() => {
    const observer = new ResizeObserver(([entry]) => setWide(entry.contentRect.width >= 860 && host.current!.clientHeight >= 500));
    observer.observe(host.current!);
    if (takeEditable()) void save();
    return () => observer.disconnect();
  }, []);
  useEffect(() => { if (status) notice.current?.scrollIntoView({ block: "nearest" }); }, [status]);
  useEffect(() => {
    const shortcut = (event: KeyboardEvent) => {
      if (busy || !(event.ctrlKey || event.metaKey) || document.querySelector("[aria-modal=true]")) return;
      if (event.key.toLowerCase() === "v") { event.preventDefault(); binder("paste"); }
      if (event.key.toLowerCase() === "o") { event.preventDefault(); binder("file"); }
    };
    window.addEventListener("keydown", shortcut);
    return () => window.removeEventListener("keydown", shortcut);
  }, [busy]);

  return <section ref={host} className="flow-place flow-import" aria-label={tr("Import")} data-wide={wide || undefined}>
    {wide && <ImportSample />}
    <div className="flow-import-options" onFocus={event => event.target.scrollIntoView({ block: "nearest" })}>
      <Block title={tr("Play a card")} icon={CardsIcon} detail={tr("Paste or open the original PNG or GIF to play it in Binder. Older .ryokucard files still work.")}>
        <Button size="compact" disabled={busy} onClick={() => binder("paste")}>{tr("Paste a card")}</Button>
        <Button size="compact" variant="outline" disabled={busy} onClick={() => binder("file")}>{tr("Open a card")}</Button>
        <Button size="compact" variant="ghost-muted" disabled={busy} onClick={() => binder()}>{tr("Binder")}</Button>
      </Block>
      <Block title={tr("Editable projects")} icon={StackIcon} detail={tr("Open a .ryokuproject as a new design. Copies include images, motion and hidden layers up to 32 MB. Projects with QML stay local.")}>
        <Button size="compact" variant="outline" disabled={busy || !!readOnly} onClick={() => void act(async () => {
          const file = await choose("archive", tr("Open a .ryokuproject file"));
          if (!file) return;
          await flush();
          const { id } = await importProject(file);
          await openDesign(id);
        })}>{tr("Open project")}</Button>
        <Button size="compact" variant="outline" disabled={busy} onClick={() => void save()}>{tr("Save editable copy")}</Button>
      </Block>
      <Block title={tr("Your artwork")} icon={ImageIcon} detail={tr("Start a new canvas with a picture, GIF, SVG or Aseprite file.")}>
        <Button size="compact" variant="outline" disabled={busy || !!readOnly} onClick={() => void act(async () => {
          const picture = await choose("artwork", tr("Start with a picture or GIF"));
          if (picture) await makeDesign({ picture });
        })}>{tr("Add artwork")}</Button>
      </Block>
      {status && <p ref={notice} role={failed ? "alert" : "status"}>{status}</p>}
    </div>
  </section>;
}

export default { id: "import", aliases: [], get title() { return tr("Import"); }, icon: DownloadSimpleIcon, order: 3, Component: Import } satisfies Section;
