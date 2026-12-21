// The Ryoku mark at the top of the rail (RyokuMark.qml: the cut 力 in ink and the accent), drawn
// from the same two SVG paths the card's seal uses.
import brand from "../../../../docs/lithic/library/qml/Lithic/RyokuMark.qml?raw";
import { markPaths } from "../render/card/geometry.ts";

const [ink, accent] = markPaths(brand);

export const RyokuMark = () => <svg viewBox="0 0 556 482" aria-hidden="true" focusable="false">
  <path d={ink} fill="currentColor" fillRule="nonzero" />
  <path d={accent} fill="var(--mark-accent, currentColor)" fillRule="nonzero" />
</svg>;
