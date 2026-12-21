// Resources, ported from ryoku/hub/quickshell/studio/panels/ResourcesPanel.qml and GuidePanel.qml at
// 324f8fda8: an emblem or icon from another site comes in by pasting what its Copy button copied.
// The text only goes to `studio paste` (without --add) to be read as data, never run; what it
// answers joins the open design as one undo step, as every other edit does.
import * as Studio from "@hub/studio/editor/Studio.js";
import * as GuideContent from "@hub/studio/panels/GuideContent.js";
import * as PlaneNames from "@hub/studio/panels/PlaneNames.js";
import * as Resources from "@hub/studio/panels/Resources.js";
import { ArrowLeftIcon, ArrowRightIcon, ArrowSquareOutIcon, BooksIcon, ClipboardTextIcon, CopyIcon, ImageIcon, PaintBrushIcon, PlusIcon, SparkleIcon, WarningIcon, XIcon } from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { keyFor } from "../../editor/actions.ts";
import * as api from "../../editor/api.ts";
import { Choice, Segmented } from "../../editor/controls.tsx";
import * as edits from "../../editor/edits.ts";
import "../../editor/editor.css";
import { session } from "../../editor/session.ts";
import * as core from "../../shared/api/core.ts";
import { tr } from "../../shared/i18n.ts";
import type { PlaneName } from "../../shared/project.ts";
import { navigate } from "../../shell/router.ts";
import { store, useStore } from "../../store/index.ts";
import { Button } from "../../ui/button";
import type { Section } from "../registry.ts";

const FIELD_LIMIT = 64 * 1024; // longer text is held, not laid out in the field, where it would stall the window
type Source = (typeof Resources.sources)[number];
type Outcome = { ok: true; answer: api.PasteAnswer; plane: PlaneName } | { ok: false; error: string; tooMany: boolean };
type Block = ReturnType<typeof GuideContent.sections>[number]["blocks"][number];

const siteName = (site: Source) => site.name || tr("Any site with SVG");
const ABOUT: Record<string, () => string> = {
  emblemsbf: () => tr("Player emblems for Battlefield 1, 4, Hardline, V, 2042 and 6. They come in as layers you can edit."),
  gtalogo: () => tr("GTA V crew emblems. They come in as one sharp picture."),
  iconify: () => tr("Over 200,000 open source icons in hundreds of sets. Each comes in as one sharp picture."),
  any: () => tr("Any SVG you copied from a site or a drawing app. It comes in as one sharp picture."),
};
const OWNERSHIP: Record<string, () => string> = {
  emblemsbf: () => tr("Emblems are made by players, and their shapes are EA's Battlefield artwork, so Ryoku draws its own stand-ins for them."),
  gtalogo: () => tr("Crew emblems are made by players and often copy game or brand logos."),
  iconify: () => tr("Each icon set has its own licence, shown on the site. Check it before you publish."),
  any: () => tr("Whoever made the SVG owns it. Use it only if its licence lets you."),
};
const HOW_TO: Record<string, () => string> = {
  copy: () => tr("Press Copy to clipboard on an emblem, then Paste here. The emblem's page link works too."),
  svg: () => tr("Open an icon, press Copy SVG, then Paste here."),
  markup: () => tr("Copy the SVG markup, from <svg to its end, then Paste here."),
};

function reportLine(answer: api.PasteAnswer, plane: PlaneName): string {
  const r = answer.report, n = r?.layers ?? answer.layers.length;
  if (answer.format !== "battlefield") return tr("Added it to %1 as one picture.", PlaneNames.label(plane, tr));
  const line = n === 1
    ? r?.standIn > 0 ? tr("Added one layer, a Ryoku stand-in for Battlefield's own shape.") : tr("Added one layer, an exact match.")
    : r?.standIn > 0 ? tr("Added %1 layers: %2 exact, %3 Ryoku stand-ins for Battlefield's own shapes.", n, r.exact || 0, r.standIn)
      : tr("Added %1 layers, every one an exact match.", n);
  return r?.skipped > 0 ? `${line} ${tr("%1 could not be drawn and were left out.", r.skipped)}` : line;
}

// the design guide: what a pack may hold, which motion is free, what moving costs, the ceilings
function Guide({ onBack }: { onBack(): void }) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(false), 1800);
    return () => clearTimeout(timer);
  }, [copied]);
  const skeleton = GuideContent.skeleton();
  const draw = (block: Block, key: number) => {
    if (block.kind === "p") return <p key={key}>{block.text}</p>;
    if (block.kind === "note") return <p key={key} className="rs-slab" data-warning>{block.text}</p>;
    if (block.kind === "table") return <table key={key} className="rs-table">
      <colgroup>{block.cols.map((share, i) => <col key={i} style={{ width: `${share * 100}%` }} />)}</colgroup>
      <thead><tr>{block.head.map((cell, i) => <th key={i}>{cell}</th>)}</tr></thead>
      <tbody>{block.rows.map((row, i) => <tr key={i}>{row.map((cell, j) => <td key={j}>{cell}</td>)}</tr>)}</tbody>
    </table>;
    if (block.kind === "code") return <div key={key} className="rs-code">
      <pre tabIndex={0} aria-label={tr("Project skeleton")}>{skeleton}</pre>
      <div className="rs-buttons">
        <Button variant="outline" size="compact" onClick={() => void core.writeText(skeleton).then(() => setCopied(true))}><CopyIcon />{tr("Copy the skeleton")}</Button>
        <span className="ed-note" role="status">{copied ? tr("Copied") : ""}</span>
      </div>
    </div>;
    return null;
  };
  return <div className="rs-page"><div className="rs-column">
    <header className="rs-head">
      <h1>{tr("Design guide")}</h1>
      <Button variant="ghost-muted" size="compact" onClick={onBack}><XIcon />{tr("Back")}</Button>
    </header>
    {GuideContent.sections(tr).map(section => <section key={section.title} className="rs-section">
      <h2>{section.title}</h2>
      {/* the points that follow each other make one list */}
      {section.blocks.reduce<(Block | Block[])[]>((out, block) => {
        const last = out.at(-1);
        if (block.kind === "li" && Array.isArray(last)) last.push(block);
        else out.push(block.kind === "li" ? [block] : block);
        return out;
      }, []).map((item, i) => Array.isArray(item)
        ? <ul key={i}>{item.map((li, j) => <li key={j}>{"text" in li ? li.text : ""}</li>)}</ul> : draw(item, i))}
    </section>)}
  </div></div>;
}

function ResourcesPage() {
  const id = useStore(s => s.id);
  const readOnly = useStore(s => s.readOnly);
  const [field, setField] = useState("");
  const [held, setHeld] = useState("");
  // a fresh visit starts on the plane the canvas showed alone
  const [plane, setPlane] = useState<PlaneName>(() => session().focus || "art0");
  const [mode, setMode] = useState<"layers" | "picture">("layers");
  const [working, setWorking] = useState(false);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const [guide, setGuide] = useState(false);
  const pasted = held || field;
  const battlefield = Resources.looksBattlefield(pasted);
  const linked = Resources.hasLink(pasted);
  const ready = !!id && !readOnly && pasted.trim() !== "" && !working;

  function take(text: string) {
    setOutcome(null);
    if (!text.trim()) return setOutcome({ ok: false, error: tr("The clipboard holds no text. Press Copy on the site first."), tooMany: false });
    if (text.length > Resources.MAX_LENGTH) return setOutcome({ ok: false, error: tr("That is more than 4 MB of text, too much for one design."), tooMany: false });
    setHeld(text.length > FIELD_LIMIT ? text : "");
    setField(text.length > FIELD_LIMIT ? "" : text);
  }
  async function bring(how: "auto" | "layers" | "picture") {
    const asked = store.id;
    if (!ready || !asked || !store.project) return;
    if (edits.full(store.project.layers.length)) return setOutcome({ ok: false, error: edits.fullText(), tooMany: true });
    setWorking(true);
    setOutcome(null);
    try {
      const answer = await api.paste(asked, pasted, plane, how);
      if (store.id !== asked || !store.project) throw new Error(tr("The design changed before this arrived. Try again."));
      const made = edits.addPasted(store.project, answer, plane);
      if ("error" in made) return setOutcome({ ok: false, ...made });
      store.change(keyFor("paste"), () => made.project);
      store.select(made.ids);
      setOutcome({ ok: true, answer, plane });
    } catch (error) {
      setOutcome({ ok: false, error: error instanceof Error ? error.message : String(error), tooMany: false });
    } finally {
      setWorking(false);
    }
  }

  if (guide) return <Guide onBack={() => setGuide(false)} />;
  const planes = Studio.planes.map(name => [name as PlaneName, PlaneNames.label(name, tr)] as const);
  return <div className="rs-page"><div className="rs-column">
    <div><Button variant="ghost-muted" size="compact" onClick={() => navigate("design")}><ArrowLeftIcon className="rs-flip" />{tr("Back to the design")}</Button></div>
    <header>
      <h1>{tr("Resources")}</h1>
      <p className="rs-muted">{tr("Bring an emblem or icon from another site into your design.")}</p>
    </header>
    <div className="rs-slab rs-split">
      <SparkleIcon className="rs-mark" aria-hidden="true" />
      <div><strong>{tr("Maximum eye candy, under the ceilings")}</strong>
        <p className="rs-muted">{tr("What a pack may hold, which motion is free, what a moving layer costs, and how to stay under review's lossless ceiling.")}</p></div>
      <Button variant="outline" size="compact" aria-label={tr("Open the design guide")} onClick={() => setGuide(true)}>{tr("Guide")}<ArrowRightIcon className="rs-flip" /></Button>
    </div>
    <div className="rs-slab rs-split" data-warning>
      <WarningIcon className="rs-mark" aria-hidden="true" />
      <div><strong>{tr("Designs from other sites are not yours")}</strong>
        <p>{tr("They belong to the people who made them, and many hold game or brand artwork you have no right to reuse. Only bring in what you are allowed to use. Ryoku reads what you paste as data and never runs it, and anything you publish to friends still goes through review.")}</p></div>
    </div>

    <section className="rs-section">
      <h2>{tr("Where designs come from")}</h2>
      <div className="rs-sites">{Resources.sources.map(site => <article key={site.id} className="rs-slab rs-site">
        <h3>{siteName(site)}</h3>
        <p>{ABOUT[site.id]?.()}</p>
        <p className="rs-muted">{HOW_TO[site.howTo]?.()}</p>
        <p className="rs-subtle">{OWNERSHIP[site.id]?.()}</p>
        {site.url && <div><Button variant="outline" size="compact" aria-label={tr("Open %1", siteName(site))}
          onClick={() => void core.openExternal(site.url)}><ArrowSquareOutIcon />{tr("Open site")}</Button></div>}
      </article>)}</div>
    </section>

    <section className="rs-section">
      <h2>{tr("Paste here")}</h2>
      <p className="rs-muted">{tr("What the site's Copy button copied, or an emblem's page link.")}</p>
      {held ? <p className="rs-well" role="status">{tr("Holding %1 KB from the clipboard, too long to show here.", Math.ceil(held.length / 1024))}</p>
        : <textarea className="rs-well" aria-label={tr("Pasted code or link")} placeholder={tr("Paste with Ctrl+V or the button below")}
          value={field} readOnly={working} spellCheck={false}
          onChange={event => { setField(event.target.value); setOutcome(null); }}
          // Ctrl+V goes the way of the button, so a long paste is held, not laid out
          onPaste={event => { event.preventDefault(); take(event.clipboardData.getData("text/plain")); }} />}
      <div className="rs-buttons">
        <Button variant="outline" size="compact" disabled={working} onClick={() => void core.readText().then(take, () => take(""))}>
          <ClipboardTextIcon />{tr("Paste from clipboard")}</Button>
        <Button variant="ghost-muted" size="compact" disabled={working || !pasted} onClick={() => { setHeld(""); setField(""); setOutcome(null); }}>
          <XIcon />{tr("Clear")}</Button>
      </div>
    </section>

    <div className="rs-slab rs-settings">
      <Choice<PlaneName> label={tr("Plane")} value={plane} options={planes} onChange={setPlane} />
      <p className="rs-muted">{PlaneNames.hint(plane, tr) || tr("Where on the card it goes. It fills most of the plane, centred.")}</p>
      {battlefield && <>
        <span className="rs-label">{tr("Battlefield emblem")}</span>
        <Segmented<"layers" | "picture"> label={tr("Bring it in as")} value={mode} onChange={setMode}
          options={[["layers", tr("Editable layers")], ["picture", tr("Picture")]]} />
        <p className="rs-muted">{mode === "picture" && !linked ? tr("A picture needs the emblem's page link. Paste the link instead of the code.")
          : mode === "picture" ? tr("One picture of the emblem as the site shows it.") : tr("Every part as its own layer you can move and recolour.")}</p>
      </>}
    </div>

    <div className="rs-section">
      <div><Button disabled={!ready} aria-busy={working || undefined} onClick={() => void bring(battlefield ? mode : "auto")}><PlusIcon />{tr("Add to my design")}</Button></div>
      {readOnly && <p className="rs-muted" role="status">{readOnly}</p>}
      {!id && <p className="rs-muted">{tr("Open a design in Create first.")}</p>}
      {outcome && <p role="status" className={outcome.ok ? undefined : "rs-error"}>{outcome.ok ? reportLine(outcome.answer, outcome.plane) : outcome.error}</p>}
      {outcome?.ok && (outcome.answer.report?.notes ?? []).map((note, i) => <p key={i} className="rs-muted">{note}</p>)}
      <div className="rs-buttons">
        {outcome?.ok && <Button variant="outline" size="compact" onClick={() => navigate("design")}><PaintBrushIcon />{tr("Show in Design")}</Button>}
        {outcome && !outcome.ok && outcome.tooMany && linked && <Button variant="outline" size="compact" disabled={!ready} onClick={() => void bring("picture")}>
          <ImageIcon />{tr("Bring it in as a picture")}</Button>}
      </div>
    </div>
  </div></div>;
}

export default { id: "resources", aliases: [], get title() { return tr("Resources"); }, icon: BooksIcon, order: -1, Component: ResourcesPage } satisfies Section;
