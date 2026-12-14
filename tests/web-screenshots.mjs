// Screenshots of the web UI in its main states, light/dark/mobile.
//   node tests/web-screenshots.mjs <url with ?token=> [output dir]
// Needs google-chrome and Node 22+. Point it at an instance running in a
// throwaway HOME so real apps are never touched. Read-only: opens dialogs,
// never confirms them.
import { spawn } from 'node:child_process';
import { mkdtempSync, writeFileSync, mkdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const [url, out = 'tests/screenshots'] = process.argv.slice(2);
if (!url) { console.error('usage: node tests/web-screenshots.mjs <url> [dir]'); process.exit(2); }
mkdirSync(out, { recursive: true });
const sleep = ms => new Promise(r => setTimeout(r, ms));
const profile = mkdtempSync(join(tmpdir(), 'brunton-shots-'));
const chrome = spawn('google-chrome', ['--headless=new', '--no-first-run', `--user-data-dir=${profile}`,
  '--remote-debugging-port=9872', 'about:blank'], { stdio: 'ignore' });
let target;
for (let i = 0; i < 50 && !target; i++) {
  await sleep(200);
  target = await fetch('http://127.0.0.1:9872/json/new?about:blank', { method: 'PUT' }).then(r => r.json()).catch(() => null);
}
const ws = new WebSocket(target.webSocketDebuggerUrl);
await new Promise(r => ws.onopen = r);
let id = 0; const waiting = {};
ws.onmessage = m => {
  const d = JSON.parse(m.data);
  if (d.id) waiting[d.id](d.result);
  if (d.method === 'Runtime.exceptionThrown') console.log('PAGE ERROR', d.params.exceptionDetails.exception?.description);
};
const cmd = (method, params = {}) => new Promise(r => { waiting[++id] = r; ws.send(JSON.stringify({ id, method, params })); });
const js = async e => (await cmd('Runtime.evaluate', { expression: e, awaitPromise: true, returnByValue: true })).result.value;
const type = async q => { await js(`$('q').value=${JSON.stringify(q)};onQuery()`); await sleep(900); };
const shot = async name => {
  if (await js('document.documentElement.scrollWidth > innerWidth')) console.log('OVERFLOW', name);
  writeFileSync(join(out, name + '.png'), Buffer.from((await cmd('Page.captureScreenshot')).data, 'base64'));
};
await cmd('Runtime.enable'); await cmd('Page.enable');
for (const [label, width, height, scheme] of [['light', 1440, 900, 'light'], ['dark', 1920, 900, 'dark'], ['mobile', 390, 844, 'light']]) {
  await cmd('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: width < 500 });
  await cmd('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: scheme }] });
  await cmd('Page.navigate', { url }); await sleep(2000);
  await shot(label + '-installed');
  await type('brunton'); await shot(label + '-typed-brunton');
  await type('android studio'.replace(' ', '-')); await shot(label + '-search');
  await js(`openInfo('google:android-studio')`); await sleep(3000); await shot(label + '-detail');
  await js(`$('dlg').close()`); await type('https://example.com/Some-App-x86_64.AppImage'); await shot(label + '-link');
  await type(''); await js(`document.querySelector('[data-act=ask-remove]').click()`); await sleep(300); await shot(label + '-remove');
  await js(`$('dlg').close();job={label:'Updating Paradev',id:'paradev'};status();toast('Example message: GitHub API rate limit reached.',true)`);
  await sleep(700); await shot(label + '-working');
}
ws.close(); chrome.kill(); await sleep(500); rmSync(profile, { recursive: true, force: true });
