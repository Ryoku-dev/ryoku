// Keeps one number: how often Ryoku has been downloaded. See README.md for what counts.

const API = "https://api.cloudflare.com/client/v4/graphql";
const IMAGES = "https://iso.ryoku.dev";
const DAY = 24 * 60 * 60 * 1000;
// Cloudflare keeps 31 days of requests.
const REACH = 30;
// The analytics trail the requests a little, so a day is closed an hour after it ends.
const SETTLE = 60 * 60 * 1000;

const QUERY = `query ($zone: string!, $day: Date!) {
  viewer { zones(filter: { zoneTag: $zone }) {
    images: httpRequestsAdaptiveGroups(limit: 1000, filter: {
      date: $day, clientRequestHTTPHost: "iso.ryoku.dev", clientRequestPath_like: "%.iso",
      clientRequestHTTPMethodName: "GET", edgeResponseStatus_in: [200, 206]
    }) { sum { edgeResponseBytes } dimensions { clientRequestPath } }
    installs: httpRequestsAdaptiveGroups(limit: 1, filter: {
      date: $day, clientRequestHTTPHost: "shell.ryoku.dev", clientRequestPath: "/install.sh",
      clientRequestHTTPMethodName: "GET", edgeResponseStatus: 200,
      OR: [{ userAgent_like: "curl/%" }, { userAgent_like: "Wget/%" }]
    }) { count }
  } }
}`;

const dayOf = (time) => new Date(time).toISOString().slice(0, 10);

async function countDay(env, day, sizes, fetch) {
  const response = await fetch(API, {
    method: "POST",
    headers: { Authorization: `Bearer ${env.ANALYTICS_TOKEN}`, "Content-Type": "application/json" },
    body: JSON.stringify({ query: QUERY, variables: { zone: env.ZONE_ID, day } }),
  });
  const body = await response.json();
  const zone = body.data?.viewer?.zones?.[0];
  if (!response.ok || body.errors?.length || !zone) throw new Error(`no analytics for ${day} (${response.status})`);

  let total = zone.installs[0]?.count ?? 0;
  for (const { sum, dimensions } of zone.images) {
    const path = dimensions.clientRequestPath;
    if (!sizes[path]) {
      const head = await fetch(IMAGES + path, { method: "HEAD" });
      sizes[path] = head.ok ? Number(head.headers.get("content-length")) : 0;
    }
    // An image that has since been removed has no size any more, and is left out.
    if (sizes[path]) total += sum.edgeResponseBytes / sizes[path];
  }
  return total;
}

export async function refresh(env, now = Date.now(), fetch = globalThis.fetch) {
  const state = (await env.COUNT.get("state", "json")) ?? { total: Number(env.START_TOTAL), day: env.START_DAY, sizes: {}, shown: 0 };
  const oldest = now - REACH * DAY;
  let time = Math.max(Date.parse(state.day) + DAY, Date.parse(dayOf(oldest)));
  let running = state.total;
  for (; time <= now; time += DAY) {
    running += await countDay(env, dayOf(time), state.sizes, fetch);
    if (time + DAY + SETTLE <= now) {
      state.total = running;
      state.day = dayOf(time);
    }
  }
  // Cloudflare samples busy days and corrects them later. The number on the site never goes down.
  state.shown = Math.max(state.shown, Math.floor(running));
  await env.COUNT.put("state", JSON.stringify(state));
  return state.shown;
}

export default {
  async scheduled(_event, env) {
    await refresh(env);
  },

  async fetch(request, env) {
    if (request.method !== "GET" && request.method !== "HEAD") return new Response(null, { status: 405 });
    const state = await env.COUNT.get("state", "json");
    return Response.json(state ? { downloads: state.shown } : {}, {
      status: state ? 200 : 503,
      headers: {
        "Access-Control-Allow-Origin": "*",
        "Cache-Control": state ? "public, max-age=300" : "no-store",
        "X-Content-Type-Options": "nosniff",
      },
    });
  },
};
