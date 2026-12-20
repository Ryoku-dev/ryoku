// a piece in world centimetres: x, y, z, width, height, depth, "#rrggbb", rotation x, y, z in degrees
export type Piece = [number, number, number, number, number, number, string, number, number, number];
export type Add = (x: number, y: number, z: number, w: number, h: number, d: number, tint: string,
  rx?: number, ry?: number, rz?: number) => unknown;
// what draw() hands each preset's build()
export interface Kit {
  box: Add; light: Add; drum: Add; random(): number; night: boolean;
  island(width: number): void; lantern(x: number, y: number, z: number, h: number): void;
}

// cloud is a "cloud" scene's points, eight base64 characters each
export function draw(preset: string, night: boolean, cloud?: unknown): { blocks: Piece[]; lights: Piece[]; drums: Piece[] };
