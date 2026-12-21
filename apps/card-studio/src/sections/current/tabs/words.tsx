// CardEditor.qml's Words tab (759-802) at cs/base 538ac4736: the name, the line under it, the big
// words and, for a Stand card, the Stand's own name. A field keeps the profile's stored text and
// writes when the person leaves it, checked as Go checks it (R33).
import { useState } from "react";
import * as Stand from "@hub/registry/stand.js";
import { tr } from "../../../shared/i18n.ts";
import { useCurrent } from "../context.ts";
import { Word } from "../controls.tsx";
import { LIMITS, listRefusal, refusal, splitWords, unchanged } from "../words.ts";

const STOCK = "For the sake of power and beauty.";

function WordsTab() {
  const { card, hero, edits } = useCurrent();
  const text = card?.profile.text ?? {};
  // what the person typed, with the stored text it was typed over
  const [fields, setFields] = useState<Record<string, { text: string; base: string } | undefined>>({});
  const standStyle = (card?.badge?.styles ?? []).includes("stand") && card?.profile.style === "stand";
  // a stored word the profile changed under the person re-appears in its box; a refresh that
  // left it alone keeps what is being typed or refused
  const shown = (path: string, value: string) => fields[path]?.base === value ? fields[path].text : value;

  const lines = [
    { path: "text.name", label: tr("Name"), value: text.name ?? "", placeholder: card?.facts.user ?? tr("Your name"), limit: LIMITS.name },
    { path: "text.tagline", label: tr("Line under the name"), value: text.tagline ?? "", placeholder: tr(STOCK), limit: LIMITS.tagline },
    { path: "text.epithets", label: tr("Big words"), value: (text.epithets ?? []).join(", "), placeholder: "Ryoku", list: true },
  ].concat(standStyle ? [{
    path: "text.standName", label: tr("Stand's name"), value: text.standName ?? "",
    placeholder: Stand.standName(text.tagline || tr(STOCK), tr(STOCK)), limit: LIMITS.standName,
  }] : []);

  const commit = (line: (typeof lines)[number], value: string) => {
    // an unchanged field writes nothing (CardEditor.qml: `if (text === stored) return`)
    if (line.list) {
      const words = splitWords(value);
      if (listRefusal(words) || unchanged(value, line.value, true)) return;
      return void edits.set(line.path, words, line.label);
    }
    if (refusal(value, (line as { limit?: number }).limit ?? LIMITS.name) || unchanged(value, line.value)) return;
    void edits.set(line.path, value, line.label);
  };

  return <div className="tab-form">
    {lines.map(line => {
      const value = shown(line.path, line.value);
      const bad = line.list ? listRefusal(splitWords(value)) : refusal(value, (line as { limit?: number }).limit ?? LIMITS.name);
      return <Word key={line.path} name={line.label} value={value} placeholder={line.placeholder} refusal={bad}
        onChange={next => setFields(current => ({ ...current, [line.path]: { text: next, base: line.value } }))}
        onDone={value2 => {
          // a refused word stays in its box with the reason, so the person sees what to fix
          if (!bad) setFields(current => ({ ...current, [line.path]: undefined }));
          commit(line, value2);
        }} />;
    })}
    {hero.kind === "default" && <p>{tr("The stock figure keeps its own name.")}</p>}
  </div>;
}

export default { id: "words", get title() { return tr("Words"); }, order: 4, Component: WordsTab };
