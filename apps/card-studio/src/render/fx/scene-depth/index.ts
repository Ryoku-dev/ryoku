import { shaderPass } from "../pass.ts";
import fragment from "./scene-depth.frag?raw";

// SceneOverlay's parallax for a received print: the depth sheet is the input
export default shaderPass("scene-depth", fragment);
