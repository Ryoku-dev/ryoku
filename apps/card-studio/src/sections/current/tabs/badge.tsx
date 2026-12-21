// BadgeTab.qml: the team badge and the card's own design, through Go (`badge ...`, `design ...`).
// Every job ends with a fresh `badge status`. Owner tools show only for the owner's machine.
import { useEffect, useState } from "react";
import { ask } from "../../../shell/dialogs.tsx";
import { toast } from "../../../shell/toasts.tsx";
import * as badgeApi from "../../../shared/api/badge.ts";
import { afterWear } from "../../../shared/api/card.ts";
import * as core from "../../../shared/api/core.ts";
import { tr } from "../../../shared/i18n.ts";
import { Button } from "../../../ui/button";
import { Toggle } from "../controls.tsx";
import { OnlineSwitch, useBadge } from "../badge/online.tsx";
import * as badge from "../badge/store.ts";
import "../badge/badge.css";

const ROLES = ["tester", "contributor", "nixos", "core", "founder"] as const;
const roleName = (role: string) => ({
  tester: tr("Tester"), contributor: tr("Contributor"), nixos: tr("NixOS"), core: tr("Core"), founder: tr("Founder"),
})[role as (typeof ROLES)[number]] ?? role;
const capital = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);
const packName = (name?: string) => `ryoku-design-${String(name ?? "card").toLowerCase().replace(/[^a-z0-9_-]+/g, "-")}.zip`;

function Text({ label, value, set, placeholder, readOnly }: {
  label: string; value: string; set?: (value: string) => void; placeholder?: string; readOnly?: boolean;
}) {
  return <input className="sb-input" aria-label={label} placeholder={placeholder} value={value} readOnly={readOnly} dir="auto"
    onChange={event => set?.(event.target.value)} />;
}

function Certificate() {
  const { status } = useBadge();
  const held = status?.badge;
  if (!held) return null;
  const show = () => void ask({
    title: tr("Badge certificate"),
    body: [capital(held.role), held.login, tr("Issued by %1 · %2", held.issuer || "neur0map", held.issued),
      held.program ? tr("Program: %1", held.program) : "", held.code ? tr("Badge code: %1", held.code) : ""].filter(Boolean).join("\n"),
    actions: [tr("Close")],
  });
  return <Button variant="outline" size="sm" onClick={show}>{tr("View certificate")}</Button>;
}

function Owner() {
  const state = useBadge();
  const idle = state.job === "";
  const [request, setRequest] = useState(""), [login, setLogin] = useState(""), [role, setRole] = useState<string>("tester");
  const [program, setProgram] = useState(""), [sha, setSha] = useState(""), [revoked, setRevoked] = useState("");
  const copy = (text: string) => core.writeText(text).catch(() => toast(tr("The code could not be copied. Select it and copy it yourself."), { error: true }));
  return <section className="sb-owner" aria-label={tr("Owner tools")}>
    <h2>{tr("Owner tools")}</h2>
    <div className="sb-field">
      <Text label={tr("Member's request code")} placeholder={tr("Member's request code")} value={request} set={setRequest} />
      <Text label={tr("GitHub login")} placeholder={tr("GitHub login")} value={login} set={setLogin} />
      <select className="sb-input" aria-label={tr("Badge role")} value={role} onChange={event => setRole(event.target.value)}>
        {ROLES.map(name => <option key={name} value={name}>{roleName(name)}</option>)}
      </select>
      <Text label={tr("Program tested, optional (for example Ryoku v2 Hyperion)")} placeholder={tr("Program tested, optional (for example Ryoku v2 Hyperion)")} value={program} set={setProgram} />
    </div>
    <div className="sb-actions">
      <Button disabled={!idle || !request.trim() || !login.trim()} onClick={() => void badge.issue({ request, login, role, program })}>{tr("Make a code")}</Button>
    </div>
    {state.issuedCode && <div className="sb-actions">
      <input className="sb-input sb-mono" aria-label={tr("Issued badge code")} readOnly value={state.issuedCode} />
      <Button variant="outline" size="sm" onClick={() => void copy(state.issuedCode)}>{tr("Copy code")}</Button>
    </div>}
    <h2>{tr("Preview a submitted design")}</h2>
    <Text label={tr("Paste the SHA from Mika's review")} placeholder={tr("Paste the SHA from Mika's review")} value={sha} set={setSha} />
    <div className="sb-actions">
      <Button variant="outline" disabled={!idle || !sha.trim()} onClick={() => void badge.fetchPending(sha.trim())}>{tr("Preview submitted design")}</Button>
      <Button variant="ghost" disabled={!state.previewing} onClick={() => badge.setPreview(false)}>{tr("Clear preview")}</Button>
    </div>
    <Text label={tr("Badge code or badge id to revoke")} placeholder={tr("Badge code or badge id to revoke")} value={revoked} set={setRevoked} />
    <div className="sb-actions">
      <Button variant="outline" disabled={!idle || !revoked.trim()} onClick={() => void badge.revoke(revoked.trim())}>{tr("Revoke")}</Button>
    </div>
  </section>;
}

function BadgeTab() {
  const state = useBadge();
  const { status, checked } = state;
  const idle = state.job === "";
  const [folder, setFolder] = useState("");
  const [code, setCode] = useState("");
  const [out, setOut] = useState("");
  const [copyError, setCopyError] = useState("");
  const held = status?.badge ?? null;
  useEffect(() => { void badge.refresh(); }, []);
  useEffect(() => { void badgeApi.downloads().then(dir => setOut(current => current || `${dir}/${packName()}`), () => undefined); }, []);

  const copy = (text: string) => { setCopyError(""); core.writeText(text).catch(() => setCopyError(tr("The code could not be copied. Select it and copy it yourself."))); };
  const load = async () => {
    const chosen = await badgeApi.folder().catch(() => null);
    if (!chosen) return;
    setFolder(chosen);
    await badge.check(chosen);
  };
  const choosePackFolder = async () => {
    const chosen = await badgeApi.folder().catch(() => null);
    if (chosen) setOut(`${chosen}/${packName(checked?.design?.name)}`);
  };
  // the card in main reads the badge and the worn design again once a wear changed
  const refreshCard = (job: Promise<boolean>) => job.then(done => done ? afterWear().then(() => undefined, () => undefined) : undefined);
  const ok = !!checked?.ok && folder !== "";
  const design = status?.design ?? null, worn = status?.worn ?? null;
  const note = state.error || copyError || state.message;

  return <div className="sb-page" data-tab="badge">
    <header className="sb-row" style={{ padding: 0, alignItems: "flex-start" }}>
      <div className="sb-grow">
        <h1>{held ? capital(held.role) : tr("No badge yet")}</h1>
        <p className="sb-note">{held ? held.login : tr("Activate a code below")}</p>
        {held && <p className="sb-note sb-small">{tr("Issued by %1 · %2", held.issuer || "neur0map", held.issued)}</p>}
        {held?.program && <p className="sb-note sb-small">{tr("Program: %1", held.program)}</p>}
      </div>
      <Certificate />
    </header>
    {note && <p className="sb-note" role={state.error || copyError ? "alert" : "status"} data-error={state.error || copyError ? "" : undefined}>{note}</p>}
    <OnlineSwitch showsError={false} />

    <h2>{tr("Your request code")}</h2>
    <p className="sb-note">{tr("Testers and contributors: run /badge in your private Discord channel and paste the code it gives you. Team members: send this code to nero, and your badge arrives by itself. A code works only on this machine.")}</p>
    <Text label={tr("Your request code")} value={status?.request ?? ""} readOnly />
    <div className="sb-actions"><Button variant="outline" size="sm" disabled={!status?.request} onClick={() => copy(status!.request)}>{tr("Copy request code")}</Button></div>
    <Text label={tr("Badge activation code")} placeholder={tr("Paste your badge code")} value={code} set={setCode} />
    <div className="sb-actions"><Button disabled={!idle || !code.trim()} onClick={() => void badge.activate(code).then(done => done && setCode(""))}>{tr("Activate")}</Button></div>

    <h2>{tr("Your card design")}</h2>
    <p className="sb-note">{design ? tr("Approved design: %1. Friends see it on your card.", design.name)
      : worn ? tr("Wearing %1 on this machine. This local design is not published to friends.", worn.name)
      : tr("Wear your own design locally, without a badge or account. Online publication is a separate approval and entitlement.")}</p>
    {status?.wornError && <p className="sb-note" data-error>{tr("The design you wear no longer passes the check, so your card is classic: %1", status.wornError)}</p>}
    {status?.designError && <p className="sb-note" data-error>{status.designError}</p>}
    <p className="sb-note">{tr("A design folder holds design.json and its pictures, including animated WebP. It cannot contain QML, shaders or scripts.")}</p>
    <div className="sb-actions"><Button variant="outline" disabled={!idle} onClick={() => void load()}>{tr("Load design folder")}</Button></div>
    {folder && <p className="sb-note sb-mono">{folder}</p>}
    {checked && <p className="sb-note" data-error={checked.ok ? undefined : ""}>{checked.ok
      ? tr("Design checked · %1 files · %2 bytes", checked.files.length, checked.bytes)
      : tr("The design needs changes before it can be worn or packed.")}</p>}
    {(checked?.errors ?? []).map(text => <p key={text} className="sb-note" data-error>{text}</p>)}
    <label className="sb-row" style={{ padding: 0 }}>
      <span className="sb-grow">
        <strong>{tr("Preview on my card")}</strong>
        <small>{tr("Shows this design while you are on the Badge tab")}</small>
      </span>
      <Toggle name={tr("Preview on my card")} checked={state.previewing} disabled={!state.candidate} onChange={badge.setPreview} />
    </label>
    <div className="sb-actions">
      {!design && <Button variant="outline" disabled={!idle || !ok} onClick={() => void refreshCard(badge.wear(folder))}>{tr("Wear on this machine")}</Button>}
      {worn && <Button variant="ghost" disabled={!idle} onClick={() => void refreshCard(badge.unwear())}>{tr("Stop wearing")}</Button>}
      {design && <Button variant="ghost" disabled={!idle} onClick={() => void refreshCard(badge.retire())}>{tr("Take it off my card")}</Button>}
    </div>
    <p className="sb-note">{design
      ? tr("Taking an approved design off your card hides it from your friends' binders too. Ryoku's next approval of a design wears again; put this one back with ryoku-hub design restore.")
      : tr("A worn design stays on this machine's card. It is never sent to friends or Ryoku's servers.")}</p>
    <Text label={tr("Design pack save path")} value={out} set={setOut} />
    <div className="sb-actions">
      <Button variant="ghost" size="sm" onClick={() => void choosePackFolder()}>{tr("Choose save folder")}</Button>
      <Button disabled={!idle || !ok || !out.startsWith("/")} onClick={() => void badge.pack(folder, out)}>{tr("Save design pack")}</Button>
    </div>
    <p className="sb-note">{tr("Saving a pack does not approve or publish it. Friends receive custom motion only through the online review and entitlement checks.")}</p>
    {status?.owner && <Owner />}
  </div>;
}

export default { id: "badge", get title() { return tr("Badge"); }, order: 5, Component: BadgeTab };
