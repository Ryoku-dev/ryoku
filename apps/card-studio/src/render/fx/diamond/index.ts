import { shaderPass } from "../pass.ts";
import fragment from "./diamond.frag?raw";

// TradingCard's Secret rare border and DesignEffects' diamond on the border pass
export default shaderPass("diamond", fragment, { sized: (w, h) => ({ size: [w, h] }) });
