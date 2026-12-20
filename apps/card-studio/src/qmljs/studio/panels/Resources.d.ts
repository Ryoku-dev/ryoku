export const sources: readonly { id: string; name: string; url: string; kind: "layers" | "picture" | "vector"; howTo: "copy" | "svg" | "markup" }[];
export const MAX_LENGTH: number;
export function hasLink(text: unknown): boolean;
export function looksBattlefield(text: unknown): boolean;
