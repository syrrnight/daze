<p align="center"><img src="core/brand/mark/audio_signal_black_on_white.svg" width="112" height="112" alt="daze"></p>

<h1 align="center">daze</h1>
<p align="center">Your music, across your screens.<br>Maintained by night.</p>

<p align="center"><a href="https://daze.icu">Website</a> · <a href="https://web.daze.icu">Web player</a> · <a href="https://canvas.daze.icu">Community canvas</a></p>

## Project status

Version **2.0.0, build 1** is in local development and is not a verified release. This repository contains the Kotlin Android clients and shared modules, the web player and browser extensions, and the service code used by daze.

## Features

- Music discovery, search, radio, playlists and a local library.
- Downloads, synced lyrics, motion artwork and Replay listening summaries.
- Listen Together with shared playback and queues.
- Device audio settings, equalizer and output controls where supported.
- Custom sources and offline downloads on Android and TV, with provider support where available in the web player.
- A web player with companion extensions for Chromium browsers and Firefox.

Source availability, account requirements and audio quality depend on the selected provider. Adding a source does not grant access to its content.

## Local builds

Android needs an installed Android SDK and a compatible JDK. Set `ANDROID_HOME` or `sdk.dir` in `local.properties`, then run from the repository root:

```powershell
.\gradlew.bat :app:assembleProdDebug :tv:assembleProdDebug --offline
```

The web workspace uses Node.js and pnpm. From `app/web`, run `pnpm install --offline`, then `pnpm build` or `pnpm typecheck`. Offline commands require dependencies to have been cached previously.

The Listen Together Worker uses Node.js. From `core/worker`, run `npm test`. The self-hosted add-ons include Go services; run `go test ./...` from an add-on's directory.

## Repository

| Path | Purpose |
| --- | --- |
| `app/android/mobile` | Android phone and tablet app |
| `app/android/tv` | Android TV app |
| `app/web` | Web player and browser extensions |
| `app/backend` | Source add-ons and self-hosted services |
| `core/shared`, `core/sharedUi` | Shared Kotlin logic and Compose components |
| `core/native` | Native audio components |
| `core/worker` | Listen Together, presence and Canvas service |
| `core/website` | Website, documentation and legal pages |
| `core/brand` | Shared brand assets |

## Music links

Public catalogue links use `https://daze.icu/open/{song|album|artist|playlist}/{id}`. The website tries the installed app, then offers the device installer and web player. Android domain verification requires the release signing SHA-256 fingerprints in the website environment: `DAZE_ANDROID_SHA256` and `DAZE_TV_SHA256` (comma-separated when multiple certificates are valid). The association endpoint intentionally returns no claims until real certificates are configured. Browser and operating-system confirmation prompts still apply.

## Community canvas

Community Canvas uploads in `core/canvas` accept daze song, artist, album and playlist links. MP4s are limited to 10 MB; songs use `<id>.mp4`, while other targets use `{artist|album|playlist}/<id>.mp4`. The Worker needs `CANVAS_GITHUB_TOKEN`; song uploads need a title and artist so they can be indexed. `CANVAS_PASSCODE` is only needed to replace an existing video. The uploader and clients are prepared locally; this does not configure or publish a deployment.

## License

See [LICENSE](LICENSE) and [third-party notices](THIRD_PARTY_NOTICES.md). Third-party components retain their original licenses and required attribution.
