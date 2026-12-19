# WebRTC latency lab

Experiment branch for SRT → MediaMTX → LL-HLS and WebRTC/WHEP. Both readers use the same video-only input. The existing production deployment is independent.

## VPS deployment

1. Copy this directory into a separate directory on the existing VPS. Install Docker Compose, join the existing gateway network and check the proposed UDP ports (18890 SRT, 18189 ICE) are free. Copy `.env.example` to `.env`, set the publicly reachable VPS address and a random 32–79 character SRT passphrase. Restrict file permissions.
2. Run `docker compose config --quiet`, then `docker compose up -d --build`. Permit the two selected UDP ports in the VPS firewall. Do not expose the MediaMTX signaling or HLS ports directly.
3. Insert the locations in `gateway-location.conf` into the existing development HTTPS server block. Verify the gateway can resolve `kicau-webrtc-lab-web-1`. Run `nginx -t` in the gateway container before reloading it. Verify the existing site and live endpoint.
4. Open `https://dev.megaallstararena.com/webrtc-lab/`. For WHEP, the reverse proxy preserves the external session Location prefix and permits POST/PATCH/DELETE. The browser negotiates directly against the advertised public UDP ICE address. If UDP is blocked, investigate connectivity before running measurements.

## Publisher

Requires Node.js and FFmpeg with libx264 and SRT support. PowerShell example:

```powershell
$env:FFMPEG = 'C:/workdir/go/kicau-mania/local-app/bin/ffmpeg.exe'
$env:SRT_HOST = 'ingest-dev.megaallstararena.com'
$env:SRT_PORT = '18890'
$env:SRT_PASSPHRASE = '<lab passphrase>'
$env:SRT_LATENCY_MS = '200'
node publish.cjs synthetic
```

The synthetic generator encodes the Unix epoch timestamp in a 52-bit visual marker (4-bit leading marker, 44 timestamp bits, 4-bit trailing marker) at the top of 640x360 video. Both readers decode the timestamp from the displayed video frame. Use the same computer for the publisher and browser, or supply the measured browser-source clock offset in the page before starting (browser clock minus source clock).

For camera mode, set `RTSP_SOURCE` to a reachable arena RTSP input and run `node publish.cjs arena`. The camera test displays both readers, records startup/stall/transport diagnostics, and requires an independent physical-clock measurement of end-to-end delay (film timestamp display and playback together). The synthetic marker cannot be decoded from ordinary camera footage.

## Measurement

- Start the publisher, wait for MediaMTX to report the path ready and allow at least four seconds of LL-HLS segments to accumulate, then start the readers together from the page.
- Record several minutes of stable operation and export the JSON for each run. Repeat to examine variability. Samples include actual source timestamp, browser capture time and latency in milliseconds. Transport RTT and jitter buffer are diagnostics and are not used as end-to-end latency.
- Compare p50, p95, max, startup, stalls and decoded frames. For resource and bitrate measurements use Docker stats and FFmpeg progress/MediaMTX logs. Keep source, network and encoding settings constant. The synthetic comparison uses 640x360/30 fps, GOP 0.5s, H.264 baseline, LL-HLS 500ms segments and 200ms parts, and 2s player target. Camera mode uses the same output resolution and encoder configuration.
- To test lower SRT latency, adjust SRT_LATENCY_MS in the publisher and SRT_MIN_LATENCY in the VPS env together. Repeat with one change at a time; document the settings and any stalls. Actual values depend on RTT and loss.
- To stop, close the readers and publisher. Run `docker compose down` from this lab only. Remove the added gateway locations, validate and reload the gateway.

No audio is included.

## Local verification

Set MEDIAMTX and FFMPEG to installed executable paths, then run:

```powershell
node smoke.cjs
```

The smoke test uses loopback-only ports and a temporary test passphrase. To verify actual browser playback and decoded timestamp samples, additionally set PLAYWRIGHT_CORE to an installed playwright-core module directory, BROWSER to a Chromium/Edge executable, and HLS_SCRIPT to an installed hls.js dist/hls.min.js. Run the same command. A successful browser test prints independent LL-HLS and WHEP latency summaries. It is a short functional test; use the VPS measurement procedure above for the final comparison.


### Initial local functional result

MediaMTX v1.22.1 (available Windows binary), Edge headless, loopback SRT/ICE, synthetic source. After LL-HLS warmup, both streams rendered video and decoded the visual timestamp.

| Metric | LL-HLS | WebRTC |
| --- | ---: | ---: |
| Samples | 8 | 5 |
| p50 | 2345 ms | 278 ms |
| p95 | 2414 ms | 278 ms |
| Startup | 401 ms | 1055 ms |
| Observed stalls | 0 | 0 |

The sample count is intentionally small because this is a smoke test. The dedicated VPS image is pinned to v1.21.4, and the camera and internet comparisons remain to be executed. An early test that opened HLS immediately after the first manifest timed out before playback; allowing segments to accumulate before starting both readers resolved it in the subsequent run.
