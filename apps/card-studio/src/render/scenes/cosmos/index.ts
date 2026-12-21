// The cosmos preset: an inclined two-arm galaxy of 2340 gaussian splats (Cosmos.js) on World's rig.
import { worldScene } from "../_world/world.ts";
import { splats } from "./splats.ts";

export default worldScene("cosmos", splats(false));
