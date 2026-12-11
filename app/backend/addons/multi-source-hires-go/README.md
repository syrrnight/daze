# Multi-source Hi-Res Go addon

This is the incremental Go implementation of the multi-source Hi-Res addon. It is not yet wired into the existing Cloudflare Worker or Docker deployment; the current Node and Python services remain the production implementations.

## Tidal configuration

The Go resolver supports Tidal playback using an existing access token or a refresh token:

- `TIDAL_ACCESS_TOKEN`: current OAuth access token.
- `TIDAL_REFRESH_TOKEN`: OAuth refresh token. Required to renew an expired access token.
- `TIDAL_TOKEN_EXPIRES_AT`: access-token expiry as Unix seconds.
- `TIDAL_CLIENT_ID`: OAuth client ID; defaults to the Android Automotive app ID.
- `TIDAL_ATMOS_CLIENT_SECRET` (or `TIDAL_CLIENT_SECRET`): OAuth client secret, needed for refresh and device authorization.
- `TIDAL_COUNTRY_CODE`: two-letter country code; defaults to `US`.
- `TIDAL_TOKEN_FILE`: optional path for persisted token state. The Go service creates the file with owner-only permissions (0600) and writes it atomically.

If `TIDAL_TOKEN_FILE` is set, the resolver loads saved tokens when the file exists and is private. Environment variables take precedence. Rotated refresh tokens are saved after successful refresh.

### Device authorization

Device login is disabled unless `TIDAL_DEVICE_AUTH_TOKEN` is configured. Set it to a long, random secret and keep the service behind HTTPS. Anyone with this secret can authorize the Tidal account configured on this service.

Start a login:

```http
POST /auth/tidal/device
X-Admin-Token: <TIDAL_DEVICE_AUTH_TOKEN>
```

The response includes the verification URL, user code, expiry, and polling interval. The user opens the verification URL and enters the code.

Poll for approval:

```http
POST /auth/tidal/poll
X-Admin-Token: <TIDAL_DEVICE_AUTH_TOKEN>
```

The response is `{"status":"pending"}` while approval is pending and `{"status":"authorized"}` after success. Device tokens are persisted when `TIDAL_TOKEN_FILE` is configured. The API never returns access or refresh tokens.

## Tidal playback

- `quality=max` tries Hi-Res Lossless, Lossless, then High.
- `quality=lossless`, `high`, and `low` select narrower fallback plans.
- `atmos=auto` tries Dolby Atmos first, then falls back to stereo.
- `atmos=strict` requires an Atmos rendition.
- Direct FLAC/BTS streams return their signed media URL.
- Segmented DASH streams are served through a short-lived, bounded local manifest cache at `/dash/{id}.mpd`. Set `PUBLIC_BASE_URL` when the service is behind a reverse proxy or served under a public URL that differs from the request host.

## Qobuz configuration

Native signed Qobuz playback is enabled when `QOBUZ_APP_SECRET` is configured and either an account token or password login is available.

- `QOBUZ_APP_SECRET`: required for signed stream requests.
- `QOBUZ_USER_AUTH_TOKEN` and `QOBUZ_USER_ID`: existing account-token login (both optional when using password login).
- `QOBUZ_EMAIL` and `QOBUZ_PASSWORD`: optional password login. The Go client sends the MD5 digest expected by Qobuz; the plaintext password is not sent to Qobuz.
- `QOBUZ_PASSWORD_MD5`: alternatively provide an already-computed MD5 password digest.
- `QOBUZ_TOKEN_FILE`: optional private token file. The client loads a valid owner-only token file and writes refreshed credentials atomically with owner-only permissions (0600).
- `QOBUZ_ACCOUNTS_FILE`: optional owner-only JSON account pool. The primary account is tried first, then enabled backup accounts are tried in order. Each account gets its own token file by default.
- `QOBUZ_APP_ID` and `QOBUZ_BASE_URL`: optional API settings.

When a configured account token is rejected, the resolver can fall back to password login and persist the replacement token. When an account cannot authenticate or resolve a track, the next enabled pool account is tried. Without native credentials or an account pool, the resolver retains its configured upstream compatibility bridge.

Example private `qobuz-accounts.json`:

```json
{
  "qobuz_accounts": [
    {
      "id": "backup-1",
      "label": "Backup account",
      "user_id": "123456",
      "user_auth_token": "...",
      "app_secret": "",
      "enabled": true
    },
    {
      "id": "backup-2",
      "email": "account@example.com",
      "password_md5": "...",
      "enabled": true
    }
  ]
}
```

Keep this file readable only by the service account (mode `0600`); it contains account credentials. `app_secret` and `app_id` may be omitted to inherit the primary Qobuz app credentials.

## Important limitations

This is not yet a complete port of the Python backend. It does not yet provide multi-account pools, full Qobuz password login/token persistence, Tidal device-login account pools, full health monitoring, or complete deployment wiring. Tidal's DASH manifest is handed to the player; the Go service does not proxy or decrypt audio segments. Encrypted Tidal manifests are rejected.
