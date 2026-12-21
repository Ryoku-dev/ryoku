// CardEditor.qml's Adjust tab (643-757) at cs/base 538ac4736: the look, the frame, and every slider
// with its own reset. The drag and the wheel on the preview write the same settings (G19), which the
// preview keeps beside this column.
import { useCurrent } from "../context.ts";
import { tr } from "../../../shared/i18n.ts";
import { Button } from "../../../ui/button.tsx";
import { Choice, Field, Slide, Toggle } from "../controls.tsx";
import { FALLBACK, lookOf, RESTORE, round, TUNES } from "../hero.ts";

const valueOf = (hero: Record<string, unknown>, key: string, fallback: number) =>
  typeof hero[key] === "number" ? hero[key] as number : fallback;

function AdjustTab() {
  const { card, hero, edits, narrow } = useCurrent();
  const custom = hero.kind === "custom";
  const look = lookOf(hero);
  const stored = (card?.profile.hero ?? {}) as Record<string, unknown>;

  if (!custom) return <div className="tab-form"><p>{tr("Choose your own picture in Picture, then frame and tune it here.")}</p></div>;

  return <div className="tab-form">
    <Field title={tr("Look")} detail={tr("How your picture is drawn")} control={<Choice name={tr("Look")} value={look}
      onChange={value => void edits.setHero({ style: value }, tr("Card look"))}
      options={[{ value: "photo", label: tr("Photo") }, { value: "mono", label: narrow ? tr("Mono") : tr("Black & white") }, { value: "dither", label: tr("Dots") }]} />} />
    <Field title={tr("Frame")} detail={tr("Fill the figure's space, or show the whole picture")} control={<Choice name={tr("Frame")}
      value={hero.fit === true ? "fit" : "fill"} onChange={value => void edits.setHero({ fit: value === "fit" }, tr("Card frame"))}
      options={[{ value: "fill", label: tr("Fill") }, { value: "fit", label: narrow ? tr("Fit") : tr("Whole picture") }]} />} />
    {TUNES.filter(tune => !("look" in tune) || tune.look === look).map(tune => {
      const at = valueOf(stored, tune.key, tune.fallback);
      return <Field key={tune.key} title={tune.label()} changed={Math.abs(at - tune.fallback) > 0.001}
        onReset={() => void edits.setHero({ [tune.key]: FALLBACK[tune.key as keyof typeof FALLBACK] ?? tune.fallback }, tune.label())}
        control={<Slide name={tune.label()} from={tune.from} to={tune.to} value={at}
          onChange={value => void edits.setHero({ [tune.key]: round(value) }, tune.label())} />} />;
    })}
    {look === "dither" && <Field title={tr("Ink the dark parts")} detail={tr("For a dark subject on a pale background")}
      control={<Toggle name={tr("Ink the dark parts")} checked={hero.invert === true}
        onChange={on => void edits.setHero({ invert: on }, tr("Card ink"))} />} />}
    <Field title={tr("Start over")} detail={tr("Framing and tone back as they were, the picture kept")}
      control={<Button size="compact" variant="ghost-muted" onClick={() => void edits.setHero(RESTORE, tr("Card picture"))}>
        <span>{tr("Reset")}</span>
      </Button>} />
  </div>;
}

export default { id: "adjust", get title() { return tr("Adjust"); }, order: 3, Component: AdjustTab };
