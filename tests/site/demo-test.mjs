// Uses the demo page like a visitor would (live catalogs, so it needs the network).
//   node tests/site/demo-test.mjs [url] [folder for screenshots]
import { writeFileSync } from 'node:fs';
import { open, sleep } from '../chrome.mjs';
const url = (process.argv[2] || 'http://127.0.0.1:8098/') + 'demo/', shots = process.argv[3];
let failed = 0;
const check = (what, ok) => { console.log(ok ? 'ok   ' : 'FAIL ', what); if (!ok) failed = 1; };
const page = await open({ width: 1280, height: 860 });
const asked = [];
page.on('Network.requestWillBeSent', p => asked.push(p.request.url));
await page.cmd('Network.enable');
const shot = async name => { if (shots) writeFileSync(`${shots}/${name}.png`, await page.png()); };
const until = async (what, e, ms = 20000) => { for (const end = Date.now() + ms; Date.now() < end; await sleep(150)) if (await page.js(e)) return check(what, true); check(what + ' (got: ' + await page.js(`$('status').textContent + ' | ' + $('toast').innerText`) + ')', false); };
const dialog = `($('dlg').open ? $('dlg').innerText : '')`;
await page.goto(url);
check('says it is a demo', await page.js(`document.querySelector('.demo').innerText.includes('This is a demo')`));
check('shows the pretend apps with their icons', await page.js(`document.querySelectorAll('.app').length === 5 && [...document.querySelectorAll('.app img')].length === 5 && [...document.querySelectorAll('.app img')].every(i => i.naturalWidth)`));
await shot('demo');
await page.js(`$('q').value = 'gimp'; onQuery()`);
await until('searches the real catalogs', `/^\\d+ apps? found/.test($('status').textContent) && document.querySelectorAll('.hit').length > 1`);
await page.js(`$('q').value = 'obsidian'; onQuery()`);
await until('marks what is installed', `!!document.querySelector('.hit .tag')`);
await shot('demo-search');
await page.js(`$('q').value = 'heroic'; onQuery()`); await sleep(900);
await page.js(`document.querySelector('.hit').click()`);
await until('opens a catalog app with an Install button', `!!document.querySelector('#dlg [data-act=install]')`);
await page.js(`document.querySelector('#dlg [data-act=install]').click()`); await sleep(200);
check('installing explains how to get Brunton', await page.js(`${dialog}.includes('This is a demo') && !!document.querySelector('#dlg a[href="../#install"]')`));
await shot('demo-install');
await page.js(`$('dlg').close(); $('q').value = 'https://example.com/App.AppImage'; onQuery(); document.querySelector('#address button').click()`); await sleep(200);
check('so does a pasted link', await page.js(`${dialog}.includes('App.AppImage for real')`));
check('Get Brunton leads to the site', await page.js(`document.querySelector('.demo a.btn').getAttribute('href') === '../#install'`));
await page.js(`$('dlg').close(); actions.clear(); document.querySelector('[data-act=ask-update][data-id=obsidian]').click(); document.querySelector('#dlg [data-act=update]').click()`);
await until('updating works on the pretend apps', `$('toast').innerText.includes('Obsidian is updated')`);
await page.js(`document.querySelector('[data-act=ask-remove][data-id=krita]').click(); document.querySelector('#dlg [data-act=remove]').click()`);
await until('and so does removing', `document.querySelectorAll('.app').length === 4`);
await page.js(`openInfo('joplin')`); await sleep(400);
check('details show where things are', await page.js(`${dialog}.includes('/home/you/.local/share/brunton/joplin/')`));
const own = asked.filter(u => new URL(u).pathname.startsWith('/api/') || /\/(sw\.js|manifest\.json)$/.test(u));
check('never asks the site for the app\'s server ' + own.join(' '), !own.length);
for (const [width, scheme] of [[390, 'dark'], [768, 'light']]) {
  await page.cmd('Emulation.setDeviceMetricsOverride', { width, height: 844, deviceScaleFactor: 1, mobile: false });
  await page.cmd('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: scheme }] });
  await page.goto(url);
  check(`${width}px ${scheme}: nothing sticks out`, await page.js('document.documentElement.scrollWidth <= innerWidth'));
  await shot('demo-' + width);
}
await page.close();
process.exit(failed);
