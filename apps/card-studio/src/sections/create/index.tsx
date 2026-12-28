// Where a card starts: a blank canvas, a picture or a file, words for the AI chat, a design of the
// person's own, or one that ships with Ryoku. Browsing only reads the shipped ones; nothing is made
// before a press that says so.
import { ArrowCounterClockwiseIcon, ArrowUpIcon, FolderOpenIcon, ImageSquareIcon, PauseIcon, PlayIcon, PlusCircleIcon, SelectionBackgroundIcon, SparkleIcon, type Icon } from "@phosphor-icons/react";
import { useEffect, useState, type FormEvent } from "react";
import { askFor } from "../../assistant/index.tsx";
import { IconButton, Segmented } from "../../editor/controls.tsx";
import { chosen } from "../../flows/arrivals.tsx";
import { projects } from "../../shared/api/core.ts";
import { choose, templates, type Template } from "../../shared/api/flows.ts";
import { tr } from "../../shared/i18n.ts";
import type { Project, ProjectEntry } from "../../shared/project.ts";
import { useLook } from "../../shell/look.ts";
import { store, useStore } from "../../store/index.ts";
import { Button } from "../../ui/button.tsx";
import { createRenderContext } from "../../render/core/context.ts";
import { loadTemplate } from "../../render/core/harness.ts";
import { CardCanvas } from "../../render/core/canvas.tsx";
import { makeDesign, openDesign } from "../../flows/design-project.ts";
import { openDesigns, Thumb } from "../../flows/designs.tsx";
import { TemplateTile } from "../../flows/templates.tsx";
import type { Section } from "../registry.ts";

const collections = {
  playable: ["dragon", "tidepool", "pond", "garden", "ascii", "press", "mesh", "aurora", "cosmos", "city"],
  loops: ["fox", "morph", "puppet", "neon", "orbit", "frost", "oni"],
  classic: ["plain", "paper", "crest", "root", "oni", "frost", "neon", "orbit"],
};
type Category = keyof typeof collections;

function hint(id: string, category: Category) {
  const hints: Record<string, string> = {
    dragon: tr("Drag sideways to circle the dragon in 3D. Drag vertically to look down from above or return to its side. Watch it breathe and glance around on its own."),
    tidepool: tr("Drag the current through a school of jellyfish. Tap to send a pulse of light."),
    garden: tr("Tug the branches. Add your Aseprite frames and tune the wind and falling leaves."),
    pond: tr("Orbit the lantern bridge, zoom into the shrine or tap the water to make ripples."),
    ascii: tr("Turn the city through a moving field of characters. Adjust the type and contrast."),
    press: tr("Explore the pond through an ink screen. Change the grain or switch to dithering."),
    mesh: tr("Drag the colour stops to steer a looping gradient."),
    aurora: tr("Pan across the northern lights and tap the lake for a reflection."),
    city: tr("Orbit a neon street and change the weather, light and lens."),
    cosmos: tr("Drift through the stars. Change the camera and the density of the sky."),
    fox: tr("Watch a sleeping fox breathe. Open Layers to move its ears, tail and hanging stars."),
    morph: tr("Animate one silhouette into another. Change the two paths or add your own SVG."),
    puppet: tr("A garden of moving cutouts. Change the bones, wind and timing of each layer."),
  };
  return hints[id] ?? (category === "loops" ? tr("Edit the layers and their timing, then save the loop as a GIF.")
    : tr("Keep your machine stats and team badge. Change the artwork, colours and foil."));
}

function Start({ icon: Glyph, title, detail, disabled, press }: { icon: Icon; title: string; detail: string; disabled: boolean; press(): void }) {
  return <button type="button" className="create-start" disabled={disabled} onClick={press}>
    <Glyph weight="fill" aria-hidden="true" /><span><strong>{title}</strong><small>{detail}</small></span>
  </button>;
}

function Create() {
  const [list, setList] = useState<Template[]>([]);
  const [own, setOwn] = useState<ProjectEntry[]>([]);
  const [category, setCategory] = useState<Category>("playable");
  const [picked, setPicked] = useState("");
  const [sample, setSample] = useState<{ id: string; project: Project }>();
  const [playing, setPlaying] = useState(true);
  const [turn, setTurn] = useState(false);
  const [replay, setReplay] = useState(0);
  const [wish, setWish] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const look = useLook(), reduced = !!look?.reduceMotion;
  const readOnly = useStore(s => s.readOnly), open = useStore(s => s.id);
  const options = collections[category].flatMap(id => list.filter(template => template.id === id));
  const selected = options.find(template => template.id === picked) ?? options[0];
  const id = selected?.id ?? "";
  const project = sample?.id === id ? sample.project : null;
  const off = busy || !!readOnly;
  useEffect(() => {
    void templates().then(setList, error => setError(error.message));
    void projects().then(all => setOwn(all.filter(p => !p.damaged)), () => undefined);
  }, []);
  useEffect(() => {
    if (!id) return;
    let live = true;
    setPlaying(category !== "classic");
    setTurn(false);
    void loadTemplate(createRenderContext(), id).then(project => { if (live) setSample({ id, project }); }, error => { if (live) setError(error.message); });
    return () => { live = false; };
  }, [category, id]);
  async function act(run: () => Promise<void>) {
    if (busy) return;
    setBusy(true); setError("");
    try { await run(); } catch (error) { setError((error as Error).message); } finally { setBusy(false); }
  }
  const describe = (event: FormEvent) => {
    event.preventDefault();
    const text = wish.trim();
    if (text) void act(async () => { await makeDesign(); askFor(store, text); });
  };
  return <section className="flow-place flow-create" aria-label={tr("Create")}>
    <div className="flow-create-stage">
      {project && <CardCanvas key={`${category}:${id}`} className="flow-sample-card" source={{ kind: "design", projectId: "", project }} replay={replay}
        playing={playing && !reduced && !turn} interactive={playing && !reduced && !turn} turn={turn ? 1 : 0} bleed />}
      <div className="flow-selection">
        <div className="create-named"><h2>{selected ? tr(selected.name) : tr("Choose a design")}</h2>
          {project && <div className="flow-actions">
            {category !== "classic" && !reduced && <>
              <IconButton label={playing ? tr("Pause") : tr("Play")} icon={playing ? PauseIcon : PlayIcon} disabled={busy || turn} onClick={() => setPlaying(!playing)} />
              <IconButton label={tr("Replay")} icon={ArrowCounterClockwiseIcon} disabled={busy} onClick={() => { setReplay(replay + 1); setPlaying(true); setTurn(false); }} />
            </>}
            {project.card.sticker?.enabled && <Button variant="ghost-muted" size="compact" disabled={busy} onClick={() => setTurn(!turn)}>{turn ? tr("Show front") : tr("Show back")}</Button>}
          </div>}</div>
        <p>{id ? hint(id, category) : tr("You can also start with a picture or a blank canvas.")}</p>
        <Button disabled={off || !project} onClick={() => void act(() => makeDesign({ template: selected, playing: category !== "classic" && !reduced }))}>{tr("Start from this design")}</Button>
      </div>
    </div>
    <div className="flow-create-list" aria-busy={busy}>
      {(error || readOnly) && <p role="alert">{error || readOnly}</p>}
      <div className="create-starts">
        <Start icon={SelectionBackgroundIcon} title={tr("Blank canvas")} detail={tr("Draw it all yourself")} disabled={off} press={() => void act(() => makeDesign())} />
        <Start icon={ImageSquareIcon} title={tr("Picture or GIF")} detail={tr("Your artwork, full size")} disabled={off} press={() => void act(async () => {
          const picture = await choose("artwork", tr("Start with a picture or GIF"));
          if (picture) await makeDesign({ picture });
        })} />
        <Start icon={FolderOpenIcon} title={tr("Open a file")} detail={tr("Card, design, song or video")} disabled={busy} press={() => void act(() => chosen())} />
      </div>
      <form className="create-wish" data-slot="input-group" onSubmit={describe}>
        <SparkleIcon weight="fill" aria-hidden="true" />
        <input aria-label={tr("Describe your card")} placeholder={tr("Or describe it: a red moon over a quiet sea, slow waves")} value={wish} maxLength={600} disabled={off}
          onChange={event => setWish(event.target.value)} />
        <Button type="submit" size="icon-sm" variant={wish.trim() ? "default" : "outline"} disabled={off || !wish.trim()} title={tr("Make it with Ryoni")} aria-label={tr("Make it with Ryoni")}><ArrowUpIcon /></Button>
      </form>
      {own.length > 0 && <section className="create-own" aria-label={tr("Your designs")}>
        <header><h2>{tr("Your designs")}</h2>
          <Button variant="ghost-muted" size="compact" disabled={busy} onClick={openDesigns}>{tr("Show all")}</Button></header>
        <div className="create-shelf">{own.slice(0, 8).map(entry => <button key={entry.id} type="button" className="flow-tile" aria-label={tr("Open %1", entry.name)}
          disabled={busy} onClick={() => void act(() => openDesign(entry.id))}><Thumb entry={entry} current={entry.id === open} /><span>{entry.name}</span></button>)}</div>
      </section>}
      <section className="create-ready" aria-label={tr("Ready-made, yours to change")}>
        <header><h2>{tr("Ready-made, yours to change")}</h2>
          <div inert={busy}><Segmented<Category> label={tr("Design examples")} value={category} options={[["playable", tr("Playable")], ["loops", tr("GIF loops")], ["classic", tr("Classic")]]}
            onChange={next => { setCategory(next); setPicked(""); }} /></div></header>
        <div key={category} className="flow-template-grid">
          {options.map(template => <TemplateTile key={template.id} template={template} picked={id === template.id} disabled={busy} choose={() => setPicked(template.id)} />)}
        </div>
      </section>
    </div>
  </section>;
}

export default { id: "create", aliases: [], get title() { return tr("Create"); }, icon: PlusCircleIcon, order: 0, Component: Create } satisfies Section;
