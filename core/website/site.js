(() => {
  const root = document.documentElement;
  const themeToggle = document.querySelector('#theme-toggle');
  const themeColor = document.querySelector('meta[name="theme-color"]');
  const isDark = () => root.dataset.theme === 'dark';
  const updateTheme = () => {
    if (themeColor) themeColor.content = isDark() ? '#000000' : '#fbfbfb';
    themeToggle?.setAttribute('aria-label', `Switch to ${isDark() ? 'light' : 'dark'} mode`);
  };
  themeToggle?.addEventListener('click', () => {
    root.dataset.theme = isDark() ? 'light' : 'dark';
    try { localStorage.setItem('daze-theme', root.dataset.theme); } catch {}
    updateTheme();
  });
  updateTheme();

  const pauseButton = document.querySelector('#ambient-pause');
  let motionPaused = false;
  try { motionPaused = localStorage.getItem('daze-motion') === 'paused'; } catch {}
  const syncMotion = () => {
    root.toggleAttribute('data-motion-paused', motionPaused);
    pauseButton?.setAttribute('aria-pressed', String(motionPaused));
    if (pauseButton) pauseButton.textContent = motionPaused ? 'Play wallpaper' : 'Pause wallpaper';
  };
  pauseButton?.addEventListener('click', () => {
    motionPaused = !motionPaused;
    try { localStorage.setItem('daze-motion', motionPaused ? 'paused' : 'on'); } catch {}
    syncMotion();
  });
  syncMotion();

  const topbar = document.querySelector('.home-topbar');
  const menu = document.querySelector('#menu-toggle');
  const setMenu = (open) => {
    if (!topbar || !menu) return;
    topbar.toggleAttribute('data-menu-open', open);
    menu.setAttribute('aria-expanded', String(open));
    menu.setAttribute('aria-label', open ? 'Close navigation' : 'Open navigation');
  };
  menu?.addEventListener('click', () => setMenu(menu.getAttribute('aria-expanded') !== 'true'));
  topbar?.addEventListener('click', (event) => {
    if (event.target.closest('a')) setMenu(false);
  });
  document.addEventListener('pointerdown', (event) => {
    if (topbar && !topbar.contains(event.target)) setMenu(false);
  });
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && topbar?.hasAttribute('data-menu-open')) {
      setMenu(false);
      menu?.focus();
    }
  });

  const countFormat = new Intl.NumberFormat(document.documentElement.lang || 'en');
  const setCount = (id, value, label) => {
    const output = document.getElementById(id);
    if (!output) return;
    if (Number.isSafeInteger(value) && value >= 0) {
      output.textContent = countFormat.format(value);
      output.setAttribute('aria-label', `${countFormat.format(value)} ${label}`);
    } else {
      output.textContent = '—';
      output.setAttribute('aria-label', `${label} unavailable`);
    }
  };
  const fetchJson = async (path) => {
    const response = await fetch(`https://listen.daze.icu${path}`, {
      cache: 'no-store',
      signal: AbortSignal.timeout(8000),
    });
    if (!response.ok) throw new Error(`Counter request failed with ${response.status}`);
    return response.json();
  };
  const updateCounters = async () => {
    try {
      const live = await fetchJson('/api/stats/live');
      setCount('listener-count', live.online, 'active listeners');
    } catch {
      setCount('listener-count', null, 'active listeners');
    }
    try {
      const downloads = await fetchJson('/api/stats/downloads');
      setCount('download-count', downloads.downloads, 'package downloads');
    } catch {
      setCount('download-count', null, 'package downloads');
    }
  };
  if (document.getElementById('listener-count') || document.getElementById('download-count')) {
    updateCounters();
    window.setInterval(() => {
      if (!document.hidden) updateCounters();
    }, 30_000);
  }

  const userAgent = navigator.userAgent.toLowerCase();
  const platform = (navigator.userAgentData?.platform || navigator.platform || '').toLowerCase();
  const device = /android/.test(userAgent) && /tv|aft|bravia|shield|googletv/.test(userAgent)
    ? 'Android TV'
    : /android/.test(userAgent)
      ? 'Android'
      : /iphone|ipad|ipod/.test(userAgent) || /ios/.test(platform) || (/mac/.test(platform) && navigator.maxTouchPoints > 1)
        ? 'iOS'
        : /mac/.test(platform)
          ? 'macOS'
          : /win/.test(platform)
            ? 'Windows'
            : /linux/.test(platform)
              ? 'Linux'
              : '';
  const downloadLabels = {
    Android: ['android', 'Download for Android'],
    'Android TV': ['tv', 'Download for Android TV'],
    Windows: ['windows', 'Download for Windows'],
    Linux: ['linux', 'Download for Linux'],
    macOS: ['mac-arm', 'Download for macOS'],
  };
  const deviceLink = document.querySelector('#device-download');
  const downloadLabel = document.querySelector('#download-label');
  const deviceNote = document.querySelector('#device-note');
  if (device && downloadLabels[device]) {
    const [target, label] = downloadLabels[device];
    if (deviceLink) deviceLink.href = `/api/download?platform=${target}`;
    if (downloadLabel) downloadLabel.textContent = label;
    if (deviceNote) deviceNote.textContent = `Get the daze ${device} app. See Downloads for other platforms.`;
  } else if (device === 'iOS' && deviceNote) {
    deviceNote.textContent = 'There is no iOS app yet. Open the web player to listen in your browser.';
  }
  if (deviceLink && device === 'macOS' && navigator.userAgentData?.getHighEntropyValues) {
    navigator.userAgentData.getHighEntropyValues(['architecture'])
      .then(({ architecture }) => {
        if (architecture === 'x86') deviceLink.href = '/api/download?platform=mac-intel';
      }).catch(() => {});
  }
})();
