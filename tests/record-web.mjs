// Records the web UI being used: installs an app from a link, then opens it.
//   node tests/record-web.mjs <url with ?token=> <app link> <app name> <out without extension>
// Use an instance running in tests/demo-home.sh. It really installs the app.
import { mkdtempSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { open, sleep } from './chrome.mjs';
import { encode } from './video.mjs';

const [url, link, name, out] = process.argv.slice(2);
const dir = mkdtempSync(join(tmpdir(), 'brunton-web-'));
const page = await open({ width: 1000, height: 700 });
await page.cmd('Page.addScriptToEvaluateOnNewDocument', { source: `addEventListener('DOMContentLoaded', () => {
  const c = document.createElement('div');
  c.innerHTML = '<svg width="26" height="26" viewBox="0 0 24 24"><path d="M4 2l6.5 18 2.6-7.4L20 9.8z" fill="#000" stroke="#fff" stroke-width="1.8"/></svg>';
  c.style.cssText = 'position:fixed;left:0;top:0;z-index:99;pointer-events:none;transition:transform .55s cubic-bezier(.4,0,.2,1);transform:translate(620px,420px);border:0;padding:0;margin:0;background:none;overflow:visible';
  c.popover = 'manual'; document.body.append(c); c.showPopover();
  window.pointer = (x, y) => { c.hidePopover(); c.showPopover(); c.style.transform = 'translate(' + (x - 4) + 'px,' + (y - 2) + 'px)'; };
})` });
await page.goto(url);

const frames = [];
let recording = true;
page.on('Page.screencastFrame', p => {
  page.cmd('Page.screencastFrameAck', { sessionId: p.sessionId });
  if (!recording) return;
  const file = join(dir, String(frames.length).padStart(5, '0') + '.png');
  writeFileSync(file, Buffer.from(p.data, 'base64'));
  frames.push({ file, at: p.metadata.timestamp });
});
await page.cmd('Page.startScreencast', { format: 'png', everyNthFrame: 2 });
const move = async selector => {
  const [x, y] = await page.js(`(() => { const e = [...document.querySelectorAll(${JSON.stringify(selector)})].find(e => e.offsetParent !== null || e.closest('dialog'));
    e.scrollIntoView({ block: 'nearest', behavior: 'instant' }); const r = e.getBoundingClientRect(); const p = [r.x + Math.min(r.width / 2, 90), r.y + r.height / 2]; pointer(...p); return p; })()`);
  await sleep(650);
  await page.cmd('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y });
  return [x, y];
};
const click = async selector => {
  const [x, y] = await move(selector);
  await sleep(250);
  for (const type of ['mousePressed', 'mouseReleased']) await page.cmd('Input.dispatchMouseEvent', { type, x, y, button: 'left', clickCount: 1 });
};
const cuts = []; // [from, to, seconds it should take]
const now = () => Date.now() / 1000;

await sleep(1300);
await click('#q');
await sleep(400);
await page.cmd('Input.insertText', { text: link });
await sleep(1800);
await click('#address [data-act=install]');
await sleep(1800);
const from = now();
for (let i = 0; i < 900 && await page.js('!!job'); i++) await sleep(100);
cuts.push([from, now(), 1.2]); // skip most of the download
await sleep(2600);
const app = `.app[data-id="${await page.js(`apps.find(a => a.name === ${JSON.stringify(name)}).id`)}"] .name`;
await click(app);
await sleep(2600);
await page.js(`$('dlg').scrollTo({ top: 400, behavior: 'smooth' })`);
await sleep(2400);
await click('#dlg [data-act=close]');
await sleep(1200);
recording = false;
const end = now();
await page.cmd('Page.stopScreencast');
await page.close();

const warp = t => {
  let shift = 0;
  for (const [a, b, s] of cuts) {
    if (b - a <= s) continue;
    if (t > b) shift += b - a - s;
    else if (t > a) return t - shift - (t - a) * (1 - s / (b - a));
  }
  return t - shift;
};
frames.forEach((f, i) => f.seconds = Math.max(0.001, warp(i + 1 < frames.length ? frames[i + 1].at : end) - warp(f.at)));
encode(frames, dir, out, { colors: 160 });
rmSync(dir, { recursive: true });
console.log(`${out}: ${frames.length} frames, ${(warp(end) - warp(frames[0].at)).toFixed(1)}s`);
