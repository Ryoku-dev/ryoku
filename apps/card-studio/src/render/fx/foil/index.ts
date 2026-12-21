import { shaderPass } from "../pass.ts";
import fragment from "./foil.frag?raw";

// TradingCard's face and window foil, DesignEffects' foil effect
export default shaderPass("foil", fragment, { sized: (w, h) => ({ size: [w, h] }) });
