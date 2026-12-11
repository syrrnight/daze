import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import worker from '../worker.js';

test('the GitHub shortcut redirects to the Daze repository', async () => {
  const response = await worker.fetch(new Request('https://daze.icu/github'), {});
  assert.equal(response.status, 302);
  assert.equal(response.headers.get('location'), 'https://github.com/syrrnight/daze');
});

test('the short terms route serves the existing terms page', async () => {
  let assetPath = '';
  const response = await worker.fetch(new Request('https://daze.icu/tos'), {
    ASSETS: {
      fetch: async (request) => {
        assetPath = new URL(request.url).pathname;
        return new Response('Terms of service', { status: 200 });
      },
    },
  });
  assert.equal(response.status, 200);
  assert.equal(assetPath, '/terms.html');
  assert.equal(await response.text(), 'Terms of service');
});

test('Canvas, Web player and GitHub open in new tabs from the homepage', async () => {
  const html = await readFile(new URL('../index.html', import.meta.url), 'utf8');
  for (const href of ['https://canvas.daze.icu', 'https://web.daze.icu', '/github']) {
    const escaped = href.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    assert.match(html, new RegExp(`<a\\b(?=[^>]*href="${escaped}")(?=[^>]*target="_blank")(?=[^>]*rel="noopener noreferrer")[^>]*>`));
  }
});
