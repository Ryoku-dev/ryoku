// ryoku/hub/quickshell/registry/stand.js at cs/base 538ac4736: the Stand card's invented name.
// The Hub's own file runs from the tree (design.md R3); these are its shapes, never a copy.

export const stockStand: string;
/** The Stand's name from a motto: its last clause, cut to the words that fit. */
export function standName(tagline: string, stockTagline: string): string;
/** The English title, such as "NERO'S BIZARRE MACHINE". */
export function title(name: string): string;
export function grade(value: number, floors: readonly number[]): string;
export function of(machine: { points?: number; level?: number }): string;
