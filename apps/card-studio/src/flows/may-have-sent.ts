import { StudioError } from "../shared/bridge.ts";

// Go's own 6 minute limit fires before the runner's, and arrives as plain text, not a timeout kind.
export function maybeSent(error: unknown) {
  return error instanceof StudioError && error.kind === "timeout" || error instanceof Error && /took too long/.test(error.message);
}
