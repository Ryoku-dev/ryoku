import { shaderPass } from "../pass.ts";
import fragment from "./scene.frag?raw";

// SceneLens over the card's composite: finishes, filters, moods and the foil mask
export default shaderPass("scene", fragment);
