import { shaderPass } from "../pass.ts";
import fragment from "./sticker.frag?raw";

// CardSticker's finish over its ink map (148 x 148, nearest), the input
export default shaderPass("sticker", fragment);
