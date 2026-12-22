// Typed calls for the Badge tab (electron/ipc/badge.mts). Every badge and
// design verb is Go's; each one is followed by a fresh `badge status`, as Badge.qml does.
import { call } from "../bridge.ts";
import type { BadgeStatus } from "./card.ts";
import type { DesignSpec } from "./card.ts";

/** What a badge job answered: its own result and the status that follows it. */
export interface BadgeJobResult<T = unknown> {
  result: T;
  status: BadgeStatus;
}

export type BadgeAction =
  | { action: "activate"; code: string }
  | { action: "unwear" }
  | { action: "check" | "wear"; folder: string }
  | { action: "pack"; folder: string; out: string };

/** The checked design folder, from `design check`: whether the card service would take it. */
export interface DesignCheck {
  ok: boolean;
  files: unknown[];
  bytes: number;
  errors?: string[];
  design?: DesignSpec;
}

/** A folder the person chose, or null when they cancelled. */
export const folder = () => call<string | null>("studio:badge:folder");

/** The .zip the person named in a save dialog, or null when they cancelled. */
export const savePack = (name: string) => call<string | null>("studio:badge:save", { name });

/** Where a saved design pack starts. */
export const downloads = () => call<string>("studio:badge:downloads");

export const status = (fresh = false) => call<BadgeStatus>("studio:badge:status", { fresh });

export const run = <T = unknown>(job: BadgeAction) => call<BadgeJobResult<T>>("studio:badge:job", job);
