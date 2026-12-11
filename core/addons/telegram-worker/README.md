# Telegram add-on on Cloudflare Workers

This guide sets up a Telegram bot that lets you send or forward audio and video to a private chat, then search and stream those files through Daze. The Worker stores item details in D1 and caches downloaded media in R2. It uses Telegram webhooks, so it does not need a server that polls for updates.

The Worker files are in [`core/worker/src/telegram-addon.ts`](../../worker/src/telegram-addon.ts). This is a separate Worker configuration from the existing Listen Together service; it does not replace or migrate that service.

## What you need

- A Cloudflare account with Workers, D1, and R2 available.
- Node.js and npm.
- A Telegram account to create and privately message the bot.
- The Daze source/add-on settings screen.

The hosted Telegram Bot API currently limits `getFile` downloads to 20 MB. The Worker reports a clear error for larger media; use the Go self-hosted service with Telegram's local Bot API server for larger files. See [Telegram `getFile` documentation](https://core.telegram.org/bots/api#getfile) and the [local Bot API server guide](https://github.com/tdlib/telegram-bot-api#building).

## 1. Create the bot and get your numeric user ID

1. Open [BotFather](https://t.me/BotFather) in Telegram and send `/newbot`.
2. Choose a display name and username. Copy the bot token it returns; keep it private.
3. Start a private chat with your new bot and send `/id`. The bot replies with your numeric Telegram user ID. Record the number. The Worker only accepts private messages from IDs in its allow-list.

## 2. Prepare the Worker locally

From this repository, open a terminal in `core/worker`:

```sh
npm ci
npm test
npm run check:telegram-addon
```

The dry-run compiles the Worker but does not publish it or contact the Telegram bot. Local D1 and R2 storage are available through `npm run dev:telegram-addon` after the bindings are provisioned in the Wrangler configuration.

For local D1 development, apply the migration locally before starting Wrangler:

```sh
npx wrangler d1 migrations apply daze-telegram-addon --local --config wrangler.telegram.toml
```

## 3. Create D1 and R2 resources

Log Wrangler into the Cloudflare account that should own this Worker:

```sh
npx wrangler login
npx wrangler d1 create daze-telegram-addon
npx wrangler r2 bucket create daze-telegram-media
```

Copy the `database_id` printed by D1 into `database_id` in `core/worker/wrangler.telegram.toml`. The bucket name in that file is already `daze-telegram-media`; if you choose a different name, update `bucket_name` too. Wrangler configuration binds a Worker to D1 and R2 by those names and identifiers; see the [Wrangler configuration reference](https://developers.cloudflare.com/workers/wrangler/configuration/).

Apply the schema to the new database:

```sh
npx wrangler d1 migrations apply daze-telegram-addon --remote --config wrangler.telegram.toml
```

The migration creates one table for Telegram media metadata and indexes for recently added items and titles. Keep this database separate from the Listen Together database.

## 4. Add private secrets

Generate random values. `openssl` is available on macOS/Linux:

```sh
openssl rand -hex 32
openssl rand -hex 32
```

In Windows PowerShell, run this twice:

```powershell
[Convert]::ToHexString([System.Security.Cryptography.RandomNumberGenerator]::GetBytes(32)).ToLowerInvariant()
```

These 64-character values are valid for both the add-on URL token and webhook header token.

Use URL-safe characters for `ADDON_TOKEN` and `WEBHOOK_SECRET` (letters, digits, `_`, and `-`). Keep the values in a password manager while you enter them at the prompts below.

Run the secret command once for each value. Wrangler asks for the value interactively:

```sh
npx wrangler secret put BOT_TOKEN --config wrangler.telegram.toml
npx wrangler secret put WEBHOOK_SECRET --config wrangler.telegram.toml
npx wrangler secret put ADDON_TOKEN --config wrangler.telegram.toml
npx wrangler secret put TELEGRAM_ALLOWED_USER_IDS --config wrangler.telegram.toml
```

For `TELEGRAM_ALLOWED_USER_IDS`, enter the numeric ID from `/id`. Add multiple IDs as a comma-separated list such as `123456789,987654321`. The Worker reads these as a secret; they are not placed in the checked-in configuration. Do not paste bot tokens or access tokens into chats, issue trackers, or public files.

## 5. Publish the Worker and apply the webhook

The setup below publishes the Worker to Cloudflare. It is a user-run step; it is not run as part of local development or tests.

```sh
npx wrangler d1 migrations list daze-telegram-addon --remote --config wrangler.telegram.toml
npm run deploy:telegram-addon
```

Copy the HTTPS `workers.dev` URL printed by Wrangler, for example `https://daze-telegram-addon.example-account.workers.dev`. The webhook URL is that origin plus `/telegram/webhook`.

Set `BOT_TOKEN` and `WEBHOOK_SECRET` in the terminal environment from your password manager, then register the webhook. Bash example:

```sh
curl -fsS "https://api.telegram.org/bot${BOT_TOKEN}/setWebhook" \
  --data-urlencode "url=${WORKER_URL}/telegram/webhook" \
  --data-urlencode "secret_token=${WEBHOOK_SECRET}" \
  --data-urlencode 'allowed_updates=["message"]'
```

Telegram sends `X-Telegram-Bot-Api-Secret-Token` with each webhook request. The Worker compares this value before reading the update. The Bot API documents this header and requires an HTTPS webhook URL for the hosted API: [Telegram webhook methods](https://core.telegram.org/bots/api#setwebhook).

You can check the webhook status without changing it:

```sh
curl -fsS "https://api.telegram.org/bot${BOT_TOKEN}/getWebhookInfo"
```

The result should show the Worker URL and no recent delivery error. Do not share the result if it contains data you consider private.

## 6. Add it to Daze and try it

Use this source URL in Daze, replacing the hostname and token:

```text
https://daze-telegram-addon.example-account.workers.dev/<ADDON_TOKEN>
```

The app checks `/<ADDON_TOKEN>/manifest.json` and searches using the same add-on contract as other Daze sources. Then send or forward a supported audio/video message to the bot in a private chat. Search its title, performer, album, or caption in Daze and play it. Single HTTP byte ranges are supported for playback.

The Worker accepts audio, voice, video, video notes, and supported audio/video documents. It ignores group messages and users outside the allow-list. Telegram media is downloaded to R2 the first time Daze streams it; metadata remains in D1.

## Update, rotate, or remove it

Update the Worker from `core/worker` with `npm run deploy:telegram-addon`. Apply any new checked-in migration before publishing a release. To rotate credentials, use `wrangler secret put` again and re-register the Telegram webhook with the new webhook secret.

To remove access, remove users from `TELEGRAM_ALLOWED_USER_IDS`, set an empty webhook with Telegram's `deleteWebhook`, and remove the Worker. D1 metadata and R2 media are separate resources: delete them only if you also want to erase the library index and cached media. Keep a backup before deleting either resource.

## Troubleshooting

- **Worker returns 404 for the manifest:** check that the exact `ADDON_TOKEN` is in the source URL and has no extra slash at the end.
- **Worker returns “Add-on is not configured”:** set a 24–128 character URL-safe `ADDON_TOKEN` secret and redeploy.
- **Webhook status shows a recent error:** confirm the Worker is published, the URL ends in `/telegram/webhook`, and `WEBHOOK_SECRET` in both Cloudflare and the `setWebhook` request is identical.
- **The bot receives files but Daze search is empty:** verify `TELEGRAM_ALLOWED_USER_IDS` contains the sender's numeric ID and re-send the file after changing the allow-list.
- **A file is indexed but will not play:** the hosted Bot API download cap is 20 MB. Larger files require the local Bot API server and the Go service.
- **D1 query errors:** apply the migration to `daze-telegram-addon` using `--remote`, and check that `database_id` in the Telegram Worker config points to that database.
- **A file plays but artwork is missing:** Telegram does not include artwork for every message. Add or forward media with a Telegram thumbnail/cover when available.

## Data and access notes

`ADDON_TOKEN` is a bearer credential embedded in the add-on URL. Keep it private and rotate it if exposed. Bot access is also limited to private chats from the configured user IDs. The Worker does not ask for or imitate a Telegram account login; Telegram handles the bot chat directly.

Audio/video bytes are stored in R2 after first playback, so review your Cloudflare storage and retention settings. Removing the D1 row alone would not remove its R2 object; the current Worker intentionally has no public delete route.
