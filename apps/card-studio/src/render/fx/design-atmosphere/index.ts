import { shaderPass } from "../pass.ts";
import fragment from "./design-atmosphere.frag?raw";

// DesignEffects' hexgrid, circuit, scan, embers and aurora: mode 0 to 4, emission the glow mask
export default shaderPass("design-atmosphere", fragment, { sized: (w, h) => ({ size: [w, h] }) });
