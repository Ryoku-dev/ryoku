import type { Add, Kit } from "./Diorama.js";

export function build(kit: Pick<Kit, "light" | "random" | "night">): void;
// a card's point cloud as lights; CloudPoster.qml projects them itself
export function cloud(kit: { light: Add }, data: unknown): void;
