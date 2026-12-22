import { useSyncExternalStore } from "react";
import * as badge from "./store.ts";

export const useBadge = () => useSyncExternalStore(badge.subscribe, badge.snapshot);
