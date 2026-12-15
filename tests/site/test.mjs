// Clicks through the site and checks it at several sizes.
//   node tests/site/test.mjs [url]   (default: http://127.0.0.1:8098/)
import { open, sleep } from '../chrome.mjs';
const url = process.argv[2] || 'http://127.0.0.1:8098/';
let failed = 0;
const check = (what, ok) => { console.log(ok ? 'ok   ' : 'FAIL ', what); if (!ok) failed = 1; };
for (const [width, scheme] of [[1440, 'light'], [1024, 'dark'], [768, 'light'], [390, 'dark'], [320, 'light']]) {
  const page = await open({ width, height: 900, scheme });
  const missing = [];
  page.on('Network.responseReceived', p => { if (p.response.status >= 400 && p.response.url.startsWith(url)) missing.push(p.response.url); });
  await page.cmd('Network.enable');
  await page.goto(url);
  await page.js(`document.querySelectorAll('img').forEach(i => i.loading = 'eager')`);
  await sleep(800);
  check(`${width}px ${scheme}: nothing sticks out`, await page.js('document.documentElement.scrollWidth <= innerWidth'));
  check(`${width}px ${scheme}: every file loads`, !missing.length && await page.js('[...document.images].every(i => i.naturalWidth)'));
  const brand = `getComputedStyle(document.querySelector('.brand')).visibility === 'visible'`;
  const before = await page.js(brand);
  await page.js(`document.documentElement.style.scrollBehavior = 'auto'; document.querySelector('#usage').scrollIntoView()`);
  await sleep(700);
  check(`${width}px ${scheme}: header logo appears only after the big one is gone`, !before && await page.js(brand + ' && document.documentElement.scrollWidth <= innerWidth'));
  await page.js('scrollTo(0, 0)');
  if (width === 1440) {
    const anchors = await page.js(`[...document.querySelectorAll('a[href^="#"]')].map(a => a.hash.slice(1)).filter(id => !document.getElementById(id)).join()`);
    check('section links lead somewhere ' + anchors, !anchors);
    for (const id of ['t-arm', 't-arch', 't-keys', 't-tui'])
      check(`tab ${id} shows its panel`, await page.js(`(() => { const t = document.getElementById('${id}'); t.click(); const p = document.getElementById(t.getAttribute('aria-controls'));
        return p.offsetHeight > 0 && [...t.parentElement.children].every(o => o === t || !document.getElementById(o.getAttribute('aria-controls')).offsetHeight); })()`));
    await page.js(`document.documentElement.style.scrollBehavior = 'auto'; location.hash = '#usage'`); await sleep(500);
    await page.js(`document.querySelector('.brand').click()`); await sleep(1500);
    check('the logo goes to the top and leaves a clean address', await page.js(`scrollY === 0 && !location.href.includes('#')`));
    await page.js(`document.querySelector('.managers a[data-select-tab=t-arch]').click()`); await sleep(1200);
    check('a package manager button opens its family', await page.js(`!document.getElementById('p-arch').hidden && document.getElementById('p-debian').hidden`));
    check('the menu marks the section on screen', await page.js(`document.querySelector('.site-header nav a[aria-current]')?.hash === '#install'`));
    check('logos are drawn', await page.js(`[...document.querySelectorAll('.logo')].every(l => getComputedStyle(l).maskImage.includes('.svg'))`));
    await page.js(`document.documentElement.style.scrollBehavior = 'auto'; document.querySelector('.faces-tabs').scrollIntoView()`);
    await sleep(2500);
    check('the video in view plays and moves its bar', await page.js(`(() => { const v = document.querySelector('#p-tui video'); return !v.paused && v.currentTime > 0.5 && +getComputedStyle(document.getElementById('t-tui')).getPropertyValue('--played') > 0; })()`));
    await page.js(`document.querySelector('#p-tui video').click()`); await sleep(300);
    check('clicking it pauses', await page.js(`document.querySelector('#p-tui video').paused`));
    await page.js(`scrollTo(0, 0)`); await sleep(400);
    check('others stay paused off screen', await page.js(`[...document.querySelectorAll('video')].every(v => v.paused)`));
    await page.js(`document.querySelector('.stills a').click()`); await sleep(1200);
    check('screenshots open in the lightbox', await page.js(`location.href.startsWith('${url}') && !location.href.endsWith('.png') && !!document.querySelector('.supermodal')`));
  }
  await page.close();
}
process.exit(failed);
