import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { installerFor, targetFor } from '../link-targets.mjs';

test('music links retain their target across app and web fallbacks', () => {
  for (const [kind, id] of [['song', 'J7p4bzqLvCw'], ['album', 'MPREb_abc123'],
    ['artist', 'UClYV6hHlupm_S_ObS1W-DYw'], ['playlist', 'PL12345']]) {
    const target = targetFor(`https://daze.icu/open/${kind}/${id}`);
    assert.equal(target.id, id);
    assert.equal(target.kind, kind);
    assert.equal(target.app, `daze://open/${kind}/${id}`);
    assert(target.android.includes(encodeURIComponent(`https://daze.icu/open/${kind}/${id}#install`)));
    assert(target.web.startsWith('https://web.daze.icu/'));
  }
});

test('rejects malformed links and host spoofing', () => {
  for (const bad of ['https://daze.icu.evil/open/song/J7p4bzqLvCw',
    'https://evil@daze.icu/open/song/J7p4bzqLvCw', 'http://daze.icu/open/song/J7p4bzqLvCw',
    'https://daze.icu/open/song/short', 'https://daze.icu/open/playlist/%2Fetc',
    'https://daze.icu/open/playlist/VL', 'https://daze.icu/open/playlist/a/extra']) {
    assert.equal(targetFor(bad), null, bad);
  }
});

test('selects device installers without guessing an unknown Mac architecture', () => {
  assert.equal(installerFor('Mozilla Android Mobile'), 'android');
  assert.equal(installerFor('Mozilla Android TV AFTMM'), 'tv');
  assert.equal(installerFor('Windows NT 10.0', 'Win32'), 'windows');
  assert.equal(installerFor('Macintosh', 'MacIntel'), 'mac');
  assert.equal(installerFor('Linux x86_64'), 'linux');
  assert.equal(installerFor('iPhone OS 18'), null);
});

const { associations } = createRequire(import.meta.url)('../api/assetlinks.js');
test('domain association uses configured signing certificates only', () => {
  assert.deepEqual(associations({}), []);
  const sha = Array(32).fill('AB').join(':');
  const entries = associations({ DAZE_ANDROID_SHA256: sha, DAZE_TV_SHA256: sha });
  assert.deepEqual(entries.map((entry) => entry.target.package_name), ['app.daze.night', 'app.daze.night.tv']);
  assert.deepEqual(entries[0].target.sha256_cert_fingerprints, [sha]);
  assert.throws(() => associations({ DAZE_ANDROID_SHA256: 'not-a-certificate' }));
});
