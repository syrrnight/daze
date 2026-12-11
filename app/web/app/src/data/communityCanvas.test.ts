import { describe, expect, it } from 'vitest';
import { communityCanvasUrl, fetchCommunityCanvas } from './communityCanvas';

describe('community canvases', () => {
  it('matches the uploader paths for all four target types', () => {
    expect(communityCanvasUrl('song', '9qnqYL0eNNI')).toBe('https://canvas.daze.icu/9qnqYL0eNNI.mp4');
    expect(communityCanvasUrl('album', 'MPREb_test')).toBe('https://canvas.daze.icu/album/MPREb_test.mp4');
    expect(communityCanvasUrl('artist', 'UC123456789')).toBe('https://canvas.daze.icu/artist/UC123456789.mp4');
    expect(communityCanvasUrl('playlist', 'VLPL123')).toBe('https://canvas.daze.icu/playlist/PL123.mp4');
    expect(communityCanvasUrl('playlist', '../secret')).toBeNull();
    expect(communityCanvasUrl('playlist', 'VL')).toBeNull();
  });

  it('rejects missing files and HTML fallbacks without affecting playback', async () => {
    expect(await fetchCommunityCanvas('song', '9qnqYL0eNNI', async () => new Response(null, { status: 404 }))).toBeNull();
    expect(await fetchCommunityCanvas('song', '9qnqYL0eNNI', async () => new Response('', { headers: { 'content-type': 'text/html' } }))).toBeNull();
    expect(await fetchCommunityCanvas('song', '9qnqYL0eNNI', async () => { throw new Error('offline'); })).toBeNull();
    expect(await fetchCommunityCanvas('song', 'short', async () => { throw new Error('must not fetch invalid IDs'); })).toBeNull();
  });

  it('uses a bounded HEAD request to check for a video', async () => {
    expect(await fetchCommunityCanvas('song', '9qnqYL0eNNI', async (_url, options) => {
      expect(options?.method).toBe('HEAD');
      expect(options?.signal).toBeDefined();
      return new Response(null, { headers: { 'content-type': 'video/mp4' } });
    })).toBe('https://canvas.daze.icu/9qnqYL0eNNI.mp4');
  });

  it('falls back to the shared song index when the source video has no canvas', async () => {
    const requests: string[] = [];
    const get: typeof fetch = async (input, options) => {
      const url = String(input);
      requests.push((options?.method ?? 'GET') + ' ' + url);
      if (url.endsWith('/aaaaaaaaaaa.mp4')) return new Response(null, { status: 404 });
      if (url.endsWith('/index.json')) {
        return new Response(JSON.stringify({ 'falling down|lil peep': '9qnqYL0eNNI' }), {
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.endsWith('/9qnqYL0eNNI.mp4')) return new Response(null, { headers: { 'content-type': 'video/mp4' } });
      return new Response(null, { status: 404 });
    };

    expect(await fetchCommunityCanvas('song', 'aaaaaaaaaaa', get, ' Falling   Down ', 'Lil Peep - Topic'))
      .toBe('https://canvas.daze.icu/9qnqYL0eNNI.mp4');
    expect(requests.map((request) => request.split(' ')[0])).toEqual(['HEAD', 'GET', 'HEAD']);
  });

  it('ignores unsafe or malformed IDs in the shared song index', async () => {
    const get: typeof fetch = async (input) => String(input).endsWith('/index.json')
      ? new Response(JSON.stringify({ 'falling down|lil peep': '../private' }), { headers: { 'content-type': 'application/json' } })
      : new Response(null, { status: 404 });

    expect(await fetchCommunityCanvas('song', '', get, 'Falling Down', 'Lil Peep')).toBeNull();
  });
});
