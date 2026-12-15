# Download count

This Worker keeps the number of Ryoku downloads that ryoku.dev shows. It answers
`https://downloads.ryoku.dev` with one number and nothing else:

```json
{"downloads":48079}
```

This counter uses no client telemetry. Ryostore’s optional
[install reports](../../docs/store.md#optional-install-counts) are separate.
Nothing sits in front of the downloads either. Every ten minutes the Worker asks
Cloudflare's analytics for three things: each image's path, how many bytes of it
were sent, and how often the installer script was fetched. What
comes back holds no addresses, countries or browsers.

## What counts

- **Images:** the bytes sent of an image, divided by its size. Two halves make one
  download, so a download that stops and resumes is not counted twice.
- **The install command:** `install.sh` fetched with curl or wget. Reading it in a
  browser does not count.

It counts downloads, not machines. One person can download twice. Scripts fetched
straight from GitHub are missing, and so is the NixOS port after `START_DAY`.

## Where it starts

`START_TOTAL` covers everything up to the end of `START_DAY`, rounded down at each
step. All of it but the first and last lines was worked out from the analytics:

- About 220 for February to April 2026, when the first images came out. ryoku.dev was
  not on Cloudflare yet, so this is an estimate: three months like July 2026, the
  quietest month on record.
- About 310 images from May to July 2026, at today's image size.
- About 39,100 images since August 2026, taking 93% of the traffic of ryoku.dev as images. That was
  the lowest share measured in a week where both could be compared.
- About 8,900 runs of the install command since it moved to shell.ryoku.dev in October 2026, less a tenth
  for browsers and bots.
- About 3,200 for the NixOS port up to December 2026: 718 images on its GitHub releases,
  and 2,500 runs of its install script, the low end of its maintainers' estimate.

Cloudflare keeps 31 days of requests. The Worker catches up after an outage shorter
than that.

## Deploying it

It needs a KV namespace, whose id goes in `wrangler.jsonc`, and two secrets:

- `ANALYTICS_TOKEN`: a Cloudflare API token that can only read the analytics of
  ryoku.dev (Zone, Analytics, Read)
- `ZONE_ID`: the zone id of ryoku.dev

```sh
npx wrangler secret put ANALYTICS_TOKEN
npx wrangler secret put ZONE_ID
npx wrangler deploy
```

The running total is kept in KV, so a new `START_TOTAL` only applies after the key
`state` is deleted. The Worker then counts again from `START_DAY`, which has to be
within the 31 days.

Test it from the repository root:

```sh
node --test release/download-count/test/*.test.js
```
