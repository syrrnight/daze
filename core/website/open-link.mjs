import { targetFor, installerFor } from './link-targets.mjs';

const target = targetFor(location.href);
const status = document.querySelector('#status');
if (!target) {
  status.textContent = 'This music link is invalid. Ask the sender for a new link.';
} else {
  const android = /android/i.test(navigator.userAgent);
  const app = document.querySelector('#open-app');
  app.href = android ? target.android : target.app;
  app.hidden = false;
  const web = document.querySelector('#open-web');
  web.href = target.web;
  web.hidden = false;
  const install = document.querySelector('#install');
  const platform = installerFor(navigator.userAgent, navigator.userAgentData?.platform || navigator.platform);
  if (platform) install.href = `/api/download?platform=${platform}`;
  else {
    install.href = target.web;
    install.textContent = 'Use daze on the web';
  }
  if (platform === 'mac' && navigator.userAgentData?.getHighEntropyValues) {
    navigator.userAgentData.getHighEntropyValues(['architecture']).then(({ architecture }) => {
      if (architecture === 'arm') install.href = '/api/download?platform=mac-arm';
      else if (architecture === 'x86') install.href = '/api/download?platform=mac-intel';
    }).catch(() => {});
  }
  let timer;
  const attempt = () => {
    clearTimeout(timer);
    status.textContent = 'Opening your music in daze.';
    timer = setTimeout(() => {
      if (!document.hidden) status.textContent = 'If daze didn’t open, install it below or continue on the web.';
    }, 1800);
  };
  app.addEventListener('click', attempt);
  document.addEventListener('visibilitychange', () => { if (document.hidden) clearTimeout(timer); });
  if (location.hash === '#install') {
    status.textContent = 'Install daze to open this music, or continue on the web.';
  } else {
    attempt();
    location.href = app.href;
  }
}
