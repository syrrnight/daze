(() => {
  const root = document.documentElement;
  try {
    const theme = localStorage.getItem('daze-theme');
    if (theme === 'light' || theme === 'dark') root.dataset.theme = theme;
    root.toggleAttribute('data-motion-paused', localStorage.getItem('daze-motion') === 'paused');
  } catch {}
})();
