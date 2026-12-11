# Go migration tracker

## Scope

Rewrite every in-scope Python, JavaScript, and TypeScript implementation in Go while preserving its behavior. This includes runtime code, tests, scripts, build tooling, browser-facing behavior, and deployment glue where they are implemented in these languages.

**Kotlin is explicitly out of scope.** Do not edit, rename, delete, or rewrite Kotlin source or Kotlin build files. The final GitHub language breakdown is therefore expected to retain Kotlin alongside Go; Python, JavaScript, and TypeScript must disappear from the detected language breakdown.

Do not delete an original implementation until its Go replacement exists, has equivalent coverage, and has been verified. Do not hide languages with Linguist overrides or by renaming files.

## Baseline inventory

Audited recursively at commit `a13360d0b30485eb871a8ba6843f3a2174a0c890` on branch `migration/go-everywhere`.

| Extension | Files |
| --- | ---: |
| `.py` | 43 |
| `.js` | 51 |
| `.mjs` | 22 |
| `.ts` | 158 |
| `.tsx` | 64 |
| **Total in-scope files** | **338** |

Counts include tests and scripts, not just production runtime code. Refresh the inventory after each large migration batch.

## Work areas and proposed order

1. **Python Hi-Res service** — `app/backend/hires-addon`: port the FastAPI service, Qobuz/Tidal clients, account pools and failover, cache, rate limits, play ledger, stats, telemetry, artwork cache, dashboard/admin pages, scripts, and tests. Preserve the existing HTTP contract and security behavior.
2. **Multi-source Hi-Res addon** — `app/backend/addons/multi-source-hires`: finish provider and stream parity in the existing Go module; replace Node server and Cloudflare entrypoints only after deployment compatibility is proven.
3. **Other backend addons** — archive FLAC, FLAC streams, Telegram music, and their tests/scripts.
4. **Cloudflare/core services** — listen-together Worker, artist signatures, canvas, website APIs, and related tests. Resolve Cloudflare Go/Wasm/runtime constraints before replacing Worker entrypoints; do not silently change hosting.
5. **Web app** — replace the TS/TSX app, state, playback, lyrics, routing, UI, and tests with Go-based browser delivery (Go/Wasm and/or server-rendered HTML). Preserve browser interactions and supported platforms.
6. **Browser extension** — migrate extension behavior and build tooling; verify browser APIs and packaging can be preserved without a JS implementation.
7. **Website/build tooling and remaining scripts** — migrate the remaining JS/MJS utilities and tests.
8. **Repository cleanup and verification** — remove old-language files only after parity is demonstrated, then run the full test/build/deployment matrix and inspect GitHub Linguist's language report.

## Required parity gates

For each work area:
- Inventory every source file, public endpoint, event, background task, integration, and externally visible behavior.
- Write Go replacements and equivalent tests before removing originals.
- Verify API/wire compatibility, auth and secret handling, persistence formats, failure behavior, and deployment/runtime behavior.
- Run relevant tests, race checks where applicable, static analysis, and production builds.
- Keep rollback possible until the replacement has been exercised.

## Definition of complete

- Every in-scope Python, JavaScript, and TypeScript source file has a behaviorally equivalent Go replacement.
- No in-scope functionality is lost or merely deleted.
- No Python, Node.js, or TypeScript runtime/build dependency remains for migrated functionality.
- Old implementations are removed only after their Go replacements pass parity checks.
- GitHub's detected language breakdown no longer includes Python, JavaScript, or TypeScript. Kotlin remains because it is explicitly excluded from this migration.
- Tests, builds, packaging, and deployment checks pass for all supported targets.
