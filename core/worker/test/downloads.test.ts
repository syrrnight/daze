import assert from "node:assert/strict";
import { test } from "node:test";
import { countReleaseDownloads } from "../src/downloads.ts";

test("counts app packages across release pages and skips checksums and drafts", async () => {
  const pages = [
    Array.from({ length: 100 }, () => ({ assets: [
      { name: "daze-tv-v2.0.0.apk", download_count: 2 },
      { name: "daze-setup-2.0.0-windows-x64.exe", download_count: 3 },
      { name: "daze-2.0.0-linux-x64.tar.gz", download_count: 4 },
      { name: "daze-2.0.0-macos-arm64.zip", download_count: 5 },
      { name: "daze-2.0.0-windows-x64.zip", download_count: 6 },
      { name: "daze-extension-chrome-2.0.0.zip", download_count: 80 },
      { name: "SHA256SUMS", download_count: 100 },
    ] })),
    [
      { assets: [{ name: "daze-2.0.0-macos-x86_64.zip", download_count: 8 }] },
      { draft: true, assets: [{ name: "daze-v2.1.0.apk", download_count: 100 }] },
    ],
  ];
  const get: typeof fetch = async (url, options) => {
    const request = new URL(String(url));
    assert.equal(request.origin, "https://api.github.com");
    assert.equal(new Headers(options?.headers).get("authorization"), "Bearer fixture-token");
    assert.equal(options?.redirect, "manual");
    return Response.json(pages[Number(request.searchParams.get("page")) - 1]);
  };
  assert.equal(await countReleaseDownloads(get, "fixture-token"), 2008);
});

test("an unavailable GitHub API cannot report zero downloads", async () => {
  await assert.rejects(countReleaseDownloads(async () => new Response(null, { status: 403 })), /403/);
});
