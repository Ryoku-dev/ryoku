// The aurora's two measured shapes (README.md), apart from index.ts so a node test can load them.
import * as THREE from "three";

// 176 x 176 quads in the XZ plane, built into the geometry: Field.vert reads VERTEX.xz itself
export function fieldGeometry() {
  const grid = new THREE.PlaneGeometry(1500, 1500, 176, 176).rotateX(-Math.PI / 2);
  const index = grid.index!.array;
  for (let i = 0; i < index.length; i += 6) { // Qt cuts each quad along the other diagonal, which the grid lines show
    const [a, b, c, d] = [index[i], index[i + 1], index[i + 4], index[i + 2]];
    index.set([a, b, c, a, c, d], i);
  }
  return grid;
}

// Qt's TorusGeometry lies flat in XZ (measured against Aurora.qml), three's in XY
export const haloGeometry = (i: number) => new THREE.TorusGeometry(96 + 13 * i, i === 1 ? 1.4 : 0.65, 6, 112).rotateX(Math.PI / 2);
