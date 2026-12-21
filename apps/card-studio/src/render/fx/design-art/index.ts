import { shaderPass } from "../pass.ts";
import fragment from "./design-art.frag?raw";

// ArtLayers' composite: source0 to source3 and the lettering come in params, so input is unused
export default shaderPass("design-art", fragment, { sized: (w, h) => ({ aspect: w / Math.max(1, h) }) });
