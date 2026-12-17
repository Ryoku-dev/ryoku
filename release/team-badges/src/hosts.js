// One Worker answers two hostnames. cards.ryoku.dev is everyone's: live cards, Creator designs,
// submissions, their review and card safety. team.ryoku.dev is only for org members holding signed
// badge certificates. They share the bucket because a card pull must read the badge inventory to
// mark a friend's card verified, so the split is by route, not by data.
const CARDS_HOST = 'cards.ryoku.dev';
const TEAM_HOST = 'team.ryoku.dev';
const TEAM_ROUTE = /^\/v1\/(?:list|badges|revoke|designs(?:\/retire)?)$|^\/v1\/(?:pending|packs)\//;
// LEGACY: the card routes the Nov 18 gate served on team.ryoku.dev, where every released client
// still pulls and publishes live cards. Remove once the release carrying cardsURL() has reached
// users; newer card routes were never on team.ryoku.dev and stay cards-only.
const LEGACY_TEAM_CARD_ROUTE = /^\/v1\/cards\/(?:batch|[0-9a-f]{16}|[0-9a-f]{16}\/[0-9a-f]{64}\.jpg)$/;
// local development and workers.dev previews have one hostname, so it serves every route
const SINGLE_HOST = /^(?:localhost|127\.0\.0\.1|\[::1\])$|\.workers\.dev$/;

export function teamRoute(path) {
  return TEAM_ROUTE.test(path);
}

// Any other hostname serves nothing, so a route never answers where its clients don't expect it.
export function servedOn(hostname, path) {
  if (SINGLE_HOST.test(hostname)) return true;
  if (hostname === CARDS_HOST) return !teamRoute(path);
  if (hostname === TEAM_HOST) return teamRoute(path) || LEGACY_TEAM_CARD_ROUTE.test(path);
  return false;
}
