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

## Manual GitHub Actions deployment

Workflow: .github/workflows/webrtc-lab.yml (manual dispatch only). It uses the existing GitHub Environment development and SSH secrets VPS_HOST, VPS_PORT (optional), VPS_USER, VPS_SSH_KEY and VPS_KNOWN_HOSTS.

Add secret WEBRTC_LAB_SRT_PASSPHRASE in the development environment, using a separate random 32–79 character passphrase (letters, digits, underscores and hyphens). Use the same value in the publisher. Optionally set environment variable WEBRTC_LAB_ICE_HOST to the VPS public IPv4 address or DNS-only hostname. It defaults to VPS_HOST.

1. Push the branch containing the lab and workflow. GitHub requires the workflow file on the default branch for manual dispatch. Once registered, select the branch containing the experiment.
2. Open Actions → WebRTC Lab CI/CD → Run workflow and select deploy. The dedicated project is installed under /opt/apps/kicau-webrtc-lab/current. The workflow adds its marked Nginx locations, validates and reloads the gateway, and opens the two lab UDP ports if UFW is active. If there is a provider firewall, the corresponding ports must also be allowed there.
3. For rollback, run the same workflow with rollback. It skips the image build check, removes the marked gateway locations, validates and reloads Nginx, stops the dedicated Compose project and removes only UFW rules created with the lab comment. The lab release and deployment log remain available on the VPS.

The workflow transfers the source tarball from the selected Git revision over SSH, verifying the server host key against the existing pinned known-hosts secret.
