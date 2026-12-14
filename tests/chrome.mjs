// Minimal Chrome driver for the capture scripts (Node 22+, google-chrome).
import { spawn } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

export const sleep = ms => new Promise(r => setTimeout(r, ms));

export async function open({ width, height, scale = 1, scheme = 'light', port = 9878 }) {
  const profile = mkdtempSync(join(tmpdir(), 'brunton-chrome-'));
  const chrome = spawn('google-chrome', ['--headless=new', '--no-first-run', '--hide-scrollbars', '--allow-file-access-from-files',
    `--user-data-dir=${profile}`, `--remote-debugging-port=${port}`, 'about:blank'], { stdio: 'ignore' });
  let target;
  for (let i = 0; i < 60 && !target; i++) {
    await sleep(200);
    target = await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' }).then(r => r.json()).catch(() => null);
  }
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise(r => ws.onopen = r);
  let id = 0;
  const waiting = {}, handlers = {};
  ws.onmessage = m => {
    const d = JSON.parse(m.data);
    if (d.id) waiting[d.id](d.result);
    else handlers[d.method]?.(d.params);
  };
  const cmd = (method, params = {}) => new Promise(r => { waiting[++id] = r; ws.send(JSON.stringify({ id, method, params })); });
  handlers['Runtime.exceptionThrown'] = p => console.log('PAGE ERROR', p.exceptionDetails.exception?.description);
  await cmd('Page.enable');
  await cmd('Runtime.enable');
  await cmd('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: scale, mobile: false });
  await cmd('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: scheme }] });
  return {
    cmd, on: (event, fn) => handlers[event] = fn,
    js: async e => {
      const r = await cmd('Runtime.evaluate', { expression: e, awaitPromise: true, returnByValue: true });
      if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description);
      return r.result.value;
    },
    goto: async url => { await cmd('Page.navigate', { url }); await sleep(1500); },
    png: async () => Buffer.from((await cmd('Page.captureScreenshot', { format: 'png' })).data, 'base64'),
    close: async () => { ws.close(); chrome.kill(); await sleep(400); rmSync(profile, { recursive: true, force: true }); },
  };
}
