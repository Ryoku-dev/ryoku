// ProjectsPanel.qml at 3dd4b8264. The open design is renamed through the store. Deleting it
// first switches to another saved design, so an autosave cannot bring it back.
import { CopyIcon, PencilSimpleIcon, StackIcon, TrashIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { remember } from "../assistant/chats.ts";
import { IconButton } from "../editor/controls.tsx";
import { setName as renameProject } from "../editor/edits.ts";
import { CardCanvas } from "../render/core/canvas.tsx";
import * as core from "../shared/api/core.ts";
import * as api from "../shared/api/flows.ts";
import { useFaceRender } from "../shared/face.ts";
import { tr } from "../shared/i18n.ts";
import type { Project, ProjectEntry } from "../shared/project.ts";
import { ask } from "../shell/dialogs.tsx";
import { store, useStore } from "../store/index.ts";
import { Button } from "../ui/button.tsx";
import { flush, makeDesign, openDesign } from "./design-project.ts";
import { FlowDialog, show } from "./host.tsx";
import { TemplateTile } from "./templates.tsx";

export function openDesigns() {
  show(close => <Designs close={close} />);
}

/** A design as a tile draws it: the open one live, the rest from their kept pictures. */
export function Thumb({ entry, current }: { entry: ProjectEntry; current: boolean }) {
  const host = useRef<HTMLSpanElement>(null);
  const openProject = useStore(s => current ? s.project : null);
  const revision = useStore(s => current ? s.md5 : null);
  const dirty = useStore(s => current && s.dirty);
  const video = useStore(s => current ? s.video : null);
  const [project, setProject] = useState<Project | null>(null);
  const [source, setSource] = useState("");
  useEffect(() => {
    let stopped = false, url = "";
    const observer = new IntersectionObserver(([hit]) => {
      if (!hit.isIntersecting) return;
      observer.disconnect();
      if (current) return;
      void api.thumbLoad(entry.id).then(async png => {
        if (stopped) return;
        if (png) setSource(url = URL.createObjectURL(new Blob([png], { type: "image/png" })));
        else if (entry.thumb) setSource(`studio://project/${entry.id}/thumb.png`);
        else {
          const saved = await api.thumbProject(entry.id);
          if (!stopped) setProject(saved);
        }
      }).catch(() => undefined);
    });
    observer.observe(host.current!);
    return () => { stopped = true; observer.disconnect(); if (url) URL.revokeObjectURL(url); };
  }, [entry.id, current]);
  const data = openProject ?? project;
  // the open design draws live, so its QML face comes from the Hub's render like on Design
  const face = useFaceRender(entry.id, current && !!data?.face, revision);
  return <span ref={host} className="flow-project-image">
    {data && (current || !source) ? <CardCanvas key={`${entry.id}:${revision}:${video?.revision ?? ""}`} className="flow-thumb-card"
      source={{ kind: "design", projectId: entry.id, project: data, face: current ? face : undefined, video: video && {
        cover: `studio://video/cover/${entry.id}.png?v=${video.revision}`, width: video.width, height: video.height,
      } }} seconds={0} onReady={() => {
        const canvas = host.current?.querySelector("canvas");
        // a face design is saved from the Hub's own frame, never from its plate
        if (!canvas || dirty || data.face) return;
        canvas.toBlob(blob => { if (blob) void blob.arrayBuffer().then(bytes => api.thumbSave(entry.id, new Uint8Array(bytes))).catch(() => undefined); });
      }} /> : source ? <img src={source} alt="" /> : <StackIcon aria-hidden="true" />}
  </span>;
}

function Designs({ close }: { close(): void }) {
  const [templates, setTemplates] = useState<api.Template[]>([]);
  const [projects, setProjects] = useState<ProjectEntry[]>([]);
  const [busy, setBusy] = useState(true);
  const [error, setError] = useState("");
  const [rename, setRename] = useState<string | null>(null);
  const [name, setName] = useState("");
  const open = useStore(s => s.id);
  const readOnly = useStore(s => s.readOnly);
  const refresh = async () => setProjects(await core.projects());
  const fail = (error: unknown) => setError(tr("Card Studio could not finish: %1", (error as Error).message));
  useEffect(() => {
    void Promise.all([refresh(), api.templates().then(setTemplates)]).catch(fail).finally(() => setBusy(false));
  }, []);
  async function act(run: () => Promise<void>, editing = true) {
    if (busy || editing && readOnly) return;
    setBusy(true);
    setError("");
    try { await run(); } catch (error) { fail(error); } finally { setBusy(false); }
  }
  function change(event: FormEvent, id: string) {
    event.preventDefault();
    const next = name.trim();
    if (next) void act(async () => {
      if (id === store.id) {
        // refuse before staging, and take the name back if the save still fails
        await flush();
        store.change("name", p => renameProject(p, next));
        try { await flush(); } catch (error) { store.undo(); throw error; }
      }
      else await core.rename(id, next);
      setRename(null);
      await refresh();
    });
  }
  function remove(entry: ProjectEntry) {
    void act(async () => {
      const answer = await ask({ title: tr("Delete %1?", entry.name), body: tr("The design and the pictures you added to it go to the Trash, and you can take them back from there. A design you wear stays as it is."), actions: [tr("Delete"), tr("Cancel")] });
      if (answer !== 0) return;
      await flush();
      if (store.id === entry.id) {
        const other = projects.find(p => p.id !== entry.id && !p.damaged);
        if (other) await openDesign(other.id);
        else await makeDesign();
      }
      await core.remove(entry.id);
      remember(entry.id, []); // its conversation goes with it
      await refresh();
    });
  }
  const create = (options?: Parameters<typeof makeDesign>[0]) => () => void act(async () => { await makeDesign(options); close(); });
  return <FlowDialog title={tr("Designs")} close={close} wide locked={busy} footer={<Button variant="ghost-muted" disabled={busy} onClick={close}>{tr("Close")}</Button>}>
    <div className="flow-actions">
      <Button disabled={busy || !!readOnly} onClick={create()}>{tr("New blank design")}</Button>
      <Button variant="outline" disabled={busy || !!readOnly} onClick={create({ fromWorn: true })}>{tr("Start from my card")}</Button>
    </div>
    {(error || readOnly) && <p role="alert">{error || readOnly}</p>}
    {projects.length > 0 && <><h3>{tr("Yours")}</h3>
      <div className="flow-projects">{projects.map(entry => <article key={entry.id}>
        <button type="button" className="flow-tile" aria-label={tr("Open %1", entry.name)} aria-current={entry.id === open || undefined}
          disabled={busy || entry.damaged} onClick={() => void act(async () => { await openDesign(entry.id); close(); }, false)}>
          <Thumb entry={entry} current={entry.id === open} />
        </button>
        {rename === entry.id ? <form onSubmit={event => change(event, entry.id)}>
          <input aria-label={tr("Design name")} value={name} maxLength={24} disabled={busy} onFocus={event => event.target.select()}
            autoFocus onChange={event => setName(event.target.value)} onKeyDown={event => { if (event.key === "Escape") { event.stopPropagation(); setRename(null); } }} />
        </form> : <h3>{entry.name}</h3>}
        {entry.damaged ? <p>{tr("Its project file is damaged")}</p> : <time>{new Date(entry.updated * 1000).toLocaleDateString()}</time>}
        <div className="flow-actions">
          <IconButton icon={PencilSimpleIcon} label={tr("Rename")} disabled={busy || !!readOnly || entry.damaged} onClick={() => { setName(entry.name); setRename(entry.id); }} />
          <IconButton icon={CopyIcon} label={tr("Duplicate")} disabled={busy || !!readOnly || entry.damaged} onClick={() => void act(async () => { await flush(); await core.duplicate(entry.id); await refresh(); })} />
          <IconButton icon={TrashIcon} label={tr("Delete")} disabled={busy || !!readOnly} onClick={() => remove(entry)} />
        </div>
      </article>)}</div></>}
    {templates.length > 0 && <><h3>{tr("Ready-made, yours to change")}</h3>
      <div className="flow-shelf">{templates.map(template => <TemplateTile key={template.id} template={template} disabled={busy || !!readOnly} choose={create({ template })} />)}</div></>}
  </FlowDialog>;
}
