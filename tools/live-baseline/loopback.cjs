const fs = require("node:fs"),
  path = require("node:path"),
  { spawn } = require("node:child_process");
const { setTimeout: sleep } = require("node:timers/promises");
const { chromium } = require("playwright-core");
const edge = path.resolve(__dirname, "../../local-app");
const exe = (name) => path.join(edge, "bin", name + ".exe");
const routes = JSON.parse(
  fs.readFileSync(path.join(edge, "runtime/mediamtx.yml"), "utf8"),
).paths;
const channels = ["117", "118"].map((ip) =>
  Object.keys(routes).find(
    (k) =>
      routes[k].source?.includes("192.168.1." + ip + ":") ||
      routes[k].source?.includes("192.168.1." + ip + "/"),
  ),
);
if (channels.some((x) => !x || !/^[a-zA-Z0-9-]+$/.test(x)))
  throw Error("Missing two local hub paths");
const children = new Set();
function start(name, args) {
  const p = spawn(exe(name), args, {
    windowsHide: true,
    stdio: ["pipe", "pipe", "pipe"],
  });
  children.add(p);
  p.on("exit", () => children.delete(p));
  p.stdin.on("error", () => {});
  return p;
}
const [profile = "original", count = "2"] = process.argv.slice(2);
if (
  !["original", "short", "low", "compact", "flush", "audio", "direct"].includes(
    profile,
  ) ||
  !(+count >= 1 && +count <= 60)
)
  throw Error("Invalid test");
const root = "http://127.0.0.1:18888";
let browser, server, active;
const config = "lab-" + process.pid + ".yml";
function cleanup() {
  for (const p of children) p.kill();
  if (fs.existsSync(config)) fs.unlinkSync(config);
}
process.once("exit", cleanup);
const watchdog = setTimeout(
  () => process.exit(2),
  30000 + Number(count) * 23000,
);
async function run() {
  const state = await (
    await fetch("http://127.0.0.1:8090/api/v1/local/round")
  ).json();
  if (["RUNNING", "PREPARING"].includes(state.data?.state))
    throw Error("Round active");
  fs.writeFileSync(
    config,
    [
      "logLevel: info",
      "rtsp: false",
      "rtmp: true",
      "rtmpAddress: 127.0.0.1:11935",
      "hls: true",
      "hlsAddress: 127.0.0.1:18888",
      "hlsVariant: fmp4",
      "hlsAlwaysRemux: true",
      "hlsSegmentDuration: " + (profile === "original" ? "1s" : "500ms"),
      "api: true",
      "apiAddress: 127.0.0.1:19997",
      "webrtc: false",
      "srt: false",
      "paths:",
      "  all_others:",
      "    overridePublisher: false",
    ].join("\n"),
  );
  server = start("mediamtx", [config]);
  server.stderr.on("data", (b) => console.error(b.toString().slice(0, 200)));
  server.stdout.on("data", (b) => {
    for (const line of b.toString().split("\n")) {
      if (line.includes("ERR")) console.error(line.slice(0, 200));
      if (
        active &&
        line.includes(active.name) &&
        line.includes("is publishing")
      )
        active.publish = Date.now() - active.start;
    }
  });
  await sleep(600);
  if (server.exitCode !== null) throw Error("Test server exited");
  browser = await chromium.launch({ channel: "msedge" });
  const page = await browser.newPage();
  const app = process.argv[4] === "app";
  let runID, playlist;
  if (app) {
    const grid = "a-1-e-7-web-grid-" + "a".repeat(32);
    const sd = start("ffmpeg", [
      "-loglevel",
      "error",
      "-re",
      "-f",
      "lavfi",
      "-i",
      "testsrc2=size=320x180:rate=10",
      "-threads",
      "1",
      "-c:v",
      "libx264",
      "-preset",
      "ultrafast",
      "-tune",
      "zerolatency",
      "-g",
      "10",
      "-f",
      "flv",
      "rtmp://127.0.0.1:11935/" + grid,
    ]);
    sd.stderr.on("data", (b) => console.error(b.toString().slice(0, 120)));
    await page.route("**/api/v1/media/livestream-programs**", (r) => {
      if (r.request().method() === "PUT")
        return r.fulfill({ status: 204, headers: { Location: playlist } });
      return r.fulfill({
        json: {
          success: true,
          data: [
            {
              arena_id: "1",
              arena_name: "Test",
              mode: "ROUND",
              revision: 1,
              ads: [],
              stream_url: "/live/" + grid + "/index.m3u8",
              tiles: [
                {
                  name: "A",
                  number: 1,
                  x: 0,
                  y: 0,
                  width: 1,
                  height: 1,
                  focus_url:
                    "/api/v1/media/livestream-programs/1/focus/" + runID + "/0",
                },
              ],
            },
          ],
        },
      });
    });
    await page.route("**/live/**", async (r) => {
      const u = new URL(r.request().url());
      try {
        await r.fulfill({
          response: await r.fetch({
            url: root + u.pathname.slice(5) + u.search,
          }),
        });
      } catch {
        await r.abort().catch(() => {});
      }
    });
    page.on("pageerror", (err) => console.error(err.message));
    await sleep(2300);
  }
  await page.route(root + "/test.html", (route) =>
    route.fulfill({
      contentType: "text/html",
      body: "<video muted playsinline></video>",
    }),
  );
  await page.goto(root + "/test.html");
  const useHls = process.argv[4] === "hls";
  if (useHls)
    await page.addScriptTag({
      path: path.resolve(
        process.env.WEB_ROOT,
        "node_modules/hls.js/dist/hls.min.js",
      ),
    });
  page.on("response", (r) => {
    if (active && r.status() >= 400)
      console.log("http", r.status(), new URL(r.url()).pathname);
  });
  page.on("response", (r) => {
    if (
      active &&
      r.url().includes(active.name) &&
      r.url().includes("index.m3u8") &&
      r.status() === 200
    )
      active.manifest ??= Date.now() - active.start;
  });
  for (let i = 0; i < Number(count); i++) {
    const status = await (
      await fetch("http://127.0.0.1:8090/api/v1/local/round")
    ).json();
    if (
      !status.data?.state ||
      ["RUNNING", "PREPARING"].includes(status.data.state)
    )
      throw Error("Round not idle");
    const camera = (i + (process.argv[5] === "118" ? 1 : 0)) % 2;
    runID = require("node:crypto").randomBytes(16).toString("hex");
    const name = app
      ? "a-1-e-7-web-focus-" + runID + "-0"
      : "cam" + camera + "trial" + i;
    playlist = "/live/" + name + "/index.m3u8";
    if (app) {
      await page.goto("http://127.0.0.1:5187/", {
        waitUntil: "domcontentloaded",
      });
      await page
        .locator('button[aria-label^="Fokus "]')
        .first()
        .waitFor({ timeout: 10000 });
    }
    const low = !["original", "short"].includes(profile);
    const compact = profile === "compact";
    const args = [
      "-hide_banner",
      "-loglevel",
      "error",
      "-rtsp_transport",
      "tcp",
      "-timeout",
      "10000000",
      ...(low
        ? [
            "-analyzeduration",
            "150000",
            "-probesize",
            "256000",
            "-threads",
            "2",
          ]
        : []),
      "-i",
      "rtsp://127.0.0.1:8554/" + channels[camera],
      "-map",
      "0:v:0",
      "-map",
      "0:a:0?",
      "-vf",
      "setpts=PTS-STARTPTS,scale=1920:1080",
      "-af",
      "asetpts=PTS-STARTPTS",
      "-threads:v",
      "2",
      "-c:v",
      "libx264",
      "-preset",
      "veryfast",
      "-tune",
      "zerolatency",
      "-pix_fmt",
      "yuv420p",
      "-crf",
      "20",
      "-maxrate",
      compact ? "3500k" : "6M",
      "-bufsize",
      compact ? "1750k" : "12M",
      "-force_key_frames",
      "expr:gte(t,n_forced*" + (profile === "original" ? "2" : "0.5") + ")",
      "-c:a",
      "aac",
      "-b:a",
      "128k",
      "-progress",
      "pipe:1",
      "-nostats",
      "-stats_period",
      "0.1",
      "-f",
      "flv",
      "rtmp://127.0.0.1:11935/" + name,
    ];
    if (["flush", "direct"].includes(profile))
      args.splice(
        -3,
        0,
        "-flush_packets",
        "1",
        "-max_interleave_delta",
        "100000",
      );
    if (["audio", "direct"].includes(profile))
      args.splice(-3, 0, "-ar", "48000");
    const trial = (active = {
      name,
      profile,
      player: app ? "app" : useHls ? "hls" : "native",
      camera: 117 + camera,
      start: Date.now(),
      decodeErrors: 0,
    });
    if (app) {
      const put = page.waitForRequest(
        (r) => r.method() === "PUT" && r.url().endsWith("/0?activate=1"),
        { timeout: 3000 },
      );
      await page.evaluate(() => {
        const [, sd, v] = document.querySelectorAll("video");
        let last = performance.now(),
          maxGap = 0,
          frames = 0,
          decoded;
        const watch = (now) => {
          maxGap = Math.max(maxGap, now - last);
          last = now;
          frames++;
          sd.requestVideoFrameCallback(watch);
        };
        sd.requestVideoFrameCallback(watch);
        v.addEventListener(
          "loadeddata",
          () => {
            decoded = Date.now();
          },
          { once: true },
        );
        window.result = new Promise((resolve) => {
          setTimeout(() => resolve({ error: "timeout" }), 11000);
          v.requestVideoFrameCallback(() => {
            const frame = Date.now();
            function visible() {
              if (v.getAttribute("aria-hidden") === "false")
                resolve({
                  frame,
                  visible: Date.now(),
                  width: v.videoWidth,
                  height: v.videoHeight,
                  decoded,
                  sdFrames: frames,
                  sdMaxGap: Math.round(
                    Math.max(maxGap, performance.now() - last),
                  ),
                });
              else requestAnimationFrame(visible);
            }
            visible();
          });
        });
        document.querySelector('button[aria-label^="Fokus "]').click();
      });
      await put;
      trial.request = Date.now() - trial.start;
    }
    const p = start("ffmpeg", args);
    p.stderr.on("data", (b) => {
      trial.decodeErrors += (
        b.toString().match(/Error constructing|Could not find ref/g) || []
      ).length;
      if (/failed|unknown|invalid/i.test(b.toString()))
        console.error(
          b
            .toString()
            .replace(/rtsp:\/\/\S+/g, "input")
            .slice(0, 140),
        );
    });
    p.stdout.on("data", (b) => {
      if (/frame=\s*[1-9]/.test(b.toString()))
        trial.output ??= Date.now() - trial.start;
    });
    while (Date.now() - trial.start < 9000 && p.exitCode === null) {
      const data = await (
        await fetch("http://127.0.0.1:19997/v3/paths/list")
      ).json();
      if (data.items?.some((x) => x.name === name && x.ready)) {
        trial.ready = Date.now() - trial.start;
        break;
      }
      await sleep(60);
    }
    if (app) {
      const result = await page.evaluate(() => window.result);
      Object.assign(
        trial,
        result,
        result.visible ? { render: result.visible - trial.start } : {},
      );
    } else if (trial.ready)
      Object.assign(
        trial,
        await page.evaluate(
          ({ url, start }) =>
            new Promise((resolve) => {
              const v = document.createElement("video");
              v.muted = true;
              document.body.replaceChildren(v);
              let hls,
                done = false;
              const finish = (out) => {
                if (done) return;
                done = true;
                clearTimeout(timer);
                v.onerror = null;
                hls?.destroy();
                v.pause();
                v.removeAttribute("src");
                v.load();
                resolve(out);
              };
              const timer = setTimeout(
                () => finish({ error: "timeout" }),
                10500,
              );
              v.onerror = () =>
                finish({
                  error: "video " + v.error?.code,
                  detail: v.error?.message,
                });
              if (window.Hls) {
                hls = new Hls();
                hls.on(Hls.Events.ERROR, (_, d) => {
                  if (d.fatal) finish({ error: d.details });
                });
                hls.attachMedia(v);
                hls.loadSource(url);
              } else v.src = url;
              v.requestVideoFrameCallback(() =>
                finish({
                  render: Date.now() - start,
                  width: v.videoWidth,
                  height: v.videoHeight,
                }),
              );
              v.play().catch(() => finish({ error: "play" }));
            }),
          { url: root + "/" + name + "/index.m3u8", start: trial.start },
        ),
      );
    active = null;
    p.kill();
    fs.appendFileSync("results.jsonl", JSON.stringify(trial) + "\n");
    console.log(JSON.stringify(trial));
    await sleep(200);
  }
}
run()
  .catch((e) => {
    console.error(e.message);
    process.exitCode = 1;
  })
  .finally(async () => {
    clearTimeout(watchdog);
    cleanup();
    if (browser) await browser.close();
  });
