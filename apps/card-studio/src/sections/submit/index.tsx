// The Submit place (CardSubmitTab.qml, CardSubmissionPanel.qml, PublishPanel.qml, design.md R35):
// a design pack or a picture sent for online review under the Ryoku Account. Go checks, packs,
// signs and uploads; this shows the exact draft and carries the person's three consents. Nothing
// is sent until they press the last button, and `studio submit` is never run.
import { Checkbox } from "@base-ui/react/checkbox";
import { CheckIcon, PaperPlaneTiltIcon } from "@phosphor-icons/react";
import { useCallback, useEffect, useRef, useState } from "react";
import * as account from "../../shared/api/account.ts";
import * as badgeApi from "../../shared/api/badge.ts";
import * as core from "../../shared/api/core.ts";
import { tr } from "../../shared/i18n.ts";
import { toast } from "../../shell/toasts.tsx";
import { store, useStore } from "../../store/index.ts";
import { Button } from "../../ui/button";
import * as badge from "../current/badge/store.ts";
import type { Section } from "../registry.ts";
import { budget, cardConsentReady, draftFits, draftText, planeLine, sizeText } from "./submit.ts";
import "../current/badge/badge.css";
import "./submit.css";

const say = (error: unknown) => (error instanceof Error ? error.message : String(error)).replace(/^ryoku-hub:\s*/, "");

function Consent({ label, name, detail, checked, set, disabled }: {
  label: string; name: string; detail: string; checked: boolean; set: (on: boolean) => void; disabled: boolean;
}) {
  return <label className="sb-check">
    <Checkbox.Root data-slot="checkbox" aria-label={name} checked={checked} disabled={disabled} onCheckedChange={set}>
      <Checkbox.Indicator><CheckIcon weight="bold" /></Checkbox.Indicator>
    </Checkbox.Root>
    <span><strong>{label}</strong><small>{detail}</small></span>
  </label>;
}

// PublishPanel: the check's problems with their fixes, then the pack's size, then Continue
function Ready({ id, name, ember, onPack }: { id: string; name: string; ember: boolean; onPack: (path: string) => void }) {
  const [report, setReport] = useState<account.CheckReport | null>(null);
  const [outcome, setOutcome] = useState<account.PackOutcome | null>(null);
  const [busy, setBusy] = useState<"" | "check" | "pack">(""), [failure, setFailure] = useState("");
  const free = useStore(s => !!s.project?.card.sticker?.enabled);
  const run = useCallback(async () => {
    setReport(null);
    setOutcome(null);
    setFailure("");
    setBusy("check");
    try {
      // what the disk holds is what gets checked (R22)
      if (!(await store.flush())) throw new Error(store.snapshot().error ?? tr("The open design could not be saved, so it stays open."));
      const found = await account.check(id);
      if (!Array.isArray(found.problems)) throw new Error(tr("The design could not be checked. Try again."));
      setReport(found);
      if (found.problems.length === 0) {
        setBusy("pack");
        setOutcome(await account.pack(id));
      }
    } catch (error) {
      setFailure(say(error) || tr("The design could not be checked. Try again."));
    } finally {
      setBusy("");
    }
  }, [id]);
  const baked = !!outcome?.ok && !!outcome.pack;
  const heavy = report && budget(report);
  return <section className="sb-ready" aria-label={tr("Get your design ready for friends")}>
    <h2>{tr("Get your design ready for friends")}</h2>
    <p className="sb-note">{name}</p>
    {free && <p className="sb-note">{tr("Card updates use Classic. An empty background takes a still of your world. Use Share for a playable edition.")}</p>}
    <p className="sb-note">{tr("A person at Ryoku looks at every design before friends see it. It passes when everything on it is yours or free to use, nothing on it is unsafe for work or aimed at someone, and the words are easy to read.")}</p>
    {report?.problems.map(item => <div key={item.problem} className="sb-slab sb-problem" role="alert">
      <p className="sb-note" style={{ color: "var(--ink)", fontWeight: 600 }}>{item.problem}</p><p className="sb-note">{item.fix}</p>
    </div>)}
    {busy === "pack" && <p className="sb-note" role="status">{tr("Drawing the design and packing it")}</p>}
    {heavy && heavy.fraction > 0.5 && <div className="sb-meter">
      <div className="sb-row" style={{ padding: 0 }}><strong>{tr("Motion budget")}</strong>
        <span className="sb-mono" data-over={heavy.over ? "" : undefined} data-near={heavy.near ? "" : undefined}>{tr("%1%", Math.round(heavy.fraction * 100))}</span></div>
      <meter min={0} max={1} value={Math.min(1, heavy.fraction)} aria-label={tr("Motion budget")} />
      {heavy.hint && <p className="sb-note sb-small">{heavy.hint}</p>}
    </div>}
    {outcome && !!outcome.limit && <div className="sb-meter">
      <strong>{tr("%1 of %2", sizeText(outcome.stored ?? 0), sizeText(outcome.limit))}</strong>
      <meter min={0} max={1} value={Math.min(1, (outcome.stored ?? 0) / outcome.limit)} aria-label={tr("%1 of %2", sizeText(outcome.stored ?? 0), sizeText(outcome.limit))} />
      <ul className="sb-screens">
        {Object.entries(outcome.planes ?? {}).map(([plane, info]) => <li key={plane}><span>{planeLine(plane, info.frames)}</span><span>{sizeText(info.bytes)}</span></li>)}
      </ul>
    </div>}
    {(failure || (outcome && !outcome.ok)) && <p className="sb-note" data-error role="alert">
      {failure || outcome?.error || tr("The design could not be drawn. Try again.")}</p>}
    <div className="sb-actions">
      <Button variant={baked ? "default" : "outline"} disabled={busy !== ""} aria-busy={busy !== "" || undefined}
        onClick={() => baked ? onPack(outcome!.pack!) : void run()}>
        {baked ? tr("Continue to submission") : report || failure ? tr("Check again") : tr("Check and get ready")}
      </Button>
      {baked && <Button variant="ghost" disabled={busy !== ""} onClick={() => void run()}>{tr("Check again")}</Button>}
    </div>
    <p className="sb-note sb-small">{ember
      ? tr("You have Ryoku Ember. Once approved, friends see your design moving and kept up to date.")
      : tr("Submitting needs a Ryoku account with Ryoku Ember. Without it you can still wear the design and share it as a picture or a GIF.")}</p>
  </section>;
}

export function Submit() {
  const [status, setStatus] = useState<account.AccountStatus>({ state: "unread" });
  const [kind, setKind] = useState<"design" | "hero">("design");
  const [path, setPath] = useState("");
  const [draft, setDraft] = useState<account.Draft | null>(null);
  const [submission, setSubmission] = useState<account.Submission | null>(null);
  const [busy, setBusy] = useState(""), [error, setError] = useState(""), [message, setMessage] = useState("");
  const [rights, setRights] = useState(false), [policy, setPolicy] = useState(false), [review, setReview] = useState(false);
  const id = useStore(s => s.id), name = useStore(s => s.project?.name ?? "");
  const mounted = useRef(true);

  const signedIn = status.state === "signed_in";
  const ember = signedIn && status.creator?.active === true;
  const consented = cardConsentReady(status);
  const shown = draftFits(draft, status) ? draft : null;
  const forget = () => { setRights(false); setPolicy(false); setReview(false); };

  // CardAccount.run: one account call at a time; a failed submission call reads the local job
  async function run<T>(what: string, work: () => Promise<T>, done: (value: T) => void) {
    if (busy) return;
    setBusy(what);
    setError("");
    try {
      done(await work());
    } catch (failure) {
      setError(say(failure));
      const local = (failure as { data?: { local?: account.Submission | null } }).data?.local;
      if (local?.id) setSubmission(local);
    } finally {
      if (mounted.current) setBusy("");
    }
  }
  const refresh = useCallback(() => run("status", account.status, value => {
    setStatus(value);
    if (value.job?.id) setSubmission(value.job);
  }), [busy]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    mounted.current = true;
    void refresh();
    const focus = () => { if (document.visibilityState === "visible") void refresh(); };
    window.addEventListener("focus", focus);
    return () => { mounted.current = false; window.removeEventListener("focus", focus); };
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const prepare = () => run("prepare", () => account.prepare(kind, path.trim()), value => { setDraft(value); forget(); });
  const send = () => shown && run("submit", () => account.submit(shown), value => {
    setSubmission(value);
    setDraft(null);
    forget();
    setMessage(tr("Submitted for independent inspection and review. Queued is not approved."));
  });
  const act = (action: account.JobAction) => run(action, () => account.job(action, submission?.id), value => {
    if (value) setSubmission(value);
    if (action === "select" || action === "clear") {
      // the next sync publishes the selection (design.md R34)
      void badgeApi.publish();
      void badge.refresh(false);
      void refresh();
    }
  });
  const choose = async (what: "design" | "hero") => {
    try {
      const chosen = what === "design" ? await badgeApi.folder() : await core.openFile("picture");
      if (!chosen) return;
      setKind(what);
      setPath(chosen);
      setDraft(null);
    } catch (failure) {
      toast(say(failure), { error: true });
    }
  };
  const openAccount = () => account.open().catch(failure => setError(say(failure)));
  const idle = busy === "";
  const state = submission?.state ?? "";

  return <div className="sb-page" data-place="submit">
    <h1>{tr("Submit")}</h1>
    <p className="sb-note">{signedIn
      ? tr("Submissions go out under your Ryoku Account. Making and wearing cards offline needs no account.")
      : tr("Submitting a design for online review needs your Ryoku Account. Making and wearing cards offline needs none.")}</p>
    <div className="sb-actions">
      <Button variant={signedIn ? "outline" : "default"} onClick={() => void openAccount()}>{tr("Open Ryoku Account")}</Button>
      <Button variant="ghost" disabled={!idle} onClick={() => void refresh()}>{tr("Refresh")}</Button>
    </div>
    {error && <p className="sb-note" data-error role="alert">{error}</p>}
    {message && <p className="sb-note" role="status">{message}</p>}

    {id && <Ready id={id} name={name} ember={ember} onPack={next => { setKind("design"); setPath(next); setDraft(null); }} />}

    {signedIn && <section className="sb-submit" aria-label={tr("Submit for online review")}>
      <h2>{tr("Submit for online review")}</h2>
      <p className="sb-note">{tr("The exact original ZIP and a separate device-signed inventory go to private quarantine. Local checking is not an approval or a proof of rights. Independent inspection and authorized content review must finish before publication. Your signature confirms this action and these bytes, not a mathematical proof that a local check happened.")}</p>
      {!consented && <p className="sb-note" data-error>{tr("Accept the account terms and online card policy in Ryoku Account to inspect a submission.")}</p>}
      {!ember && <p className="sb-note" data-error>{tr("Submitting needs a Ryoku account with Ryoku Ember. Without it you can still wear the design and share it as a picture or a GIF.")}</p>}
      <div className="sb-actions" role="group" aria-label={tr("Submission kind")}>
        <Button variant={kind === "design" ? "default" : "outline"} size="sm" aria-pressed={kind === "design"} disabled={!idle}
          onClick={() => { setKind("design"); setDraft(null); }}>{tr("Design pack")}</Button>
        <Button variant={kind === "hero" ? "default" : "outline"} size="sm" aria-pressed={kind === "hero"} disabled={!idle}
          onClick={() => { setKind("hero"); setDraft(null); }}>{tr("Hero image")}</Button>
      </div>
      <div className="sb-actions">
        <Button variant="outline" size="sm" disabled={!idle} onClick={() => void choose("design")}>{tr("Design folder")}</Button>
        <Button variant="outline" size="sm" disabled={!idle} onClick={() => void choose("hero")}>{tr("Image or animation")}</Button>
      </div>
      <input className="sb-input" aria-label={tr("Submission source path")} placeholder={tr("Local design folder or ZIP, or image path")}
        value={path} disabled={!idle} dir="auto" onChange={event => { setPath(event.target.value); setDraft(null); }} />
      <div className="sb-actions">
        <Button variant="outline" aria-busy={busy === "prepare" || undefined} disabled={!idle || !ember || !consented || !path.trim().startsWith("/")}
          onClick={() => void prepare()}>{tr("Inspect exact submission")}</Button>
      </div>
      {shown && <div className="sb-draft">
        <p className="sb-note sb-mono" data-draft>{draftText(shown)}</p>
        <ul className="sb-screens sb-files">
          {shown.files.map(file => <li key={file.name}><span>{file.name}</span><span>{tr("%1 bytes", file.bytes)} · {file.sha}</span></li>)}
        </ul>
        <div className="sb-slab">
          <Consent label={tr("I own this content or have permission to publish it")} detail={tr("Including depicted people's consent and every bundled asset")}
            name={tr("Confirm content rights")} checked={rights} set={setRights} disabled={!idle} />
          <Consent label={tr("I accept the disclosed current online-card policy")} detail={tr("For this exact submission; no future signatures or payments")}
            name={tr("Confirm submission policy")} checked={policy} set={setPolicy} disabled={!idle} />
          <Consent label={tr("I reviewed the full intended animation and permit inspection")} detail={tr("Private quarantine, technical inspection and authorized content review as disclosed")}
            name={tr("Confirm inspection and review consent")} checked={review} set={setReview} disabled={!idle} />
        </div>
        <div className="sb-actions">
          <Button disabled={!idle || !ember || !consented || !rights || !policy || !review} aria-busy={busy === "submit" || undefined}
            onClick={() => void send()}><PaperPlaneTiltIcon />{tr("Sign exact bytes and submit")}</Button>
        </div>
      </div>}
      {submission?.id && <div className="sb-job">
        <h2>{tr("Submission status")}</h2>
        <input className="sb-input sb-mono" readOnly aria-label={tr("Submission job UUID")} value={submission.id} />
        <p className="sb-note">{tr("State: %1. Uploading, queued, inspecting, needs review and awaiting signature are not approval. Refresh to read the service's current state.", state)}</p>
        <div className="sb-actions">
          <Button variant="outline" size="sm" disabled={!idle} onClick={() => void act("status")}>{tr("Refresh job")}</Button>
          {state === "uploading" && <Button variant="outline" size="sm" disabled={!idle} onClick={() => void act("upload")}>{tr("Retry immutable upload")}</Button>}
          {["uploading", "queued"].includes(state) && <Button variant="ghost" size="sm" disabled={!idle} onClick={() => void act("cancel")}>{tr("Cancel job")}</Button>}
          {state === "approved" && <Button size="sm" disabled={!idle} onClick={() => void act("select")}>{tr("Use approved publication")}</Button>}
        </div>
      </div>}
      <p className="sb-note">{status.selection
        ? tr("Selected approved publication: %1. Selection does not turn live-card sync on.", status.selection)
        : tr("No approved publication selected. Signed static sharing remains separate; live-card sync stays off unless you choose it.")}</p>
      {status.selection && <div className="sb-actions"><Button variant="ghost" size="sm" disabled={!idle} onClick={() => void act("clear")}>{tr("Clear approved selection")}</Button></div>}
    </section>}
  </div>;
}

export default { id: "submit", aliases: [], get title() { return tr("Submit"); }, icon: PaperPlaneTiltIcon, order: -1, Component: Submit } satisfies Section;
