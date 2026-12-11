# daze self-hosted media add-on

This Go service exposes separate daze add-on routes for Internet Archive, Telegram, and private media servers. It supports Plex, Jellyfin, Emby, and Navidrome/Subsonic. Audio and video items are searchable; the daze clients decide which formats they can play.

## Quick setup with Docker Compose

You need Docker Engine with the Compose plugin and a server or PC that can reach the configured media servers.

1. Copy this folder to the machine that will host the add-on. Create a private `.env` file from the template:

   ```sh
   cp .env.example .env
   ```

   On Windows PowerShell:

   ```powershell
   Copy-Item .env.example .env
   ```

2. Generate a long random access token and put it in `ADDON_ACCESS_TOKEN` in `.env`:

   ```sh
   openssl rand -hex 32
   ```

   Keep the whole value. It protects every add-on URL and will appear in the URL you enter into daze.

3. Set `ADDON_PUBLIC_BASE_URL` to the HTTPS origin that will reach this server, for example `https://media.example.net`. Put that hostname behind a reverse proxy with TLS. The Go service listens on port `8788` and does not terminate TLS itself. Compose binds it to loopback by default for a reverse proxy on the same host. For private LAN/VPN access without a reverse proxy, change the Compose port mapping to `8788:8788` and restrict that port with your firewall; do not expose it directly to the internet.

4. Fill in the server URLs and credentials for the libraries you use. Use addresses reachable from the add-on container. Examples:

   ```dotenv
   PLEX_URL=http://plex:32400
   PLEX_TOKEN=your-plex-token
   JELLYFIN_URL=http://jellyfin:8096
   JELLYFIN_API_KEY=your-jellyfin-api-key
   EMBY_URL=http://emby:8096
   EMBY_API_KEY=your-emby-api-key
   NAVIDROME_URL=http://navidrome:4533
   NAVIDROME_USERNAME=your-user
   NAVIDROME_PASSWORD=your-password
   ```

   Only configure the services you have. Plex, Jellyfin, and Emby return music plus supported video items. Navidrome/Subsonic returns audio.

5. Start it:

   ```sh
   docker compose up -d --build
   docker compose logs -f daze-addon
   ```

6. In daze, open **Sources** and add the source URLs you want:

   ```text
   https://media.example.net/<ADDON_ACCESS_TOKEN>/internet-archive
   https://media.example.net/<ADDON_ACCESS_TOKEN>/telegram
   https://media.example.net/<ADDON_ACCESS_TOKEN>/self-hosted
   https://media.example.net/<ADDON_ACCESS_TOKEN>/multi-source
   ```

   Replace the example host and token with your values. Each URL is a separate source entry you can enable or disable in daze. The Internet Archive route needs no server credentials. Telegram and the self-hosted route appear when their corresponding services are configured. **daze Multi Source** combines every configured source; use it as the single combined source, or add the three individual routes when you want separate switches.

   The old URL without a route suffix remains available as a combined **daze Self Hosted** entry. New setups should use the scoped URLs above so each source has its own switch.

To stop it, run `docker compose down`. The `daze-addon-data` volume keeps Telegram library metadata and cached Telegram files across container updates. `docker compose down -v` deletes that data.

## Render service

The Render service name is **`daze-media-addons`**. Its free Render hostname is **`https://daze-media-addons.onrender.com`**; use that as `ADDON_PUBLIC_BASE_URL` when this service is created. Render assigns the `onrender.com` hostname from the service name, so confirm the hostname shown by Render when creating it before sharing source URLs.

Create a free **Web Service** from this repository with the repository root directory `core/addons/self-hosted`, Dockerfile `Dockerfile`, and health check path `/healthz`. Set `ADDON_ACCESS_TOKEN` to a private, 64-character hexadecimal value and `ADDON_PUBLIC_BASE_URL` to the Render hostname above. Add the Telegram and media-server credentials only as Render environment variables; do not put them in the repository. The server listens on Render's `PORT` automatically and continues to use port `8788` under Docker Compose.

Render's free Web Service can sleep when idle and its filesystem is ephemeral. A wake-up can delay the first request, and Telegram's local index/cache can be lost after a restart. Use this free service for a secondary endpoint or testing; keep a persistent self-hosted installation for durable Telegram indexing and always-on playback.

## Add Telegram

1. In Telegram, open [BotFather](https://t.me/BotFather), create a bot with `/newbot`, and copy its bot token into `TELEGRAM_BOT_TOKEN` in `.env`.
2. Start the service once, then open a private chat with the bot and send `/id`. Copy the numeric user ID from the reply into `TELEGRAM_ALLOWED_USER_IDS`. You can allow more than one person with comma-separated IDs. Restart the service after changing `.env`:

   ```sh
   docker compose up -d
   ```

3. Send or forward an audio or video file to the bot in a private chat. It confirms when the item is indexed. Search by its title or caption in daze.

The bot accepts audio, voice, video, video notes, and audio/video documents. It ignores group messages and users outside the allow-list. Do not put the bot in a group for this setup.

The hosted Telegram Bot API currently limits bot downloads to 20 MB. This Worker/server can index larger file metadata, but Telegram-hosted playback will fail for files above that limit. For larger Telegram media, run Telegram's [local Bot API server](https://github.com/tdlib/telegram-bot-api#building) and configure:

```dotenv
TELEGRAM_API_BASE_URL=http://telegram-bot-api:8081
TELEGRAM_LOCAL_FILE_ROOT=/telegram-files
```

Mount the local Bot API server's file directory into the daze add-on container at `/telegram-files` as read-only, and set `TELEGRAM_LOCAL_FILE_ROOT` to that same mount. The add-on checks that returned local paths stay inside this directory. Keep the Bot API server and add-on on a private container network; do not expose its API port publicly. The local server requires an API ID and API hash from [my.telegram.org](https://my.telegram.org/).

## Cloudflare Worker option for Telegram

The separate Worker implementation is in [`../../worker/src/telegram-addon.ts`](../../worker/src/telegram-addon.ts). It uses Cloudflare D1 for item metadata and R2 for cached files. Its setup guide is [`../telegram-worker/README.md`](../telegram-worker/README.md).

Use the Worker when you want a hosted, low-maintenance Telegram source and files are within Telegram's hosted 20 MB download limit. Use this Go service for Plex/Jellyfin/Emby/Navidrome, private LAN access, or Telegram's local Bot API server and larger files.

## Supported routes

- `/<token>/manifest.json` describes the legacy combined daze add-on.
- `/<token>/search?q=...` searches configured libraries.
- `/<token>/stream/<id>` returns a playable URL and media type.
- `/<token>/media/<id>` streams audio/video and supports single HTTP byte ranges.
- `/<token>/artwork/<id>` proxies artwork where the provider has it.
- `/<token>/internet-archive/...` exposes the Internet Archive source alone.
- `/<token>/telegram/...` exposes the Telegram library alone.
- `/<token>/self-hosted/...` exposes Plex, Jellyfin, Emby, and Navidrome alone.
- `/<token>/multi-source/...` combines all configured sources.
- `/healthz` reports whether the process responds; it does not expose credentials.

The access token is part of the URL, so use HTTPS and configure your reverse proxy not to retain full request paths in access logs. Restrict port `8788` to the reverse proxy or trusted LAN. Store `.env` securely and rotate provider keys if it is exposed.

## Troubleshooting

- **daze cannot reach the source:** open `https://media.example.net/<token>/internet-archive/manifest.json` in a browser from the same network as daze. Check the reverse-proxy route, TLS certificate, and `ADDON_PUBLIC_BASE_URL`.
- **Search returns nothing:** verify that each service URL is reachable from the container and that its API key/token has permission to read the library.
- **Search works but a Telegram file will not play:** files above 20 MB need Telegram's local Bot API server. Confirm that the server's file directory is mounted at `TELEGRAM_LOCAL_FILE_ROOT` and that the add-on can read it.
- **Video appears but will not play:** playback depends on the client and the container/codec supported by that client. Test an MP4/H.264 file first.
- **The bot does not add a file:** use a private chat, check the sender's numeric ID, allow-list it, then restart the service.

## Local checks

From this directory, run:

```sh
go test ./...
go build ./...
```

The Docker image compiles the service without CGO and runs it as a non-root user.
