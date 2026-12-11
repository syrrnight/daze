// @vitest-environment happy-dom
import { act, createElement } from 'react';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { MotionArtwork } from './MotionArtwork';

vi.mock('hls.js', () => { throw new Error('MP4 playback must not load HLS'); });

it('plays uploaded MP4s directly and releases the video on unmount', async () => {
  const play = vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue();
  const pause = vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(() => {});
  const load = vi.spyOn(HTMLMediaElement.prototype, 'load').mockImplementation(() => {});
  const host = document.createElement('div');
  document.body.append(host);
  const root = createRoot(host);
  try {
    await act(async () => root.render(createElement(MotionArtwork, {
      motion: { url: 'https://canvas.daze.icu/album/MPREb_test.mp4', fallbackUrl: null }, playing: true,
    })));
    const video = host.querySelector('video')!;
    expect(video.src).toBe('https://canvas.daze.icu/album/MPREb_test.mp4');
    expect(play).toHaveBeenCalled();
    await act(async () => root.render(createElement(MotionArtwork, {
      motion: { url: 'https://canvas.daze.icu/album/MPREb_test.mp4', fallbackUrl: null }, playing: false,
    })));
    expect(pause).toHaveBeenCalled();
    await act(async () => root.unmount());
    expect(video.hasAttribute('src')).toBe(false);
    expect(load).toHaveBeenCalled();
  } finally {
    host.remove();
    vi.restoreAllMocks();
  }
});
