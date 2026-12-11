function associations(env) {
  return [
    ['app.daze.night', env.DAZE_ANDROID_SHA256],
    ['app.daze.night.tv', env.DAZE_TV_SHA256],
  ].flatMap(([packageName, value]) => {
    if (!value) return [];
    const fingerprints = [...new Set(value.split(',').map((v) => v.trim().toUpperCase()))];
    if (!fingerprints.every((v) => /^(?:[0-9A-F]{2}:){31}[0-9A-F]{2}$/.test(v))) {
      throw new Error('Invalid Android signing certificate fingerprint.');
    }
    return [{ relation: ['delegate_permission/common.handle_all_urls'], target: {
      namespace: 'android_app', package_name: packageName, sha256_cert_fingerprints: fingerprints,
    } }];
  });
}

module.exports = (_req, res) => {
  try {
    const entries = associations(process.env);
    res.writeHead(entries.length ? 200 : 503, {
      'Content-Type': 'application/json',
      'Cache-Control': entries.length ? 'public, max-age=300' : 'no-store',
    });
    res.end(JSON.stringify(entries));
  } catch {
    res.writeHead(503, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' });
    res.end('[]');
  }
};
module.exports.associations = associations;
