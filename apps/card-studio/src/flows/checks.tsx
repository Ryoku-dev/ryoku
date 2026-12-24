// What ryoku-hub found when it checked a card file, as its maker and the friend who opens it both
// see it: what needs a look first, and everything that passed behind one line.
import * as Sheet from "@hub/components/about/CardSheet.js";
import { CheckCircleIcon, WarningIcon, XCircleIcon } from "@phosphor-icons/react";
import type { Check } from "../shared/api/cardfile.ts";
import { tr } from "../shared/i18n.ts";

const MARK = { fail: XCircleIcon, warn: WarningIcon, pass: CheckCircleIcon };
const words = { fail: () => tr("Failed"), warn: () => tr("Warning"), pass: () => tr("Passed") };

function Rows({ checks }: { checks: Check[] }) {
  return <ul className="flow-checks">{checks.map((check, n) => {
    const Mark = MARK[check.state];
    return <li key={n} data-state={check.state}><Mark weight="fill" role="img" aria-label={words[check.state]()} />
      <div><strong>{check.title}</strong><p>{check.detail}</p></div></li>;
  })}</ul>;
}

export function Checks({ checks }: { checks: Check[] }) {
  const rows = Sheet.rows(checks), open = rows.filter(check => check.state !== "pass"), passed = rows.filter(check => check.state === "pass");
  return <>
    {open.length > 0 && <Rows checks={open} />}
    {passed.length > 0 && <details className="flow-fold"><summary>
      <CheckCircleIcon weight="fill" aria-hidden="true" />{passed.length === 1 ? tr("1 check passed") : tr("%1 checks passed", passed.length)}</summary>
      <Rows checks={passed} /></details>}
  </>;
}
