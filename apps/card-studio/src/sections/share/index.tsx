// The system card's Share place (CardEditor.qml Share tab, ShareImages.qml, CardShare.qml): the
// card as a signed picture or moving card, with Copy and Save, what makes it rare, the online
// switch, and Back to stock. Go draws and signs every file; hosted shares of the own card have
// no Go path and are left out.
import { CaretDownIcon, CaretUpIcon, DownloadSimpleIcon, CopyIcon, ArrowCounterClockwiseIcon, ShareNetworkIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState } from "react";
import { cardProfile, type CardFacts } from "../../shared/api/card.ts";
import * as api from "../../shared/api/share.ts";
import { tr } from "../../shared/i18n.ts";
import { Rarity } from "../../shared/studio/index.ts";
import { ask } from "../../shell/dialogs.tsx";
import { navigate } from "../../shell/router.ts";
import { Button } from "../../ui/button";
import { OnlineSwitch } from "../current/badge/online.tsx";
import * as badge from "../current/badge/store.ts";
import type { Section } from "../registry.ts";
import { explainer, partName, rarityOf, refusal, result, tierName, type ShareJob, type ShareKind } from "./share.ts";
import "../current/badge/badge.css";

interface Running { kind: ShareKind; job: ShareJob }

function Way({ title, detail, kind, busy, disabled, run }: {
  title: string; detail: string; kind: ShareKind; busy: Running | null; disabled: boolean; run: (kind: ShareKind, job: ShareJob) => void;
}) {
  return <div className="sb-row">
    <div className="sb-grow"><strong>{title}</strong><small>{detail}</small></div>
    {(["copy", "save"] as const).map(job => <Button key={job} variant={job === "copy" ? "default" : "outline"} size="sm" disabled={disabled}
      aria-label={(job === "copy" ? tr("Copy: %1", title) : tr("Save: %1", title))} aria-busy={busy?.kind === kind && busy.job === job || undefined}
      onClick={() => run(kind, job)}>{job === "copy" ? <CopyIcon /> : <DownloadSimpleIcon />}{job === "copy" ? tr("Copy") : tr("Save")}</Button>)}
  </div>;
}

export function Share() {
  const [state, setState] = useState<api.ShareState | null>(null);
  const [facts, setFacts] = useState<CardFacts | null>(null);
  const [pictures, setPictures] = useState("~/Pictures");
  const [busy, setBusy] = useState<Running | null>(null);
  const [error, setError] = useState(""), [message, setMessage] = useState("");
  const [advanced, setAdvanced] = useState(false);
  const [undo, setUndo] = useState<Record<string, unknown> | null>(null);
  const last = useRef<Running | null>(null);

  useEffect(() => {
    void badge.refresh();
    api.state().then(setState, () => setState({ worn: null, free: false, video: false, videoFailed: false }));
    cardProfile().then(profile => setFacts(profile.facts), () => undefined);
    api.pictures().then(setPictures, () => undefined);
  }, []);

  const video = !!state?.video, free = !!state?.free;
  async function run(kind: ShareKind, job: ShareJob) {
    if (busy) return;
    last.current = { kind, job };
    setBusy({ kind, job });
    setError("");
    setMessage("");
    try {
      const done = kind === "sticker" || kind === "card"
        ? await api.worn({ id: state!.worn!.id, kind: kind === "card" ? "card" : "sticker", job })
        : await api.own({ job, still: kind === "png" });
      setMessage(result(kind, job, free, done.shown));
    } catch (failure) {
      setError(refusal(job, failure, pictures));
    } finally {
      setBusy(null);
    }
  }

  async function stock() {
    const choice = await ask({
      title: tr("Back to the stock card?"),
      body: tr("Your figure, words and choices are forgotten. Undo is offered right after."),
      actions: [tr("Reset the card"), tr("Cancel")],
    });
    if (choice !== 0) return;
    try {
      setUndo((await api.stock()).before);
      setMessage(tr("The card is back to stock"));
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure));
    }
  }
  async function restore() {
    if (!undo) return;
    try {
      await api.restore(undo);
      setUndo(null);
      setMessage(tr("Your card is back as it was"));
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure));
    }
  }

  const rarity = facts && rarityOf(facts);
  const waiting = !state || state.videoFailed;
  return <div className="sb-page" data-place="share">
    <h1>{tr("Share")}</h1>
    <div className="sb-slab">
      <Way kind="png" title={tr("Share PNG")} disabled={!!busy || waiting} busy={busy} run={run}
        detail={video ? tr("Thumbnail in chat · Play video in Binder") : tr("Still picture in chat")} />
      {!video && <Way kind="gif" title={tr("Share GIF")} detail={tr("Animated loop in chat")} disabled={!!busy || waiting} busy={busy} run={run} />}
    </div>
    <p className="sb-note">{explainer(video, free)}</p>
    {(busy || error || message) && <p className="sb-note" role={error ? "alert" : "status"} data-error={error ? "" : undefined}>
      {error || (busy ? (busy.kind === "png" || busy.kind === "sticker" ? tr("Drawing the card") : tr("Drawing the moving card, a few seconds")) : message)}
    </p>}
    {state?.videoFailed && <p className="sb-note" data-error>{tr("Could not verify the saved video. Reopen Video before sharing.")}</p>}
    <div className="sb-actions">
      {error && last.current && <Button variant="ghost" size="sm" onClick={() => void run(last.current!.kind, last.current!.job)}>
        <ArrowCounterClockwiseIcon />{tr("Retry")}</Button>}
      {free && !video && state?.worn && <Button variant="ghost" size="sm" aria-expanded={advanced} onClick={() => setAdvanced(!advanced)}>
        {advanced ? <CaretUpIcon /> : <CaretDownIcon />}{tr("Advanced")}</Button>}
      <Button variant="outline" size="sm" onClick={() => navigate("import")}>{tr("Import")}</Button>
    </div>
    {advanced && free && !video && <>
      <div className="sb-slab">
        <Way kind="sticker" title={tr("Legacy sticker")} detail={tr("Carries identity and specs only. Use Share PNG or Share GIF above for playback.")}
          disabled={!!busy} busy={busy} run={run} />
      </div>
      <div className="sb-actions">
        <Button variant="outline" size="sm" disabled={!!busy} onClick={() => void run("card", "copy")}><CopyIcon />{tr("Copy .ryokucard")}</Button>
        <Button variant="outline" size="sm" disabled={!!busy} onClick={() => void run("card", "save")}><DownloadSimpleIcon />{tr("Save .ryokucard")}</Button>
      </div>
    </>}

    {rarity && <section className="sb-rarity" aria-label={tr("Rarity")}>
      <h2>{(["uncommon", "ultra-rare", "epic"].includes(rarity.tier.id) ? tr("Your machine draws an %1 card", tierName(rarity.tier)) : tr("Your machine draws a %1 card", tierName(rarity.tier)))}</h2>
      <p className="sb-note">{rarity.next
        ? tr("%1 points. %2 more for %3.", rarity.points, rarity.toNext, tierName(rarity.next))
        : tr("%1 points, the rarest card there is.", rarity.points)}</p>
      <dl className="sb-parts">
        {rarity.parts.map(part => <div key={part.id}><dt>{partName(part.id)}</dt><dd data-zero={part.points > 0 ? undefined : ""}>+{part.points}</dd></div>)}
      </dl>
      {rarity.displays.count > 1 && <div>
        <p className="sb-note">{tr("%1 connected displays · %2 extra points", rarity.displays.count, rarity.displays.extras)}</p>
        <ul className="sb-screens">
          {rarity.displays.screens.slice(0, 6).map((screen, at) => <li key={at}>
            <span>{`${screen.name || tr("Display")} · ${screen.width}×${screen.height} · ${Math.round(screen.refresh)} Hz`}</span>
            <span data-zero={screen.points > 0 ? undefined : ""}>+{screen.points}</span>
          </li>)}
        </ul>
      </div>}
      <ol className="sb-tiers">
        {Rarity.tiers.map((tier, at) => <li key={tier.id} aria-current={at === rarity.level ? "true" : undefined} data-reached={at <= rarity.level ? "" : undefined}>
          <span aria-hidden>{tier.mark}</span><span>{tierName(tier)}</span><span>{tr("%1 pts", tier.min)}</span>
        </li>)}
      </ol>
    </section>}

    <OnlineSwitch />
    <div className="sb-actions">
      <Button variant="outline" size="sm" onClick={() => void stock()}><ArrowCounterClockwiseIcon />{tr("Back to stock")}</Button>
      {undo && <Button variant="ghost" size="sm" onClick={() => void restore()}>{tr("Undo")}</Button>}
    </div>
    <p className="sb-note sb-small">{tr("Send your card picture to a friend. Collect their pictures in your Binder, compare your machines, or use their picture without changing your words.")}</p>
  </div>;
}

export default { id: "share", aliases: [], get title() { return tr("Share"); }, icon: ShareNetworkIcon, order: 4, Component: Share } satisfies Section;
