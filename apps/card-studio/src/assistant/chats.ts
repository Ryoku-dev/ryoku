// Each design's conversation with the AI, kept on this computer so it is there after a restart and
// when the design is opened again. ponytail: localStorage and the 40 designs talked about last;
// files beside each design if people ever miss an older one.
import type { Message } from "./session.ts";

const KEY = "card-studio.assistant.chats";
function all(): Record<string, Message[]> {
  try { return JSON.parse(localStorage.getItem(KEY) ?? "{}"); } catch { return {}; }
}
export const recall = (id: string): Message[] => all()[id] ?? [];
/** Keeps a design's conversation; an empty one is forgotten. */
export function remember(id: string, history: readonly Message[]): void {
  const { [id]: _, ...others } = all();
  const now = history.length ? { [id]: history } : {};
  const keep = (chats: object) => localStorage.setItem(KEY, JSON.stringify(chats));
  // full storage gives up the older conversations, never the one that is open
  try { keep(Object.fromEntries(Object.entries({ ...others, ...now }).slice(-40))); } catch { keep(now); }
}
