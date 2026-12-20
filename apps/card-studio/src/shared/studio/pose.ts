// LayerItem's `pose` (ryoku/hub/quickshell/studio/editor/LayerItem.qml, ported from 0ed936273):
// the layer's box in plane pixels before the mirror, its centre and size, and the matrix the box
// is drawn through about its centre. The box's opacity and the morph come from Motion.at.
import * as Motion from "@hub/studio/editor/Motion.js";
import type { Part } from "@hub/studio/editor/Motion.js";

export interface Pose {
  cx: number; cy: number; w: number; h: number;
  rotation: number; // radians
  skew: number; // tan of the skew angle, clamped to 80 degrees
  sx: number; sy: number;
  a11: number; a12: number; a21: number; a22: number;
}

export function layerPose(layer: Part, parts: Readonly<Record<string, Part>> | null | undefined,
  planeWidth: number, planeHeight: number, time: number, loop: number): Pose {
  const m = Motion.at(layer, time, loop);
  const joint = Motion.joint(layer, m, parts, planeWidth, planeHeight, time, loop);
  const rotation = (layer.rotation + joint.rotation) * Math.PI / 180;
  const skew = Math.tan(Math.max(-80, Math.min(80, layer.skewX + m.skewX)) * Math.PI / 180);
  const sx = (layer.flipX ? -1 : 1) * m.scale, sy = (layer.flipY ? -1 : 1) * m.scale;
  const c = Math.cos(rotation), s = Math.sin(rotation);
  return {
    cx: joint.x, cy: joint.y,
    w: Math.max(1, layer.w * planeWidth), h: Math.max(1, layer.h * planeHeight),
    rotation, skew, sx, sy,
    a11: c * sx, a12: (c * skew - s) * sy, a21: s * sx, a22: (s * skew + c) * sy,
  };
}
