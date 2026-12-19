const {spawn} = require('node:child_process');
const {setTimeout: delay} = require('node:timers/promises');

const mode = process.argv[2];
const host = process.env.SRT_HOST;
const passphrase = process.env.SRT_PASSPHRASE;
if (!['synthetic', 'arena'].includes(mode) || !host || !passphrase || (mode === 'arena' && !process.env.RTSP_SOURCE)) {
  console.error('Usage: set SRT_HOST, SRT_PASSPHRASE and optionally RTSP_SOURCE; node publish.cjs synthetic|arena');
  process.exit(1);
}
const width = 640, height = 360, fps = 30;
const port = process.env.SRT_PORT || '18890';
const latency = Number(process.env.SRT_LATENCY_MS || 200);
const target = new URL('srt://' + host + ':' + port);
target.searchParams.set('streamid', 'publish:' + mode);
target.searchParams.set('passphrase', passphrase);
target.searchParams.set('latency', String(latency * 1000));
target.searchParams.set('mode', 'caller');
const input = mode === 'synthetic'
  ? ['-f','rawvideo','-pixel_format','rgb24','-video_size',width+'x'+height,'-framerate',String(fps),'-i','pipe:0']
  : ['-rtsp_transport','tcp','-i',process.env.RTSP_SOURCE];
const ffmpeg = spawn(process.env.FFMPEG || 'ffmpeg', [
  '-hide_banner','-loglevel','warning',...input,'-map','0:v:0','-an',
  '-vf','scale=640:360','-c:v','libx264','-preset','veryfast',
  '-tune','zerolatency','-profile:v','baseline','-pix_fmt','yuv420p',
  '-crf','20','-maxrate','6M','-bufsize','12M','-g','15','-bf','0',
  '-force_key_frames','expr:gte(t,n_forced*0.5)','-muxdelay','0','-muxpreload','0',
  '-flush_packets','1','-f','mpegts',target.href.replace(/\/$/,'')
], {stdio:[mode === 'synthetic' ? 'pipe' : 'ignore','ignore','inherit']});
let stopped = false;
ffmpeg.on('error', err => {console.error(err.message); stopped = true; process.exitCode = 1;});
ffmpeg.on('exit', code => {stopped = true; process.exitCode = code || 0;});
process.on('SIGINT', () => {stopped = true; ffmpeg.kill();});
process.on('SIGTERM', () => {stopped = true; ffmpeg.kill();});

function frame() {
  const bytes = Buffer.alloc(width * height * 3, 50);
  const now = Date.now();
  const bits = BigInt(now).toString(2).padStart(44, '0');
  const marker = '1010' + bits + '0101';
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const p = (y * width + x) * 3;
      if (y < 48 && x < marker.length * 12) {
        bytes.fill(marker[Math.floor(x / 12)] === '1' ? 240 : 16, p, p + 3);
      } else {
        bytes[p] = 40 + Math.floor(x / 5);
        bytes[p + 1] = 60 + Math.floor(y / 3);
        bytes[p + 2] = 90 + Math.floor((now / 15 + x) % 100);
      }
    }
  }
  return bytes;
}
async function run() {
  if (mode !== 'synthetic') return;
  ffmpeg.stdin.on('error', () => {stopped = true;});
  let deadline = performance.now();
  while (!stopped) {
    if (!ffmpeg.stdin.write(frame())) {
      await new Promise(resolve => {
        const finish = () => {
          ffmpeg.stdin.removeListener('drain', finish);
          ffmpeg.stdin.removeListener('error', finish);
          ffmpeg.removeListener('exit', finish);
          resolve();
        };
        ffmpeg.stdin.once('drain', finish);
        ffmpeg.stdin.once('error', finish);
        ffmpeg.once('exit', finish);
        if (stopped || ffmpeg.stdin.destroyed) finish();
      });
    }
    deadline = Math.max(deadline + 1000 / fps, performance.now());
    await delay(Math.max(0, deadline - performance.now()));
  }
}
run().catch(err => {console.error(err.message); ffmpeg.kill(); process.exitCode = 1;});

