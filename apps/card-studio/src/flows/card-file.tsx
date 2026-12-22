// CardFileMake.qml: a design as one sealed .ryocard file and the QR that opens it, with the same
// checks the person who adds it will see.
import { CheckCircleIcon, WarningIcon, XCircleIcon } from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import * as api from "../shared/api/cardfile.ts";
import { tr } from "../shared/i18n.ts";
import type { EditorStore } from "../store/store.ts";
import { Button } from "../ui/button.tsx";
import { savedDesign } from "./design-project.ts";

const RANK = { fail: 0, warn: 1, pass: 2 };
const MARK = { fail: XCircleIcon, warn: WarningIcon, pass: CheckCircleIcon };
const words = { fail: () => tr("Failed"), warn: () => tr("Warning"), pass: () => tr("Passed") };

// CardSheet.js rows(): failures first, and a badge that did not verify is not mentioned
export const rows = (checks: api.Check[]) => checks
  .filter(check => check.id !== "badge" || check.state === "pass")
  .sort((a, b) => RANK[a.state] - RANK[b.state]);

export function CardFile({ store, id, name, busy, setBusy }: { store: EditorStore; id: string; name: string; busy: boolean; setBusy(busy: boolean): void }) {
  const [making, setMaking] = useState(false);
  const [made, setMade] = useState<api.Made | null>(null);
  const [error, setError] = useState("");
  const [note, setNote] = useState("");
  useEffect(() => () => { void api.forget().catch(() => undefined); }, []);

  async function act(run: () => Promise<void>) {
    setError(""); setNote("");
    try { await run(); } catch (error) { setError((error as Error).message); }
  }
  async function make() {
    if (busy) return;
    setBusy(true); setMaking(true); setMade(null);
    await act(async () => {
      await savedDesign(store, id);
      const next = await api.make(id, name);
      setMade(next);
      setError(next.error);
    });
    setBusy(false); setMaking(false);
  }
  return <section>
    <div className="flow-setting"><div><h3>{tr("Card file")}</h3>
      <p>{tr("One file that holds your whole card, with your own QML if you wrote some. It opens only with its QR.")}</p></div>
      <Button size="compact" variant="outline" disabled={busy} onClick={() => void make()}>{made?.ok ? tr("Make it again") : tr("Make a card file")}</Button>
    </div>
    {making && <p role="status">{tr("Drawing the card, checking it and sealing it. This can take a minute.")}</p>}
    {error && <p role="alert">{error}</p>}
    {made?.ok && <>
      <p role="status">{tr("Saved to %1", made.shown)}</p>
      <img className="flow-qr" src={made.qr} alt={tr("QR of the card file")} />
      <div className="flow-actions">
        <Button size="compact" variant="outline" onClick={() => void act(async () => { await api.copyQr(); setNote(tr("QR text copied")); })}>{tr("Copy QR text")}</Button>
        <Button size="compact" variant="outline" onClick={() => void act(async () => { setNote(tr("QR picture saved to %1", (await api.saveQr()).shown)); })}>{tr("Save QR picture")}</Button>
      </div>
      {note && <p role="status">{note}</p>}
      <p>{tr("Send the file and the QR. Whoever has both can open the card.")}</p>
    </>}
    {!!made?.checks.length && <>
      <h3>{tr("What the person who adds it will see")}</h3>
      <ul className="flow-checks">{rows(made.checks).map((check, n) => {
        const Mark = MARK[check.state];
        return <li key={n} data-state={check.state}><Mark weight="fill" role="img" aria-label={words[check.state]()} />
          <div><strong>{check.title}</strong><p>{check.detail}</p></div></li>;
      })}</ul>
    </>}
  </section>;
}
