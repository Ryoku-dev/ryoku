import assert from "node:assert/strict";
import test from "node:test";
import worker, { refresh } from "../src/index.js";

const ISO = "/stable/ryoku.iso";

function setup(days, start = {}) {
  const kv = new Map();
  const asked = [];
  const env = {
    ANALYTICS_TOKEN: "secret-token", ZONE_ID: "secret-zone", START_TOTAL: "100", START_DAY: "2026-12-13", ...start,
    COUNT: { get: async (key) => JSON.parse(kv.get(key) ?? "null"), put: async (key, value) => void kv.set(key, value) },
  };
  const fetch = async (url, init) => {
    if (init.method === "HEAD") {
      return new Response(null, url.endsWith(ISO) ? { headers: { "content-length": "1000" } } : { status: 404 });
    }
    const { day } = JSON.parse(init.body).variables;
    asked.push(day);
    const found = days[day];
    if (!found) return Response.json({ data: null, errors: [{ message: "no" }] });
    return Response.json({ data: { viewer: { zones: [{
      images: Object.entries(found.bytes ?? {}).map(([path, bytes]) => ({ sum: { edgeResponseBytes: bytes }, dimensions: { clientRequestPath: path } })),
      installs: found.installs ? [{ count: found.installs }] : [],
    }] } } });
  };
  return { env, kv, asked, fetch };
}

const at = (text) => Date.parse(text);

test("half an image twice is one download, and installs are added", async () => {
  const { env, fetch } = setup({ "2026-12-14": { bytes: { [ISO]: 1000, "/stable/gone.iso": 9000 }, installs: 4 } });
  assert.equal(await refresh(env, at("2026-12-14T12:00Z"), fetch), 105);
  assert.equal(await refresh(env, at("2026-12-14T12:10Z"), fetch), 105, "a second run must not count the day again");
});

test("a finished day is closed an hour later, and missed days are caught up", async () => {
  const days = { "2026-12-14": { installs: 1 }, "2026-12-15": { installs: 2 }, "2026-12-16": { installs: 4 } };
  const { env, kv, asked, fetch } = setup(days);
  assert.equal(await refresh(env, at("2026-12-16T00:30Z"), fetch), 107);
  assert.equal(JSON.parse(kv.get("state")).day, "2026-12-14");
  assert.equal(await refresh(env, at("2026-12-16T01:30Z"), fetch), 107);
  assert.equal(JSON.parse(kv.get("state")).day, "2026-12-15");
  asked.length = 0;
  await refresh(env, at("2026-12-16T02:00Z"), fetch);
  assert.deepEqual(asked, ["2026-12-16"]);
});

test("the number never goes down, and a failed read changes nothing", async () => {
  const days = { "2026-12-14": { installs: 9 } };
  const { env, kv, fetch } = setup(days);
  await refresh(env, at("2026-12-14T12:00Z"), fetch);
  days["2026-12-14"].installs = 7;
  assert.equal(await refresh(env, at("2026-12-14T13:00Z"), fetch), 109);
  const before = kv.get("state");
  delete days["2026-12-14"];
  await assert.rejects(refresh(env, at("2026-12-14T14:00Z"), fetch), /no analytics for 2026-12-14/);
  assert.equal(kv.get("state"), before);
});

test("the public answer holds the number and nothing else", async () => {
  const { env, fetch } = setup({ "2026-12-14": { installs: 3 } });
  assert.equal((await worker.fetch(new Request("https://downloads.ryoku.dev/"), env)).status, 503);
  await refresh(env, at("2026-12-14T12:00Z"), fetch);
  const answer = await worker.fetch(new Request("https://downloads.ryoku.dev/?x=1"), env);
  assert.equal(await answer.text(), '{"downloads":103}');
  assert.equal((await worker.fetch(new Request("https://downloads.ryoku.dev/", { method: "POST" }), env)).status, 405);
});
