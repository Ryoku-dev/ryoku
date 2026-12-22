// Typed calls for the Ryoku Account state (electron/ipc/account.mts): signed in or out, and what
// the Ember assistant needs. Signing in itself happens on the Ryoku Account page.
import { call } from "../bridge.ts";

/** `account status`: the state of this machine's Ryoku Account, as Go answers it. */
export interface AccountStatus {
  state: "unread" | "signed_in" | "signed_out" | "pending" | "unconfigured" | "unavailable" | string;
  server?: string;
  accountID?: string;
  username?: string;
}

export const status = () => call<AccountStatus>("studio:account:status");
export const open = () => call<void>("studio:account:open");
