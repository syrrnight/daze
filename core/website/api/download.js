const releases = 'https://github.com/syrrnight/daze/releases';
const files = {
  windows: 'daze-setup-{v}-windows-x64.exe',
  linux: 'daze-{v}-linux-x64.tar.gz',
  'mac-arm': 'daze-{v}-macos-arm64.zip',
  'mac-intel': 'daze-{v}-macos-x86_64.zip',
  android: 'daze-v{v}.apk',
  tv: 'daze-tv-v{v}.apk',
  chrome: 'daze-extension-chrome-{v}.zip',
  firefox: 'daze-extension-firefox-{v}.zip',
};

module.exports = async (req, res) => {
  const params = new URL(req.url, 'https://daze.icu').searchParams;
  if (params.get('channel') === 'nightly') {
    let tag;
    try {
      const response = await fetch('https://api.github.com/repos/syrrnight/daze/releases?per_page=30', {
        signal: AbortSignal.timeout(4000),
      });
      if (response.ok) {
        const builds = await response.json();
        tag = builds
          .filter((build) => build.prerelease && !build.draft && /^(?:nightly\.\d+\.\d+|v\d+\.\d+\.\d+-nightly\.\d+\.\d+)$/.test(build.tag_name))
          .sort((a, b) => (Date.parse(b.created_at || '') || 0) - (Date.parse(a.created_at || '') || 0))[0]
          ?.tag_name;
      }
    } catch {
    }
    res.writeHead(302, {
      Location: tag ? releases + '/tag/' + tag : releases,
      'Cache-Control': 'no-store',
      ...(tag && { 'Vercel-CDN-Cache-Control': 's-maxage=60' }),
    });
    res.end();
    return;
  }
  const platform = params.get('platform');
  let target = releases + '/latest';
  if (Object.hasOwn(files, platform)) {
    try {
      const latest = await fetch(target, { method: 'HEAD', redirect: 'manual', signal: AbortSignal.timeout(4000) });
      const tag = new URL(latest.headers.get('location'), target);
      const version = /^\/syrrnight\/daze\/releases\/tag\/v(\d+\.\d+\.\d+)$/.exec(tag.pathname)?.[1];
      if (latest.status === 302 && tag.origin === 'https://github.com' && version) {
        const asset = releases + '/download/v' + version + '/' + files[platform].replace('{v}', version);
        const response = await fetch(asset, { method: 'HEAD', redirect: 'manual', signal: AbortSignal.timeout(4000) });
        if (response.ok || response.status === 302) target = asset;
      }
    } catch {
    }
  }
  res.writeHead(302, { Location: target, 'Cache-Control': 'no-store' });
  res.end();
};
