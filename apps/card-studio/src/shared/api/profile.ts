// Your card's writes (WP10a), typed. Every one of these runs a ryoku-hub verb in
// electron/ipc/profile.mts: Electron never edits profile.json or its picture itself.
// Reads come from src/shared/api/card.ts, which serves the one card snapshot.
import { call } from "../bridge.ts";

export interface SavedPicture { source: string; moving: boolean }
export interface SavedCutout { cutout: string; width?: number; height?: number }
export interface Wallpaper { video: boolean; path?: string; bytes?: number; size?: string; limit?: number }
export interface Preview { extension?: string; width?: number; height?: number; frames?: number; durations?: number[] }
export interface MusicClip { url: string }
export interface VideoClip { url: string; cover: string; revision: string; width: number; height: number }

/** A profile change: [[path, value]] pairs, written as one validated atomic file. */
export const setProfile = (pairs: [string, unknown][]) => call<unknown>("studio:profile:set", { pairs });
/** Back to Ryoku's own choice for one setting. */
export const unsetProfile = (path: string) => call<unknown>("studio:profile:unset", { path });
/** Back to stock: the whole profile, the picture files left alone. */
export const resetProfile = () => call<unknown>("studio:profile:reset");
/** Ask for the debounced publish of the card record (also after a publication select or clear). */
export const publishCard = () => call<null>("studio:profile:publish");

export const setPicture = (path: string) => call<SavedPicture>("studio:profile:picture", { path });
export const setCutout = (path: string) => call<SavedCutout>("studio:profile:cutout", { path });
export const clearCutout = () => call<SavedCutout>("studio:profile:cutout", { clear: true });
export const profileWallpaper = () => call<Wallpaper>("studio:profile:wallpaper");
/** What a file really is, from its bytes: the chooser refuses what it cannot read. */
export const mediaPreview = (path: string) => call<Preview>("studio:profile:inspect", { path });

/** The worn design's saved clip, or null when the design has none. */
export const musicClip = (id: string) => call<MusicClip | null>("studio:profile:music", { id });
/** The worn design's saved video, or null; R40. */
export const videoClip = (id: string) => call<VideoClip | null>("studio:profile:video", { id });

export const wearDesign = (id: string) => call<unknown>("studio:profile:wear", { id });
export const unwearDesign = () => call<unknown>("studio:profile:unwear");
