// The Add pane, ported from ryoku/hub/quickshell/studio/panels/LibraryPanel.qml at 324f8fda8: the
// library with its search and categories, the animated pieces and the design's own pictures. A
// press adds the piece; a drag puts it where it is let go. Escape clears the search, Down goes
// into the results, Enter or Space adds the focused piece (G4).
import { ImageIcon, MagnifyingGlassIcon, TextTIcon } from "@phosphor-icons/react";
import { useState, type KeyboardEvent } from "react";
import { tr } from "../shared/i18n.ts";
import type { Motion } from "../shared/project.ts";
import { navigate } from "../shell/router.ts";
import { useStore } from "../store/index.ts";
import { Button } from "../ui/button";
import * as act from "./actions.ts";
import { PIECE } from "./canvas.tsx";
import { Segmented } from "./controls.tsx";
import { credit, search, useLibrary } from "./library.ts";

type Entry = { kind: "shape" | "icon" | "image"; src: string; name: string; motion: Motion[]; art: string };
type Tab = "library" | "animated" | "pictures";

export function AddPane() {
  const library = useLibrary();
  const id = useStore(s => s.id) ?? "";
  const assets = useStore(s => s.project?.assets);
  const ready = useStore(s => !!s.project && !s.readOnly);
  const [tab, setTab] = useState<Tab>("library");
  const [query, setQuery] = useState("");
  const [chip, setChip] = useState("");
  const [focused, setFocused] = useState("");
  const q = query.trim().toLowerCase();
  const category = q ? "" : chip || library.categories[0]?.id || "";

  const entries: Entry[] = tab === "pictures"
    ? Object.keys(assets ?? {}).map((src, i) => ({ kind: "image" as const, src, name: tr("Picture %1", i + 1), motion: [], art: `studio://project/${id}/asset/${src}` }))
      .filter(e => !q || e.name.toLowerCase().includes(q))
    : tab === "animated"
      ? library.animated.filter(a => !q || a.name.toLowerCase().includes(q)).map(a => ({ kind: a.kind, src: a.item, name: a.name, motion: a.motion, art: `studio://library/${a.item}.svg` }))
      : search(library.items, query, category).map(i => ({ kind: i.kind, src: i.id, name: i.name, motion: [], art: `studio://library/${i.id}.svg` }));
  const add = (e: Entry) => act.add({ kind: e.kind, src: e.src, name: e.name, ...(e.motion.length ? { motion: e.motion } : {}) });

  function searchKeys(event: KeyboardEvent) {
    if (event.key === "Escape" && query) {
      setQuery("");
      event.preventDefault();
    } else if (event.key === "ArrowDown") {
      (document.querySelector(".ed-grid button") as HTMLElement | null)?.focus();
      event.preventDefault();
    }
  }
  function gridKeys(event: KeyboardEvent) {
    const cells = [...document.querySelectorAll<HTMLElement>(".ed-grid button")];
    const at = cells.indexOf(document.activeElement as HTMLElement);
    const columns = Math.max(1, Math.round((event.currentTarget as HTMLElement).clientWidth / 76));
    const by = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: columns, ArrowUp: -columns }[event.key];
    if (by === undefined || at < 0) return;
    event.preventDefault();
    if (at + by < 0 && event.key === "ArrowUp") return (document.querySelector(".ed-search input") as HTMLElement | null)?.focus();
    cells[Math.max(0, Math.min(cells.length - 1, at + by))]?.focus();
  }

  const placeholder = tab === "pictures" ? tr("Search your pictures") : tab === "animated" ? tr("Search the library") : tr("Search shapes and icons");
  return <div className="ed-pane-body ed-add">
    <Segmented<Tab> label={tr("What to add")} value={tab} onChange={setTab}
      options={[["library", tr("Library")], ["animated", tr("Animated")], ["pictures", tr("Yours")]]} />
    <div className="ed-add-row">
      <label className="ed-search" data-slot="input-group">
        <MagnifyingGlassIcon aria-hidden="true" />
        <input type="search" value={query} placeholder={placeholder} aria-label={placeholder} onKeyDown={searchKeys} onChange={event => setQuery(event.target.value)} />
      </label>
      <Button variant="outline" size="compact" aria-label={tr("Add text")} disabled={!ready}
        onClick={() => act.add({ kind: "text", text: tr("Your words"), font: "display" })}><TextTIcon />{tr("Text")}</Button>
    </div>
    {tab === "library" && !q && <div className="ed-chips" role="radiogroup" aria-label={tr("Category")}>
      {library.categories.map(c => <button key={c.id} type="button" role="radio" aria-checked={c.id === category} className="ed-chip"
        onClick={() => setChip(c.id)}>{c.name}</button>)}
    </div>}
    {library.error && <p className="ed-note" role="alert">{library.error}</p>}
    {entries.length > 0
      ? <div className="ed-grid" role="list" aria-label={tr("Library")} title={tr("Press to add, or drag onto the card")} onKeyDown={gridKeys}>
        {entries.map(e => <div key={`${e.kind}:${e.src}:${e.name}`} role="listitem">
          <button type="button" className="ed-cell" title={e.name} aria-label={e.name}
            disabled={!ready} draggable={ready} onFocus={() => setFocused(e.src)} onClick={() => add(e)}
            onDragStart={event => event.dataTransfer.setData(PIECE, JSON.stringify({ kind: e.kind, src: e.src, name: e.name, ...(e.motion.length ? { motion: e.motion } : {}) }))}>
            {e.kind === "image" ? <img alt="" src={e.art} draggable={false} /> : <i className="ed-glyph" style={{ maskImage: `url("${e.art}")` }} />}
          </button>
        </div>)}
      </div>
      : tab === "pictures" && !q
        ? <div className="ed-empty"><ImageIcon aria-hidden="true" /><strong>{tr("No pictures yet")}</strong>
          <p>{tr("Add a PNG, JPEG, WebP or GIF. Moving pictures keep moving on the card.")}</p>
          <Button variant="outline" size="compact" disabled={!ready} onClick={() => void act.choosePicture()}>{tr("Add a picture or GIF")}</Button></div>
        : library.ready && <div className="ed-empty"><strong>{tr("Nothing matches")}</strong><p>{tr("Try another word or category.")}</p></div>}
    <footer className="ed-add-foot">
      {focused && tab !== "pictures" && <small>{credit(focused)}</small>}
      <Button variant="ghost-muted" size="compact" onClick={() => navigate("resources")}>{tr("Bring in from other sites")}</Button>
    </footer>
  </div>;
}
