// The Worker answers team.ryoku.dev only. Local development and workers.dev previews have one
// hostname of their own, so they serve the same three routes. Any other hostname serves nothing.
const TEAM_HOST = 'team.ryoku.dev';
const SINGLE_HOST = /^(?:localhost|127\.0\.0\.1|\[::1\])$|\.workers\.dev$/;

export function servedOn(hostname) {
  return hostname === TEAM_HOST || SINGLE_HOST.test(hostname);
}
