// Your card's tabs, kept apart from the folder scan so the deep links can be tested. Each tab is a
// file in tabs/ that default-exports {id, title, order, Component}; badge.tsx is WP10b's.
import type { ReactElement } from "react";

export interface Tab {
  id: string;
  /** `get title() { return tr("Card"); }`: the rail and the extractor follow the language. */
  title: string;
  order: number;
  Component: () => ReactElement;
}

/** The tab a route name opens. The rail's own name lands on the Card tab every time (parity.md G23). */
export function tabFor(route: string, ids: string[]): string | null {
  if (ids.includes(route)) return route;
  if (route === "current" || route === "") return "card";
  return null;
}
