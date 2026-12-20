// a vertex is [x, y, z], with the smooth normal when the builder made one
export type Vertex = number[] & { normal?: number[] };
export type Triangle = [Vertex, Vertex, Vertex, string];
export interface Builder {
  tri(a: Vertex, b: Vertex, c: Vertex, color: string): void;
  quad(a: Vertex, b: Vertex, c: Vertex, d: Vertex, color: string): void;
  // ellipsoid at centre with radii size
  ell(center: number[], size: number[], color: string, sides?: number, rings?: number): void;
  // path points are [x, y, z, radius]
  tube(path: number[][], color: string, sides?: number): void;
}
export interface Joint { name: string; triangles: Triangle[] }
export interface Vector { x: number; y: number; z: number }

// built once per name and shared, like the Hub's
export function part(name: string, build: (g: Builder) => void): Joint;
export function buffers(part: Joint): { positions: Vector[]; normals: Vector[]; colors: (Vector & { w: number })[] };
