const OWNER = "syrrnight";
const REPOSITORY = "daze";
const RELEASES = `https://github.com/${OWNER}/${REPOSITORY}/releases`;
const RELEASE_FILES = {
  windows: "daze-setup-{v}-windows-x64.exe",
  linux: "daze-{v}-linux-x64.tar.gz",
  "mac-arm": "daze-{v}-macos-arm64.zip",
  "mac-intel": "daze-{v}-macos-x86_64.zip",
  android: "daze-v{v}.apk",
  tv: "daze-tv-v{v}.apk",
  chrome: "daze-extension-chrome-{v}.zip",
  firefox: "daze-extension-firefox-{v}.zip",
};

const securityHeaders = (headers) => {
  headers.set("x-content-type-options", "nosniff");
  headers.set("referrer-policy", "strict-origin-when-cross-origin");
  headers.set("permissions-policy", "camera=(), microphone=(), geolocation=()");
  headers.set("content-security-policy", "default-src 'self'; connect-src 'self' https://api.github.com https://raw.githubusercontent.com https://listen.daze.icu; style-src 'self'; img-src 'self' data: https://github.com https://*.githubusercontent.com; font-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'");
  return headers;
};

function response(body, status, headers = {}) {
  return new Response(body, { status, headers: securityHeaders(new Headers(headers)) });
}

async function pipelineHealth(url) {
  try {
    const upstream = await fetch(url, {
      headers: { accept: "application/json" },
      signal: AbortSignal.timeout(6000),
    });
    if (!upstream.ok) return { ok: false, failure: `HTTP ${upstream.status}` };
    return { ok: true, body: await upstream.json() };
  } catch {
    return { ok: false, failure: "Daze endpoint unreachable" };
  }
}

async function audioPipelineStatus() {
  const [multi, archive] = await Promise.all([
    pipelineHealth("https://flachires.daze.icu/health"),
    pipelineHealth("https://archive.daze.icu/health"),
  ]);
  const providers = multi.ok && Array.isArray(multi.body.providers)
    ? multi.body.providers.map((item) => ({
      id: item.provider,
      configured: item.configured !== false,
      reachable: item.reachable === true,
      latencyMs: Number.isFinite(item.latencyMs) ? item.latencyMs : null,
      failure: typeof item.reason === "string" && /^http \d{3}$/i.test(item.reason)
        ? item.reason.toUpperCase()
        : item.configured === false ? "Not configured" : item.reachable ? null : "Unreachable",
    }))
    : [];
  const archiveSource = archive.ok && Array.isArray(archive.body.sources)
    ? archive.body.sources.find((item) => item.id === "archive")
    : null;
  return response(JSON.stringify({
    checkedAt: new Date().toISOString(),
    multiSource: { ok: multi.ok && multi.body.ok !== false, providers, failure: multi.ok ? null : multi.failure },
    internetArchive: {
      ok: archiveSource?.ok === true,
      detail: archiveSource?.detail ?? archive.failure ?? "Status unavailable",
    },
  }), 200, {
    "content-type": "application/json; charset=utf-8",
    "cache-control": "no-store",
    "x-robots-tag": "noindex, nofollow",
  });
}

function assetLinks(env) {
  const packages = [
    ["app.daze.night", env.DAZE_ANDROID_SHA256],
    ["app.daze.night.tv", env.DAZE_TV_SHA256],
  ];
  const entries = [];
  for (const [packageName, value] of packages) {
    if (!value) continue;
    const fingerprints = [...new Set(value.split(",").map((fingerprint) => fingerprint.trim().toUpperCase()))];
    if (!fingerprints.every((fingerprint) => /^(?:[0-9A-F]{2}:){31}[0-9A-F]{2}$/.test(fingerprint))) {
      return response("[]", 503, { "content-type": "application/json", "cache-control": "no-store" });
    }
    entries.push({
      relation: ["delegate_permission/common.handle_all_urls"],
      target: { namespace: "android_app", package_name: packageName, sha256_cert_fingerprints: fingerprints },
    });
  }
  return response(JSON.stringify(entries), entries.length ? 200 : 503, {
    "content-type": "application/json; charset=utf-8",
    "cache-control": entries.length ? "public, max-age=300" : "no-store",
  });
}

async function download(url) {
  if (url.searchParams.get("channel") === "nightly") {
    let tag = null;
    try {
      const response = await fetch(`https://api.github.com/repos/${OWNER}/${REPOSITORY}/releases?per_page=30`, {
        headers: { accept: "application/vnd.github+json", "user-agent": "daze-site" },
        signal: AbortSignal.timeout(4000),
      });
      if (response.ok) {
        const builds = await response.json();
        tag = builds
          .filter((build) => build.prerelease && !build.draft && /^(?:nightly\.\d+\.\d+|v\d+\.\d+\.\d+-nightly\.\d+\.\d+)$/.test(build.tag_name))
          .sort((a, b) => (Date.parse(b.created_at || "") || 0) - (Date.parse(a.created_at || "") || 0))[0]?.tag_name ?? null;
      }
    } catch { }
    return new Response(null, { status: 302, headers: { location: tag ? `${RELEASES}/tag/${tag}` : RELEASES, "cache-control": "no-store" } });
  }

  const platform = url.searchParams.get("platform");
  let target = `${RELEASES}/latest`;
  if (Object.hasOwn(RELEASE_FILES, platform)) {
    try {
      const latest = await fetch(target, { method: "HEAD", redirect: "manual", signal: AbortSignal.timeout(4000) });
      const location = latest.headers.get("location");
      if (location) {
        const tag = new URL(location, target);
        const version = new RegExp(`^/${OWNER}/${REPOSITORY}/releases/tag/v(\\d+\\.\\d+\\.\\d+)$`).exec(tag.pathname)?.[1];
        if (latest.status === 302 && tag.origin === "https://github.com" && version) {
          const asset = `${RELEASES}/download/v${version}/${RELEASE_FILES[platform].replace("{v}", version)}`;
          const check = await fetch(asset, { method: "HEAD", redirect: "manual", signal: AbortSignal.timeout(4000) });
          if (check.ok || check.status === 302) target = asset;
        }
      }
    } catch { }
  }
  return new Response(null, { status: 302, headers: { location: target, "cache-control": "no-store" } });
}

function cleanAssetPath(pathname) {
  const cleanRoutes = {
    "/docs": "/docs.html",
    "/changelog": "/changelog.html",
    "/terms": "/terms.html",
    "/tos": "/terms.html",
    "/privacy": "/privacy.html",
    "/audio-pipeline": "/audio-pipeline.html",
  };
  return cleanRoutes[pathname] ?? pathname;
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (request.method === "GET" && url.pathname === "/api/audio-pipeline/status") return audioPipelineStatus();
    if (request.method === "GET" && url.pathname === "/api/download") return download(url);
    if (request.method === "GET" && (url.pathname === "/github" || url.pathname === "/github/")) {
      const headers = securityHeaders(new Headers({
        location: `https://github.com/${OWNER}/${REPOSITORY}`,
        "cache-control": "public, max-age=3600",
      }));
      return new Response(null, {
        status: 302,
        headers,
      });
    }
    if (request.method === "GET" && (url.pathname === "/api/assetlinks" || url.pathname === "/.well-known/assetlinks.json")) return assetLinks(env);
    const invite = url.pathname.match(/^\/invite\/([0-9A-HJKMNP-TV-Z]{6})$/i);
    if (request.method === "GET" && invite) {
      try {
        const upstream = await fetch(`https://listen.daze.icu/invite/${invite[1]}`, { headers: { accept: request.headers.get("accept") ?? "text/html" } });
        const page = response(upstream.body, upstream.status, upstream.headers);
        page.headers.set("content-security-policy", "default-src 'none'; connect-src 'self' wss://listen.daze.icu https://listen.daze.icu; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'");
        return page;
      } catch {
        return response("Listen Together is temporarily unavailable.", 503, { "content-type": "text/plain; charset=utf-8", "cache-control": "no-store" });
      }
    }

    const assetPath = url.pathname.startsWith("/open/") ? "/open.html" : cleanAssetPath(url.pathname);
    const assetUrl = new URL(assetPath, url);
    const assetRequest = new Request(assetUrl, request);
    const assetResponse = await env.ASSETS.fetch(assetRequest);
    return new Response(assetResponse.body, {
      status: assetResponse.status,
      statusText: assetResponse.statusText,
      headers: securityHeaders(new Headers(assetResponse.headers)),
    });
  },
};
