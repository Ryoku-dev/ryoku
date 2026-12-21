import { shaderPass } from "../pass.ts";
import fragment from "./plate.frag?raw";

// CardFigure's dithered picture and the sheets' Plate.qml; its picture sampler is src
export default shaderPass("plate", fragment, { input: "src" });
