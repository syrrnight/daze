# daze Listen Together worker

**Default endpoint:** https://listen.daze.icu, configured as a Cloudflare custom domain in `wrangler.toml`.

A Cloudflare Worker that serves:

- **Listen Together parties**: one Durable Object (`Party`) per six-character code. Parties sync track ids, the queue
  and playback state, never audio; every device streams on its own.
- **Live stats**: `GET /api/stats/live` reports `online` from recent app presence pings and `listening` from
  connected devices in parties with playback running. `POST /api/presence` updates the online count.
  `GET /api/stats/live/badge.svg` displays the online count.
- **Release downloads**: `GET /api/stats/downloads` sums GitHub download counts for published daze app packages.
  It refreshes at most every five minutes and serves the last successful total if GitHub is unavailable.
- **Invite pages**: `GET /invite/{code}`, which daze.icu rewrites here.
- **Canvas uploads**: `POST /canvas` from canvas.daze.icu (validates and commits MP4 files to `core/canvas/`; GitHub Pages publishes them at the custom domain).

The wire contract is the upstream Go party server's, with its names replaced by daze. Routes, frames, limits and the reasoning are
in [docs/designs/listen-together-worker.md](../docs/designs/listen-together-worker.md); the party logic is
`src/party.ts`.

**Rules.** The first joiner hosts; when the host leaves, the longest-present member takes over. Parties hold 2–10
devices (5 by default). Anyone may control the music unless the host turns on host-only control. A member
disconnected for 45 s is removed; a party is deleted 2 minutes after its last device disconnects, or after 12 hours.
Each member may send 30 frames and 25 controls per second. Per IP: 2 party creations, 60 other party requests and
20 presence pings per minute. Bodies and frames are limited to 16 KiB. Nothing is logged.

## Develop

```bash
npm ci
npm test                 # party logic + canvas (node --test)
npx wrangler dev         # local runtime, then in another shell:
npm run e2e              # real WebSocket clients against wrangler dev
npm run check            # bundle + binding check without deploying
```

## Render fallback services

The root [`render.yaml`](../../render.yaml) describes two secondary web services:

- `daze-listen-together` runs `src/render-server.ts` at `https://daze-listen-together.onrender.com` and implements the same HTTP and WebSocket party protocol.
- `daze-media-addons` runs the Go media add-on at `https://daze-media-addons.onrender.com`.

The mobile and TV builds use `https://listen.daze.icu` first and probe the Render Listen Together service as a fallback. The fallback has separate in-memory rooms. A room created on Cloudflare is not copied to Render, so a live room cannot transfer between them; use the fallback for a new room when the primary is unavailable.

Both services are configured on Render's free plan. Free web services spin down after 15 minutes without inbound traffic and can take about a minute to start again. Their local files are erased on a spin-down or restart. The first fallback request can therefore wait, and the free setup does not provide seamless live-room failover or durable Telegram media indexing. These services are secondary availability options, not production-grade always-on storage.

The media add-on access token is left for manual entry in the Blueprint because its path token must be URL-safe. Use the 64-character hexadecimal token generated in the self-hosted setup guide. Do not put Plex, Jellyfin, Emby, Navidrome, or Telegram credentials in `render.yaml`; set them as service secrets only when configuring that add-on.

## Deploy

`npx wrangler login`, then `npm run deploy` (or a `CLOUDFLARE_API_TOKEN` secret in CI). The deploy applies migration
`v2`, which deletes the old `Room` Durable Object class and its data.

The website is served separately from this Worker. Cloudflare must have the `daze.icu` zone active before deploying the
`listen.daze.icu` custom domain.

Canvas submissions are public and are committed to `core/canvas/`; the GitHub Pages workflow publishes new media after each accepted upload. The Worker needs a repository token with `contents:write` permission in `CANVAS_GITHUB_TOKEN`. Only create uploads are accepted without a code; `CANVAS_PASSCODE` is optional and permits replacing an existing canvas. Set it with `wrangler secret put CANVAS_PASSCODE` if replacement is needed. The Canvas form requires a rights confirmation and accepts MP4 files up to 10 MB.
