// CardEditor.qml's Layout tab (804-870) at cs/base 538ac4736: what Home opens on, how much of the
// plate it shows, which side the figure stands on, and the parts that are switched by hand. The
// preview turns to the plate here, drawn in plate.tsx rather than loading Home's own page.
import { useCurrent } from "../context.ts";
import { tr } from "../../../shared/i18n.ts";
import type { Value } from "../undo.ts";
import { Choice, Field, Toggle } from "../controls.tsx";

// which parts each choice turns on; the choice and the parts are one change, so one Undo
const PRESETS: Record<string, Record<string, boolean>> = {
  full: { epithets: true, telemetry: true, specs: true },
  minimal: { epithets: false, telemetry: false, specs: true },
};
const PARTS = [
  { id: "epithets", label: () => tr("Big words") },
  { id: "telemetry", label: () => tr("Live readings") },
  { id: "specs", label: () => tr("Display, window manager and uptime") },
];

const matches = (blocks: Record<string, Value>, preset: string) =>
  PARTS.every(part => (blocks[part.id] ?? true) === PRESETS[preset][part.id]);

function LayoutTab() {
  const { card, edits, onView } = useCurrent();
  const profile = card?.profile ?? {};
  const blocks = (profile.blocks ?? {}) as Record<string, Value>;
  const home = profile.homeView === "card" ? "card" : "plate";
  const chosen = String(profile.preset || "full");

  const setLayout = (preset: string) => {
    if (chosen === preset && matches(blocks, preset)) return;
    void edits.set("layout", { preset, blocks: { ...blocks, ...PRESETS[preset] } }, tr("Card layout"));
  };

  return <div className="tab-form">
    <Field title={tr("Home shows")} detail={tr("The plate with your figure, or your system card")}
      control={<Choice name={tr("Home shows")} value={home}
        onChange={value => { void edits.set("homeView", value, tr("Home view")); onView(value === "card" ? "card" : "home"); }}
        options={[{ value: "plate", label: tr("The plate") }, { value: "card", label: tr("The card") }]} />} />
    <Field title={tr("Show")} detail={tr("Everything, or just the name, figure and a few facts")}
      control={<Choice name={tr("Show")} value={matches(blocks, "minimal") ? "minimal" : "full"} onChange={setLayout}
        options={[{ value: "full", label: tr("Everything") }, { value: "minimal", label: tr("A little") }]} />} />
    <Field title={tr("Figure on the")} control={<Choice name={tr("Figure on the")} value={profile.heroSide === "left" ? "left" : "right"}
      onChange={value => void edits.set("heroSide", value, tr("Card figure side"))}
      options={[{ value: "left", label: tr("Left") }, { value: "right", label: tr("Right") }]} />} />
    {PARTS.filter(part => part.id !== "epithets" || home !== "card").map(part => <Field key={part.id} title={part.label()}
      changed={blocks[part.id] === false} onReset={() => void edits.set("blocks." + part.id, true, part.label())}
      control={<Toggle name={part.label()} checked={blocks[part.id] !== false}
        onChange={on => void edits.set("blocks." + part.id, on, part.label())} />} />)}
  </div>;
}

export default { id: "layout", get title() { return tr("Layout"); }, order: 5, Component: LayoutTab };
