const { chromium } = require("playwright-core");
const assert = require("node:assert/strict");
(async () => {
  const browser = await chromium.launch({ channel: "msedge" });
  try {
    const page = await browser.newPage();
    const run = "a".repeat(32);
    let focus = false,
      puts = 0,
      polls = 0,
      fail = false,
      ads = false;
    const grid = "/live/a-1-e-7-web-grid-" + run + "/index.m3u8";
    const fhd = "/live/a-1-e-7-web-focus-" + run + "-0/index.m3u8";
    await page.route("**/api/v1/media/livestream-programs**", (r) => {
      if (r.request().method() === "PUT") {
        puts++;
        focus = true;
        return r.fulfill({ status: 204 });
      }
      polls++;
      if (fail) return r.fulfill({ status: 503 });
      return r.fulfill({
        json: {
          success: true,
          data: [
            {
              arena_id: "1",
              arena_name: "Test",
              revision: 1,
              mode: ads ? "ADS" : "ROUND",
              ads: [],
              stream_url: ads ? undefined : grid,
              tiles: [
                {
                  name: "A",
                  number: 1,
                  x: 0,
                  y: 0,
                  width: 0.45,
                  height: 1,
                  focus_url:
                    "/api/v1/media/livestream-programs/1/focus/" + run + "/0",
                  stream_url: focus ? fhd : undefined,
                },
              ],
            },
          ],
        },
      });
    });
    await page.addInitScript(() => {
      Object.defineProperty(window, "MediaSource", { value: undefined });
      const timer = window.setTimeout;
      window.setTimeout = (fn, ms, ...args) =>
        timer(
          fn,
          ms === 5000 && fn.name === "refresh"
            ? 400
            : window.slow && ms === 15000
              ? 500
              : ms,
          ...args,
        );
      window.loads = [];
      window.slow = false;
      const media = HTMLMediaElement.prototype;
      media.canPlayType = () => "probably";
      media.load = function () {};
      media.pause = function () {};
      media.play = async function () {
        queueMicrotask(() => this.dispatchEvent(new Event("playing")));
      };
      Object.defineProperty(media, "src", {
        get() {
          return this.getAttribute("data-playing") || "";
        },
        set(value) {
          this.setAttribute("data-playing", value);
          window.loads.push(value);
        },
      });
      Element.prototype.requestFullscreen = async () => {};
      HTMLVideoElement.prototype.requestVideoFrameCallback = function (cb) {
        this.present = cb;
        return 1;
      };
      HTMLVideoElement.prototype.cancelVideoFrameCallback = function () {
        this.present = null;
      };
    });
    page.on("pageerror", (err) => console.error(err.message));
    await page.goto("http://127.0.0.1:5187/", {
      waitUntil: "domcontentloaded",
    });
    const checkPortrait = async (element) => {
      const box = await element.boundingBox({ timeout: 15000 });
      assert.ok(
        box && Math.abs(box.width / box.height - 0.8) < 0.005,
        JSON.stringify(box),
      );
    };
    const tile = page.locator('button[aria-label^="Fokus "]').first();
    await checkPortrait(tile);
    await tile.click({ timeout: 15000 });
    await page.waitForFunction(
      () => window.loads.some((x) => x.includes("-focus-")),
      null,
      {
        timeout: 4000,
      },
    );
    const state = () =>
      page.evaluate(() => ({
        loads: window.loads.map((x) =>
          x.includes("-focus-") ? "fhd" : "grid",
        ),
        visible: [...document.querySelectorAll("video[aria-hidden=false]")].map(
          (x) => (x.src.includes("-focus-") ? "fhd" : "grid"),
        ),
      }));
    const pending = await state();
    await checkPortrait(page.locator(".focused .video-frame"));
    await page.evaluate(() =>
      document
        .querySelector('video[data-playing*="-focus-"]')
        .present?.(performance.now(), {}),
    );
    await page.waitForTimeout(60);
    const playing = await state();
    await checkPortrait(page.locator(".focused .video-frame"));
    await page.evaluate(() =>
      document
        .querySelector('video[data-playing*="-focus-"]')
        .dispatchEvent(new Event("error")),
    );
    await page.waitForTimeout(1250);
    const recovered = await state();
    console.log({ pending, playing, recovered, puts, polls });
    assert.deepEqual(pending.visible, ["grid"]);
    assert.deepEqual(playing.visible, ["fhd"]);
    assert.deepEqual(recovered.visible, ["grid"]);
    assert.deepEqual(recovered.loads, ["grid", "fhd"]);
    assert.equal(puts, 1);
    await page.getByText("Kembali ke 24 Kamera").click();
    await page.evaluate(() => (window.slow = true));
    await page.locator('button[aria-label^="Fokus "]').first().click();
    await page.waitForTimeout(750);
    const timedOut = await state();
    console.log("startup timeout", timedOut);
    assert.deepEqual(timedOut.loads, ["grid", "fhd", "fhd", "fhd"]);
    assert.deepEqual(timedOut.visible, ["grid"]);
    await page.getByText("Kembali ke 24 Kamera").click();
    fail = true;
    await page.evaluate(() => {
      const now = Date.now;
      Date.now = () => now() + 20000;
    });
    await page.waitForTimeout(1000);
    console.log("metadata outage", await state());
    assert.deepEqual((await state()).visible, ["grid"]);
    fail = false;
    ads = true;
    await page.waitForTimeout(600);
    assert.deepEqual((await state()).visible, []);

    const overviewPage = await browser.newPage();
    const overview = "/live/a-1-e-7-web-overview-" + run + "/index.m3u8";
    await overviewPage.addInitScript(() => {
      const media = HTMLMediaElement.prototype;
      const canPlayType = media.canPlayType;
      media.canPlayType = function (type) {
        return type === "application/vnd.apple.mpegurl" ? "maybe" : canPlayType.call(this, type);
      };
      const src = Object.getOwnPropertyDescriptor(media, "src");
      window.overviewSources = [];
      Object.defineProperty(media, "src", {
        ...src,
        set(value) {
          if (value.includes("-web-overview-")) window.overviewSources.push(value);
          src.set.call(this, value);
        },
      });
    });
    await overviewPage.route("**/api/v1/media/livestream-programs**", (route) =>
      route.fulfill({
        json: {
          success: true,
          data: [{
            arena_id: "1",
            arena_name: "Test",
            revision: 1,
            mode: "ADS",
            ads: [],
            primary: { type: "OVERVIEW", overview_url: overview },
          }],
        },
      }),
    );
    await overviewPage.route(`**${overview}`, (route) => route.fulfill({ status: 404 }));
    const overviewRequest = overviewPage.waitForRequest((request) =>
      new URL(request.url()).pathname === overview && request.resourceType() === "xhr",
    );
    await overviewPage.goto("http://127.0.0.1:5187/", { waitUntil: "domcontentloaded" });
    await overviewRequest;
    assert.deepEqual(await overviewPage.evaluate(() => window.overviewSources), []);
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
