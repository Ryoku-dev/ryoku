import { shaderPass } from "../pass.ts";
import fragment from "./sweep.frag?raw";

// TradingCard's Secret rare sweep and DesignEffects' sweep; pos comes from Shimmer.at
export default shaderPass("sweep", fragment, { sized: (w, h) => ({ size: [w, h] }) });
