export function targetFor(value) {
  let url;
  try { url = new URL(value); } catch { return null; }
  if (url.protocol !== 'https:' || url.hostname !== 'daze.icu' || url.username || url.password || url.port) return null;
  const match = /^\/open\/(song|album|artist|playlist)\/([A-Za-z0-9_-]{1,200})$/.exec(url.pathname);
  if (!match) return null;
  const [, kind, raw] = match;
  const id = kind === 'playlist' ? raw.replace(/^VL/, '') : raw;
  if (!id || kind === 'song' && id.length !== 11 || kind === 'album' && !id.startsWith('MPREb_') || kind === 'artist' && (!id.startsWith('UC') || id.length < 10)) return null;
  const route = `${kind}/${id}`;
  const fallback = encodeURIComponent(`https://daze.icu/open/${route}#install`);
  return {
    kind, id,
    app: `daze://open/${route}`,
    android: `intent://open/${route}#Intent;scheme=daze;S.browser_fallback_url=${fallback};end`,
    web: `https://web.daze.icu/${route}`,
  };
}

export function installerFor(userAgent, platform = '') {
  const device = `${userAgent} ${platform}`.toLowerCase();
  if (/android/.test(device)) return /\btv\b|aft|bravia|shield|googletv/.test(device) ? 'tv' : 'android';
  if (/iphone|ipad|ipod/.test(device)) return null;
  if (/windows|win32|win64/.test(device)) return 'windows';
  if (/mac/.test(device)) return /arm|aarch64/.test(device) ? 'mac-arm' : 'mac';
  if (/linux|x11/.test(device)) return 'linux';
  return null;
}
