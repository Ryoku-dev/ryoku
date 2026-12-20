import type { Kit, Piece } from "./Diorama.js";

export function build(kit: Kit): void;
// one tree's crown in its joint's own coordinates (Grove.qml), id 0 to 7
export function crown(id: number, night: boolean): Piece[];
