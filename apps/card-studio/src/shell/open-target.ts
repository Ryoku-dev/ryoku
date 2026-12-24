// What a deep link asks the shell to do: which place to show and what to open in it.
// `share/<id>` opens the design and then its Share dialog; plain `share` shares the card Home wears,
// over Your card.
// A Design link with no design opens the remembered one (startDesign), never racing a load.
export interface OpenPlan { place: string; load: string | null; share: boolean; start: boolean }

export function planOpen(section: string, project: string | null, openId: string | null): OpenPlan {
  const share = section === "share";
  const place = !share ? section : project ? "design" : "current";
  return {
    place,
    load: project && project !== openId && !share ? project : null, // the dialog opens its own design
    share,
    start: !project && !openId && (place === "design" || place === "assistant"),
  };
}
