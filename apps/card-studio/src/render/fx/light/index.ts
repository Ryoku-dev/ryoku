import { shaderPass } from "../pass.ts";
import fragment from "./light.frag?raw";

// The light Home's plate view draws behind the figure, not the card
export default shaderPass("light", fragment, { sized: (w, h) => ({ size: [w, h] }) });
