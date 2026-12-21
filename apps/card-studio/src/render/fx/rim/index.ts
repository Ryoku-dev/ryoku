import { shaderPass } from "../pass.ts";
import fragment from "./rim.frag?raw";

// Home's figure lit from the pointer (its layer effect), not the card
export default shaderPass("rim", fragment, { sized: (w, h) => ({ texel: [1 / Math.max(1, w), 1 / Math.max(1, h)] }) });
