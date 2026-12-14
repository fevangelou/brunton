// Turns [{ file, seconds }] into <out>.mp4 and <out>.gif (needs ffmpeg).
import { execFileSync } from 'node:child_process';
import { writeFileSync } from 'node:fs';
import { join } from 'node:path';

export function encode(frames, dir, out, { gifWidth = 960, colors = 64 } = {}) {
  const list = join(dir, 'frames.txt');
  const last = frames[frames.length - 1];
  writeFileSync(list, 'ffconcat version 1.0\n' + frames.map(f => `file '${f.file}'\nduration ${f.seconds.toFixed(3)}\n`).join('') + `file '${last.file}'\n`);
  const ff = args => execFileSync('ffmpeg', ['-y', '-v', 'error', '-f', 'concat', '-safe', '0', '-i', list, ...args]);
  ff(['-vf', 'fps=30,scale=trunc(iw/2)*2:trunc(ih/2)*2,format=yuv420p', '-c:v', 'libx264', '-preset', 'slow', '-crf', '20', '-movflags', '+faststart', out + '.mp4']);
  ff(['-vf', `fps=12,scale=${gifWidth}:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=${colors}:stats_mode=diff[p];[b][p]paletteuse=dither=none:diff_mode=rectangle`, out + '.gif']);
}
