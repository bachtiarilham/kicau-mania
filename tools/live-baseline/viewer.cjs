const { chromium } = require("playwright-core");
const fs = require("node:fs");
const { setTimeout: sleep } = require("node:timers/promises");
const { randomUUID } = require("node:crypto");
const { spawn } = require("node:child_process");
const path = require("node:path");
const probe = path.resolve(__dirname, "../../local-app/bin/ffprobe.exe");
const initSegments = new Map();
const checked = new Set();
const capturedGridAssets = new Set();
let gridCaptures = 0;
async function captureGridAsset(response, request) {
  const asset = request.path;
  if (process.env.KICAU_CAPTURE_GRID_HLS !== "1" ||
      !/^\/live\/[\w-]+-web-grid-[\w-]+\/[\w.-]+\.(m3u8|mp4|m4s)$/.test(asset) ||
      gridCaptures >= 60 ||
      (!asset.endsWith(".m3u8") && capturedGridAssets.has(asset))) return;
  gridCaptures++;
  capturedGridAssets.add(asset);
  const directory = "grid-hls-capture";
  fs.mkdirSync(directory, { recursive: true });
  const name = `${request.seq}-${path.posix.basename(asset)}`;
  await fs.promises.writeFile(path.join(directory, name), await response.body());
}
async function inspectSegment(response, request) {
  if (!request.path.includes("_video")) return;
  const dir = path.posix.dirname(request.path);
  if (checked.has(dir)) return;
  const bytes = await response.body();
  const received = Date.now();
  if (
    bytes.toString("ascii", 4, 8) === "ftyp" &&
    bytes.includes(Buffer.from("moov"))
  ) {
    initSegments.set(dir, bytes);
    return;
  }
  const init = initSegments.get(dir);
  if (!init || !bytes.includes(Buffer.from("moof"))) return;
  checked.add(dir);
  const child = spawn(
    probe,
    [
      "-v",
      "error",
      "-select_streams",
      "v:0",
      "-show_entries",
      "packet=pts_time,flags",
      "-of",
      "json",
      "-i",
      "pipe:0",
    ],
    { windowsHide: true, timeout: 5000 },
  );
  let result = "";
  child.stdout.on("data", (b) => (result += b));
  child.stderr.resume();
  child.stdin.on("error", () => {});
  child.on("error", () => log("probe_error", { dir }));
  child.on("close", () => {
    try {
      const key = JSON.parse(result).packets.find((p) => p.flags.includes("K"));
      if (key) {
        log(
          "first_keyframe_segment",
          { dir, pts: key.pts_time, seq: request.seq },
          received,
        );
        return;
      }
    } catch {}
    checked.delete(dir);
    log("no_keyframe_observed", { dir });
  });
  child.stdin.end(Buffer.concat([init, bytes]));
}
const session = randomUUID();
const out = fs.createWriteStream("viewer.jsonl", { flags: "a" });
function log(event, data = {}, at = Date.now()) {
  out.write(
    JSON.stringify({
      at: new Date(at).toISOString(),
      session,
      event,
      ...data,
    }) + "\n",
  );
}
function observe() {
  const stamp = () => performance.timeOrigin + performance.now();
  const send = (event, data = {}) =>
    void window.recordMedia(event, data, stamp());
  const videos = new Map();
  let counter = 0;
  function mount(v) {
    if (videos.has(v)) return;
    const id = ++counter;
    const label = v.getAttribute("aria-label");
    const layer = label === "CCTV Overview Arena" ? "overview" :
      label === "Video siaran" ? "primary_video" :
      ["legacy_ad", "grid", "focus"][Array.from(v.closest(".video-stage")?.querySelectorAll("video") ?? []).indexOf(v)] ?? "other";
    const visible = () => v.getAttribute("aria-hidden") !== "true" &&
      getComputedStyle(v).visibility === "visible" &&
      v.getBoundingClientRect().width > 1 && !v.closest(".matrix-source");
    const abort = new AbortController();
    videos.set(v, abort);
    const canvas = document.createElement("canvas");
    canvas.width = 96;
    canvas.height = 54;
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    let last = 0,
      first = true,
      decoded = false,
      generation = 0;
    const emit = (event, extra = {}) =>
      send(event, {
        id,
        generation,
        layer,
        t: v.currentTime,
        width: v.videoWidth,
        height: v.videoHeight,
        ...extra,
      });
    emit("mount");
    for (const event of [
      "emptied",
      "loadstart",
      "loadeddata",
      "playing",
      "pause",
      "waiting",
      "stalled",
      "error",
      "ended",
      "resize",
    ]) {
      v.addEventListener(
        event,
        () => {
          if (event === "loadstart") {
            generation++;
            first = true;
            last = 0;
            decoded = false;
            const current = generation;
            const sample = () => {
              if (abort.signal.aborted || decoded || generation !== current)
                return;
              if (v.webkitDecodedFrameCount > 0 && v.readyState >= 2) {
                decoded = true;
                emit("decoded_observed", { frames: v.webkitDecodedFrameCount });
              } else requestAnimationFrame(sample);
            };
            requestAnimationFrame(sample);
          }
          emit(event, { code: v.error?.code });
        },
        { signal: abort.signal },
      );
    }
    const timer = setInterval(() => {
      const q = v.getVideoPlaybackQuality();
      const frames = v.webkitDecodedFrameCount;
      if (!decoded && frames > 0) {
        decoded = true;
        emit("decoded_observed", { frames });
      }
      if (v.videoWidth)
        emit("quality", {
          frames,
          dropped: q.droppedVideoFrames,
          total: q.totalVideoFrames,
          ready: v.readyState,
          visible: visible(),
        focused: v.closest(".video-stage")?.classList.contains("focused") ?? false,
        });
    }, 1000);
    function frame(now, m) {
      if (abort.signal.aborted) return;
      const gap = last ? now - last : null;
      last = now;
      const stats = [];
      if (v.videoWidth === 1280 && v.videoHeight === 720) {
        try {
          ctx.drawImage(v, 0, 0, 96, 54);
          const px = ctx.getImageData(0, 0, 96, 54).data;
          for (const tile of window.gridTiles || []) {
            let n = 0,
              s = 0,
              s2 = 0;
            for (
              let y = Math.ceil(tile.y * 54);
              y < Math.floor((tile.y + tile.height) * 54);
              y++
            )
              for (
                let x = Math.ceil(tile.x * 96);
                x < Math.floor((tile.x + tile.width) * 96);
                x++
              ) {
                const i = 4 * (y * 96 + x),
                  l = (px[i] + 2 * px[i + 1] + px[i + 2]) / 4;
                s += l;
                s2 += l * l;
                n++;
              }
            stats.push([
              Math.round(s / n),
              Math.round(Math.sqrt(Math.max(0, s2 / n - (s / n) ** 2))),
            ]);
          }
        } catch {
          stats.push("unavailable");
        }
      }
      emit(first ? "first_render" : "render", {
        gap,
        pts: m.mediaTime,
        frames: m.presentedFrames,
        decodeMs: 1000 * m.processingDuration,
        stats,
        visible: visible(),
        focused: v.closest(".video-stage")?.classList.contains("focused") ?? false,
      });
      first = false;
      v.requestVideoFrameCallback(frame);
    }
    v.requestVideoFrameCallback(frame);
    abort.signal.onabort = () => {
      clearInterval(timer);
      emit("unmount");
    };
  }
  new MutationObserver(() => {
    for (const [v, a] of videos)
      if (!v.isConnected) {
        a.abort();
        videos.delete(v);
      }
    document.querySelectorAll("video").forEach(mount);
  }).observe(document, { childList: true, subtree: true });
  document.addEventListener(
    "click",
    (e) => {
      const b = e.target.closest("button");
      if (b)
        send("viewer_click", {
          label:
            b.getAttribute("aria-label") || b.textContent.trim().slice(0, 48),
        });
    },
    true,
  );
}
async function run() {
  const browser = await chromium.launch({ channel: "msedge" });
  try {
    const page = await browser.newPage({
      viewport: { width: 1366, height: 860 },
    });
    if (process.argv.includes("--local-player")) {
      await page.route("https://dev.megaallstararena.com/**", async (route) => {
        const url = new URL(route.request().url());
        if (
          url.pathname.startsWith("/live/") ||
          url.pathname.startsWith("/api/")
        )
          return route.continue();
        const response = await route.fetch({
          url: "http://127.0.0.1:5187" + url.pathname + url.search,
          maxRedirects: 0,
        });
        await route.fulfill({ response });
      });
      await page.routeWebSocket("**/*", () => {});
      page.on("pageerror", (e) => console.error(e.message.slice(0, 100)));
    }
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Media.enable");
    cdp.on("Media.playerErrorsRaised", ({ errors }) =>
      log("decoder_error", {
        errors: errors.map((e) => [e.errorType, e.code]),
      }),
    );
    await page.exposeFunction("recordMedia", log);
    await page.addInitScript(observe);
    let active = 0,
      ended = 0,
      requests = 0;
    const times = new WeakMap();
    const playlist = "/api/v1/media/livestream-programs";
    const arenaID = process.env.KICAU_TEST_ARENA_ID || "1";
    page.on("request", (r) => {
      const path = new URL(r.url()).pathname;
      if (!path.startsWith(playlist) && !path.startsWith("/live/")) return;
      const data = { path, method: r.method(), seq: ++requests };
      times.set(r, { ...data, start: Date.now() });
      log("request", data);
    });
    page.on("requestfailed", (r) => {
      if (times.has(r)) log("request_failed", times.get(r));
    });
    page.on("response", async (res) => {
      const req = times.get(res.request());
      if (!req) return;
      log("response", {
        ...req,
        status: res.status(),
        ms: Date.now() - req.start,
      });
      if (req.path.startsWith("/live/") && res.ok()) {
        void captureGridAsset(res, req).catch(() => log("capture_failed", { seq: req.seq }));
        if (req.path.endsWith("/index.m3u8"))
          checked.delete(path.posix.dirname(req.path));
        if (/\.(mp4|m4s)$/.test(req.path))
          void inspectSegment(res, req).catch(() =>
            log("probe_unavailable", { seq: req.seq }),
          );
      }
      if (req.path !== playlist || !res.ok()) return;
      try {
        const p = (await res.json()).data.find((p) => p.arena_id === arenaID);
        if (!p) {
          log("absent");
          return;
        }
        log("catalog", {
          mode: p.mode,
          primary: p.primary?.type,
          playbackId: p.primary?.playback_id,
          startedAtMs: p.primary?.started_at_ms,
          serverTimeMs: p.server_time_ms,
          requestStartMs: req.start,
          overview: p.primary?.overview_url,
          grid: p.stream_url,
          tiles: p.tiles?.map((t) => [t.name, t.number, t.stream_url]),
        });
        if (p.mode === "ROUND") {
          if (!active) {
            active = Date.now();
            console.log("ROUND", new Date());
          }
          ended = 0;
          await page.evaluate(
            (tiles) => (window.gridTiles = tiles),
            p.tiles || [],
          );
        } else if (active && !ended) ended = Date.now();
      } catch {
        log("catalog_error");
      }
    });
    await page.goto("https://dev.megaallstararena.com/", {
      waitUntil: "domcontentloaded",
    });
    await page
      .locator("video")
      .first()
      .waitFor({ state: "attached", timeout: process.argv.includes("--wait") ? 600000 : 20000 });
    if ((await page.locator("select").first().inputValue()) !== arenaID)
      await page.locator("select").first().selectOption(arenaID);
    console.log("ready", session);
    const start = Date.now();
    while (Date.now() - start < 3600000 && !fs.existsSync("stop")) {
      if (active && !ended && fs.existsSync("viewer-action")) {
        const action = fs.readFileSync("viewer-action", "utf8").trim();
        fs.unlinkSync("viewer-action");
        const button =
          action === "back"
            ? page.getByRole("button", { name: "Kembali ke 24 Kamera" })
            : /^[01]$/.test(action)
              ? page
                  .locator('button[aria-label^="Fokus "]:enabled')
                  .nth(Number(action))
              : null;
        if (button)
          await button
            .click({ timeout: 3000 })
            .catch(() => log("click_unavailable", { action }));
      }
      if (ended && Date.now() - ended > 20000) break;
      if (active && Date.now() - active > 720000) break;
      await sleep(500);
    }
  } finally {
    await browser.close();
    log("closed");
    out.end();
  }
}
run().catch((e) => {
  console.error(e.message);
  process.exitCode = 1;
});
