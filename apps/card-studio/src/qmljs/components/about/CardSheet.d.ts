export interface Gate { done: boolean }
export type Phase = "failed" | "wait" | "older" | "hold";
export interface CheckLike { id: string; state: string }

export const WAIT: number;
export const HOLD: number;
// older: the card is older than the one in the binder; fail: some check failed
export function make(older: boolean, fail: boolean): Gate;
export function setFocus(gate: Gate, focused: boolean, now: number): void;
export function waitLeft(gate: Gate, now: number): number;
export function phase(gate: Gate, now: number): Phase;
export function tickOlder(gate: Gate, on: boolean): void;
export function press(gate: Gate, now: number, by: string, repeat: boolean): boolean;
export function release(gate: Gate, by: string, repeat: boolean): void;
export function progress(gate: Gate, now: number): number;
export function complete(gate: Gate, now: number): boolean;
export function rows<T extends CheckLike>(checks: T[]): T[];
