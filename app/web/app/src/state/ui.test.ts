// @vitest-environment happy-dom

import { beforeEach, describe, expect, it } from 'vitest';
import { useUi } from './ui';

describe('custom layout preferences', () => {
  beforeEach(() => {
    localStorage.clear();
    useUi.getState().resetSettingsLayout();
    useUi.getState().setLayoutEditMode(false);
  });

  it('persists a setting moved into another category and inserts it before the chosen row', () => {
    const ui = useUi.getState();
    ui.moveSetting('audio-quality', 'playback');
    useUi.getState().moveSetting('lyrics', 'playback', 'audio-quality');

    expect(useUi.getState().settingsLayout.categoryById).toEqual({
      'audio-quality': 'playback',
      lyrics: 'playback',
    });
    expect(useUi.getState().settingsLayout.order).toEqual(['lyrics', 'audio-quality']);
    expect(JSON.parse(localStorage.getItem('daze:settings-layout') ?? '{}')).toMatchObject({
      categoryById: { lyrics: 'playback', 'audio-quality': 'playback' },
      order: ['lyrics', 'audio-quality'],
    });
  });

  it('removes a setting from the visible layout and restores the default layout', () => {
    const ui = useUi.getState();
    ui.moveSetting('reverb', 'playback');
    useUi.getState().hideSetting('reverb');
    expect(useUi.getState().settingsLayout.hidden).toContain('reverb');

    useUi.getState().restoreSetting('reverb', 'playback');
    expect(useUi.getState().settingsLayout.hidden).not.toContain('reverb');
    expect(useUi.getState().settingsLayout.categoryById.reverb).toBe('playback');

    useUi.getState().hideSetting('reverb');
    useUi.getState().resetSettingsLayout();
    expect(useUi.getState().settingsLayout).toEqual({ categoryById: {}, order: [], hidden: [] });
  });

  it('saves sidebar order within its navigation group', () => {
    const ui = useUi.getState();
    ui.moveNavigationItem('primary', 'search');
    useUi.getState().moveNavigationItem('primary', 'home', 'search');

    expect(useUi.getState().navigationOrder.primary).toEqual(['home', 'search']);
    expect(JSON.parse(localStorage.getItem('daze:navigation-order') ?? '{}')).toEqual({
      primary: ['home', 'search'],
    });
  });

  it('reorders and removes page blocks, then restores the page layout', () => {
    const ui = useUi.getState();
    ui.moveContentBlock('home', 'new-releases');
    useUi.getState().moveContentBlock('home', 'recent', 'new-releases');
    useUi.getState().hideContentBlock('home', 'recent');

    expect(useUi.getState().contentLayouts.home).toEqual({
      order: ['recent', 'new-releases'],
      hidden: ['recent'],
    });

    useUi.getState().restoreContentBlock('home', 'recent');
    expect(useUi.getState().contentLayouts.home?.hidden).not.toContain('recent');

    useUi.getState().hideContentBlock('home', 'recent');
    useUi.getState().resetContentLayout('home');
    expect(useUi.getState().contentLayouts.home).toBeUndefined();
  });
});
