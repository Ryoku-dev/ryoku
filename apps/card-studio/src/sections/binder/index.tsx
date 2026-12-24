// The Binder: every card friends sent, whatever file it came in. A picture card plays and compares;
// a card file with its design can be put on your own card or opened as a copy; a card with code of
// its maker's own plays in ryoku-hub's locked box. Cards arrive through flows/arrivals.tsx.
import { CardsIcon, ClipboardTextIcon, HandshakeIcon, PlayIcon, PlusIcon } from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import { chosen, pasted } from "../../flows/arrivals.tsx";
import { CardCanvas } from "../../render/core/canvas.tsx";
import * as api from "../../shared/api/flows.ts";
import { tr } from "../../shared/i18n.ts";
import { tierName } from "../../shared/rarity.ts";
import { ask } from "../../shell/dialogs.tsx";
import { useLook } from "../../shell/look.ts";
import { toast } from "../../shell/toasts.tsx";
import { Button } from "../../ui/button.tsx";
import type { Section } from "../registry.ts";
import { rarity } from "./details.tsx";
import { Print } from "./print.tsx";
import { Sealed } from "./sealed.tsx";
import { pick, useShown } from "./state.ts";
import "../../flows/flows.css";
import "./binder.css";

const fail = (error: unknown) => { toast((error as Error).message, { error: true }); };

function Add() {
  const [busy, setBusy] = useState(false);
  const act = (run: () => Promise<void>) => () => { setBusy(true); void run().catch(fail).finally(() => setBusy(false)); };
  return <div className="flow-actions">
    <Button disabled={busy} onClick={act(() => chosen("cards"))}><PlusIcon />{tr("Add a card")}</Button>
    <Button variant="outline" disabled={busy} onClick={act(pasted)}><ClipboardTextIcon />{tr("Paste")}</Button>
  </div>;
}

/** What a tile says of its card under the name. */
function about(entry: api.Received): string {
  if (entry.sealed) return entry.usable ? entry.from || entry.by ? tr("Design from %1", entry.from || entry.by) : tr("A design you can use") : tr("Plays in its own window");
  const rank = rarity(entry), prints = entry.editions?.length ?? 0;
  return `${tr("%1 · %2 pts", tierName(rank.tier), rank.points)}${prints > 1 ? ` · ${tr("%1 prints", prints)}` : ""}`;
}

function Tile({ entry, open }: { entry: api.Received; open(): void }) {
  const [over, setOver] = useState(false);
  const reduced = !!useLook()?.reduceMotion;
  const moves = entry.sealed ? entry.loop : !!(entry.scene || entry.videoRev);
  return <button type="button" className="binder-tile" aria-label={tr("Open %1", entry.name)} onClick={open}
    onPointerEnter={() => setOver(true)} onPointerLeave={() => setOver(false)}>
    <span className="binder-tile-card">
      {!entry.sealed ? <CardCanvas className="flow-thumb-card" source={{ kind: "print", entry, focused: false }} seconds={0} />
        : entry.poster ? <img src={`studio://cards/${entry.id}/${over && entry.loop && !reduced ? "loop.webp" : "poster.png"}`} alt="" />
          : <CardsIcon aria-hidden="true" />}
    </span>
    <strong>{entry.name}</strong>
    <span className="binder-tile-about">{entry.usable ? <HandshakeIcon weight="fill" aria-hidden="true" /> : moves ? <PlayIcon weight="fill" aria-hidden="true" /> : null}{about(entry)}</span>
  </button>;
}

function Binder() {
  const [cards, setCards] = useState<api.Received[]>();
  const [failed, setFailed] = useState("");
  const [busy, setBusy] = useState(false);
  const { id, note, arrived } = useShown();
  const list = async () => {
    const next = (await api.cardList()).cards;
    next.sort((a, b) => Date.parse(b.added) - Date.parse(a.added));
    setCards(next);
    return next;
  };
  useEffect(() => {
    setFailed("");
    void list().then(next => { if (id && !next.some(card => card.id === id)) { pick(null); throw new Error(tr("The card was added, but could not be displayed. Close the binder and open it again.")); } })
      .catch(error => setFailed((error as Error).message));
  }, [arrived]);
  useEffect(() => {
    const key = (event: KeyboardEvent) => { if (event.key === "Escape" && !document.querySelector('[role="alertdialog"], [role="dialog"]')) pick(null); };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);

  /** One change to the binder at a time, then the list as Go has it now. */
  async function change(run: () => Promise<string | void>) {
    if (busy) return;
    setBusy(true);
    try {
      const said = await run();
      await list();
      if (said) toast(said);
    } catch (error) { fail(error); } finally { setBusy(false); }
  }
  const entry = cards?.find(card => card.id === id);
  const remove = () => void change(async () => {
    const prints = entry!.editions?.length ?? 1;
    const answer = await ask({ title: tr("Remove %1?", entry!.name), body: prints > 1 ? tr("All %1 prints from this friend will leave your binder.", prints)
      : tr("It leaves your binder. To have it again, ask your friend to send it again."), actions: [tr("Remove card"), tr("Cancel")] });
    if (answer !== 0) return;
    await api.removeCard(entry!.id);
    pick(null);
    return tr("Card removed from your binder");
  });

  if (entry) {
    const props = { note, arrived: note ? arrived : 0, busy, change, remove, back: () => pick(null) };
    return entry.sealed ? <Sealed key={entry.id} entry={entry} {...props} /> : <Print key={`${entry.id}:${entry.printRev}`} entry={entry} {...props} />;
  }
  return <section className="flow-place binder" aria-label={tr("Binder")}>
    <header className="binder-head"><div><h1>{tr("Binder")}</h1><p>{tr("Cards from your friends. Drop a new one anywhere in this window.")}</p></div>
      {!!cards?.length && <Add />}</header>
    {failed && <p role="alert">{failed}</p>}
    {!cards && !failed && <p role="status">{tr("Reading your binder…")}</p>}
    {cards && !cards.length && <div className="binder-empty">
      <div className="binder-fan" aria-hidden="true"><i /><i /><i /></div>
      <h2>{tr("A place for your friends' cards")}</h2>
      <p>{tr("Add the PNG or GIF a friend sent, or their .ryocard file with its key. Moving cards play here, and a traded design can go on your own card.")}</p>
      <Add />
    </div>}
    {!!cards?.length && <div className="binder-grid">{cards.map(card => <Tile key={card.id} entry={card} open={() => pick(card.id)} />)}</div>}
  </section>;
}

export default { id: "binder", aliases: ["import"], get title() { return tr("Binder"); }, icon: CardsIcon, order: 3, Component: Binder } satisfies Section;
