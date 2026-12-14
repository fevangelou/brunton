// Renders a recording from record-terminal.py in a real terminal emulator.
//   node tests/render-terminal.mjs rec.json <xterm.js folder> <out without extension> [still=SECONDS:file.png ...]
// xterm.js folder: node_modules/@xterm/xterm after "npm i @xterm/xterm"
import { mkdtempSync, readFileSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { open } from './chrome.mjs';
import { encode } from './video.mjs';

const [rec, xterm, out, ...extra] = process.argv.slice(2);
const { cols, rows, events } = JSON.parse(readFileSync(rec));
const stills = extra.map(s => { const [t, f] = s.replace('still=', '').split(':'); return { t: +t, f }; });
const MAX_GAP = 2.6; // nothing to see in a longer pause

const dir = mkdtempSync(join(tmpdir(), 'brunton-render-'));
const repo = resolve(import.meta.dirname, '..');
writeFileSync(join(dir, 'page.html'), `<!DOCTYPE html><meta charset="utf-8">
<link rel="stylesheet" href="file://${resolve(xterm)}/css/xterm.css"><script src="file://${resolve(xterm)}/lib/xterm.js"></script>
<style>@font-face{font-family:Blocks;src:url(file://${repo}/tests/blocks.ttf)}
@font-face{font-family:Plex;src:url(file://${repo}/web/fonts/ibm-plex-mono.woff2)}
html{background:#000}body{margin:0;padding:26px 28px;display:inline-block}.xterm-viewport{overflow:hidden!important}</style><div id="t"></div>`);
const page = await open({ width: 1400, height: 1000, scale: 2 });
await page.goto('file://' + join(dir, 'page.html'));
const size = await page.js(`(async () => {
  await Promise.all([document.fonts.load('16px Plex'), document.fonts.load('16px Blocks', '█')]); // Blocks: see block-font.py
  window.term = new Terminal({ cols: ${cols}, rows: ${rows}, fontFamily: 'Blocks, Plex, monospace', fontSize: 16, lineHeight: 1, scrollback: 0, cursorBlink: false, cursorStyle: 'block',
    theme: { background: '#000000', foreground: '#ededed', cursor: '#ededed', red: '#E4251B', brightRed: '#E4251B' } });
  term.open(document.getElementById('t'));
  const r = document.body.getBoundingClientRect();
  return [Math.ceil(r.width), Math.ceil(r.height)];
})()`);
await page.cmd('Emulation.setDeviceMetricsOverride', { width: size[0], height: size[1], deviceScaleFactor: 2, mobile: false });

const frames = [];
let clock = 0, previous = 0;
// output closer together than a video frame is drawn once
for (let i = 0; i < events.length;) {
  let j = i, data = '';
  while (j < events.length && events[j][0] - events[i][0] < 0.04) data += events[j++][1];
  if (frames.length) {
    const gap = Math.min(events[i][0] - previous, MAX_GAP);
    frames[frames.length - 1].seconds = gap;
    clock += gap;
  }
  previous = events[i][0];
  await page.js(`new Promise(r => term.write(${JSON.stringify(data)}, () => requestAnimationFrame(() => requestAnimationFrame(r))))`);
  const file = join(dir, String(frames.length).padStart(5, '0') + '.png');
  writeFileSync(file, await page.png());
  frames.push({ file, seconds: 2, at: clock });
  i = j;
}
await page.close();
for (const s of stills) {
  const frame = frames.findLast(f => f.at <= s.t);
  writeFileSync(s.f, readFileSync(frame.file));
}
encode(frames, dir, out);
rmSync(dir, { recursive: true });
console.log(`${out}: ${frames.length} frames, ${(clock + 2).toFixed(1)}s, ${size.join('×')}`);
