// What a deep link asks the shell to do: which place to show and what to open in it.
// `share/<id>` opens the design and then its Share dialog; plain `share` stays the Share place.
// A Design link with no design opens the remembered one (startDesign), never racing a load.
export interface OpenPlan { place: string; load: string | null; share: boolean; start: boolean }

export function planOpen(section: string, project: string | null, openId: string | null): OpenPlan {
  const share = section === "share" && !!project;
  const place = share ? "design" : section;
  return {
    place,
    load: project && project !== openId ? project : null,
    share,
    start: !project && !openId && (place === "design" || place === "assistant"),
  };
}
