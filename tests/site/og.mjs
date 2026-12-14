// Rebuilds docs/assets/img/og-image.png.   node tests/site/og.mjs
import { writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { open } from '../chrome.mjs';
const page = await open({ width: 1200, height: 630 });
await page.goto('file://' + resolve(import.meta.dirname, 'og.html'));
writeFileSync(resolve(import.meta.dirname, '../../docs/assets/img/og-image.png'), await page.png());
await page.close();
process.exit();
